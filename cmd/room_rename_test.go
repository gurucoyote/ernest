package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// renameTestManager builds a manager with one deck and no rooms.
func renameTestManager() *RoomManager {
	m := NewRoomManager()
	m.RegisterDeck("bazaarat", []Card{
		{ID: "01", Number: "01", Name: "Eins"},
		{ID: "02", Number: "02", Name: "Zwei"},
		{ID: "03", Number: "03", Name: "Drei"},
		{ID: "04", Number: "04", Name: "Vier"},
	}, DeckConfig{Name: "Bazaarat"})
	return m
}

// TestRenameRoomKeepsState pins that a rename moves the room and loses
// nothing: spread order, available cards, secret and the sequence counter.
func TestRenameRoomKeepsState(t *testing.T) {
	m := renameTestManager()
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create room: %v", err)
	}
	if err := m.SetRoomSecret("bazaarat/default", "geheim"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	first, err := m.DrawCard("bazaarat/default", "spieler", "erste frage")
	if err != nil {
		t.Fatalf("first draw: %v", err)
	}
	if _, err := m.DrawCard("bazaarat/default", "spieler", "zweite frage"); err != nil {
		t.Fatalf("second draw: %v", err)
	}

	if err := m.RenameRoom("bazaarat", "default", "haupt"); err != nil {
		t.Fatalf("rename: %v", err)
	}

	if m.GetRoom("bazaarat/default") != nil {
		t.Error("old room key still exists")
	}
	room := m.GetRoom("bazaarat/haupt")
	if room == nil {
		t.Fatal("new room key missing")
	}
	details := m.GetRoomDetails("bazaarat/haupt")
	if details == nil {
		t.Fatal("details for the new key missing")
	}
	if got := details["drawn_count"]; got != 2 {
		t.Errorf("drawn_count = %v, want 2", got)
	}
	if got := details["secret_set"]; got != true {
		t.Errorf("secret_set = %v, want true", got)
	}

	room.mu.Lock()
	if len(room.spread) != 2 || room.spread[0].Card.ID != first.Card.ID {
		t.Errorf("spread changed by the rename: %+v", room.spread)
	}
	room.mu.Unlock()

	next, err := m.DrawCard("bazaarat/haupt", "spieler", "dritte frage")
	if err != nil {
		t.Fatalf("draw after rename: %v", err)
	}
	if next.SequenceIndex != 3 {
		t.Errorf("sequence index after rename = %d, want 3", next.SequenceIndex)
	}
}

// TestRenameRoomRejectsOccupiedTarget keeps two rooms from merging by accident.
func TestRenameRoomRejectsOccupiedTarget(t *testing.T) {
	m := renameTestManager()
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create default: %v", err)
	}
	if err := m.CreateRoom("alt", "bazaarat"); err != nil {
		t.Fatalf("create alt: %v", err)
	}

	if err := m.RenameRoom("bazaarat", "default", "alt"); err == nil {
		t.Fatal("rename onto an existing room did not fail")
	}
	if m.GetRoom("bazaarat/default") == nil {
		t.Error("source room vanished after the failed rename")
	}
	if d := m.GetRoomDetails("bazaarat/alt"); d == nil || d["drawn_count"] != 0 {
		t.Error("target room changed after the failed rename")
	}
}

// TestRenameRoomRejectsBadInput pins the guard rails on the identifiers.
func TestRenameRoomRejectsBadInput(t *testing.T) {
	m := renameTestManager()
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create default: %v", err)
	}

	cases := []struct {
		name    string
		deck    string
		room    string
		newRoom string
	}{
		{"unknown deck", "gibtsnicht", "default", "haupt"},
		{"unknown room", "bazaarat", "gibtsnicht", "haupt"},
		{"empty new id", "bazaarat", "default", ""},
		{"slash in new id", "bazaarat", "default", "a/b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := m.RenameRoom(tc.deck, tc.room, tc.newRoom); err == nil {
				t.Fatalf("%s: rename succeeded, want an error", tc.name)
			}
			if m.GetRoom("bazaarat/default") == nil {
				t.Error("source room vanished after a rejected rename")
			}
		})
	}
}

