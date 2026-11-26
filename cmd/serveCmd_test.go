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

func setupTestManager() *Server {
	manager = NewRoomManager()
	cards := []Card{
		{Number: "01", Name: "Eins"},
	}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")
	srv := &Server{manager: manager}
	return srv
}

const defaultRoomKey = "bazaarat/default"

func TestServerHandleAllCards(t *testing.T) {
	srv := setupTestManager()

	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/cards", nil)
	w := httptest.NewRecorder()
	srv.serveRoomCards(w, req, defaultRoomKey)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Eins") {
		t.Errorf("response does not contain expected card name: %s", body)
	}
}

func TestHandleAllCardsMethodNotAllowed(t *testing.T) {
	srv := setupTestManager()
	req := httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/cards", nil)
	w := httptest.NewRecorder()
	srv.serveRoomCards(w, req, defaultRoomKey)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleDrawCard(t *testing.T) {
	srv := setupTestManager()

	form := url.Values{}
	form.Set("username", "testuser")
	form.Set("question", "testquestion")

	req := httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/draw", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.serveRoomDraw(w, req, defaultRoomKey)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "testuser") {
		t.Errorf("response does not contain username: %s", body)
	}
}

func TestHandleDrawCardOptions(t *testing.T) {
	srv := setupTestManager()
	req := httptest.NewRequest(http.MethodOptions, "/bazaarat/default/api/draw", nil)
	w := httptest.NewRecorder()
	srv.serveRoomDraw(w, req, defaultRoomKey)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNoContent)
	}
	if got := w.Header().Get("Access-Control-Allow-Methods"); got != "POST, OPTIONS" {
		t.Errorf("Allow-Methods = %q, want POST, OPTIONS", got)
	}
}

func TestHandleShuffle(t *testing.T) {
	srv := setupTestManager()
	_, _ = manager.DrawCard(defaultRoomKey, "u", "")

	if len(manager.ListDrawnCards(defaultRoomKey)) != 1 {
		t.Fatalf("expected 1 drawn card before shuffle")
	}

	req := httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/shuffle", nil)
	w := httptest.NewRecorder()
	srv.serveRoomShuffle(w, req, defaultRoomKey)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	if len(manager.ListDrawnCards(defaultRoomKey)) != 0 {
		t.Errorf("spread not cleared, len=%d", len(manager.ListDrawnCards(defaultRoomKey)))
	}
}

func TestHandleSSEClientDisconnect(t *testing.T) {
	srv := setupTestManager()

	room := manager.GetRoom(defaultRoomKey)
	if room == nil {
		t.Fatal("room not found")
	}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/events", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		srv.serveRoomSSE(w, req, defaultRoomKey, room)
		close(done)
	}()

	cancel()
	<-done

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHandleSSEEnvelope(t *testing.T) {
	srv := setupTestManager()

	room := manager.GetRoom(defaultRoomKey)
	if room == nil {
		t.Fatal("room not found")
	}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/events", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		srv.serveRoomSSE(w, req, defaultRoomKey, room)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	_, err := manager.DrawCard(defaultRoomKey, "tester", "testq")
	if err != nil {
		t.Fatalf("draw failed: %v", err)
	}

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
	srv := setupTestManager()

	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/cards", nil)
	w := httptest.NewRecorder()
	srv.serveRoomCards(w, req, defaultRoomKey)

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

	d1, err := manager.DrawCard("bazaarat/room1", "u1", "")
	if err != nil {
		t.Fatalf("draw room1 failed: %v", err)
	}

	d2, err := manager.DrawCard("bazaarat/room2", "u2", "")
	if err != nil {
		t.Fatalf("draw room2 failed: %v", err)
	}

	if len(manager.ListDrawnCards("bazaarat/room1")) != 1 {
		t.Errorf("room1 spread len = %d, want 1", len(manager.ListDrawnCards("bazaarat/room1")))
	}
	if len(manager.ListDrawnCards("bazaarat/room2")) != 1 {
		t.Errorf("room2 spread len = %d, want 1", len(manager.ListDrawnCards("bazaarat/room2")))
	}

	if d1.Name == "" || d2.Name == "" {
		t.Errorf("drawn cards should have names")
	}
}

func TestUnknownRoomReturns404(t *testing.T) {
	srv := setupTestManager()

	req := httptest.NewRequest(http.MethodGet, "/bazaarat/nonexistent/api/cards", nil)
	w := httptest.NewRecorder()
	srv.handleRoomRoot(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}
