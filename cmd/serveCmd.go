package cmd

import (
	"bufio"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var port int
var basePath string

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start HTTP server",
	Run: func(cmd *cobra.Command, args []string) {
		if err := initManager(); err != nil {
			log.Fatal(err)
		}
		startServer()
	},
}

func init() {
	RootCmd.AddCommand(serveCmd)
	serveCmd.Flags().IntVarP(&port, "port", "p", 8080, "Port for the HTTP server")
	serveCmd.Flags().StringVar(&basePath, "base-path", "", "URL prefix (e.g. /ernest) for reverse-proxy operation")
}

func startServer() {
	// Normalize basePath: must start with /, must not end with /
	if basePath != "" {
		if !strings.HasPrefix(basePath, "/") {
			basePath = "/" + basePath
		}
		basePath = strings.TrimRight(basePath, "/")
	}

	// Parse the HTML template once at startup
	if err := parseRoomTemplate(templateFS); err != nil {
		log.Fatalf("Failed to parse room template: %v", err)
	}
	if err := parseRoomsTemplate(templateFS); err != nil {
		log.Fatalf("Failed to parse rooms template: %v", err)
	}

	// Load .env file if present (before auth setup so env vars take effect)
	loadEnvFile("/app/.env")

	srv := &Server{manager: manager, auth: authFromEnv()}
	mux := newMux(srv, basePath)

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Ernest starting on http://localhost%s (basePath=%q)\n", addr, basePath)
	if err := newHTTPServer(addr, mux).ListenAndServe(); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

// newHTTPServer is the one place the HTTP server is configured. The header
// timeout bounds a client that sends a request line and then stalls; the idle
// timeout closes kept-alive connections that stopped talking. Write and read
// timeouts stay zero on purpose: the event stream is a long-lived response and
// a deadline would cut it.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

// newMux registers every route on a fresh mux. The base path is an argument
// rather than a package variable so a test can build the mux without binding a
// port. An empty prefix registers no prefix handler: mux.HandleFunc("") panics
// with "http: invalid pattern" under Go 1.22+.
func newMux(srv *Server, prefix string) *http.ServeMux {
	mux := http.NewServeMux()

	register := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(prefix+pattern, handler)
	}

	// Health check
	mux.HandleFunc("/healthz", handleHealthz)
	if prefix != "" {
		register("/healthz", handleHealthz)
	}

	// Legacy API endpoints (backward-compat, map to "default" room)
	register("/api/cards", srv.handleDefaultCards)
	register("/api/draw", srv.handleDefaultDraw)
	register("/api/drawn", srv.handleDefaultDrawn)
	register("/api/shuffle", srv.handleDefaultShuffle)
	register("/events", srv.handleDefaultSSE)

	// Admin endpoints
	register("/api/admin/room/create", srv.adminMW(srv.handleCreateRoom))
	register("/api/admin/room/delete", srv.adminMW(srv.handleDeleteRoom))
	register("/api/admin/room/rename", srv.adminMW(srv.handleRenameRoom))
	register("/api/admin/room/set-secret", srv.adminMW(srv.handleAdminSetSecret))
	register("/api/admin/room/clear-drawn", srv.adminMW(srv.handleAdminClearDrawn))
	register("/api/admin/rooms", srv.adminMW(srv.handleListRooms))
	register("/api/admin/rooms/detail", srv.adminMW(srv.handleAdminRoomDetails))

	// Auth endpoints
	register("/auth/login", srv.handleAdminLogin)
	register("/auth/logout", srv.handleAdminLogout)
	register("/auth/status", srv.handleAdminStatus)

	// Dynamic room routes: /{deck}/{room}/...
	// This also serves static files by checking for known prefixes.
	if prefix != "" {
		mux.HandleFunc(prefix+"/{deck}/{rest...}", srv.handleRoomRoot)
	} else {
		mux.HandleFunc("/{deck}/{rest...}", srv.handleRoomRoot)
	}

	// Static files
	fs := http.FileServer(http.Dir("static"))
	registerFS := func(pattern string) {
		mux.Handle(prefix+pattern, http.StripPrefix(prefix, fs))
	}
	registerFS("/cards/")
	registerFS("/bazaarat_cards.json")

	// Root handler: the base path lists all rooms, a bare base path redirects.
	rootHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == prefix+"/" || (prefix == "" && r.URL.Path == "/") {
			srv.handleRoomsIndex(w, r)
			return
		}
		if prefix != "" && r.URL.Path == prefix {
			http.Redirect(w, r, prefix+"/", http.StatusMovedPermanently)
			return
		}
		http.NotFound(w, r)
	}
	mux.HandleFunc("/", rootHandler)
	if prefix != "" {
		mux.HandleFunc(prefix, rootHandler)
	}

	return mux
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "ok")
}

