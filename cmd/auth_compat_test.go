package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// kleinKaiHash is a kk1$sha256$ hash for the password "probe" with the salt
// "salz-und-pfeffer" and 1000 iterations. The digest comes from an independent
// implementation, not from deriveSHA256:
//
//	python3 -c 'import hashlib; h=hashlib.sha256(b"probe"+b"salz-und-pfeffer").digest(); \
//	[h:=hashlib.sha256(h).digest() for _ in range(999)]; print(h.hex())'
//
// A hash computed with the code under test would only prove that the function
// equals itself.
const kleinKaiHash = "kk1$sha256$1000$73616c7a2d756e642d70666566666572$ee6a4ed17c9ee79d0b5c0b6d43e0f7cd519a8d137dfec45b6e424e276ffca0f5"

// TestKleinKaiHashAcceptsItsPassword pins the compatibility promise: a hash
// written by KleinKai logs in. Without this test the SHA-256 branch was only
// ever exercised with a wrong password, so a broken derivation would still
// have looked green.
func TestKleinKaiHashAcceptsItsPassword(t *testing.T) {
	os.Setenv("ERNEST_ADMIN_USER", "admin")
	os.Setenv("ERNEST_ADMIN_PASSWORD_HASH", kleinKaiHash)
	t.Cleanup(func() {
		os.Unsetenv("ERNEST_ADMIN_USER")
		os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")
	})

	auth := authFromEnv()
	if !auth.Enabled() {
		t.Fatal("auth not enabled for a valid kk1 hash")
	}
	if err := auth.VerifyPassword("admin", "probe"); err != nil {
		t.Fatalf("correct password rejected: %v", err)
	}
	if err := auth.VerifyPassword("admin", "falsch"); err == nil {
		t.Error("wrong password accepted")
	}
	if err := auth.VerifyPassword("jemand", "probe"); err == nil {
		t.Error("wrong user accepted")
	}
}

// TestAdminLogoutClearsSessionCookie pins the logout contract the frontend
// depends on: the answer carries a cookie that expires the session, and the
// status endpoint reports "not authenticated" once that cookie is gone.
func TestAdminLogoutClearsSessionCookie(t *testing.T) {
	os.Setenv("ERNEST_ADMIN_USER", "admin")
	os.Setenv("ERNEST_ADMIN_PASSWORD_HASH", kleinKaiHash)
	t.Cleanup(func() {
		os.Unsetenv("ERNEST_ADMIN_USER")
		os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")
		basePath = ""
	})
	basePath = ""

	srv := &Server{manager: NewRoomManager(), auth: authFromEnv()}
	mux := newMux(srv, "")

	login := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"password":"probe"}`))
	loginW := httptest.NewRecorder()
	mux.ServeHTTP(loginW, login)
	if loginW.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginW.Code, http.StatusOK)
	}
	var session *http.Cookie
	for _, c := range loginW.Result().Cookies() {
		if c.Name == adminCookieName {
			session = c
		}
	}
	if session == nil || session.Value == "" {
		t.Fatal("login did not set the session cookie")
	}

	// The same cookie must identify the admin, not just "some cookie".
	statusReq := httptest.NewRequest(http.MethodGet, "/auth/status", nil)
	statusReq.AddCookie(&http.Cookie{Name: adminCookieName, Value: session.Value})
	statusW := httptest.NewRecorder()
	mux.ServeHTTP(statusW, statusReq)
	if body := statusW.Body.String(); !strings.Contains(body, `"authenticated":true`) || !strings.Contains(body, `"user":"admin"`) {
		t.Fatalf("status with a valid cookie = %s, want authenticated admin", body)
	}

	logoutReq := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	logoutReq.AddCookie(&http.Cookie{Name: adminCookieName, Value: session.Value})
	logoutW := httptest.NewRecorder()
	mux.ServeHTTP(logoutW, logoutReq)
	if logoutW.Code != http.StatusOK {
		t.Fatalf("logout status = %d, want %d", logoutW.Code, http.StatusOK)
	}
	var cleared *http.Cookie
	for _, c := range logoutW.Result().Cookies() {
		if c.Name == adminCookieName {
			cleared = c
		}
	}
	if cleared == nil {
		t.Fatal("logout did not touch the session cookie")
	}
	if cleared.Value != "" {
		t.Errorf("logout cookie value = %q, want empty", cleared.Value)
	}
	if cleared.MaxAge >= 0 {
		t.Errorf("logout cookie MaxAge = %d, want a negative value", cleared.MaxAge)
	}

	// After the browser dropped the cookie, the status endpoint must say so.
	afterW := httptest.NewRecorder()
	mux.ServeHTTP(afterW, httptest.NewRequest(http.MethodGet, "/auth/status", nil))
	if body := afterW.Body.String(); strings.Contains(body, `"authenticated":true`) {
		t.Fatalf("status after logout = %s, want unauthenticated", body)
	}

	getW := httptest.NewRecorder()
	mux.ServeHTTP(getW, httptest.NewRequest(http.MethodGet, "/auth/logout", nil))
	if getW.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET logout status = %d, want %d", getW.Code, http.StatusMethodNotAllowed)
	}
}