// TestRenameRoomSurvivesRestart pins the persistence write: one UPDATE on
// room_state, no delete-and-insert, so a crashed rename cannot lose a spread.
func TestRenameRoomSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath := dir + "/rename.sqlite"

	rp := NewRoomPersistence()
	if err := rp.Init(context.Background(), dbPath); err != nil {
		t.Fatalf("init persistence: %v", err)
	}
	m := renameTestManager()
	m.SetPersistence(rp)
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create default: %v", err)
	}
	drawn, err := m.DrawCard("bazaarat/default", "spieler", "frage")
	if err != nil {
		t.Fatalf("draw: %v", err)
	}
	if err := m.RenameRoom("bazaarat", "default", "haupt"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if err := rp.Close(); err != nil {
		t.Fatalf("close persistence: %v", err)
	}

	rp2 := NewRoomPersistence()
	if err := rp2.Init(context.Background(), dbPath); err != nil {
		t.Fatalf("reopen persistence: %v", err)
	}
	defer rp2.Close()

	states, err := rp2.LoadAllRooms(context.Background(), m)
	if err != nil {
		t.Fatalf("load rooms: %v", err)
	}
	var keys []string
	for _, st := range states {
		keys = append(keys, st.RoomKey)
	}
	if len(keys) != 1 || keys[0] != "bazaarat/haupt" {
		t.Fatalf("persisted room keys = %v, want [bazaarat/haupt]", keys)
	}
	// The room_id column has to follow as well: the loader reads both columns,
	// and a stale room_id is invisible in the key alone.
	if got := states[0].RoomID; got != "haupt" {
		t.Errorf("persisted room_id = %q, want %q", got, "haupt")
	}
	if got := states[0].DeckID; got != "bazaarat" {
		t.Errorf("persisted deck_id = %q, want %q", got, "bazaarat")
	}

	m2 := renameTestManager()
	m2.LoadRooms(context.Background(), states)
	room := m2.GetRoom("bazaarat/haupt")
	if room == nil {
		t.Fatal("room not reconstructed under the new key")
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	if len(room.spread) != 1 || room.spread[0].Card.ID != drawn.Card.ID {
		t.Errorf("spread after restart = %+v, want the drawn card %q", room.spread, drawn.Card.ID)
	}
}

// TestRenameRoomUndoesOnDBError keeps the in-memory map in step with a failed
// persistence write.
func TestRenameRoomUndoesOnDBError(t *testing.T) {
	rp := newTestPersistence(t)
	m := renameTestManager()
	m.SetPersistence(rp)
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create default: %v", err)
	}
	if err := rp.Close(); err != nil {
		t.Fatalf("close persistence: %v", err)
	}

	if err := m.RenameRoom("bazaarat", "default", "haupt"); err == nil {
		t.Fatal("rename succeeded against a closed database")
	}
	if m.GetRoom("bazaarat/default") == nil {
		t.Error("source room missing after the undo")
	}
	if m.GetRoom("bazaarat/haupt") != nil {
		t.Error("new key left in memory after the undo")
	}
}