// Server holds HTTP handlers and their dependencies
type Server struct {
	manager *RoomManager
	auth    *AuthManager
}

// ---------- Room Dispatcher (wildcard routes) ----------

func (s *Server) handleRoomRoot(w http.ResponseWriter, r *http.Request) {
	deck := r.PathValue("deck")
	rest := r.PathValue("rest")
	if deck == "" {
		http.NotFound(w, r)
		return
	}

	// Static files: serve /cards/ and .json from static/
	if deck == "cards" {
		r2 := *r
		r2.URL.Path = "/cards" + rest
		http.FileServer(http.Dir("static")).ServeHTTP(w, &r2)
		return
	}
	if deck == "bazaarat_cards.json" && (rest == "" || rest == "/") {
		r2 := *r
		r2.URL.Path = "/bazaarat_cards.json"
		http.FileServer(http.Dir("static")).ServeHTTP(w, &r2)
		return
	}

	room := strings.TrimPrefix(rest, "/")
	if room == "" {
		http.NotFound(w, r)
		return
	}
	if slash := strings.Index(room, "/"); slash >= 0 {
		room = room[:slash]
	}
	if room == "" {
		http.NotFound(w, r)
		return
	}
	roomKey := deck + "/" + room

	// The word list does not depend on deck or room state, so it answers even
	// before a room has been created. Without this the request would fall
	// through to the index page and return HTML.
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/api/words") {
		s.serveRoomWords(w, r, roomKey)
		return
	}

	existentRoom := s.manager.GetRoom(roomKey)

	// If room doesn't exist, serve index.html with ROOM_EXISTS=false
	// so the frontend can prompt an admin to create it
	if existentRoom == nil {
		s.serveRoomIndex(w, r, deck, room, roomKey)
		return
	}

	remaining := "/" + strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, basePath+"/"+deck+"/"+room+"/"), r.URL.Path[0:0])
	if !strings.HasPrefix(remaining, "/") {
		remaining = "/" + remaining
	}
	if strings.HasSuffix(remaining, "//") {
		remaining = strings.TrimSuffix(remaining, "/")
	}

	// Room auth middleware: block protected endpoints if room has a secret
	// and the user hasn't authenticated. Skip for index page and auth endpoint.
	if existentRoom.Secret != "" {
		adminLoggedIn := s.auth != nil && s.auth.Enabled() && s.auth.Authenticated(r)
		cookieValid := verifyRoomCookie(r, roomKey, existentRoom.Secret)
		if !adminLoggedIn && !cookieValid {
			if remaining != "/" && remaining != "" &&
				!strings.HasSuffix(remaining, "/auth/enter") && remaining != "/auth/enter" {
				writeJSONError(w, http.StatusForbidden, "authentication required")
				return
			}
		}
	}

	switch {
	case remaining == "/" || remaining == "":
		s.serveRoomIndex(w, r, deck, room, roomKey)
	case strings.HasSuffix(remaining, "/auth/enter") || remaining == "/auth/enter":
		s.handleRoomAuthEnter(w, r)
	case strings.HasSuffix(remaining, "/events"):
		s.serveRoomSSE(w, r, roomKey, existentRoom)
	case strings.HasSuffix(remaining, "/api/cards"):
		s.serveRoomCards(w, r, roomKey)
	case strings.HasSuffix(remaining, "/api/draw"):
		s.serveRoomDraw(w, r, roomKey)
	case strings.HasSuffix(remaining, "/api/drawn"):
		s.serveRoomDrawn(w, r, roomKey)
	case strings.HasSuffix(remaining, "/api/words"):
		s.serveRoomWords(w, r, roomKey)
	case strings.HasSuffix(remaining, "/api/shuffle"):
		s.serveRoomShuffle(w, r, roomKey)
	default:
		http.NotFound(w, r)
	}
}

