package cmd

import (
	"context"
	"strings"
	"testing"
)

// ========== Task 7 Tests: roomStateJSON helper ==========

func TestRoomStateJSON_Basic(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	room := rm.GetRoom("d/r")
	if room == nil {
		t.Fatal("room not found")
	}

	availableJSON, spreadJSON, err := roomStateJSON(room, "d")
	if err != nil {
		t.Fatalf("roomStateJSON failed: %v", err)
	}

	slots, err := DeserializeAvailableSlots(availableJSON)
	if err != nil {
		t.Fatalf("deserialize slots failed: %v", err)
	}
	if len(slots) != 2 {
		t.Errorf("slots count = %d, want 2", len(slots))
	}

	spread, err := DeserializeSpread(spreadJSON)
	if err != nil {
		t.Fatalf("deserialize spread failed: %v", err)
	}
	if len(spread) != 0 {
		t.Errorf("spread count = %d, want 0", len(spread))
	}
}

func TestRoomStateJSON_AfterDraw(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	_, err := rm.DrawCard("d/r", "alice", "q?")
	if err != nil {
		t.Fatalf("DrawCard failed: %v", err)
	}

	room := rm.GetRoom("d/r")
	if room == nil {
		t.Fatal("room not found")
	}

	availableJSON, spreadJSON, err := roomStateJSON(room, "d")
	if err != nil {
		t.Fatalf("roomStateJSON failed: %v", err)
	}

	slots, _ := DeserializeAvailableSlots(availableJSON)
	if len(slots) != 1 {
		t.Errorf("slots after draw = %d, want 1", len(slots))
	}

	spread, _ := DeserializeSpread(spreadJSON)
	if len(spread) != 1 {
		t.Errorf("spread after draw = %d, want 1", len(spread))
	}
	if spread[0].UserName != "alice" {
		t.Errorf("spread[0].UserName = %q, want alice", spread[0].UserName)
	}
}

func TestRoomStateJSON_AfterShuffle(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	_, _ = rm.DrawCard("d/r", "u", "q")
	rm.ShuffleRoom("d/r")

	room := rm.GetRoom("d/r")
	if room == nil {
		t.Fatal("room not found")
	}

	_, spreadJSON, err := roomStateJSON(room, "d")
	if err != nil {
		t.Fatalf("roomStateJSON failed: %v", err)
	}

	spread, _ := DeserializeSpread(spreadJSON)
	if len(spread) != 0 {
		t.Errorf("spread after shuffle = %d, want 0 (cleared)", len(spread))
	}
}

// ========== Task 6 + 8 Tests: Persistence Wiring in RoomManager ==========

// --- CreateRoom persistence and roundtrip ---

func TestCreateRoom_WritesToPersistence(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)

	err := rm.CreateRoom("r", "d")
	if err != nil {
		t.Fatalf("CreateRoom failed: %v", err)
	}

	ctx := context.Background()
	var count int
	err = rp.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM room_state WHERE room_key = ?", "d/r").Scan(&count)
	if err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 1 {
		t.Errorf("room_state count = %d, want 1", count)
	}
}

func TestCreateRoom_RestartRoundtrip(t *testing.T) {
	t.Parallel()
	// Phase 1: CreateRoom + persist
	dbPath := t.TempDir() + "/restart_create.sqlite"
	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	rm := NewRoomManager()
	rm.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	if err := rm.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("CreateRoom failed: %v", err)
	}
	rp.Close() // simulate shutdown

	// Phase 2: Restart fresh manager, load from DB, verify state
	rp2 := NewRoomPersistence()
	if err := rp2.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init after restart failed: %v", err)
	}
	defer rp2.Close()

	rm2 := NewRoomManager()
	rm2.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
	}, DeckConfig{})
	rm2.SetPersistence(rp2)

	states, err := rp2.LoadAllRooms(ctx, rm2)
	if err != nil {
		t.Fatalf("LoadAllRooms after restart failed: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("loaded %d rooms, want 1", len(states))
	}

	if err := rm2.LoadRooms(ctx, states); err != nil {
		t.Fatalf("LoadRooms after restart failed: %v", err)
	}

	room := rm2.GetRoom("bazaarat/default")
	if room == nil {
		t.Fatal("room not found after restart")
	}
	if len(room.availableSlots) != 2 {
		t.Errorf("availableSlots after restart = %d, want 2", len(room.availableSlots))
	}
	if len(room.spread) != 0 {
		t.Errorf("spread after restart = %d, want 0 (never drawn)", len(room.spread))
	}
	if room.Secret != "" {
		t.Errorf("secret after restart = %q, want empty (open room)", room.Secret)
	}

	// Verify we can draw after restart
	_, err = rm2.DrawCard("bazaarat/default", "bob", "q?")
	if err != nil {
		t.Fatalf("DrawCard after restart failed: %v", err)
	}
}