// renameTestServer returns a running mux with an admin login and one room.
func renameTestServer(t *testing.T) (*Server, *http.ServeMux, string) {
	t.Helper()

	hash, _ := bcrypt.GenerateFromPassword([]byte("adminpass"), bcrypt.DefaultCost)
	os.Setenv("ERNEST_ADMIN_USER", "admin")
	os.Setenv("ERNEST_ADMIN_PASSWORD_HASH", string(hash))
	t.Cleanup(func() {
		os.Unsetenv("ERNEST_ADMIN_USER")
		os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")
		basePath = ""
	})
	basePath = ""

	m := renameTestManager()
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create default: %v", err)
	}
	if err := m.CreateRoom("alt", "bazaarat"); err != nil {
		t.Fatalf("create alt: %v", err)
	}
	srv := &Server{manager: m, auth: authFromEnv()}
	mux := newMux(srv, "")

	login := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"password":"adminpass"}`))
	loginW := httptest.NewRecorder()
	mux.ServeHTTP(loginW, login)
	if loginW.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d", loginW.Code)
	}
	var cookie string
	for _, c := range loginW.Result().Cookies() {
		if c.Name == adminCookieName {
			cookie = c.Value
		}
	}
	if cookie == "" {
		t.Fatal("no admin cookie after login")
	}
	return srv, mux, cookie
}

func renameRequest(t *testing.T, mux *http.ServeMux, method, body, cookie string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/admin/room/rename", strings.NewReader(body))
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: adminCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestRenameRoomHandlerAuth pins the gate: no admin cookie, no rename.
func TestRenameRoomHandlerAuth(t *testing.T) {
	_, mux, _ := renameTestServer(t)

	rec := renameRequest(t, mux, http.MethodPost, `{"deck_id":"bazaarat","room_id":"default","new_room_id":"haupt"}`, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status without admin cookie = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

// TestRenameRoomHandlerRenames pins the happy path and the answer shape.
func TestRenameRoomHandlerRenames(t *testing.T) {
	srv, mux, cookie := renameTestServer(t)

	rec := renameRequest(t, mux, http.MethodPost, `{"deck_id":"bazaarat","room_id":"default","new_room_id":"haupt"}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if resp["room_key"] != "bazaarat/haupt" {
		t.Errorf("room_key = %v, want bazaarat/haupt", resp["room_key"])
	}
	if srv.manager.GetRoom("bazaarat/haupt") == nil {
		t.Error("room not renamed in the manager")
	}
}

// TestRenameRoomHandlerConflict keeps the two failure shapes apart: an
// occupied target is a conflict, not a bad request.
func TestRenameRoomHandlerConflict(t *testing.T) {
	_, mux, cookie := renameTestServer(t)

	rec := renameRequest(t, mux, http.MethodPost, `{"deck_id":"bazaarat","room_id":"default","new_room_id":"alt"}`, cookie)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, http.StatusConflict, rec.Body.String())
	}

	rec = renameRequest(t, mux, http.MethodPost, `{"deck_id":"bazaarat","room_id":"gibtsnicht","new_room_id":"haupt"}`, cookie)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status for unknown room = %d, want %d", rec.Code, http.StatusNotFound)
	}

	rec = renameRequest(t, mux, http.MethodPost, `{"deck_id":"bazaarat","room_id":"default"}`, cookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status for missing new_room_id = %d, want %d", rec.Code, http.StatusBadRequest)
	}

	rec = renameRequest(t, mux, http.MethodGet, "", cookie)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status for GET = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

// TestIndexHTMLWiresRenameRoom keeps the admin table and the fetch in step:
// the button exists and the request uses the documented payload.
func TestIndexHTMLWiresRenameRoom(t *testing.T) {
	raw, err := templateFS.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	body := string(raw)

	tableStart := strings.Index(body, "function loadRoomDetails")
	tableEnd := strings.Index(body, "function populateDeckSelect")
	if tableStart < 0 || tableEnd < tableStart {
		t.Fatal("admin room table block not found")
	}
	if table := body[tableStart:tableEnd]; !strings.Contains(table, "adminRenameRoom(") {
		t.Error("admin room table has no rename button")
	}

	fnStart := strings.Index(body, "function adminRenameRoom")
	if fnStart < 0 {
		t.Fatal("adminRenameRoom is not defined")
	}
	fn := body[fnStart:]
	if !strings.Contains(fn, "/api/admin/room/rename") {
		t.Error("adminRenameRoom does not call the rename endpoint")
	}
	if !strings.Contains(fn, "new_room_id") {
		t.Error("adminRenameRoom does not send new_room_id")
	}
}
