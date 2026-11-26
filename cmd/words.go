package cmd

import (
	"encoding/json"
	"net/http"
	"strconv"

	wordlist "ernest/data"
)

const (
	defaultWordCount = 1
	maxWordCount     = 10
)

// wordsResponse is the JSON shape of GET .../api/words.
type wordsResponse struct {
	Words []string `json:"words"`
	Count int      `json:"count"`
}

// pickWords returns n random words, clamped to the bounds the API enforces.
// Both the HTTP handler and the CLI call it, so the bounds cannot drift apart.
func pickWords(n int) []string {
	return wordlist.Pick(clampWordCount(n))
}

// serveRoomWords returns random words from the embedded German list. It is the
// server side of the "Wort" button used when playing Partners.
func (s *Server) serveRoomWords(w http.ResponseWriter, r *http.Request, _ string) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodGet {
		http.Error(w, "Only GET allowed", http.StatusMethodNotAllowed)
		return
	}

	count := defaultWordCount
	if v := r.URL.Query().Get("count"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			http.Error(w, "count must be a number", http.StatusBadRequest)
			return
		}
		count = n
	}
	if count < 1 {
		count = 1
	}
	if count > maxWordCount {
		count = maxWordCount
	}

	words := wordlist.Pick(count)
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(wordsResponse{Words: words, Count: len(words)}); err != nil {
		http.Error(w, "encode error", http.StatusInternalServerError)
	}
}
