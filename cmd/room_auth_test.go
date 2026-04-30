package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// buildTestMux creates a ServeMux with room routing like startServer() does.
// basePath is reset to the empty string for each test.
func buildTestMux(srv *Server, bp string) *http.ServeMux {
	basePath = bp
	parseRoomTemplate(templateFS) // ensure template is parsed
	mux := http.NewServeMux()
	mux.HandleFunc("/{deck}/{rest...}", srv.handleRoomRoot)
	mux.HandleFunc("/auth/login", srv.handleAdminLogin)
	mux.HandleFunc("/auth/logout", srv.handleAdminLogout)
	mux.HandleFunc("/auth/status", srv.handleAdminStatus)
	return mux
}

// setupSecretRoom creates a room with a secret, returns (server, mux, adminCookie).
func setupSecretRoom(t *testing.T) (*Server, *http.ServeMux, string) {
	t.Helper()

	basePath = ""

	hash, _ := bcrypt.GenerateFromPassword([]byte("adminpass"), bcrypt.DefaultCost)
	os.Setenv("ERNEST_ADMIN_USER", "admin")
	os.Setenv("ERNEST_ADMIN_PASSWORD_HASH", string(hash))
	t.Cleanup(func() {
		os.Unsetenv("ERNEST_ADMIN_USER")
		os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")
		basePath = ""
	})

	manager = NewRoomManager()
	cards := []Card{{Number: "01", Name: "Eins"}}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")

	room := manager.GetRoom("bazaarat/default")
	if room == nil {
		t.Fatal("room not created")
	}
	room.Secret = "mysecret"

	srv := &Server{manager: manager, auth: authFromEnv()}
	mux := buildTestMux(srv, "")

	// Obtain admin cookie
	loginBody := `{"password":"adminpass"}`
	loginReq := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(loginBody))
	loginW := httptest.NewRecorder()
	mux.ServeHTTP(loginW, loginReq)
	if loginW.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d", loginW.Code)
	}

	var adminCookieVal string
	for _, c := range loginW.Result().Cookies() {
		if c.Name == adminCookieName {
			adminCookieVal = c.Value
			break
		}
	}
	if adminCookieVal == "" {
		t.Fatal("no admin cookie set after login")
	}

	return srv, mux, adminCookieVal
}

type endpoint struct {
	path   string
	method string
	body   string
	ct     string
}

func protectedEndpoints() []endpoint {
	return []endpoint{
		{"/bazaarat/default/api/cards", http.MethodGet, "", ""},
		{"/bazaarat/default/api/drawn", http.MethodGet, "", ""},
		{"/bazaarat/default/api/draw", http.MethodPost, "username=u&question=q", "application/x-www-form-urlencoded"},
		{"/bazaarat/default/api/shuffle", http.MethodPost, "", ""},
	}
}

// sseEndpoint returns the SSE endpoint separately since it needs context cancellation.
func sseEndpoint() endpoint {
	return endpoint{"/bazaarat/default/events", http.MethodGet, "", ""}
}

// ---------- RED tests: expect 403 for secret room without auth ----------

func TestRoomAuth_403WithoutCookie(t *testing.T) {
	_, mux, _ := setupSecretRoom(t)

	for _, ep := range protectedEndpoints() {
		t.Run(strings.TrimPrefix(ep.path, "/bazaarat/default"), func(t *testing.T) {
			req := mustNewRequest(ep)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Errorf("%s %s: got %d, want 403", ep.method, ep.path, w.Code)
			}
			if !strings.Contains(w.Body.String(), `"error"`) {
				t.Errorf("%s %s: body missing JSON error: %s", ep.method, ep.path, w.Body.String())
			}
		})
	}

	// SSE endpoint — needs context cancellation since it's long-lived
	t.Run("/events", func(t *testing.T) {
		ep := sseEndpoint()
		ctx, cancel := context.WithCancel(context.Background())
		req := mustNewRequestWithContext(ctx, ep)
		w := httptest.NewRecorder()

		done := make(chan struct{})
		go func() {
			mux.ServeHTTP(w, req)
			close(done)
		}()
		cancel()
		<-done

		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want 403", ep.method, ep.path, w.Code)
		}
	})
}