// handleRoomsIndex renders the entry page under the base path. It lists every
// room that exists, including rooms that ask for a secret; the secret itself
// never reaches the page.
func (s *Server) handleRoomsIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if roomsTmpl == nil {
		if err := parseRoomsTemplate(templateFS); err != nil {
			log.Printf("Failed to parse rooms template: %v", err)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}

	keys := s.manager.ListRooms()
	base := strings.TrimSuffix(r.URL.Path, "/")
	groups := make([]DeckGroup, 0, 4)
	groupIndex := make(map[string]int, 4)
	adminEntry := ""

	for _, key := range keys {
		deck, room, ok := strings.Cut(key, "/")
		if !ok {
			deck, room = key, key
		}

		idx, seen := groupIndex[deck]
		if !seen {
			name := deck
			if cfg, ok := s.manager.GetDeckConfig(deck); ok && cfg.Name != "" {
				name = cfg.Name
			}
			groups = append(groups, DeckGroup{Name: html.EscapeString(name)})
			idx = len(groups) - 1
			groupIndex[deck] = idx
		}

		secretSet := false
		if details := s.manager.GetRoomDetails(key); details != nil {
			if v, ok := details["secret_set"].(bool); ok {
				secretSet = v
			}
		}

		link := html.EscapeString(base + "/" + key + "/")
		groups[idx].Rooms = append(groups[idx].Rooms, RoomRow{
			ID:        html.EscapeString(room),
			Link:      link,
			SecretSet: secretSet,
		})
		if adminEntry == "" {
			adminEntry = link
		}
	}

	adminLoggedIn := s.auth != nil && s.auth.Enabled() && s.auth.Authenticated(r)

	data := RoomsPageData{
		BasePath:      base,
		DeckGroups:    groups,
		AdminLoggedIn: adminLoggedIn,
		AdminEntry:    adminEntry,
	}
	if err := renderRoomsPage(w, data); err != nil {
		log.Printf("Rooms template render error: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

func (s *Server) serveRoomIndex(w http.ResponseWriter, r *http.Request, deck, room, roomKey string) {
	// Check auth state
	adminLoggedIn := s.auth != nil && s.auth.Enabled() && s.auth.Authenticated(r)
	roomAuthRequired := false
	roomExists := true
	existentRoom := s.manager.GetRoom(roomKey)
	if existentRoom == nil {
		roomExists = false
	} else if existentRoom.Secret != "" {
		if !verifyRoomCookie(r, roomKey, existentRoom.Secret) {
			roomAuthRequired = true
		}
	}
	// If admin is logged in, they don't need room secret
	if adminLoggedIn {
		roomAuthRequired = false
	}

	roomPath := "/" + deck + "/" + room

	// Build deck IDs JSON
	deckIDs := s.manager.ListDecks()
	deckIDsJSON := "[]"
	if b, err := json.Marshal(deckIDs); err == nil {
		deckIDsJSON = string(b)
	}

	// Build deck config JSON
	deckConfigJSON := "{}"
	deckName := "Ernest"
	if config, ok := s.manager.GetDeckConfig(deck); ok {
		if b, err := json.Marshal(config); err == nil {
			deckConfigJSON = string(b)
		}
		if config.Name != "" {
			deckName = config.Name
		}
	}

	data := PageData{
		BasePath:         basePath,
		RoomPath:         roomPath,
		RoomAuthRequired: boolToJS(roomAuthRequired),
		AdminLoggedIn:    boolToJS(adminLoggedIn),
		RoomExists:       boolToJS(roomExists),
		DeckIDsJSON:      deckIDsJSON,
		DeckConfigJSON:   deckConfigJSON,
		DeckID:           deck,
		// The template is text/template, so the name is escaped here: it comes
		// from a deck file, not from source.
		DeckName: html.EscapeString(deckName),
		// Title and heading name the deck and the room, so a reader knows
		// which spread is on screen. Both parts come from a deck file and from
		// the URL, so both are escaped before they reach the template.
		PageTitle: "Ernest - " + html.EscapeString(deckName) + " - " + html.EscapeString(room),
		Heading:   html.EscapeString(deckName) + " - " + html.EscapeString(room),
	}

	if err := renderRoomIndex(w, data); err != nil {
		log.Printf("Template render error: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

func (s *Server) serveRoomCards(w http.ResponseWriter, r *http.Request, roomKey string) {
	if r.Method != http.MethodGet {
		http.Error(w, "Only GET allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(s.manager.AllCards(roomKey))
}

func (s *Server) serveRoomDraw(w http.ResponseWriter, r *http.Request, roomKey string) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Only POST allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Form error", http.StatusBadRequest)
		return
	}
	userName := r.FormValue("username")
	question := r.FormValue("question")
	const maxUserLen = 100
	const maxQuestionLen = 500
	if len(userName) > maxUserLen {
		userName = userName[:maxUserLen]
	}
	if len(question) > maxQuestionLen {
		question = question[:maxQuestionLen]
	}
	drawn, err := s.manager.DrawCard(roomKey, userName, question)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(drawn)
}

func (s *Server) serveRoomDrawn(w http.ResponseWriter, r *http.Request, roomKey string) {
	if r.Method != http.MethodGet {
		http.Error(w, "Only GET allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(s.manager.ListDrawnCards(roomKey))
}

func (s *Server) serveRoomShuffle(w http.ResponseWriter, r *http.Request, roomKey string) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Only POST allowed", http.StatusMethodNotAllowed)
		return
	}
	s.manager.ShuffleRoom(roomKey)
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"status":"ok","message":"Deck reshuffled"}`)
}

func (s *Server) serveRoomSSE(w http.ResponseWriter, r *http.Request, roomKey string, room *Room) {
	log.Printf("SSE: new client (room=%s)", roomKey)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}
	clientChan := make(chan DrawnCard, 10)
	room.clientsMu.Lock()
	room.clients[clientChan] = true
	room.clientsMu.Unlock()
	defer func() {
		room.clientsMu.Lock()
		delete(room.clients, clientChan)
		room.clientsMu.Unlock()
		close(clientChan)
		log.Println("SSE: client disconnected")
	}()
	fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case card, ok := <-clientChan:
			if !ok {
				return
			}
			ev := SSEEvent{Type: "draw", Payload: card}
			b, err := json.Marshal(ev)
			if err != nil {
				log.Printf("SSE: JSON error: %v", err)
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

// ---------- Legacy endpoints (map to "default" room) ----------

func (s *Server) handleDefaultCards(w http.ResponseWriter, r *http.Request) {
	s.serveRoomCards(w, r, "bazaarat/default")
}
func (s *Server) handleDefaultDraw(w http.ResponseWriter, r *http.Request) {
	s.serveRoomDraw(w, r, "bazaarat/default")
}
func (s *Server) handleDefaultDrawn(w http.ResponseWriter, r *http.Request) {
	s.serveRoomDrawn(w, r, "bazaarat/default")
}
func (s *Server) handleDefaultShuffle(w http.ResponseWriter, r *http.Request) {
	s.serveRoomShuffle(w, r, "bazaarat/default")
}
func (s *Server) handleDefaultSSE(w http.ResponseWriter, r *http.Request) {
	room := s.manager.GetRoom("bazaarat/default")
	if room == nil {
		http.Error(w, "Room not found", http.StatusInternalServerError)
		return
	}
	s.serveRoomSSE(w, r, "bazaarat/default", room)
}

var (
	//go:embed index.html rooms.html
	templateFS embed.FS
)

// loadEnvFile reads KEY=VALUE lines from path and sets them as env vars.
// Ignores comments, blank lines, and lines without '='.
func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // file not present is fine
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		// Security: restrict to known admin env vars.
		if key != "ERNEST_ADMIN_USER" && key != "ERNEST_ADMIN_PASSWORD_HASH" {
			continue
		}

		// Remove surrounding quotes if present
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		os.Setenv(key, value)
	}
	if err := scanner.Err(); err != nil {
		return
	}
}
