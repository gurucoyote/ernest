package cmd

import (
	"context"
	"testing"
)

func TestPersistenceInit_CreatesSchema(t *testing.T) {
	t.Parallel()
	dbPath := t.TempDir() + "/test_init.sqlite"

	rp := NewRoomPersistence()
	defer rp.Close()

	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	if rp.db == nil {
		t.Fatal("db is nil after Init")
	}
}

// TestPersistenceInit_SchemaMatchesSpec verifies that the room_state table
// has the exact columns specified in docs/persistence-sqlite-spec.md Section 3:
//
//	room_key TEXT PRIMARY KEY
//	deck_id TEXT NOT NULL
//	room_id TEXT NOT NULL
//	secret TEXT NOT NULL
//	available_json TEXT NOT NULL
//	spread_json TEXT NOT NULL
//	created_at TEXT NOT NULL
//	updated_at TEXT NOT NULL
func TestPersistenceInit_SchemaMatchesSpec(t *testing.T) {
	t.Parallel()
	dbPath := t.TempDir() + "/test_schema.sqlite"

	rp := NewRoomPersistence()
	defer rp.Close()

	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Verify the table exists
	var tableName string
	err := rp.db.QueryRowContext(ctx,
		"SELECT name FROM sqlite_master WHERE type='table' AND name='room_state'").Scan(&tableName)
	if err != nil {
		t.Fatalf("room_state table not found: %v", err)
	}
	if tableName != "room_state" {
		t.Fatalf("table name = %q, want 'room_state'", tableName)
	}

	// Verify column count and names via PRAGMA table_info
	rows, err := rp.db.QueryContext(ctx, "PRAGMA table_info(room_state)")
	if err != nil {
		t.Fatalf("PRAGMA table_info failed: %v", err)
	}
	defer rows.Close()

	expectedColumns := map[string]string{
		"room_key":       "TEXT",
		"deck_id":        "TEXT",
		"room_id":        "TEXT",
		"secret":         "TEXT",
		"available_json": "TEXT",
		"spread_json":    "TEXT",
		"created_at":     "TEXT",
		"updated_at":     "TEXT",
	}

	foundColumns := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var defaultValue interface{}
		var pk int

		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			t.Fatalf("PRAGMA row scan failed: %v", err)
		}

		expectedType, ok := expectedColumns[name]
		if !ok {
			t.Errorf("unexpected column: %s (type=%s)", name, colType)
			continue
		}
		if colType != expectedType {
			t.Errorf("column %s type = %q, want %q", name, colType, expectedType)
		}
		if notNull != 1 {
			t.Errorf("column %s NOT NULL = %d, want 1", name, notNull)
		}
		foundColumns[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("PRAGMA iteration failed: %v", err)
	}

	// Verify all expected columns are present
	for col := range expectedColumns {
		if !foundColumns[col] {
			t.Errorf("missing column: %s", col)
		}
	}

	// Verify the count matches
	if len(foundColumns) != len(expectedColumns) {
		t.Errorf("found %d columns, want %d", len(foundColumns), len(expectedColumns))
	}
}

func TestPersistenceInit_DefaultPath(t *testing.T) {
	t.Parallel()
	dbPath := t.TempDir() + "/custom_dir/ernest.sqlite"

	rp := NewRoomPersistence()
	defer rp.Close()

	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init with custom dir failed: %v", err)
	}
}

func TestPersistenceCreateRoomState(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	err := rp.CreateRoomState(ctx, "test/default", "test", "default", "", "[]", "[]")
	if err != nil {
		t.Fatalf("CreateRoomState failed: %v", err)
	}

	var count int
	err = rp.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM room_state").Scan(&count)
	if err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 1 {
		t.Errorf("row count = %d, want 1", count)
	}
}

func TestPersistenceDeleteRoomState(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	// Create first
	err := rp.CreateRoomState(ctx, "test/room1", "test", "room1", "", "[]", "[]")
	if err != nil {
		t.Fatalf("CreateRoomState failed: %v", err)
	}

	// Delete
	err = rp.DeleteRoomState(ctx, "test/room1")
	if err != nil {
		t.Fatalf("DeleteRoomState failed: %v", err)
	}

	var count int
	err = rp.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM room_state").Scan(&count)
	if err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 0 {
		t.Errorf("row count = %d, want 0 after delete", count)
	}
}