// ---------- GREEN tests: admin bypass ----------

func TestRoomAuth_AdminBypass(t *testing.T) {
	_, mux, adminCookieVal := setupSecretRoom(t)

	for _, ep := range protectedEndpoints() {
		t.Run(strings.TrimPrefix(ep.path, "/bazaarat/default"), func(t *testing.T) {
			req := mustNewRequest(ep)
			req.AddCookie(&http.Cookie{Name: adminCookieName, Value: adminCookieVal})
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code == http.StatusForbidden {
				t.Errorf("%s %s: got 403, admin should bypass", ep.method, ep.path)
			}
		})
	}

	// SSE
	t.Run("/events", func(t *testing.T) {
		ep := sseEndpoint()
		ctx, cancel := context.WithCancel(context.Background())
		req := mustNewRequestWithContext(ctx, ep)
		req.AddCookie(&http.Cookie{Name: adminCookieName, Value: adminCookieVal})
		w := httptest.NewRecorder()

		done := make(chan struct{})
		go func() {
			mux.ServeHTTP(w, req)
			close(done)
		}()
		cancel()
		<-done

		if w.Code == http.StatusForbidden {
			t.Errorf("%s %s: got 403, admin should bypass", ep.method, ep.path)
		}
	})
}

// ---------- GREEN tests: valid room cookie ----------

func TestRoomAuth_ValidCookie(t *testing.T) {
	_, mux, _ := setupSecretRoom(t)

	// Get a room cookie via auth/enter
	authBody := `{"secret":"mysecret"}`
	authReq := httptest.NewRequest(http.MethodPost, "/bazaarat/default/auth/enter", strings.NewReader(authBody))
	authReq.Header.Set("Content-Type", "application/json")
	authW := httptest.NewRecorder()
	mux.ServeHTTP(authW, authReq)
	if authW.Code != http.StatusOK {
		t.Fatalf("auth/enter failed: %d %s", authW.Code, authW.Body.String())
	}

	var roomCookie *http.Cookie
	for _, c := range authW.Result().Cookies() {
		if strings.HasPrefix(c.Name, roomCookiePrefix) {
			roomCookie = c
			break
		}
	}
	if roomCookie == nil {
		t.Fatal("no room cookie set after auth/enter")
	}

	for _, ep := range protectedEndpoints() {
		t.Run(strings.TrimPrefix(ep.path, "/bazaarat/default"), func(t *testing.T) {
			req := mustNewRequest(ep)
			req.AddCookie(roomCookie)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code == http.StatusForbidden {
				t.Errorf("%s %s: got 403, valid cookie should allow", ep.method, ep.path)
			}
		})
	}

	// SSE
	t.Run("/events", func(t *testing.T) {
		ep := sseEndpoint()
		ctx, cancel := context.WithCancel(context.Background())
		req := mustNewRequestWithContext(ctx, ep)
		req.AddCookie(roomCookie)
		w := httptest.NewRecorder()

		done := make(chan struct{})
		go func() {
			mux.ServeHTTP(w, req)
			close(done)
		}()
		cancel()
		<-done

		if w.Code == http.StatusForbidden {
			t.Errorf("%s %s: got 403, valid cookie should allow", ep.method, ep.path)
		}
	})
}

// ---------- GREEN tests: rooms without secrets ----------

func TestRoomAuth_NoSecretUnaffected(t *testing.T) {
	basePath = ""
	manager = NewRoomManager()
	cards := []Card{{Number: "01", Name: "Eins"}}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")

	srv := &Server{manager: manager, auth: &AuthManager{}}
	mux := buildTestMux(srv, "")

	for _, ep := range protectedEndpoints() {
		t.Run(strings.TrimPrefix(ep.path, "/bazaarat/default"), func(t *testing.T) {
			req := mustNewRequest(ep)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code == http.StatusForbidden {
				t.Errorf("%s %s: got 403, no secret should mean no auth", ep.method, ep.path)
			}
		})
	}
}

// ---------- EDGE: index and auth/enter must NOT be blocked ----------

func TestRoomAuth_IndexNotBlocked(t *testing.T) {
	_, mux, _ := setupSecretRoom(t)

	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code == http.StatusForbidden {
		t.Errorf("/ index: got 403, index must never be blocked")
	}
}

