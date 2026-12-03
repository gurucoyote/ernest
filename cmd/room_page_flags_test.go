package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// pageFlag reads a boolean JS constant out of the rendered room page.
func pageFlag(t *testing.T, body, name string) string {
	t.Helper()
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "const "+name); ok {
			rest := strings.TrimSpace(after)
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "="))
			return strings.TrimSuffix(rest, ";")
		}
	}
	t.Fatalf("constant %s not found in the page", name)
	return ""
}

// TestRoomPageAsksForTheSecret pins the flag that decides whether a guest sees
// the board or the secret overlay. The whole gate in front of the page depends
// on it, and until now nothing checked it: negating the condition kept the
// suite green while the page handed the board to a guest.
func TestRoomPageAsksForTheSecret(t *testing.T) {
	_, mux := newRoomsIndexServer(t)

	// no cookie at all
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest/partners/ann/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := pageFlag(t, rec.Body.String(), "ROOM_AUTH_REQUIRED"); got != "true" {
		t.Errorf("ROOM_AUTH_REQUIRED without a cookie = %s, want true", got)
	}

	// correct room secret
	enter := httptest.NewRequest(http.MethodPost, "/ernest/partners/ann/auth/enter",
		strings.NewReader(`{"secret":"streng-geheim"}`))
	enterW := httptest.NewRecorder()
	mux.ServeHTTP(enterW, enter)
	if enterW.Code != http.StatusOK {
		t.Fatalf("auth/enter status = %d, want %d (body %s)", enterW.Code, http.StatusOK, enterW.Body.String())
	}
	var roomCookie *http.Cookie
	for _, c := range enterW.Result().Cookies() {
		if strings.Contains(c.Name, "room") || c.Path != "" {
			roomCookie = c
		}
	}
	if roomCookie == nil {
		t.Fatal("auth/enter set no cookie")
	}

	req := httptest.NewRequest(http.MethodGet, "/ernest/partners/ann/", nil)
	req.AddCookie(&http.Cookie{Name: roomCookie.Name, Value: roomCookie.Value})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if got := pageFlag(t, rec.Body.String(), "ROOM_AUTH_REQUIRED"); got != "false" {
		t.Errorf("ROOM_AUTH_REQUIRED with a valid room cookie = %s, want false", got)
	}

	// a room without a secret never asks
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest/bazaarat/default/", nil))
	if got := pageFlag(t, rec.Body.String(), "ROOM_AUTH_REQUIRED"); got != "false" {
		t.Errorf("ROOM_AUTH_REQUIRED for an open room = %s, want false", got)
	}
}

// TestRoomPageAdminFlags pins the admin side of the same page: the admin bar
// follows the login, and an admin never sees the secret overlay.
func TestRoomPageAdminFlags(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("adminpass"), bcrypt.DefaultCost)
	os.Setenv("ERNEST_ADMIN_USER", "admin")
	os.Setenv("ERNEST_ADMIN_PASSWORD_HASH", string(hash))
	t.Cleanup(func() {
		os.Unsetenv("ERNEST_ADMIN_USER")
		os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")
		basePath = ""
	})
	basePath = "/ernest"

	m := NewRoomManager()
	m.RegisterDeck("partners", []Card{{ID: "clubs_queen", Number: "D", Name: "Kreuz Dame"}}, DeckConfig{Name: "Partners"})
	if err := m.CreateRoom("ann", "partners"); err != nil {
		t.Fatalf("create room: %v", err)
	}
	if err := m.SetRoomSecret("partners/ann", "streng-geheim"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parse room template: %v", err)
	}
	srv := &Server{manager: m, auth: authFromEnv()}
	mux := newMux(srv, "/ernest")

	// guest
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest/partners/ann/", nil))
	body := rec.Body.String()
	if got := pageFlag(t, body, "ADMIN_LOGGED_IN"); got != "false" {
		t.Errorf("ADMIN_LOGGED_IN as a guest = %s, want false", got)
	}
	if got := pageFlag(t, body, "ROOM_AUTH_REQUIRED"); got != "true" {
		t.Errorf("ROOM_AUTH_REQUIRED as a guest = %s, want true", got)
	}

	// admin
	login := httptest.NewRequest(http.MethodPost, "/ernest/auth/login", strings.NewReader(`{"password":"adminpass"}`))
	loginW := httptest.NewRecorder()
	mux.ServeHTTP(loginW, login)
	if loginW.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginW.Code, http.StatusOK)
	}
	var session string
	for _, c := range loginW.Result().Cookies() {
		if c.Name == adminCookieName {
			session = c.Value
		}
	}
	if session == "" {
		t.Fatal("login set no session cookie")
	}

	req := httptest.NewRequest(http.MethodGet, "/ernest/partners/ann/", nil)
	req.AddCookie(&http.Cookie{Name: adminCookieName, Value: session})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	body = rec.Body.String()
	if got := pageFlag(t, body, "ADMIN_LOGGED_IN"); got != "true" {
		t.Errorf("ADMIN_LOGGED_IN as an admin = %s, want true", got)
	}
	if got := pageFlag(t, body, "ROOM_AUTH_REQUIRED"); got != "false" {
		t.Errorf("ROOM_AUTH_REQUIRED as an admin = %s, want false", got)
	}
}
