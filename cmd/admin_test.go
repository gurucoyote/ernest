package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func setupAdminTestManager() {
	manager = NewRoomManager()
	cards := []Card{
		{Number: "01", Name: "Eins"},
	}
	manager.RegisterDeck("bazaarat", cards, DeckConfig{})
	manager.CreateRoom("default", "bazaarat")
}

func TestAdminCreateRoom(t *testing.T) {
	setupAdminTestManager()
	srv := &Server{manager: manager}

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "newroom"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	adminMiddleware(srv.handleCreateRoom)(w, req)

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

func TestAdminCreateRoomUnknownDeck(t *testing.T) {
	setupAdminTestManager()
	srv := &Server{manager: manager}

	body, _ := json.Marshal(map[string]string{"deck_id": "unknown", "room_id": "room2"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	adminMiddleware(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestAdminCreateRoomDuplicate(t *testing.T) {
	setupAdminTestManager()
	srv := &Server{manager: manager}

	body, _ := json.Marshal(map[string]string{"deck_id": "bazaarat", "room_id": "default"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", bytes.NewReader(body))
	w := httptest.NewRecorder()
	adminMiddleware(srv.handleCreateRoom)(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusConflict)
	}
}

func TestAdminDeleteRoom(t *testing.T) {
	setupAdminTestManager()
	srv := &Server{manager: manager}

	body, _ := json.Marshal(map[string]string{"room_id": "default"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/delete", bytes.NewReader(body))
	w := httptest.NewRecorder()
	adminMiddleware(srv.handleDeleteRoom)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if manager.GetRoom("default") != nil {
		t.Error("room still exists after delete")
	}
}

func TestAdminDeleteRoomNotFound(t *testing.T) {
	setupAdminTestManager()
	srv := &Server{manager: manager}

	body, _ := json.Marshal(map[string]string{"room_id": "missing"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/delete", bytes.NewReader(body))
	w := httptest.NewRecorder()
	adminMiddleware(srv.handleDeleteRoom)(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestAdminListRooms(t *testing.T) {
	setupAdminTestManager()
	srv := &Server{manager: manager}

	req := httptest.NewRequest(http.MethodGet, "/api/admin/rooms", nil)
	w := httptest.NewRecorder()
	adminMiddleware(srv.handleListRooms)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var resp struct {
		Rooms []string `json:"rooms"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(resp.Rooms) != 1 || resp.Rooms[0] != "default" {
		t.Errorf("rooms = %v, want [default]", resp.Rooms)
	}
}