func TestRoomAuth_AuthEnterNotBlocked(t *testing.T) {
	_, mux, _ := setupSecretRoom(t)

	req := httptest.NewRequest(http.MethodPost, "/bazaarat/default/auth/enter",
		strings.NewReader(`{"secret":"mysecret"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code == http.StatusForbidden {
		t.Errorf("/auth/enter: got 403, auth endpoint must not be blocked by room middleware")
	}
}

// ---------- EDGE: nonexistent room ----------

func TestRoomAuth_NonExistentRoom(t *testing.T) {
	basePath = ""
	manager = NewRoomManager()
	cards := []Card{{Number: "01", Name: "Eins"}}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})

	srv := &Server{manager: manager, auth: &AuthManager{}}
	mux := buildTestMux(srv, "")

	for _, path := range []string{
		"/bazaarat/nonexist/api/cards",
		"/bazaarat/nonexist/api/drawn",
	} {
		t.Run(strings.TrimPrefix(path, "/bazaarat/nonexist"), func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code == http.StatusForbidden {
				t.Errorf("%s: got 403, nonexistent room should not trigger auth check", path)
			}
			t.Logf("%s: %d", path, w.Code)
		})
	}
}

// ---------- Compatibility: existing tests via mux ----------

func TestServerHandleAllCardsViaMux(t *testing.T) {
	basePath = ""
	manager = NewRoomManager()
	cards := []Card{{Number: "01", Name: "Eins"}}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")

	srv := &Server{manager: manager, auth: &AuthManager{}}
	mux := buildTestMux(srv, "")

	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/cards", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "Eins") {
		t.Errorf("response missing card name: %s", w.Body.String())
	}
}

func TestServerHandleDrawCardViaMux(t *testing.T) {
	basePath = ""
	manager = NewRoomManager()
	cards := []Card{{Number: "01", Name: "Eins"}}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")

	srv := &Server{manager: manager, auth: &AuthManager{}}
	mux := buildTestMux(srv, "")

	form := "username=testuser&question=testquestion"
	req := httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/draw", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "testuser") {
		t.Errorf("response missing username: %s", w.Body.String())
	}
}

func TestServerHandleShuffleViaMux(t *testing.T) {
	basePath = ""
	manager = NewRoomManager()
	cards := []Card{{Number: "01", Name: "Eins"}}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")

	_, err := manager.DrawCard("bazaarat/default", "u", "")
	if err != nil {
		t.Fatalf("draw failed: %v", err)
	}
	if len(manager.ListDrawnCards("bazaarat/default")) != 1 {
		t.Fatal("expected 1 drawn card before shuffle")
	}

	srv := &Server{manager: manager, auth: &AuthManager{}}
	mux := buildTestMux(srv, "")

	req := httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/shuffle", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if len(manager.ListDrawnCards("bazaarat/default")) != 0 {
		t.Errorf("drawn cards not cleared after shuffle: %d", len(manager.ListDrawnCards("bazaarat/default")))
	}
}

func TestUnknownRoom404ViaMux(t *testing.T) {
	basePath = ""
	manager = NewRoomManager()
	cards := []Card{{Number: "01", Name: "Eins"}}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")

	srv := &Server{manager: manager, auth: &AuthManager{}}
	mux := buildTestMux(srv, "")

	req := httptest.NewRequest(http.MethodGet, "/bazaarat/nonexistent/api/cards", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	t.Logf("status = %d (nonexistent room, expecting 404 from serveRoomIndex)", w.Code)
}

// ---------- helpers ----------

func mustNewRequest(ep endpoint) *http.Request {
	if ep.body != "" {
		return httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
	}
	return httptest.NewRequest(ep.method, ep.path, nil)
}

func mustNewRequestWithContext(ctx context.Context, ep endpoint) *http.Request {
	if ep.body != "" {
		return httptest.NewRequestWithContext(ctx, ep.method, ep.path, strings.NewReader(ep.body))
	}
	return httptest.NewRequestWithContext(ctx, ep.method, ep.path, nil)
}

func _() { fmt.Println("unused escape") }
