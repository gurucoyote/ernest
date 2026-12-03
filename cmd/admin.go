package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// adminMW logs admin requests and checks authentication.
// If auth is not enabled, all traffic is allowed (backward compatible).
// Phase C will add real authentication here.
func (s *Server) adminMW(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("Admin request: %s %s\n", r.Method, r.URL.Path)
		if s.auth != nil && s.auth.Enabled() {
			if !s.auth.Authenticated(r) {
				writeJSONError(w, http.StatusForbidden, "authentication required")
				return
			}
		}
		next(w, r)
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// Auth handlers

type loginRequest struct {
	Password string `json:"password"`
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}
	if !s.auth.Enabled() {
		writeJSONError(w, http.StatusNotFound, "auth not configured")
		return
	}
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	if err := s.auth.VerifyPassword(s.auth.User, req.Password); err != nil {
		writeJSONError(w, http.StatusUnauthorized, "invalid password")
		return
	}
	if err := s.auth.SetLoginCookie(w, r, true); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "cookie error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"authenticated": true,
		"user":          s.auth.User,
	})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}
	if s.auth != nil && s.auth.Enabled() {
		s.auth.ClearCookie(w, r)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only GET allowed")
		return
	}
	if s.auth != nil && s.auth.Enabled() {
		user := s.auth.AuthUser(r)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"authenticated": user != "",
			"user":          user,
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"authenticated": false,
		"enabled":       false,
	})
}

// Room auth handler: POST /{basePath}/{deck}/{room}/auth/enter
func (s *Server) handleRoomAuthEnter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}

	deck, room, _, err := parseRoomPath(r.URL.Path, basePath)
	if err != nil || deck == "" || room == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid room path")
		return
	}
	roomKey := deck + "/" + room

	var req struct {
		Secret string `json:"secret"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	if !s.manager.VerifyRoomSecret(roomKey, req.Secret) {
		writeJSONError(w, http.StatusForbidden, "invalid secret")
		return
	}

	setRoomCookie(w, r, roomKey, req.Secret)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

type createRoomRequest struct {
	DeckID string `json:"deck_id"`
	RoomID string `json:"room_id"`
	Secret string `json:"secret,omitempty"`
}

type createRoomResponse struct {
	Status string `json:"status"`
	RoomID string `json:"room_id"`
}

type renameRoomRequest struct {
	DeckID    string `json:"deck_id"`
	RoomID    string `json:"room_id"`
	NewRoomID string `json:"new_room_id"`
}

// handleRenameRoom renames a room inside its deck. The room keeps its spread,
// its available cards and its secret; only the URL changes.
func (s *Server) handleRenameRoom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}

	var req renameRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	if req.DeckID == "" || req.RoomID == "" || req.NewRoomID == "" {
		writeJSONError(w, http.StatusBadRequest, "deck_id, room_id and new_room_id are required")
		return
	}

	oldKey := req.DeckID + "/" + req.RoomID
	newKey := req.DeckID + "/" + req.NewRoomID

	if s.manager.GetRoom(oldKey) == nil {
		writeJSONError(w, http.StatusNotFound, "Room not found")
		return
	}
	if s.manager.GetRoom(newKey) != nil {
		writeJSONError(w, http.StatusConflict, "Room already exists")
		return
	}

	if err := s.manager.RenameRoom(req.DeckID, req.RoomID, req.NewRoomID); err != nil {
		if isPersistenceError(err) {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		} else {
			writeJSONError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":   "ok",
		"room_key": newKey,
	})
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
		if isPersistenceError(err) {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		} else {
			writeJSONError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	if req.Secret != "" {
		roomKey := req.DeckID + "/" + req.RoomID
		if err := s.manager.SetRoomSecret(roomKey, req.Secret); err != nil {
			_ = s.manager.DeleteRoom(roomKey)
			if isPersistenceError(err) {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
			} else {
				writeJSONError(w, http.StatusBadRequest, err.Error())
			}
			return
		}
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
		if isPersistenceError(err) {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		} else {
			writeJSONError(w, http.StatusNotFound, err.Error())
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

type listRoomsResponse struct {
	Rooms []string `json:"rooms"`
}

type roomDetail struct {
	DeckID     string `json:"deck_id"`
	RoomID     string `json:"room_id"`
	SecretSet  bool   `json:"secret_set"`
	CardCount  int    `json:"card_count"`
	DrawnCount int    `json:"drawn_count"`
}

type roomDetailsResponse struct {
	Rooms []roomDetail `json:"rooms"`
}

type setSecretRequest struct {
	DeckID string `json:"deck_id"`
	RoomID string `json:"room_id"`
	Secret string `json:"secret"`
}

func (s *Server) handleAdminRoomDetails(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only GET allowed")
		return
	}

	rooms := s.manager.ListRooms()
	details := make([]roomDetail, 0, len(rooms))
	for _, roomKey := range rooms {
		d := s.manager.GetRoomDetails(roomKey)
		if d == nil {
			continue
		}
		details = append(details, roomDetail{
			DeckID:     d["deck_id"].(string),
			RoomID:     d["room_id"].(string),
			SecretSet:  d["secret_set"].(bool),
			CardCount:  d["card_count"].(int),
			DrawnCount: d["drawn_count"].(int),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(roomDetailsResponse{Rooms: details})
}

func (s *Server) handleAdminSetSecret(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}

	var req setSecretRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	if req.DeckID == "" || req.RoomID == "" {
		writeJSONError(w, http.StatusBadRequest, "deck_id and room_id are required")
		return
	}

	roomKey := req.DeckID + "/" + req.RoomID
	if err := s.manager.SetRoomSecret(roomKey, req.Secret); err != nil {
		if isPersistenceError(err) {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		} else {
			writeJSONError(w, http.StatusNotFound, err.Error())
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAdminClearDrawn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Only POST allowed")
		return
	}

	var req struct {
		DeckID string `json:"deck_id"`
		RoomID string `json:"room_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	if req.DeckID == "" || req.RoomID == "" {
		writeJSONError(w, http.StatusBadRequest, "deck_id and room_id are required")
		return
	}

	roomKey := req.DeckID + "/" + req.RoomID
	if err := s.manager.ClearDrawnCards(roomKey); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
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
