package cmd

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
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

	mux := http.NewServeMux()

	srv := &Server{manager: manager}

	// Helper to register route with optional basePath prefix
	prefix := basePath
	register := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(prefix+pattern, handler)
	}

	// Health check (root always; under basePath only when prefix is set)
	mux.HandleFunc("/healthz", handleHealthz)
	if prefix != "" {
		register("/healthz", handleHealthz)
	}

	// API endpoints
	register("/api/cards", srv.handleAllCards)
	register("/api/draw", srv.handleDrawCard)
	register("/api/drawn", srv.handleDrawnCards)
	register("/api/shuffle", srv.handleShuffle)
	register("/events", srv.handleSSE)

	// Admin endpoints
	register("/api/admin/room/create", adminMiddleware(srv.handleCreateRoom))
	register("/api/admin/room/delete", adminMiddleware(srv.handleDeleteRoom))
	register("/api/admin/rooms", adminMiddleware(srv.handleListRooms))

	// New explicit routes for default room under per-room URL structure
	register("/bazaarat/default/", srv.handleIndex)
	register("/bazaarat/default/api/cards", srv.handleAllCards)
	register("/bazaarat/default/api/draw", srv.handleDrawCard)
	register("/bazaarat/default/api/drawn", srv.handleDrawnCards)
	register("/bazaarat/default/api/shuffle", srv.handleShuffle)
	register("/bazaarat/default/events", srv.handleSSE)

	// Static files
	fs := http.FileServer(http.Dir("static"))
	registerFS := func(pattern string) {
		mux.Handle(prefix+pattern, http.StripPrefix(prefix, fs))
	}
	registerFS("/cards/")
	registerFS("/bazaarat_cards.json")

	// Main page
	register("/", srv.handleIndex)

	// If basePath is set, redirect bare basePath to basePath/
	if prefix != "" {
		mux.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == prefix {
				http.Redirect(w, r, prefix+"/", http.StatusMovedPermanently)
				return
			}
			mux.ServeHTTP(w, r)
		})
	}

	// Backward-compat redirect: root -> default room
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == prefix+"/" {
			http.Redirect(w, r, prefix+"/bazaarat/default/", http.StatusMovedPermanently)
			return
		}
		mux.ServeHTTP(w, r)
	})

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Ernest starting on http://localhost%s (basePath=%q)\n", addr, basePath)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "ok")
}

// Server holds HTTP handlers and their dependencies
type Server struct {
	manager *RoomManager
}

func (s *Server) roomKeyFromRequest(r *http.Request) string {
	localPath := r.URL.Path
	if basePath != "" {
		if !strings.HasPrefix(localPath, basePath) {
			return "default"
		}
		localPath = strings.TrimPrefix(localPath, basePath)
	}
	// Old-style paths without deck/room segment (backward compat)
	if localPath == "/" || strings.HasPrefix(localPath, "/api/") || localPath == "/events" {
		return "default"
	}
	deck, room, _, err := parseRoomPath(r.URL.Path, basePath)
	if err != nil || deck == "" || room == "" {
		return "default"
	}
	key := deck + "/" + room
	// Backward compat: if the composite room does not exist but a legacy "default" room does,
	// fall back to the legacy key for default rooms.
	if room == "default" && s.manager.GetRoom(key) == nil && s.manager.GetRoom("default") != nil {
		return "default"
	}
	return key
}

func (s *Server) handleAllCards(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Only GET allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	roomKey := s.roomKeyFromRequest(r)
	json.NewEncoder(w).Encode(s.manager.AllCards(roomKey))
}

func (s *Server) handleDrawnCards(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Only GET allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	roomKey := s.roomKeyFromRequest(r)
	json.NewEncoder(w).Encode(s.manager.ListDrawnCards(roomKey))
}

func (s *Server) handleDrawCard(w http.ResponseWriter, r *http.Request) {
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

	drawn, err := s.manager.DrawCard(s.roomKeyFromRequest(r), userName, question)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(drawn)
}

func (s *Server) handleShuffle(w http.ResponseWriter, r *http.Request) {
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

	s.manager.ShuffleRoom(s.roomKeyFromRequest(r))

	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"status":"ok","message":"Deck reshuffled"}`)
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	log.Println("SSE: new client connected")

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	room := s.manager.GetRoom(s.roomKeyFromRequest(r))
	if room == nil {
		http.Error(w, "Room not found", http.StatusInternalServerError)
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

	// Send initial comment to establish connection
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
			event := SSEEvent{Type: "draw", Payload: card}
			cardJSON, err := json.Marshal(event)
			if err != nil {
				log.Printf("SSE: JSON error: %v", err)
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", cardJSON)
			flusher.Flush()
		case <-ticker.C:
			// Heartbeat to keep connection alive through proxies/browsers
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	validIndex := false
	roomPath := ""

	path := r.URL.Path
	if path == basePath+"/" || path == "/" {
		validIndex = true
		roomPath = ""
	} else {
		deck, room, remaining, err := parseRoomPath(path, basePath)
		if err == nil && deck != "" && room != "" && remaining == "/" {
			validIndex = true
			roomPath = "/" + deck + "/" + room
		}
	}

	if !validIndex {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Inject basePath into HTML so JS can use it for API calls
	html := strings.Replace(indexHTML, "const BASE_PATH = \"\";", "const BASE_PATH = \""+basePath+"\";", 1)

	// Inject ROOM_PATH into HTML so JS can use it for per-room API calls
	html = strings.Replace(html, "const ROOM_PATH = \"\";", "const ROOM_PATH = \""+roomPath+"\";", 1)

	// Inject DECK_CONFIG into HTML so frontend can render generically
	deckConfigJSON := "{}"
	if config, ok := s.manager.GetDeckConfig("bazaarat"); ok {
		if b, err := json.Marshal(config); err == nil {
			deckConfigJSON = string(b)
		}
	}
	html = strings.Replace(html, "const DECK_CONFIG = {};", "const DECK_CONFIG = "+deckConfigJSON+";", 1)

	fmt.Fprint(w, html)
}

var (
	//go:embed index.html
	indexHTML string
)
