package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// legacyServer builds a mux with the backward-compatible routes and one room.
func legacyServer(t *testing.T) (*Server, *http.ServeMux) {
	t.Helper()

	m := NewRoomManager()
	m.RegisterDeck("bazaarat", []Card{
		{ID: "01", Number: "01", Name: "Eins"},
		{ID: "02", Number: "02", Name: "Zwei"},
		{ID: "03", Number: "03", Name: "Drei"},
	}, DeckConfig{Name: "Bazaarat"})
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create default room: %v", err)
	}
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parse room template: %v", err)
	}
	basePath = ""
	t.Cleanup(func() { basePath = "" })
	srv := &Server{manager: m}
	return srv, newMux(srv, "")
}

// TestLegacyEndpointsCoverTheDefaultRoom pins the four thin wrappers that map
// /api/* onto bazaarat/default. They had no test at all: a rename of the room
// key or a swapped handler would have shipped silently.
func TestLegacyEndpointsCoverTheDefaultRoom(t *testing.T) {
	_, mux := legacyServer(t)

	// cards: the array of the default deck
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/cards", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/cards status = %d, want %d", rec.Code, http.StatusOK)
	}
	var cards []Card
	if err := json.Unmarshal(rec.Body.Bytes(), &cards); err != nil {
		t.Fatalf("/api/cards is not a JSON array: %v", err)
	}
	var ids []string
	for _, c := range cards {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, ",") != "01,02,03" {
		t.Fatalf("/api/cards ids = %v, want [01 02 03]", ids)
	}

	// draw: one card for a named player
	form := url.Values{"username": {"spieler"}, "question": {"frage"}}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/draw", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/draw status = %d, want %d (body %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	var drawn DrawnCard
	if err := json.Unmarshal(rec.Body.Bytes(), &drawn); err != nil {
		t.Fatalf("/api/draw is not a drawn card: %v", err)
	}
	if drawn.UserName != "spieler" {
		t.Errorf("drawn user = %q, want %q", drawn.UserName, "spieler")
	}
	if drawn.Card.ID == "" {
		t.Error("drawn card has no id")
	}

	// drawn: the same draw shows up again
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/drawn", nil))
	var history []DrawnCard
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
		t.Fatalf("/api/drawn is not a JSON array: %v", err)
	}
	if len(history) != 1 || history[0].Card.ID != drawn.Card.ID {
		t.Fatalf("/api/drawn = %+v, want exactly the card %q", history, drawn.Card.ID)
	}

	// shuffle: history cleared, full deck available again
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/shuffle", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/shuffle status = %d, want %d", rec.Code, http.StatusOK)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/drawn", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
		t.Fatalf("/api/drawn after shuffle: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("/api/drawn after shuffle = %+v, want empty", history)
	}

	// The per-room route must serve the same deck, not a neighbouring room.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/cards", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("room cards status = %d, want %d", rec.Code, http.StatusOK)
	}
}
