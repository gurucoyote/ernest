package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func setupTestManager() {
	manager = NewRoomManager()
	cards := []Card{
		{Number: "01", Name: "Eins"},
	}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")
}

func TestServerHandleAllCards(t *testing.T) {
	setupTestManager()
	srv := &Server{manager: manager}

	req := httptest.NewRequest(http.MethodGet, "/api/cards", nil)
	w := httptest.NewRecorder()
	srv.handleAllCards(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Eins") {
		t.Errorf("response does not contain expected card name: %s", body)
	}
}

func TestHandleAllCardsMethodNotAllowed(t *testing.T) {
	srv := &Server{manager: manager}
	req := httptest.NewRequest(http.MethodPost, "/api/cards", nil)
	w := httptest.NewRecorder()
	srv.handleAllCards(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleDrawCard(t *testing.T) {
	setupTestManager()
	srv := &Server{manager: manager}

	form := url.Values{}
	form.Set("username", "testuser")
	form.Set("question", "testquestion")

	req := httptest.NewRequest(http.MethodPost, "/api/draw", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.handleDrawCard(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "testuser") {
		t.Errorf("response does not contain username: %s", body)
	}
}

func TestHandleDrawCardOptions(t *testing.T) {
	srv := &Server{manager: manager}
	req := httptest.NewRequest(http.MethodOptions, "/api/draw", nil)
	w := httptest.NewRecorder()
	srv.handleDrawCard(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNoContent)
	}
	if got := w.Header().Get("Access-Control-Allow-Methods"); got != "POST, OPTIONS" {
		t.Errorf("Allow-Methods = %q, want POST, OPTIONS", got)
	}
}

func TestHandleShuffle(t *testing.T) {
	setupTestManager()
	manager.RegisterDeck("bazaarat", []Card{
		{Number: "01", Name: "Eins"},
	}, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")
	_, _ = manager.DrawCard("default", "u", "")

	if len(manager.ListDrawnCards("default")) != 1 {
		t.Fatalf("expected 1 drawn card before shuffle")
	}

	srv := &Server{manager: manager}
	req := httptest.NewRequest(http.MethodPost, "/api/shuffle", nil)
	w := httptest.NewRecorder()
	srv.handleShuffle(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	if len(manager.ListDrawnCards("default")) != 0 {
		t.Errorf("spread not cleared, len=%d", len(manager.ListDrawnCards("default")))
	}
}

func TestHandleSSEClientDisconnect(t *testing.T) {
	setupTestManager()
	srv := &Server{manager: manager}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		srv.handleSSE(w, req)
		close(done)
	}()

	// Cancel context to simulate client disconnect
	cancel()
	<-done

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandleSSEEnvelope(t *testing.T) {
	setupTestManager()
	manager.RegisterDeck("bazaarat", []Card{
		{Number: "01", Name: "Eins", Image: "img.png"},
	}, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")
	srv := &Server{manager: manager}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		srv.handleSSE(w, req)
		close(done)
	}()

	// Give the handler a moment to register the client
	// then draw a card to trigger an SSE event
	time.Sleep(50 * time.Millisecond)
	_, err := manager.DrawCard("default", "tester", "testq")
	if err != nil {
		t.Fatalf("draw failed: %v", err)
	}

	// Allow event to be written
	// Then cancel to end the handler
	cancel()
	<-done

	body := w.Body.String()
	if !strings.Contains(body, "data: {") {
		t.Fatalf("SSE body missing data line: %s", body)
	}
	if !strings.Contains(body, `"type":"draw"`) {
		t.Errorf("SSE body missing envelope type: %s", body)
	}
	if !strings.Contains(body, `"payload"`) {
		t.Errorf("SSE body missing envelope payload: %s", body)
	}
	if !strings.Contains(body, "tester") {
		t.Errorf("SSE body missing card user_name: %s", body)
	}
}

func TestPerRoomPathCards(t *testing.T) {
	setupTestManager()
	srv := &Server{manager: manager}

	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/cards", nil)
	w := httptest.NewRecorder()
	srv.handleAllCards(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Eins") {
		t.Errorf("response does not contain expected card name: %s", body)
	}
}

func TestRoomIsolation(t *testing.T) {
	manager = NewRoomManager()
	cards := []Card{
		{Number: "01", Name: "Eins"},
		{Number: "02", Name: "Zwei"},
	}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("room1", "bazaarat")
	manager.CreateRoom("room2", "bazaarat")

	// Draw in room1
	d1, err := manager.DrawCard("bazaarat/room1", "u1", "")
	if err != nil {
		t.Fatalf("draw room1 failed: %v", err)
	}

	// Draw in room2
	d2, err := manager.DrawCard("bazaarat/room2", "u2", "")
	if err != nil {
		t.Fatalf("draw room2 failed: %v", err)
	}

	// Spreads should be independent
	if len(manager.ListDrawnCards("bazaarat/room1")) != 1 {
		t.Errorf("room1 spread len = %d, want 1", len(manager.ListDrawnCards("bazaarat/room1")))
	}
	if len(manager.ListDrawnCards("bazaarat/room2")) != 1 {
		t.Errorf("room2 spread len = %d, want 1", len(manager.ListDrawnCards("bazaarat/room2")))
	}

	// Cards should be from the same deck but possibly different cards
	if d1.Name == "" || d2.Name == "" {
		t.Errorf("drawn cards should have names")
	}
}
