package cmd

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/spf13/cobra"
)

var port int

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "HTTP Server starten",
	Run: func(cmd *cobra.Command, args []string) {
		if err := loadDeck(); err != nil {
			log.Fatal(err)
		}
		startServer()
	},
}

func init() {
	RootCmd.AddCommand(serveCmd)
	serveCmd.Flags().IntVarP(&port, "port", "p", 8080, "Port fuer den HTTP Server")
}

func startServer() {
	mux := http.NewServeMux()

	// API endpoints
	mux.HandleFunc("/api/cards", handleAllCards)
	mux.HandleFunc("/api/draw", handleDrawCard)
	mux.HandleFunc("/api/drawn", handleDrawnCards)
	mux.HandleFunc("/api/shuffle", handleShuffle)
	mux.HandleFunc("/events", handleSSE)

	// Static files
	fs := http.FileServer(http.Dir("static"))
	mux.Handle("/cards/", fs)
	mux.Handle("/bazaarat_cards.json", fs)

	// Main page
	mux.HandleFunc("/", handleIndex)

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Ernest startet auf http://localhost%s\n", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server-Fehler: %v", err)
	}
}

func handleAllCards(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Nur GET erlaubt", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	mu.Lock()
	defer mu.Unlock()
	json.NewEncoder(w).Encode(deck)
}

func handleDrawnCards(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Nur GET erlaubt", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	mu.Lock()
	defer mu.Unlock()
	json.NewEncoder(w).Encode(spread)
}

func handleDrawCard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Nur POST erlaubt", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formular-Fehler", http.StatusBadRequest)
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

	drawn, err := drawRandomCard(userName, question)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(drawn)
}

func handleShuffle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Nur POST erlaubt", http.StatusMethodNotAllowed)
		return
	}

	mu.Lock()
	available = shuffleDeck()
	spread = nil
	mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"status":"ok","message":"Stapel neu gemischt"}`)
}

func handleSSE(w http.ResponseWriter, r *http.Request) {
	log.Println("SSE: Neuer Client verbunden")

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE nicht unterstuetzt", http.StatusInternalServerError)
		return
	}

	clientChan := make(chan DrawnCard, 10)
	clientsMu.Lock()
	clients[clientChan] = true
	clientsMu.Unlock()

	defer func() {
		clientsMu.Lock()
		delete(clients, clientChan)
		clientsMu.Unlock()
		close(clientChan)
		log.Println("SSE: Client getrennt")
	}()

	// Send initial comment to establish connection
	fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	for {
		select {
		case card, ok := <-clientChan:
			if !ok {
				return
			}
			cardJSON, err := json.Marshal(card)
			if err != nil {
				log.Printf("SSE: JSON-Fehler: %v", err)
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", cardJSON)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, indexHTML)
}

var (
	//go:embed index.html
	indexHTML string
)