func TestPersistenceSetRoomSecretState(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	err := rp.CreateRoomState(ctx, "test/r1", "test", "r1", "", "[]", "[]")
	if err != nil {
		t.Fatalf("CreateRoomState precondition failed: %v", err)
	}

	err = rp.SetRoomSecretState(ctx, "test/r1", "s3cret")
	if err != nil {
		t.Fatalf("SetRoomSecretState failed: %v", err)
	}

	var secret string
	err = rp.db.QueryRowContext(ctx, "SELECT secret FROM room_state WHERE room_key = ?", "test/r1").Scan(&secret)
	if err != nil {
		t.Fatalf("secret query failed: %v", err)
	}
	if secret != "s3cret" {
		t.Errorf("secret = %q, want s3cret", secret)
	}
}

func TestPersistenceUpdateRoomState(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	slotsJSON := `[{"card_id":"c1","orientation":"upright"}]`
	spreadJSON := `[]`
	err := rp.CreateRoomState(ctx, "test/r1", "test", "r1", "", slotsJSON, spreadJSON)
	if err != nil {
		t.Fatalf("CreateRoomState precondition failed: %v", err)
	}

	// Update after a draw
	newSlotsJSON := `[{"card_id":"c2","orientation":"reversed"}]`
	newSpreadJSON := `[{"card_id":"c1","orientation":"upright","user_name":"alice","question":"why","sequence_index":1}]`

	err = rp.UpdateRoomState(ctx, "test/r1", newSlotsJSON, newSpreadJSON)
	if err != nil {
		t.Fatalf("UpdateRoomState failed: %v", err)
	}

	var gotSlots, gotSpread string
	err = rp.db.QueryRowContext(ctx,
		"SELECT available_json, spread_json FROM room_state WHERE room_key = ?", "test/r1").Scan(&gotSlots, &gotSpread)
	if err != nil {
		t.Fatalf("select updated data failed: %v", err)
	}

	if gotSlots != newSlotsJSON {
		t.Errorf("available_json = %q, want %q", gotSlots, newSlotsJSON)
	}
	if gotSpread != newSpreadJSON {
		t.Errorf("spread_json = %q, want %q", gotSpread, newSpreadJSON)
	}
}