// --- DeleteRoom persistence and undo ---

func TestDeleteRoom_RemovesFromPersistence(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	err := rm.DeleteRoom("d/r")
	if err != nil {
		t.Fatalf("DeleteRoom failed: %v", err)
	}

	ctx := context.Background()
	var count int
	err = rp.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM room_state WHERE room_key = ?", "d/r").Scan(&count)
	if err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 0 {
		t.Errorf("room_state count after delete = %d, want 0", count)
	}
}

func TestDeleteRoom_UndoOnDBError(t *testing.T) {
	t.Parallel()
	// Test that when DeleteRoomState fails, the room is restored in memory
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	// Close DB to force delete to fail
	rp.db.Close()

	err := rm.DeleteRoom("d/r")
	if err == nil {
		t.Fatal("DeleteRoom should have failed when DB is closed")
	}

	// Room should still exist in memory (undo)
	room := rm.GetRoom("d/r")
	if room == nil {
		t.Error("room was not restored after DB delete failure (undo failed)")
	}
}

func TestDeleteRoom_MissingRoom(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.SetPersistence(rp)

	err := rm.DeleteRoom("d/r")
	if err == nil {
		t.Error("DeleteRoom should fail for missing room")
	}
}

// --- SetRoomSecret persistence and undo ---

func TestSetRoomSecret_WritesToPersistence(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	err := rm.SetRoomSecret("d/r", "s3cret")
	if err != nil {
		t.Fatalf("SetRoomSecret failed: %v", err)
	}

	ctx := context.Background()
	var secret string
	err = rp.db.QueryRowContext(ctx, "SELECT secret FROM room_state WHERE room_key = ?", "d/r").Scan(&secret)
	if err != nil {
		t.Fatalf("secret query failed: %v", err)
	}
	if secret != "s3cret" {
		t.Errorf("secret in DB = %q, want s3cret", secret)
	}
}

func TestSetRoomSecret_UndoOnDBError(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	// Close DB to force set-room-secret to fail
	rp.db.Close()

	err := rm.SetRoomSecret("d/r", "s3cret")
	if err == nil {
		t.Fatal("SetRoomSecret should have failed when DB is closed")
	}

	// Secret should still be empty (undo)
	room := rm.GetRoom("d/r")
	if room == nil {
		t.Fatal("room nil after SetRoomSecret undo")
	}
	if room.Secret != "" {
		t.Errorf("secret = %q after undo, want empty", room.Secret)
	}
}

func TestSetRoomSecret_RestartRoundtrip_VerifyRoomSecret(t *testing.T) {
	t.Parallel()
	dbPath := t.TempDir() + "/restart_secret.sqlite"
	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	rm := NewRoomManager()
	rm.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("default", "bazaarat")
	rm.SetRoomSecret("bazaarat/default", "mysecret")
	rp.Close()

	// Restart
	rp2 := NewRoomPersistence()
	if err := rp2.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init after restart failed: %v", err)
	}
	defer rp2.Close()

	rm2 := NewRoomManager()
	rm2.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm2.SetPersistence(rp2)

	states, err := rp2.LoadAllRooms(ctx, rm2)
	if err != nil {
		t.Fatalf("LoadAllRooms after restart failed: %v", err)
	}
	if err := rm2.LoadRooms(ctx, states); err != nil {
		t.Fatalf("LoadRooms after restart failed: %v", err)
	}

	if rm2.VerifyRoomSecret("bazaarat/default", "mysecret") != true {
		t.Error("VerifyRoomSecret with correct secret should be true after restart")
	}
	if rm2.VerifyRoomSecret("bazaarat/default", "wrong") != false {
		t.Error("VerifyRoomSecret with wrong secret should be false after restart")
	}
}

// --- DrawCard persistence (best-effort) ---

