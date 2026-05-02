package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func setupAdminTestManager() *Server {
	manager = NewRoomManager()
	cards := []Card{
		{ID: "01", Number: "01", Name: "Eins"},
	}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")
	return &Server{manager: manager}
}

func setupAdminTestServerWithPersistence(t *testing.T) (*Server, *RoomPersistence) {
	t.Helper()
	manager = NewRoomManager()
	cards := []Card{
		{ID: "01", Number: "01", Name: "Eins"},
	}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	rp := newTestPersistence(t)
	manager.SetPersistence(rp)
	if err := manager.CreateRoom("default", "bazaarat"); err != nil {
		rp.Close()
		t.Fatalf("CreateRoom failed: %v", err)
	}
	return &Server{manager: manager}, rp
}

func TestAdminCreateRoom(t *testing.T) {
	srv := setupAdminTestManager()

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "newroom"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if resp["status"] != "ok" {
		t.Errorf("status = %v, want ok", resp["status"])
	}
	if resp["room_id"] != "newroom" {
		t.Errorf("room_id = %v, want newroom", resp["room_id"])
	}
}

func TestAdminCreateRoomWithSecret(t *testing.T) {
	srv := setupAdminTestManager()

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "secretroom", "secret": "s3cr3t"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !manager.VerifyRoomSecret("bazaarat/secretroom", "s3cr3t") {
		t.Fatal("created room should have the requested secret")
	}
}

