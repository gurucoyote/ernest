package cmd

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newTestServer builds a server with enough state for route checks.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	return &Server{manager: NewRoomManager()}
}

// TestNewMuxEmptyBasePath pins the crash that only appeared locally: with an
// empty prefix the registration used to pass "" to mux.HandleFunc, which panics
// with "http: invalid pattern" under Go 1.22+. The container always sets
// --base-path, so the bug stayed hidden.
func TestNewMuxEmptyBasePath(t *testing.T) {
	var mux *http.ServeMux
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("newMux panicked with an empty base path: %v", r)
			}
		}()
		mux = newMux(newTestServer(t), "")
	}()

	cases := []struct {
		path     string
		wantCode int
		wantLoc  string
	}{
		{"/", http.StatusMovedPermanently, "/bazaarat/default/"},
		{"/healthz", http.StatusOK, ""},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL.Path = tc.path
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.wantCode {
			t.Errorf("path %q: code = %d, want %d", tc.path, rec.Code, tc.wantCode)
		}
		if tc.wantLoc != "" {
			if loc := rec.Header().Get("Location"); loc != tc.wantLoc {
				t.Errorf("path %q: Location = %q, want %q", tc.path, loc, tc.wantLoc)
			}
		}
	}
}

// TestNewMuxBasePath keeps the reverse-proxy layout working: everything moves
// under /ernest and the unprefixed root is not served.
func TestNewMuxBasePath(t *testing.T) {
	mux := newMux(newTestServer(t), "/ernest")

	cases := []struct {
		path     string
		wantCode int
		wantLoc  string
	}{
		{"/ernest", http.StatusMovedPermanently, "/ernest/"},
		{"/ernest/", http.StatusMovedPermanently, "/ernest/bazaarat/default/"},
		{"/ernest/healthz", http.StatusOK, ""},
		{"/healthz", http.StatusOK, ""},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL.Path = tc.path
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.wantCode {
			t.Errorf("path %q: code = %d, want %d", tc.path, rec.Code, tc.wantCode)
		}
		if tc.wantLoc != "" {
			if loc := rec.Header().Get("Location"); loc != tc.wantLoc {
				t.Errorf("path %q: Location = %q, want %q", tc.path, loc, tc.wantLoc)
			}
		}
	}
}

// TestServeRoomIndexUsesDeckName makes the page follow the deck instead of the
// hardcoded Bazaarat heading, and keeps a deck name from a deck file from being
// injected as markup.
func TestServeRoomIndexUsesDeckName(t *testing.T) {
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	manager := NewRoomManager()
	manager.RegisterDeck("probe", []Card{{ID: "a", Name: "A", Image: ""}}, DeckConfig{
		ID:   "probe",
		Name: "Tom & Jerry",
	})
	srv := &Server{manager: manager}

	req := httptest.NewRequest(http.MethodGet, "/probe/room/", nil)
	rec := httptest.NewRecorder()
	srv.serveRoomIndex(rec, req, "probe", "room", "probe/room")

	body := rec.Body.String()
	if strings.Contains(body, "Bazaarat Cards") {
		t.Error("page still carries the hardcoded Bazaarat heading")
	}
	if !strings.Contains(body, "<h1>Tom &amp; Jerry</h1>") {
		t.Error("heading does not carry the escaped deck name")
	}
	if strings.Contains(body, "<h1>Tom & Jerry</h1>") {
		t.Error("deck name reached the page unescaped")
	}
}
