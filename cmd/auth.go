package cmd

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	adminCookieName  = "ernest_admin_session"
	roomCookiePrefix = "ernest_room_"
	defaultIters     = 200000
	sessionTTL       = 30 * 24 * time.Hour
)

var (
	ErrDisabled    = errors.New("auth disabled")
	ErrInvalidHash = errors.New("invalid auth hash")
	ErrBadPassword = errors.New("invalid username or password")
	ErrBadSession  = errors.New("invalid session")
)

type AuthManager struct {
	User       string
	Hash       string
	iterations int
	salt       []byte
	sum        []byte
	signingKey []byte
	persistent time.Duration
}

func authFromEnv() *AuthManager {
	user := strings.TrimSpace(os.Getenv("ERNEST_ADMIN_USER"))
	hash := strings.TrimSpace(os.Getenv("ERNEST_ADMIN_PASSWORD_HASH"))
	if user == "" || hash == "" {
		return &AuthManager{}
	}
	iters, salt, sum, err := parseHash(hash)
	if err != nil {
		return &AuthManager{}
	}
	key := sha256.Sum256([]byte("ernest:admin:session:" + hash))
	return &AuthManager{
		User:       user,
		Hash:       hash,
		iterations: iters,
		salt:       salt,
		sum:        sum,
		signingKey: key[:],
		persistent: sessionTTL,
	}
}

func (m *AuthManager) Enabled() bool {
	return m != nil && strings.TrimSpace(m.User) != "" && strings.TrimSpace(m.Hash) != ""
}

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := derive([]byte(password), salt, defaultIters)
	return fmt.Sprintf("kk1$sha256$%d$%s$%s", defaultIters, hex.EncodeToString(salt), hex.EncodeToString(sum)), nil
}

func (m *AuthManager) VerifyPassword(username, password string) error {
	if !m.Enabled() {
		return ErrDisabled
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(username)), []byte(m.User)) != 1 {
		return ErrBadPassword
	}
	got := derive([]byte(password), m.salt, m.iterations)
	if subtle.ConstantTimeCompare(got, m.sum) != 1 {
		return ErrBadPassword
	}
	return nil
}

func (m *AuthManager) SetLoginCookie(w http.ResponseWriter, r *http.Request, remember bool) error {
	if !m.Enabled() {
		return ErrDisabled
	}
	now := time.Now().UTC()
	exp := now.Add(m.persistent)
	payload := strings.Join([]string{
		m.User,
		strconv.FormatInt(now.Unix(), 10),
		strconv.FormatInt(exp.Unix(), 10),
	}, "|")
	sig := sign(m.signingKey, payload)
	value := base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + hex.EncodeToString(sig)
	cookie := &http.Cookie{
		Name:     adminCookieName,
		Value:    value,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Path:     adminCookiePath(),
		Secure:   requestIsHTTPS(r),
	}
	if remember {
		cookie.Expires = exp
		cookie.MaxAge = int(m.persistent / time.Second)
	}
	http.SetCookie(w, cookie)
	return nil
}

func (m *AuthManager) ClearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookieName,
		Value:    "",
		Path:     adminCookiePath(),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func (m *AuthManager) Authenticated(r *http.Request) bool {
	if !m.Enabled() {
		return true
	}
	if r == nil {
		return false
	}
	c, err := r.Cookie(adminCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return false
	}
	return m.verifyCookie(c.Value) == nil
}

func (m *AuthManager) AuthUser(r *http.Request) string {
	if !m.Enabled() || r == nil {
		return ""
	}
	c, err := r.Cookie(adminCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return ""
	}
	return m.authUserFromCookie(c.Value)
}

func (m *AuthManager) verifyCookie(raw string) error {
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return ErrBadSession
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return ErrBadSession
	}
	sig, err := hex.DecodeString(parts[1])
	if err != nil {
		return ErrBadSession
	}
	payload := string(payloadBytes)
	if !hmac.Equal(sig, sign(m.signingKey, payload)) {
		return ErrBadSession
	}
	fields := strings.Split(payload, "|")
	if len(fields) != 3 {
		return ErrBadSession
	}
	if subtle.ConstantTimeCompare([]byte(fields[0]), []byte(m.User)) != 1 {
		return ErrBadSession
	}
	exp, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return ErrBadSession
	}
	if time.Now().UTC().After(time.Unix(exp, 0).UTC()) {
		return ErrBadSession
	}
	return nil
}

