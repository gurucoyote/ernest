package cmd

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// RoomPersistence defines the SQLite persistence adapter for rooms.
//
// Design principles (per spec):
//   - Go-native SQLite via modernc.org/sqlite (no CGO).
//   - DB writes happen within the caller's room.mu critical section.
//   - fail-fast for CreateRoom, DeleteRoom, SetRoomSecret.
//   - best-effort for Draw, Shuffle, ClearDrawn.
//   - Restart self-healing: LoadAllRooms derives state deterministically
//     from DB and deck registry; no shuffle/create RNG during load.
type RoomPersistence struct {
	db *sql.DB
}

// NewRoomPersistence creates a new persistence adapter.
// Call Init() before using any other method.
func NewRoomPersistence() *RoomPersistence {
	return &RoomPersistence{}
}

// Init initializes the database connection and creates tables if needed.
func (rp *RoomPersistence) Init(ctx context.Context, dbPath string) error {
	if dbPath == "" {
		dbPath = "/app/.ernest/ernest.sqlite"
	}

	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return fmt.Errorf("open sqlite db: %w", err)
	}

	// Verify connectivity
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("ping db: %w", err)
	}

	rp.db = db

	if err := rp.ensureSchema(ctx); err != nil {
		return fmt.Errorf("ensure schema: %w", err)
	}

	log.Printf("persistence: initialized (db=%s)", dbPath)
	return nil
}

// Close releases the database connection.
func (rp *RoomPersistence) Close() error {
	if rp.db != nil {
		return rp.db.Close()
	}
	return nil
}

// ensureSchema creates the room_state table if it does not exist.
// Task 4 will refine this; for now it prepares the structure.
func (rp *RoomPersistence) ensureSchema(ctx context.Context) error {
	query := `
	CREATE TABLE IF NOT EXISTS room_state (
		room_key TEXT PRIMARY KEY NOT NULL,
		deck_id TEXT NOT NULL,
		room_id TEXT NOT NULL,
		secret TEXT NOT NULL DEFAULT '',
		available_json TEXT NOT NULL DEFAULT '[]',
		spread_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);`
	_, err := rp.db.ExecContext(ctx, query)
	return err
}

// DB is exposed for testing purposes.
func (rp *RoomPersistence) DB() *sql.DB {
	return rp.db
}

// LoadedRoomState represents a room loaded from the database.
// It is passed to RoomManager to reconstruct in-memory state.
// This struct bridges DB rows -> Room in-memory objects.
type LoadedRoomState struct {
	RoomKey   string
	DeckID    string
	RoomID    string
	Secret    string
	Slots     []AvailableSlot
	Spread    []DrawnCard
	CreatedAt string
	UpdatedAt string
}

// DeckRegistry is the minimal interface needed for loading rooms.
// Task 5 will implement this on RoomManager or a separate registry.
type DeckRegistry interface {
	DeckExists(deckID string) bool
	GetDeckCardIDs(deckID string) []string
}

// LoadAllRooms loads all room states from the database.
//
// Per spec (Section 5.2 / D. Restart und Load-Regeln):
// - deck_id must exist in deckRegistry, otherwise row is logged and skipped.
// - availableSlots with unknown card_id are removed (self-healing).
// - spread_json is loaded as full snapshot (no reconstruction needed).
// - NO shuffle/create RNG during load: state is derived deterministically.
func (rp *RoomPersistence) LoadAllRooms(ctx context.Context, registry DeckRegistry) ([]LoadedRoomState, error) {
	if rp.db == nil {
		return nil, fmt.Errorf("persistence not initialized")
	}

	rows, err := rp.db.QueryContext(ctx,
		"SELECT room_key, deck_id, room_id, secret, available_json, spread_json, created_at, updated_at FROM room_state")
	if err != nil {
		return nil, fmt.Errorf("query room_state: %w", err)
	}
	defer rows.Close()

	var states []LoadedRoomState
	for rows.Next() {
		var state LoadedRoomState
		var availableJSON, spreadJSON string

		if err := rows.Scan(
			&state.RoomKey, &state.DeckID, &state.RoomID, &state.Secret,
			&availableJSON, &spreadJSON, &state.CreatedAt, &state.UpdatedAt,
		); err != nil {
			log.Printf("persistence: scan row failed, skipping: %v", err)
			continue
		}

		// Validate deck exists
		if !registry.DeckExists(state.DeckID) {
			log.Printf("persistence: deck %q not found, skipping room %q", state.DeckID, state.RoomKey)
			continue
		}

		// Load available slots with self-healing
		slots, err := DeserializeAvailableSlots(availableJSON)
		if err != nil {
			log.Printf("persistence: invalid available_json for room %q, skipping: %v", state.RoomKey, err)
			continue
		}

		// Self-healing: remove slots with unknown card_id
		validCardIDs := registry.GetDeckCardIDs(state.DeckID)
		cardIDSet := make(map[string]bool, len(validCardIDs))
		for _, id := range validCardIDs {
			cardIDSet[id] = true
		}

		var healedSlots []AvailableSlot
		for _, slot := range slots {
			if cardIDSet[slot.CardID] {
				healedSlots = append(healedSlots, slot)
			} else {
				log.Printf("persistence: unknown card_id %q in room %q, removing slot (self-healing)", slot.CardID, state.RoomKey)
			}
		}
		state.Slots = healedSlots

		// Load spread as full snapshot
		spread, err := DeserializeSpread(spreadJSON)
		if err != nil {
			log.Printf("persistence: invalid spread_json for room %q, using empty spread: %v", state.RoomKey, err)
			state.Spread = []DrawnCard{}
		} else {
			state.Spread = spread
		}

		states = append(states, state)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rooms: %w", err)
	}

	log.Printf("persistence: loaded %d rooms", len(states))
	return states, nil
}

