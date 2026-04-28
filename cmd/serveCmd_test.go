package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func setupTestManager() {
	manager = NewRoomManager()
	cards := []Card{
		{Number: "01", Name: "Eins"},
	}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")
}

func TestHandleAllCards(t *testing.T) {
	setupTestManager()

	req := httptest.NewRequest(http.MethodGet, "/api/cards", nil)
	w := httptest.NewRecorder()
	handleAllCards(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Eins") {
		t.Errorf("response does not contain expected card name: %s", body)
	}
}

func TestHandleAllCardsMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/cards", nil)
	w := httptest.NewRecorder()
	handleAllCards(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleDrawCard(t *testing.T) {
	setupTestManager()

	form := url.Values{}
	form.Set("username", "testuser")
	form.Set("question", "testquestion")

	req := httptest.NewRequest(http.MethodPost, "/api/draw", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handleDrawCard(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "testuser") {
		t.Errorf("response does not contain username: %s", body)
	}
}

func TestHandleDrawCardOptions(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/draw", nil)
	w := httptest.NewRecorder()
	handleDrawCard(w, req)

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

	req := httptest.NewRequest(http.MethodPost, "/api/shuffle", nil)
	w := httptest.NewRecorder()
	handleShuffle(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	if len(manager.ListDrawnCards("default")) != 0 {
		t.Errorf("spread not cleared, len=%d", len(manager.ListDrawnCards("default")))
	}
}

func TestHandleSSEClientDisconnect(t *testing.T) {
	setupTestManager()

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		handleSSE(w, req)
		close(done)
	}()

	// Cancel context to simulate client disconnect
	cancel()
	<-done

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
}