func TestDrawCard_WritesToPersistence(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	_, err := rm.DrawCard("d/r", "alice", "why?")
	if err != nil {
		t.Fatalf("DrawCard failed: %v", err)
	}

	ctx := context.Background()
	var availableJSON, spreadJSON string
	err = rp.db.QueryRowContext(ctx,
		"SELECT available_json, spread_json FROM room_state WHERE room_key = ?", "d/r").
		Scan(&availableJSON, &spreadJSON)
	if err != nil {
		t.Fatalf("query persisted data failed: %v", err)
	}

	slots, err := DeserializeAvailableSlots(availableJSON)
	if err != nil {
		t.Fatalf("deserialize slots failed: %v", err)
	}
	if len(slots) != 1 {
		t.Errorf("available slots in DB = %d, want 1 after 1 draw", len(slots))
	}

	spread, err := DeserializeSpread(spreadJSON)
	if err != nil {
		t.Fatalf("deserialize spread failed: %v", err)
	}
	if len(spread) != 1 {
		t.Errorf("spread in DB = %d, want 1 after 1 draw", len(spread))
	}
}

func TestDrawCard_MultipleDraws_RestartRoundtrip(t *testing.T) {
	t.Parallel()
	dbPath := t.TempDir() + "/restart_draw.sqlite"
	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	rm := NewRoomManager()
	rm.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
		{ID: "c3", Name: "Card 3", Number: "03"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("default", "bazaarat")

	// Draw 2 cards
	card1, err := rm.DrawCard("bazaarat/default", "alice", "q1")
	if err != nil {
		t.Fatalf("Draw 1 failed: %v", err)
	}
	card2, err := rm.DrawCard("bazaarat/default", "bob", "q2")
	if err != nil {
		t.Fatalf("Draw 2 failed: %v", err)
	}

	// Verify both cards are in spread
	spreadBefore := rm.ListDrawnCards("bazaarat/default")
	if len(spreadBefore) != 2 {
		t.Fatalf("spread before restart = %d, want 2", len(spreadBefore))
	}
	if spreadBefore[0].Card.ID != card1.Card.ID {
		t.Errorf("spread[0].ID = %q, want %q", spreadBefore[0].Card.ID, card1.Card.ID)
	}
	if spreadBefore[1].Card.ID != card2.Card.ID {
		t.Errorf("spread[1].ID = %q, want %q", spreadBefore[1].Card.ID, card2.Card.ID)
	}

	rp.Close() // simulate shutdown

	// Restart
	rp2 := NewRoomPersistence()
	if err := rp2.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init after restart failed: %v", err)
	}
	defer rp2.Close()

	rm2 := NewRoomManager()
	rm2.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
		{ID: "c3", Name: "Card 3", Number: "03"},
	}, DeckConfig{})
	rm2.SetPersistence(rp2)

	states, err := rp2.LoadAllRooms(ctx, rm2)
	if err != nil {
		t.Fatalf("LoadAllRooms after restart failed: %v", err)
	}
	if err := rm2.LoadRooms(ctx, states); err != nil {
		t.Fatalf("LoadRooms after restart failed: %v", err)
	}

	// Verify spread is correctly restored
	spreadAfter := rm2.ListDrawnCards("bazaarat/default")
	if len(spreadAfter) != 2 {
		t.Fatalf("spread after restart = %d, want 2", len(spreadAfter))
	}
	if spreadAfter[0].Card.ID != card1.Card.ID {
		t.Errorf("recovered spread[0].ID = %q, want %q", spreadAfter[0].Card.ID, card1.Card.ID)
	}
	if spreadAfter[1].Card.ID != card2.Card.ID {
		t.Errorf("recovered spread[1].ID = %q, want %q", spreadAfter[1].Card.ID, card2.Card.ID)
	}

	// Next draw should produce the remaining card
	card3, err := rm2.DrawCard("bazaarat/default", "charlie", "q3")
	if err != nil {
		t.Fatalf("Draw after restart failed: %v", err)
	}
	if card3.SequenceIndex != 3 {
		t.Errorf("next draw sequence = %d, want 3", card3.SequenceIndex)
	}
}

// --- ShuffleRoom persistence ---

