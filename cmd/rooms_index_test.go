package cmd

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newRoomsIndexServer builds a server with two decks, two rooms and one secret.
func newRoomsIndexServer(t *testing.T) (*Server, *http.ServeMux) {
	t.Helper()

	m := NewRoomManager()
	m.RegisterDeck("bazaarat", []Card{{ID: "01", Number: "01", Name: "Eins"}}, DeckConfig{Name: "Bazaarat Karten"})
	m.RegisterDeck("partners", []Card{{ID: "clubs_queen", Number: "D", Name: "Kreuz Dame"}}, DeckConfig{Name: "Partners"})
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create default room: %v", err)
	}
	if err := m.CreateRoom("ann", "partners"); err != nil {
		t.Fatalf("create ann room: %v", err)
	}
	if err := m.SetRoomSecret("partners/ann", "streng-geheim"); err != nil {
		t.Fatalf("set secret: %v", err)
	}

	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parse room template: %v", err)
	}
	if err := parseRoomsTemplate(templateFS); err != nil {
		t.Fatalf("parse rooms template: %v", err)
	}
	// handleRoomRoot reads the package-level base path, like startServer sets it.
	basePath = "/ernest"
	t.Cleanup(func() { basePath = "" })
	srv := &Server{manager: m}
	return srv, newMux(srv, "/ernest")
}

// TestRoomsIndexListsAllRooms pins the entry page: every room shows up, with a
// hint when a secret is required, and never with the secret itself.
func TestRoomsIndexListsAllRooms(t *testing.T) {
	srv, mux := newRoomsIndexServer(t)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("content type = %q, want text/html", ct)
	}
	body := rec.Body.String()

	for _, want := range []string{
		`href="/ernest/bazaarat/default/"`,
		`href="/ernest/partners/ann/"`,
		"Bazaarat Karten",
		"secret required",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if strings.Contains(body, "streng-geheim") {
		t.Error("body leaks the room secret")
	}
	// A 301 to the default room would defeat the purpose of the page.
	if rec.Code == http.StatusMovedPermanently {
		t.Error("base path still redirects instead of listing rooms")
	}
	_ = srv
}

// TestRoomsIndexEmptyState pins that a server without rooms explains the
// situation instead of rendering an empty list.
func TestRoomsIndexEmptyState(t *testing.T) {
	if err := parseRoomsTemplate(templateFS); err != nil {
		t.Fatalf("parse rooms template: %v", err)
	}
	srv := &Server{manager: NewRoomManager()}
	mux := newMux(srv, "/ernest")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "no rooms yet") {
		t.Error("empty state text missing")
	}
	if strings.Contains(body, "<li>") {
		t.Error("empty state renders list items")
	}
}

// TestRoomsIndexDoesNotShadowRoomRoutes is the mux guard: the new base-path
// rule must not swallow room URLs.
func TestRoomsIndexDoesNotShadowRoomRoutes(t *testing.T) {
	_, mux := newRoomsIndexServer(t)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest/bazaarat/default/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("room status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "const ROOM_EXISTS = true;") {
		t.Error("room page did not render (route swallowed by base-path handler)")
	}
	if strings.Contains(body, "<h1>Ernest - Rooms</h1>") {
		t.Error("base-path page rendered for a room URL")
	}
}

// TestRoomsIndexRedirectsBarePath keeps the old behaviour for /ernest without
// the trailing slash.
func TestRoomsIndexRedirectsBarePath(t *testing.T) {
	_, mux := newRoomsIndexServer(t)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest", nil))

	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMovedPermanently)
	}
	if loc := rec.Header().Get("Location"); loc != "/ernest/" {
		t.Errorf("location = %q, want %q", loc, "/ernest/")
	}
}

// TestRoomsIndexMethodNotAllowed pins that the page is read-only.
func TestRoomsIndexMethodNotAllowed(t *testing.T) {
	_, mux := newRoomsIndexServer(t)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ernest/", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

// TestRenderRoomsAdminLink pins the admin hint: the manage link only appears
// for an authenticated admin.
func TestRenderRoomsAdminLink(t *testing.T) {
	if err := parseRoomsTemplate(templateFS); err != nil {
		t.Fatalf("parse rooms template: %v", err)
	}

	withAdmin := RoomsPageData{
		BasePath:      "/ernest",
		AdminLoggedIn: true,
		AdminEntry:    "/ernest/bazaarat/default/",
	}
	rec := httptest.NewRecorder()
	if err := renderRoomsPage(rec, withAdmin); err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(rec.Body.String(), "Manage rooms") {
		t.Error("admin link missing for a logged-in admin")
	}

	withoutAdmin := RoomsPageData{BasePath: "/ernest"}
	rec = httptest.NewRecorder()
	if err := renderRoomsPage(rec, withoutAdmin); err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(rec.Body.String(), "Manage rooms") {
		t.Error("admin link shown without admin login")
	}
}
