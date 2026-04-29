package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword(t *testing.T) {
	hash, err := HashPassword("securepass123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if len(hash) < 20 {
		t.Errorf("hash too short: %s", hash)
	}
	if !isBcryptHash(hash) {
		t.Errorf("expected bcrypt hash, got: %s", hash)
	}
}

func TestVerifyPasswordValid(t *testing.T) {
	hash, _ := HashPassword("testpassword")
	orig := map[string]string{
		"ERNEST_ADMIN_USER":          "admin",
		"ERNEST_ADMIN_PASSWORD_HASH": hash,
	}
	for k, v := range orig {
		os.Setenv(k, v)
	}
	defer func() {
		for k := range orig {
			os.Unsetenv(k)
		}
	}()

	m := authFromEnv()
	if !m.Enabled() {
		t.Fatal("auth should be enabled")
	}
	if err := m.VerifyPassword("admin", "testpassword"); err != nil {
		t.Fatalf("expected valid password to pass: %v", err)
	}
}

func TestVerifyPasswordInvalid(t *testing.T) {
	hash, _ := HashPassword("correct")
	orig := map[string]string{
		"ERNEST_ADMIN_USER":          "admin",
		"ERNEST_ADMIN_PASSWORD_HASH": hash,
	}
	for k, v := range orig {
		os.Setenv(k, v)
	}
	defer func() {
		for k := range orig {
			os.Unsetenv(k)
		}
	}()

	m := authFromEnv()
	if err := m.VerifyPassword("admin", "wrong"); err == nil {
		t.Fatal("expected invalid password to fail")
	}
}

func TestAuthDisabledWithoutEnv(t *testing.T) {
	m := authFromEnv()
	if m.Enabled() {
		t.Fatal("auth should be disabled without env vars")
	}
}

func TestAdminLoginHandler(t *testing.T) {
	hash, _ := HashPassword("testpass")
	orig := map[string]string{
		"ERNEST_ADMIN_USER":          "admin",
		"ERNEST_ADMIN_PASSWORD_HASH": hash,
	}
	for k, v := range orig {
		os.Setenv(k, v)
	}
	defer func() {
		for k := range orig {
			os.Unsetenv(k)
		}
	}()

	m := &Server{manager: NewRoomManager(), auth: authFromEnv()}

	// Bad password
	body, _ := json.Marshal(map[string]string{"password": "badpass"})
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	w := httptest.NewRecorder()
	m.handleAdminLogin(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("bad password: status = %d, want %d", w.Code, http.StatusUnauthorized)
	}

	// Good password
	body, _ = json.Marshal(map[string]string{"password": "testpass"})
	req = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	w = httptest.NewRecorder()
	m.handleAdminLogin(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("good password: status = %d, want %d", w.Code, http.StatusOK)
	}

	// Check cookie was set
	cookies := w.Result().Cookies()
	found := false
	for _, c := range cookies {
		if c.Name == adminCookieName {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected admin session cookie to be set")
	}
}

func TestAdminStatusHandler(t *testing.T) {
	m := &Server{manager: NewRoomManager(), auth: authFromEnv()}

	req := httptest.NewRequest(http.MethodGet, "/auth/status", nil)
	w := httptest.NewRecorder()
	m.handleAdminStatus(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if resp["authenticated"] != false {
		t.Errorf("expected authenticated=false, got %v", resp["authenticated"])
	}
}

func TestAuthFromEnvInvalidHash(t *testing.T) {
	orig := map[string]string{
		"ERNEST_ADMIN_USER":          "admin",
		"ERNEST_ADMIN_PASSWORD_HASH": "kk1$sha256$200000$salt$sum",
	}
	for k, v := range orig {
		os.Setenv(k, v)
	}
	defer func() {
		for k := range orig {
			os.Unsetenv(k)
		}
	}()
	m := authFromEnv()
	if m.Enabled() {
		t.Fatal("auth should be disabled with invalid legacy hash")
	}
}

func TestVerifyPasswordWithPrecomputedBcrypt(t *testing.T) {
	// Use bcrypt directly to create a hash, simulating an existing DB entry
	hash, err := bcrypt.GenerateFromPassword([]byte("mypassword"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("bcrypt.GenerateFromPassword failed: %v", err)
	}
	orig := map[string]string{
		"ERNEST_ADMIN_USER":          "admin",
		"ERNEST_ADMIN_PASSWORD_HASH": string(hash),
	}
	for k, v := range orig {
		os.Setenv(k, v)
	}
	defer func() {
		for k := range orig {
			os.Unsetenv(k)
		}
	}()
	m := authFromEnv()
	if !m.Enabled() {
		t.Fatal("auth should be enabled")
	}
	if err := m.VerifyPassword("admin", "mypassword"); err != nil {
		t.Fatalf("expected valid password to pass: %v", err)
	}
	if err := m.VerifyPassword("admin", "wrong"); err == nil {
		t.Fatal("expected invalid password to fail")
	}
}