// CreateRoomState inserts a new room state. Fail-fast: error propagates to caller.
// Called by RoomManager.CreateRoom within the manager's critical section.
func (rp *RoomPersistence) CreateRoomState(ctx context.Context, roomKey, deckID, roomID, secret, availableSlotsJSON, spreadJSON string) error {
	if rp.db == nil {
		return fmt.Errorf("persistence not initialized")
	}

	_, err := rp.db.ExecContext(ctx,
		`INSERT INTO room_state (room_key, deck_id, room_id, secret, available_json, spread_json, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`,
		roomKey, deckID, roomID, secret, availableSlotsJSON, spreadJSON,
	)
	if err != nil {
		return fmt.Errorf("create room %q: %w", roomKey, err)
	}
	log.Printf("persistence: created room %q", roomKey)
	return nil
}

// DeleteRoomState removes a room state. Fail-fast.
// Called by RoomManager.DeleteRoom within the manager's critical section.
func (rp *RoomPersistence) DeleteRoomState(ctx context.Context, roomKey string) error {
	if rp.db == nil {
		return fmt.Errorf("persistence not initialized")
	}

	result, err := rp.db.ExecContext(ctx, "DELETE FROM room_state WHERE room_key = ?", roomKey)
	if err != nil {
		return fmt.Errorf("delete room %q: %w", roomKey, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check delete result: %w", err)
	}
	if rows == 0 {
		log.Printf("persistence: delete room %q: no rows affected (best-effort)", roomKey)
	}
	log.Printf("persistence: deleted room %q", roomKey)
	return nil
}

// SetRoomSecretState updates only the secret and updated_at. Fail-fast.
// Called by RoomManager.SetRoomSecret within the room's mu critical section.
func (rp *RoomPersistence) SetRoomSecretState(ctx context.Context, roomKey, secret string) error {
	if rp.db == nil {
		return fmt.Errorf("persistence not initialized")
	}

	_, err := rp.db.ExecContext(ctx,
		"UPDATE room_state SET secret = ?, updated_at = datetime('now') WHERE room_key = ?",
		secret, roomKey,
	)
	if err != nil {
		return fmt.Errorf("update secret for room %q: %w", roomKey, err)
	}
	log.Printf("persistence: updated secret for room %q", roomKey)
	return nil
}

// UpdateRoomState updates available_json, spread_json, and updated_at.
// Used for Shuffle, Draw, and ClearDrawnCards operations (best-effort).
// Returns error but caller is expected to treat it as best-effort (log only).
// Called within the room's mu critical section.
func (rp *RoomPersistence) UpdateRoomState(ctx context.Context, roomKey, availableSlotsJSON, spreadJSON string) error {
	if rp.db == nil {
		return fmt.Errorf("persistence not initialized")
	}

	_, err := rp.db.ExecContext(ctx,
		"UPDATE room_state SET available_json = ?, spread_json = ?, updated_at = datetime('now') WHERE room_key = ?",
		availableSlotsJSON, spreadJSON, roomKey,
	)
	if err != nil {
		// Best-effort: log the error
		log.Printf("persistence: update room %q failed (best-effort): %v", roomKey, err)
		return err
	}
	return nil
}

// --- Stub methods for RoomManager integration points ---
// These are placeholder comments showing where DB writes will happen within room.mu.
// Task 6 will wire these up fully.
//
// Integration plan:
//
// 1. RoomManager gains a Persistence field:
//    type RoomManager struct {
//        rooms map[string]*Room
//        decks map[string]*Deck
//        mu    sync.RWMutex
//        persistence *RoomPersistence  // <-- new field
//    }
//
// 2. CreateRoom:
//    - In-Memory Room anlegen (wie bisher)
//    - room.mu.Lock/Unlock
//    - rp.CreateRoomState(ctx, roomKey, deckID, roomID, secret, availableSlotsJSON, spreadJSON)
//    - Bei DB-Fehler: Room aus map entfernen (Undo)
//
// 3. DeleteRoom:
//    - rp.DeleteRoomState(ctx, roomKey)
//    - Bei DB-Fehler: Room wieder in map einfuegen (Undo)
//    - delete(m.rooms, name)
//
// 4. SetRoomSecret:
//    - room.mu.Lock()
//    - oldSecret := room.Secret
//    - room.Secret = secret
//    - rp.SetRoomSecretState(ctx, roomKey, secret)
//    - Bei DB-Fehler: room.Secret = oldSecret (Rollback)
//    - room.mu.Unlock()
//
// 5. DrawCard:
//    - room.mu.Lock()
//    - ... existing draw logic ...
//    - rp.UpdateRoomState(ctx, roomKey, serializeSlots(), serializeSpread())
//    - Fehler wird geloggt (best-effort)
//    - room.mu.Unlock()
//
// 6. ShuffleRoom:
//    - room.mu.Lock()
//    - ... existing shuffle logic ...
//    - rp.UpdateRoomState(ctx, roomKey, serializeSlots(), serializeSpread())
//    - Fehler wird geloggt (best-effort)
//    - room.mu.Unlock()
//
// 7. ClearDrawnCards:
//    - room.mu.Lock()
//    - ... existing clear logic ...
//    - rp.UpdateRoomState(ctx, roomKey, serializeSlots(), serializeSpread())
//    - Fehler wird geloggt (best-effort)
//    - room.mu.Unlock()