func TestAdminCreateRoomUnknownDeck(t *testing.T) {
	srv := setupAdminTestManager()

	body, _ := json.Marshal(map[string]string{"deck_id": "unknown", "room_id": "room2"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestAdminCreateRoomDuplicate(t *testing.T) {
	srv := setupAdminTestManager()

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "default"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusConflict)
	}
}

func TestAdminCreateRoom_PersistenceFailureReturns500(t *testing.T) {
	srv, rp := setupAdminTestServerWithPersistence(t)
	defer rp.Close()
	rp.db.Close()

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "newroom"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	if manager.GetRoom("bazaarat/newroom") != nil {
		t.Fatal("room should not exist after persisted create failure")
	}
}

func TestAdminCreateRoomWithSecret_PersistenceFailureReturns500AndRollsBack(t *testing.T) {
	srv, rp := setupAdminTestServerWithPersistence(t)
	defer rp.Close()

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "secretroom", "secret": "s3cr3t"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()

	rp.db.Close()
	srv.adminMW(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	if manager.GetRoom("bazaarat/secretroom") != nil {
		t.Fatal("room should be rolled back when secret persistence fails")
	}
}

func TestAdminDeleteRoom(t *testing.T) {
	srv := setupAdminTestManager()
	// Delete the composite room key that was just created
	body, _ := json.Marshal(map[string]string{"room_id": "bazaarat/default"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/delete", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleDeleteRoom)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if manager.GetRoom("bazaarat/default") != nil {
		t.Error("room still exists after delete")
	}
}

func TestAdminDeleteRoomNotFound(t *testing.T) {
	srv := setupAdminTestManager()

	body, _ := json.Marshal(map[string]string{"room_id": "bazaarat/missing"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/delete", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleDeleteRoom)(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestAdminDeleteRoom_PersistenceFailureReturns500(t *testing.T) {
	srv, rp := setupAdminTestServerWithPersistence(t)
	defer rp.Close()
	rp.db.Close()

	body, _ := json.Marshal(map[string]string{"room_id": "bazaarat/default"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/delete", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleDeleteRoom)(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	if manager.GetRoom("bazaarat/default") == nil {
		t.Fatal("room should be restored when persisted delete fails")
	}
}

func TestAdminListRooms(t *testing.T) {
	srv := setupAdminTestManager()

	req := httptest.NewRequest(http.MethodGet, "/api/admin/rooms", nil)
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleListRooms)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var resp struct {
		Rooms []string `json:"rooms"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(resp.Rooms) != 1 || resp.Rooms[0] != "bazaarat/default" {
		t.Errorf("rooms = %v, want [bazaarat/default]", resp.Rooms)
	}
}

func TestAdminRoomDetails(t *testing.T) {
	srv := setupAdminTestManager()

	req := httptest.NewRequest(http.MethodGet, "/api/admin/rooms/detail", nil)
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleAdminRoomDetails)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var resp roomDetailsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(resp.Rooms) != 1 {
		t.Fatalf("expected 1 room, got %d", len(resp.Rooms))
	}
	r := resp.Rooms[0]
	if r.DeckID != "bazaarat" {
		t.Errorf("deck_id = %v, want bazaarat", r.DeckID)
	}
	if r.RoomID != "default" {
		t.Errorf("room_id = %v, want default", r.RoomID)
	}
	if r.SecretSet {
		t.Error("secret_set should be false")
	}
	if r.CardCount != 1 {
		t.Errorf("card_count = %d, want 1", r.CardCount)
	}
}

func TestAdminSetSecret(t *testing.T) {
	srv := setupAdminTestManager()

	// Set secret
	body, _ := json.Marshal(setSecretRequest{DeckID: "bazaarat", RoomID: "default", Secret: "test123"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/set-secret", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleAdminSetSecret)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("set secret status = %d, want %d", w.Code, http.StatusOK)
	}

	// Verify secret was set
	req2 := httptest.NewRequest(http.MethodGet, "/api/admin/rooms/detail", nil)
	w2 := httptest.NewRecorder()
	srv.adminMW(srv.handleAdminRoomDetails)(w2, req2)

	var resp roomDetailsResponse
	json.Unmarshal(w2.Body.Bytes(), &resp)
	if len(resp.Rooms) != 1 || !resp.Rooms[0].SecretSet {
		t.Error("secret should be set")
	}

	// Verify room auth works with new secret
	if !manager.VerifyRoomSecret("bazaarat/default", "test123") {
		t.Error("should verify with correct secret")
	}
}

func TestAdminSetSecretRoomNotFound(t *testing.T) {
	srv := setupAdminTestManager()

	body, _ := json.Marshal(setSecretRequest{DeckID: "bazaarat", RoomID: "nonexistent", Secret: "test"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/set-secret", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleAdminSetSecret)(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestAdminSetSecret_PersistenceFailureReturns500(t *testing.T) {
	srv, rp := setupAdminTestServerWithPersistence(t)
	defer rp.Close()
	rp.db.Close()

	body, _ := json.Marshal(setSecretRequest{DeckID: "bazaarat", RoomID: "default", Secret: "test123"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/set-secret", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleAdminSetSecret)(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	room := manager.GetRoom("bazaarat/default")
	if room == nil {
		t.Fatal("room should still exist after failed set-secret")
	}
	if room.Secret != "" {
		t.Fatalf("secret = %q, want empty after rollback", room.Secret)
	}
}

func TestAdminClearDrawn(t *testing.T) {
	srv := setupAdminTestManager()

	// Draw some cards
	manager.DrawCard("bazaarat/default", "test", "Q1")
	manager.DrawCard("bazaarat/default", "test", "Q2")

	// Verify they exist
	drawn := manager.ListDrawnCards("bazaarat/default")
	if len(drawn) != 2 {
		t.Fatalf("expected 2 drawn cards, got %d", len(drawn))
	}

	// Clear drawn cards
	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "default"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/clear-drawn", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleAdminClearDrawn)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	// Verify they're cleared
	drawn = manager.ListDrawnCards("bazaarat/default")
	if len(drawn) != 0 {
		t.Errorf("expected 0 drawn cards after clear, got %d", len(drawn))
	}
}

func TestAdminClearDrawnRoomNotFound(t *testing.T) {
	srv := setupAdminTestManager()

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "nonexistent"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/clear-drawn", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.adminMW(srv.handleAdminClearDrawn)(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}