func TestPersistenceLoadAllRooms(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	// Create test room with slots and spread
	slotsJSON := `[{"card_id":"c1","orientation":"upright"},{"card_id":"c2","orientation":"reversed"}]`
	spreadJSON := `[{"id":"drawn1","name":"Drawn","number":"01","image":"","group":"","keywords":null,"meta":null,"orientation":"upright","user_name":"alice","question":"why","sequence_index":1}]`
	err := rp.CreateRoomState(ctx, "mydeck/room1", "mydeck", "room1", "secret123", slotsJSON, spreadJSON)
	if err != nil {
		t.Fatalf("CreateRoomState precondition failed: %v", err)
	}

	// Mock deck registry
	reg := &mockDeckRegistry{
		exists: map[string]bool{"mydeck": true},
		cards:  map[string][]string{"mydeck": {"c1", "c2", "c3"}},
	}

	states, err := rp.LoadAllRooms(ctx, reg)
	if err != nil {
		t.Fatalf("LoadAllRooms failed: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("got %d loaded states, want 1", len(states))
	}

	s := states[0]
	if s.RoomKey != "mydeck/room1" {
		t.Errorf("RoomKey = %q, want mydeck/room1", s.RoomKey)
	}
	if s.DeckID != "mydeck" {
		t.Errorf("DeckID = %q, want mydeck", s.DeckID)
	}
	if s.RoomID != "room1" {
		t.Errorf("RoomID = %q, want room1", s.RoomID)
	}
	if s.Secret != "secret123" {
		t.Errorf("Secret = %q, want secret123", s.Secret)
	}
	if len(s.Slots) != 2 {
		t.Errorf("Slots count = %d, want 2", len(s.Slots))
	}
	if s.Slots[0].CardID != "c1" || s.Slots[0].Orientation != "upright" {
		t.Errorf("first slot = %+v, want c1/upright", s.Slots[0])
	}
	if s.Slots[1].CardID != "c2" || s.Slots[1].Orientation != "reversed" {
		t.Errorf("second slot = %+v, want c2/reversed", s.Slots[1])
	}
	if len(s.Spread) != 1 {
		t.Errorf("Spread count = %d, want 1", len(s.Spread))
	}
	if s.Spread[0].UserName != "alice" {
		t.Errorf("Spread[0].UserName = %q, want alice", s.Spread[0].UserName)
	}
}

func TestPersistenceLoadAllRooms_SelfHealingUnknownCard(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	// Slot with card_id "nonexistent" that doesn't exist in deck
	slotsJSON := `[{"card_id":"c1","orientation":"upright"},{"card_id":"nonexistent","orientation":"reversed"}]`
	err := rp.CreateRoomState(ctx, "mydeck/r1", "mydeck", "r1", "", slotsJSON, "[]")
	if err != nil {
		t.Fatalf("CreateRoomState precondition failed: %v", err)
	}

	reg := &mockDeckRegistry{
		exists: map[string]bool{"mydeck": true},
		cards:  map[string][]string{"mydeck": {"c1", "c2"}},
	}

	states, err := rp.LoadAllRooms(ctx, reg)
	if err != nil {
		t.Fatalf("LoadAllRooms failed: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("got %d states, want 1", len(states))
	}

	// The nonexistent card should have been removed (self-healing)
	slots := states[0].Slots
	if len(slots) != 1 {
		t.Fatalf("healed slots count = %d, want 1", len(slots))
	}
	if slots[0].CardID != "c1" {
		t.Errorf("remaining slot CardID = %q, want c1", slots[0].CardID)
	}
}

func TestPersistenceLoadAllRooms_SkipMissingDeck(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	err := rp.CreateRoomState(ctx, "unknowndeck/r1", "unknowndeck", "r1", "", "[]", "[]")
	if err != nil {
		t.Fatalf("CreateRoomState precondition failed: %v", err)
	}

	reg := &mockDeckRegistry{
		exists: map[string]bool{}, // no decks registered
		cards:  map[string][]string{},
	}

	states, err := rp.LoadAllRooms(ctx, reg)
	if err != nil {
		t.Fatalf("LoadAllRooms failed: %v", err)
	}
	// The room with unknown deck should be skipped
	if len(states) != 0 {
		t.Errorf("got %d states, want 0 (all skipped)", len(states))
	}
}

func TestPersistenceNotInitialized(t *testing.T) {
	t.Parallel()
	rp := NewRoomPersistence()
	ctx := context.Background()

	if err := rp.CreateRoomState(ctx, "x/y", "x", "y", "", "[]", "[]"); err == nil {
		t.Error("expected error when not initialized")
	}
	if err := rp.DeleteRoomState(ctx, "x/y"); err == nil {
		t.Error("expected error when not initialized")
	}
	if err := rp.SetRoomSecretState(ctx, "x/y", "s"); err == nil {
		t.Error("expected error when not initialized")
	}
	if err := rp.UpdateRoomState(ctx, "x/y", "[]", "[]"); err == nil {
		t.Error("expected error when not initialized")
	}
	if _, err := rp.LoadAllRooms(ctx, nil); err == nil {
		t.Error("expected error when not initialized")
	}
}

func TestPersistenceCreateAndGetAvailableJSON(t *testing.T) {
	t.Parallel()
	rp := newTestPersistence(t)
	defer rp.Close()

	ctx := context.Background()
	slots := []AvailableSlot{
		{CardID: "ace", Orientation: "upright"},
		{CardID: "king", Orientation: "reversed"},
	}
	slotsJSON, err := SerializeAvailableSlots(slots)
	if err != nil {
		t.Fatalf("SerializeAvailableSlots failed: %v", err)
	}

	err = rp.CreateRoomState(ctx, "test/r1", "test", "r1", "", slotsJSON, "[]")
	if err != nil {
		t.Fatalf("CreateRoomState failed: %v", err)
	}

	// Now load and roundtrip
	reg := &mockDeckRegistry{
		exists: map[string]bool{"test": true},
		cards:  map[string][]string{"test": {"ace", "king"}},
	}

	states, err := rp.LoadAllRooms(ctx, reg)
	if err != nil {
		t.Fatalf("LoadAllRooms failed: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("got %d states, want 1", len(states))
	}
	s := states[0].Slots
	if len(s) != 2 {
		t.Fatalf("slots count = %d, want 2", len(s))
	}
	if s[0].CardID != "ace" || s[0].Orientation != "upright" {
		t.Errorf("slot0 = %+v, want ace/upright", s[0])
	}
	if s[1].CardID != "king" || s[1].Orientation != "reversed" {
		t.Errorf("slot1 = %+v, want king/reversed", s[1])
	}
}

// --- Test helpers ---

func newTestPersistence(t *testing.T) *RoomPersistence {
	t.Helper()
	rp := NewRoomPersistence()
	ctx := context.Background()
	dbPath := t.TempDir() + "/test.sqlite"
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init test persistence failed: %v", err)
	}
	return rp
}

type mockDeckRegistry struct {
	exists map[string]bool
	cards  map[string][]string
}

func (m *mockDeckRegistry) DeckExists(deckID string) bool {
	return m.exists[deckID]
}

func (m *mockDeckRegistry) GetDeckCardIDs(deckID string) []string {
	return m.cards[deckID]
}