func TestShuffleRoom_WritesToPersistence(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	_, _ = rm.DrawCard("d/r", "u", "q")
	rm.ShuffleRoom("d/r")

	ctx := context.Background()
	var availableJSON, spreadJSON string
	err := rp.db.QueryRowContext(ctx,
		"SELECT available_json, spread_json FROM room_state WHERE room_key = ?", "d/r").
		Scan(&availableJSON, &spreadJSON)
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}

	spread, err := DeserializeSpread(spreadJSON)
	if err != nil {
		t.Fatalf("deserialize spread failed: %v", err)
	}
	if len(spread) != 0 {
		t.Errorf("spread in DB after shuffle = %d, want 0", len(spread))
	}

	slots, err := DeserializeAvailableSlots(availableJSON)
	if err != nil {
		t.Fatalf("deserialize slots failed: %v", err)
	}
	if len(slots) != 2 {
		t.Errorf("available slots after shuffle in DB = %d, want 2", len(slots))
	}
}

func TestShuffleRoom_RestartRoundtrip_NextDrawMatches(t *testing.T) {
	t.Parallel()
	dbPath := t.TempDir() + "/restart_shuffle.sqlite"
	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	rm := NewRoomManager()
	rm.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("default", "bazaarat")

	// Draw one, then shuffle (clears spread)
	_, _ = rm.DrawCard("bazaarat/default", "u", "q")
	rm.ShuffleRoom("bazaarat/default")

	rp.Close()

	// Restart
	rp2 := NewRoomPersistence()
	if err := rp2.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init after restart failed: %v", err)
	}
	defer rp2.Close()

	rm2 := NewRoomManager()
	rm2.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm2.SetPersistence(rp2)

	states, err := rp2.LoadAllRooms(ctx, rm2)
	if err != nil {
		t.Fatalf("LoadAllRooms failed: %v", err)
	}
	if err := rm2.LoadRooms(ctx, states); err != nil {
		t.Fatalf("LoadRooms failed: %v", err)
	}

	// After shuffle, spread is empty, so next draw gets sequence_index 1
	card, err := rm2.DrawCard("bazaarat/default", "u2", "q2")
	if err != nil {
		t.Fatalf("Draw after restart/shuffle failed: %v", err)
	}
	if card.SequenceIndex != 1 {
		t.Errorf("sequence after restart = %d, want 1 (spread was cleared by shuffle)", card.SequenceIndex)
	}
}

// --- ClearDrawnCards persistence (best-effort) ---

func TestClearDrawnCards_WritesToPersistence(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
		{ID: "c2", Name: "Card 2", Number: "02"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	_, _ = rm.DrawCard("d/r", "u", "q")
	err := rm.ClearDrawnCards("d/r")
	if err != nil {
		t.Fatalf("ClearDrawnCards failed: %v", err)
	}

	ctx := context.Background()
	var availableJSON, spreadJSON string
	err = rp.db.QueryRowContext(ctx,
		"SELECT available_json, spread_json FROM room_state WHERE room_key = ?", "d/r").
		Scan(&availableJSON, &spreadJSON)
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}

	if spreadJSON != "[]" {
		t.Errorf("spread_json after clear = %q, want []", spreadJSON)
	}

	slots, err := DeserializeAvailableSlots(availableJSON)
	if err != nil {
		t.Fatalf("deserialize slots failed: %v", err)
	}
	if len(slots) != 1 {
		t.Errorf("available slots after clear = %d, want 1", len(slots))
	}
}

// --- Best-effort: persistence error should not break operation ---

func TestDrawCard_LoggedError_Persists(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	// Close DB to force persistence error
	rp.db.Close()

	// DrawCard should still succeed (best-effort)
	_, err := rm.DrawCard("d/r", "alice", "q?")
	if err != nil {
		t.Fatalf("DrawCard should succeed even when persistence fails (best-effort): %v", err)
	}

	// Room should have the drawn card in memory
	spread := rm.ListDrawnCards("d/r")
	if len(spread) != 1 {
		t.Errorf("spread = %d, want 1 despite persistence failure", len(spread))
	}
}

func TestDrawCard_InvalidSlotCardDoesNotConsumeSlot(t *testing.T) {
	t.Parallel()
	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	if err := rm.CreateRoom("r", "d"); err != nil {
		t.Fatalf("CreateRoom failed: %v", err)
	}

	room := rm.GetRoom("d/r")
	if room == nil {
		t.Fatal("room not found")
	}

	room.mu.Lock()
	room.availableSlots = []AvailableSlot{{CardID: "missing", Orientation: "upright"}}
	room.mu.Unlock()

	_, err := rm.DrawCard("d/r", "alice", "q?")
	if err == nil {
		t.Fatal("DrawCard should fail for unknown card ID in slot")
	}

	room = rm.GetRoom("d/r")
	room.mu.Lock()
	defer room.mu.Unlock()
	if len(room.availableSlots) != 1 {
		t.Fatalf("availableSlots = %d, want 1 after failed draw", len(room.availableSlots))
	}
	if room.availableSlots[0].CardID != "missing" {
		t.Fatalf("remaining slot CardID = %q, want missing", room.availableSlots[0].CardID)
	}
	if len(room.spread) != 0 {
		t.Fatalf("spread = %d, want 0 after failed draw", len(room.spread))
	}
}

