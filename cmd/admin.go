package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// adminMiddleware logs admin requests and allows all traffic.
// Phase C will add real authentication here.
func adminMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("Admin request: %s %s\n", r.Method, r.URL.Path)
		// Future auth check will go here and can return 403
		next(w, r)
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

type createRoomRequest struct {
	DeckID string `json:"deck_id"`
	RoomID string `json:"room_id"`
}

type createRoomResponse struct {
	Status string `json:"status"`
	RoomID string `json:"room_id"`
}

func (s *Server) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}

	var req createRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	if req.RoomID == "" || req.DeckID == "" {
		writeJSONError(w, http.StatusBadRequest, "room_id and deck_id are required")
		return
	}

	if s.manager.GetRoomByDeck(req.DeckID, req.RoomID) != nil {
		writeJSONError(w, http.StatusConflict, "Room already exists")
		return
	}
	// Backward-compat: the legacy default room lives under key "default"
	if req.RoomID == "default" && s.manager.GetRoom("default") != nil {
		writeJSONError(w, http.StatusConflict, "Room already exists")
		return
	}

	if err := s.manager.CreateRoom(req.RoomID, req.DeckID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(createRoomResponse{Status: "ok", RoomID: req.RoomID})
}

type deleteRoomRequest struct {
	RoomID string `json:"room_id"`
}

func (s *Server) handleDeleteRoom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}

	var req deleteRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	if req.RoomID == "" {
		writeJSONError(w, http.StatusBadRequest, "room_id is required")
		return
	}

	if err := s.manager.DeleteRoom(req.RoomID); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

type listRoomsResponse struct {
	Rooms []string `json:"rooms"`
}

func (s *Server) handleListRooms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only GET allowed")
		return
	}

	rooms := s.manager.ListRooms()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(listRoomsResponse{Rooms: rooms})
}
