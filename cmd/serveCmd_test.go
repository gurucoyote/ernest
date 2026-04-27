package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestHandleAllCards(t *testing.T) {
	deck = []BazaaratCard{{Nr: "01", Tier: "Eins"}}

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
	deck = []BazaaratCard{{Nr: "01", Tier: "Eins", IsDragon: false}}
	available = shuffleDeck()
	spread = nil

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
	deck = []BazaaratCard{{Nr: "01", Tier: "Eins"}}
	available = []BazaaratCard{{Nr: "02", Tier: "Zwei"}}
	spread = []DrawnCard{{BazaaratCard: BazaaratCard{Nr: "03", Tier: "Drei"}}}

	req := httptest.NewRequest(http.MethodPost, "/api/shuffle", nil)
	w := httptest.NewRecorder()
	handleShuffle(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	mu.Lock()
	if len(spread) != 0 {
		t.Errorf("spread not cleared, len=%d", len(spread))
	}
	mu.Unlock()
}

func TestHandleSSEClientDisconnect(t *testing.T) {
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