func TestShuffleRoom_LoggedError_Persists(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("r", "d")

	// Close DB to force persistence error
	rp.db.Close()

	// ShuffleRoom should still succeed
	rm.ShuffleRoom("d/r")

	room := rm.GetRoom("d/r")
	if room == nil {
		t.Fatal("room nil after ShuffleRoom with persistence failure")
	}
	if len(room.availableSlots) != 1 {
		t.Errorf("availableSlots = %d, want 1", len(room.availableSlots))
	}
}

// --- No persistence attached should still work ---

func TestCreateRoom_NoPersistence(t *testing.T) {
	t.Parallel()
	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	// Do NOT call SetPersistence

	err := rm.CreateRoom("r", "d")
	if err != nil {
		t.Fatalf("CreateRoom without persistence should succeed: %v", err)
	}
}

func TestDrawCard_NoPersistence(t *testing.T) {
	t.Parallel()
	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})

	rm.CreateRoom("r", "d")
	_, err := rm.DrawCard("d/r", "u", "q")
	if err != nil {
		t.Fatalf("DrawCard without persistence should succeed: %v", err)
	}
}

func TestSetRoomSecret_NoPersistence(t *testing.T) {
	t.Parallel()
	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})

	rm.CreateRoom("r", "d")
	err := rm.SetRoomSecret("d/r", "secret")
	if err != nil {
		t.Fatalf("SetRoomSecret without persistence should succeed: %v", err)
	}
}

func TestDeleteRoom_NoPersistence(t *testing.T) {
	t.Parallel()
	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})

	rm.CreateRoom("r", "d")
	err := rm.DeleteRoom("d/r")
	if err != nil {
		t.Fatalf("DeleteRoom without persistence should succeed: %v", err)
	}
	if rm.GetRoom("d/r") != nil {
		t.Error("room should be deleted")
	}
}

func TestClearDrawnCards_NoPersistence(t *testing.T) {
	t.Parallel()
	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})

	rm.CreateRoom("r", "d")
	_, _ = rm.DrawCard("d/r", "u", "q")
	err := rm.ClearDrawnCards("d/r")
	if err != nil {
		t.Fatalf("ClearDrawnCards without persistence should succeed: %v", err)
	}
}

// --- CreateRoom Undo on DB error ---

func TestCreateRoom_UndoOnDBError(t *testing.T) {
	t.Parallel()
	// Create persistence with a non-writable path to force failure
	rp := &RoomPersistence{}

	rm := NewRoomManager()
	rm.RegisterDeck("d", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp) // rp.db is nil → CreateRoomState returns error

	err := rm.CreateRoom("r", "d")
	if err == nil {
		t.Fatal("CreateRoom should fail when persistence fails")
	}

	// Room should not exist in memory (undo)
	room := rm.GetRoom("d/r")
	if room != nil {
		t.Error("room should not exist in memory after persisted create failure (undo failed)")
	}
}

// --- room_key consistency check ---

func TestRoomKey_DeckID_Slash_RoomID(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	rm := NewRoomManager()
	rm.RegisterDeck("bazaarat", []Card{
		{ID: "c1", Name: "Card 1", Number: "01"},
	}, DeckConfig{})
	rm.SetPersistence(rp)
	rm.CreateRoom("default", "bazaarat")

	ctx := context.Background()
	var roomKey string
	err := rp.db.QueryRowContext(ctx, "SELECT room_key FROM room_state LIMIT 1").Scan(&roomKey)
	if err != nil {
		t.Fatalf("room_key query failed: %v", err)
	}
	if roomKey != "bazaarat/default" {
		t.Errorf("room_key = %q, want bazaarat/default", roomKey)
	}
	if !strings.HasPrefix(roomKey, "bazaarat/") {
		t.Errorf("room_key = %q, should start with deck_id + /", roomKey)
	}
}
