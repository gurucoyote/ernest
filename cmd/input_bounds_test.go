package cmd

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestWordCountBounds pins the clamp of the word service at its edges. 0, the
// negative case and the value above the maximum were never asked for, so a
// mutated comparison kept the suite green.
func TestWordCountBounds(t *testing.T) {
	cases := []struct {
		query  string
		status int
		want   int
	}{
		{"count=0", http.StatusOK, 1},
		{"count=-1", http.StatusOK, 1},
		{"count=1", http.StatusOK, 1},
		{"count=10", http.StatusOK, maxWordCount},
		{"count=11", http.StatusOK, maxWordCount},
		{"count=abc", http.StatusBadRequest, 0},
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			srv := setupTestManager()
			req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/words?"+c.query, nil)
			w := httptest.NewRecorder()
			srv.serveRoomWords(w, req, defaultRoomKey)

			if w.Code != c.status {
				t.Fatalf("status = %d, want %d", w.Code, c.status)
			}
			if c.status != http.StatusOK {
				return
			}
			resp := decodeWords(t, w.Body.Bytes())
			if resp.Count != c.want || len(resp.Words) != c.want {
				t.Fatalf("%s: count=%d words=%d, want %d", c.query, resp.Count, len(resp.Words), c.want)
			}
		})
	}
}

// TestDrawTruncatesLongInput pins the limits on the two free-text fields. The
// limit exists so a script cannot push a megabyte into the room state.
func TestDrawTruncatesLongInput(t *testing.T) {
	srv := setupTestManager()

	name := strings.Repeat("n", 101)
	question := strings.Repeat("q", 501)
	form := url.Values{"username": {name}, "question": {question}}
	req := httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/draw", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.serveRoomDraw(w, req, defaultRoomKey)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}

	if got := srv.manager.GetRoom(defaultRoomKey); got == nil {
		t.Fatal("room vanished")
	}
	drawn := srv.manager.ListDrawnCards(defaultRoomKey)
	if len(drawn) != 1 {
		t.Fatalf("drawn cards = %d, want 1", len(drawn))
	}
	if got := len(drawn[0].UserName); got != 100 {
		t.Errorf("stored user name length = %d, want 100", got)
	}
	if got := len(drawn[0].Question); got != 500 {
		t.Errorf("stored question length = %d, want 500", got)
	}

	// Short input must arrive unchanged, not padded or cut.
	form = url.Values{"username": {"martin"}, "question": {"kurz"}}
	req = httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/draw", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	srv.serveRoomDraw(w, req, defaultRoomKey)
	drawn = srv.manager.ListDrawnCards(defaultRoomKey)
	last := drawn[len(drawn)-1]
	if last.UserName != "martin" || last.Question != "kurz" {
		t.Errorf("short input changed: user %q question %q", last.UserName, last.Question)
	}
}

// TestCookiePathsFollowTheBasePath keeps the session cookie on the path the
// reverse proxy serves, in both layouts.
func TestCookiePathsFollowTheBasePath(t *testing.T) {
	prev := basePath
	t.Cleanup(func() { basePath = prev })

	basePath = ""
	if got := adminCookiePath(); got != "/" {
		t.Errorf("adminCookiePath without a base path = %q, want /", got)
	}
	if got := roomCookiePath("bazaarat/default"); got != "/bazaarat/default/" {
		t.Errorf("roomCookiePath without a base path = %q, want /bazaarat/default/", got)
	}

	basePath = "/ernest"
	if got := adminCookiePath(); got != "/ernest" {
		t.Errorf("adminCookiePath with /ernest = %q, want /ernest", got)
	}
	if got := roomCookiePath("bazaarat/default"); got != "/ernest/bazaarat/default/" {
		t.Errorf("roomCookiePath with /ernest = %q, want /ernest/bazaarat/default/", got)
	}
}

// TestRequestIsHTTPS pins the three ways a proxy tells us the request was
// encrypted, and the two ways it says it was not.
func TestRequestIsHTTPS(t *testing.T) {
	cases := []struct {
		name string
		req  *http.Request
		want bool
	}{
		{"nil", nil, false},
		{"plain", httptest.NewRequest(http.MethodGet, "/", nil), false},
		{"tls", &http.Request{TLS: &tls.ConnectionState{}}, true},
		{"xfp https", headerRequest("X-Forwarded-Proto", "https"), true},
		{"xfp HTTPS", headerRequest("X-Forwarded-Proto", "HTTPS"), true},
		{"xfp http", headerRequest("X-Forwarded-Proto", "http"), false},
		{"forwarded https", headerRequest("Forwarded", "for=1.2.3.4;proto=https"), true},
		{"forwarded quoted", headerRequest("Forwarded", `proto="https"`), true},
		{"forwarded http", headerRequest("Forwarded", "for=1.2.3.4;proto=http"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := requestIsHTTPS(c.req); got != c.want {
				t.Errorf("requestIsHTTPS = %v, want %v", got, c.want)
			}
		})
	}
}

func headerRequest(name, value string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(name, value)
	return req
}

// TestLoginCookieSecureFollowsTheProxy pins the wiring: the Secure attribute of
// the session cookie comes from requestIsHTTPS, not from a constant.
func TestLoginCookieSecureFollowsTheProxy(t *testing.T) {
	hash, err := HashPassword("adminpass")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	auth := &AuthManager{User: "admin", Hash: hash, hashType: hashBcrypt}
	if !auth.Enabled() {
		t.Fatal("auth not enabled")
	}

	for _, c := range []struct {
		name   string
		header string
		secure bool
	}{
		{"proxied tls", "https", true},
		{"plain http", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
			if c.header != "" {
				req.Header.Set("X-Forwarded-Proto", c.header)
			}
			w := httptest.NewRecorder()
			if err := auth.SetLoginCookie(w, req, false); err != nil {
				t.Fatalf("SetLoginCookie: %v", err)
			}
			var session *http.Cookie
			for _, cookie := range w.Result().Cookies() {
				if cookie.Name == adminCookieName {
					session = cookie
				}
			}
			if session == nil {
				t.Fatal("no session cookie set")
			}
			if session.Name != adminCookieName {
				t.Fatalf("cookie name = %q, want %q", session.Name, adminCookieName)
			}
			if session.Secure != c.secure {
				t.Errorf("Secure = %v, want %v", session.Secure, c.secure)
			}
			if !session.HttpOnly {
				t.Error("session cookie is not HttpOnly")
			}
			if session.Path != adminCookiePath() {
				t.Errorf("Path = %q, want %q", session.Path, adminCookiePath())
			}
			_ = fmt.Sprintf("%v", session)
		})
	}
}