func (m *AuthManager) authUserFromCookie(raw string) string {
	if err := m.verifyCookie(raw); err != nil {
		return ""
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return ""
	}
	payloadBytes, _ := base64.RawURLEncoding.DecodeString(parts[0])
	fields := strings.Split(string(payloadBytes), "|")
	if len(fields) != 3 {
		return ""
	}
	return fields[0]
}

func adminCookiePath() string {
	if basePath == "" {
		return "/"
	}
	return basePath
}

func requestIsHTTPS(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	for _, part := range strings.Split(r.Header.Get("Forwarded"), ";") {
		part = strings.TrimSpace(part)
		if len(part) > 6 && strings.EqualFold(part[:6], "proto=") && strings.EqualFold(strings.Trim(part[6:], "\""), "https") {
			return true
		}
	}
	return false
}

func sign(key []byte, payload string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func parseHash(s string) (int, []byte, []byte, error) {
	parts := strings.Split(strings.TrimSpace(s), "$")
	if len(parts) != 5 || parts[0] != "kk1" || parts[1] != "sha256" {
		return 0, nil, nil, ErrInvalidHash
	}
	iters, err := strconv.Atoi(parts[2])
	if err != nil || iters < 10000 {
		return 0, nil, nil, ErrInvalidHash
	}
	salt, err := hex.DecodeString(parts[3])
	if err != nil || len(salt) < 16 {
		return 0, nil, nil, ErrInvalidHash
	}
	sum, err := hex.DecodeString(parts[4])
	if err != nil || len(sum) != sha256.Size {
		return 0, nil, nil, ErrInvalidHash
	}
	return iters, salt, sum, nil
}

func derive(password, salt []byte, iterations int) []byte {
	block := make([]byte, 0, len(password)+len(salt))
	block = append(block, password...)
	block = append(block, salt...)
	sum := sha256.Sum256(block)
	out := sum[:]
	for i := 1; i < iterations; i++ {
		next := sha256.Sum256(out)
		out = next[:]
	}
	dst := make([]byte, len(out))
	copy(dst, out)
	return dst
}

// Room auth helpers

func roomCookieName(roomKey string) string {
	return roomCookiePrefix + strings.ReplaceAll(roomKey, "/", "_")
}

func roomSigningKey(secret string) []byte {
	key := sha256.Sum256([]byte("ernest:room:session:" + secret))
	return key[:]
}

func roomCookiePath(roomKey string) string {
	if basePath == "" {
		return "/" + roomKey + "/"
	}
	return basePath + "/" + roomKey + "/"
}

func setRoomCookie(w http.ResponseWriter, r *http.Request, roomKey, secret string) {
	now := time.Now().UTC()
	exp := now.Add(sessionTTL)
	payload := strings.Join([]string{
		"room",
		strconv.FormatInt(now.Unix(), 10),
		strconv.FormatInt(exp.Unix(), 10),
	}, "|")
	key := roomSigningKey(secret)
	sig := sign(key, payload)
	value := base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + hex.EncodeToString(sig)
	cookie := &http.Cookie{
		Name:     roomCookieName(roomKey),
		Value:    value,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Path:     roomCookiePath(roomKey),
		Secure:   requestIsHTTPS(r),
		Expires:  exp,
		MaxAge:   int(sessionTTL / time.Second),
	}
	http.SetCookie(w, cookie)
}

func verifyRoomCookie(r *http.Request, roomKey, secret string) bool {
	c, err := r.Cookie(roomCookieName(roomKey))
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 2 {
		return false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	sig, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	payload := string(payloadBytes)
	key := roomSigningKey(secret)
	if !hmac.Equal(sig, sign(key, payload)) {
		return false
	}
	fields := strings.Split(payload, "|")
	if len(fields) != 3 || fields[0] != "room" {
		return false
	}
	exp, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return false
	}
	if time.Now().UTC().After(time.Unix(exp, 0).UTC()) {
		return false
	}
	return true
}

func clearRoomCookie(w http.ResponseWriter, r *http.Request, roomKey string) {
	http.SetCookie(w, &http.Cookie{
		Name:     roomCookieName(roomKey),
		Value:    "",
		Path:     roomCookiePath(roomKey),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}
