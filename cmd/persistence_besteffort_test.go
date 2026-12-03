package cmd

import (
	"bytes"
	"context"
	"log"
	"path/filepath"
	"strings"
	"testing"
)

// captureLog redirects the standard logger into a buffer for the duration of
// one test and returns the buffer.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

// managerWithBrokenPersistence builds a room, attaches a database and closes
// it, so every later write fails while the in-memory room keeps working.
func managerWithBrokenPersistence(t *testing.T) *RoomManager {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "rooms.sqlite")
	rp := NewRoomPersistence()
	if err := rp.Init(context.Background(), dbPath); err != nil {
		t.Fatalf("init persistence: %v", err)
	}
	m := NewRoomManager()
	m.RegisterDeck("bazaarat", []Card{
		{ID: "01", Number: "01", Name: "Eins"},
		{ID: "02", Number: "02", Name: "Zwei"},
	}, DeckConfig{Name: "Bazaarat"})
	m.SetPersistence(rp)
	if err := m.CreateRoom("default", "bazaarat"); err != nil {
		t.Fatalf("create room: %v", err)
	}
	if err := rp.Close(); err != nil {
		t.Fatalf("close persistence: %v", err)
	}
	return m
}

// TestDrawSurvivesABrokenPersistence pins the best-effort contract: a failed
// write must not cost the player the draw, and it must be logged so an operator
// can see the database drifting away from the room.
func TestDrawSurvivesABrokenPersistence(t *testing.T) {
	m := managerWithBrokenPersistence(t)
	buf := captureLog(t)

	card, err := m.DrawCard("bazaarat/default", "spieler", "frage")
	if err != nil {
		t.Fatalf("draw failed on a persist error: %v", err)
	}
	if card.Card.ID == "" {
		t.Error("draw returned an empty card")
	}
	if got := len(m.ListDrawnCards("bazaarat/default")); got != 1 {
		t.Errorf("drawn cards in memory = %d, want 1", got)
	}
	if !strings.Contains(buf.String(), "update after draw failed (best-effort)") {
		t.Errorf("log does not name the failed draw write: %q", buf.String())
	}
}

// TestShuffleSurvivesABrokenPersistence is the same claim for the shuffle.
func TestShuffleSurvivesABrokenPersistence(t *testing.T) {
	m := managerWithBrokenPersistence(t)
	if _, err := m.DrawCard("bazaarat/default", "spieler", ""); err != nil {
		t.Fatalf("draw: %v", err)
	}
	buf := captureLog(t)

	m.ShuffleRoom("bazaarat/default")

	if got := len(m.ListDrawnCards("bazaarat/default")); got != 0 {
		t.Errorf("drawn cards after shuffle = %d, want 0", got)
	}
	if !strings.Contains(buf.String(), "update after shuffle failed (best-effort)") {
		t.Errorf("log does not name the failed shuffle write: %q", buf.String())
	}
}

// TestClearDrawnSurvivesABrokenPersistence is the same claim for the clear.
func TestClearDrawnSurvivesABrokenPersistence(t *testing.T) {
	m := managerWithBrokenPersistence(t)
	if _, err := m.DrawCard("bazaarat/default", "spieler", ""); err != nil {
		t.Fatalf("draw: %v", err)
	}
	buf := captureLog(t)

	if err := m.ClearDrawnCards("bazaarat/default"); err != nil {
		t.Fatalf("clear failed on a persist error: %v", err)
	}
	if got := len(m.ListDrawnCards("bazaarat/default")); got != 0 {
		t.Errorf("drawn cards after clear = %d, want 0", got)
	}
	if !strings.Contains(buf.String(), "update after clear failed (best-effort)") {
		t.Errorf("log does not name the failed clear write: %q", buf.String())
	}
}

// TestDeleteUnknownRoomStateIsReported pins the one observable effect of the
// rows-affected check: an operator must see that the database and the room
// disagree instead of a silent success.
func TestDeleteUnknownRoomStateIsReported(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rooms.sqlite")
	rp := NewRoomPersistence()
	if err := rp.Init(context.Background(), dbPath); err != nil {
		t.Fatalf("init persistence: %v", err)
	}
	t.Cleanup(func() { _ = rp.Close() })

	buf := captureLog(t)
	if err := rp.DeleteRoomState(context.Background(), "bazaarat/does-not-exist"); err != nil {
		t.Fatalf("delete of an unknown room returned an error: %v", err)
	}
	if !strings.Contains(buf.String(), "no rows affected") {
		t.Errorf("delete of an unknown room was not reported: %q", buf.String())
	}

	// A real row must not claim to have matched nothing.
	if err := rp.CreateRoomState(context.Background(), "bazaarat/default", "bazaarat", "default", "", "[]", "[]"); err != nil {
		t.Fatalf("create room state: %v", err)
	}
	buf.Reset()
	if err := rp.DeleteRoomState(context.Background(), "bazaarat/default"); err != nil {
		t.Fatalf("delete of a known room: %v", err)
	}
	if strings.Contains(buf.String(), "no rows affected") {
		t.Errorf("delete of a known room claimed no rows: %q", buf.String())
	}
}
