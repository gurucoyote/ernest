package cmd

import (
	"context"
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Helper: create a minimal xlsx that BazaaratXLSXLoader can parse.
// The card IDs will be the zero-padded numbers from the Number field.
func newTestXLSXHelper(t *testing.T, rows []testXLSXRow) string {
	t.Helper()
	f := excelize.NewFile()
	// Headers
	f.SetCellValue("Sheet1", "A1", "Nummer")
	f.SetCellValue("Sheet1", "B1", "Tier")
	f.SetCellValue("Sheet1", "C1", "Ohtek-Name")

	for i, r := range rows {
		rowN := i + 2
		rn := itoa(rowN)
		f.SetCellValue("Sheet1", "A"+rn, r.Number)
		f.SetCellValue("Sheet1", "B"+rn, r.Name)
	}

	tmpFile, err := os.CreateTemp("", "test-*.xlsx")
	if err != nil {
		t.Fatalf("create temp xlsx: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()

	if err := f.SaveAs(tmpPath); err != nil {
		os.Remove(tmpPath)
		t.Fatalf("save xlsx: %v", err)
	}
	return tmpPath
}

type testXLSXRow struct {
	Number string
	Name   string
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// TestStartupLoadAllRooms verifies that initManager with a prepared temp DB
// loads room_state and makes the room available via manager.GetRoom.
func TestStartupLoadAllRooms(t *testing.T) {
	// Prepare a temp SQLite DB with a persisted room state
	dbPath := t.TempDir() + "/startup_test.sqlite"

	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init test persistence failed: %v", err)
	}
	defer rp.Close()

	// Create a room with known slots and spread
	// Card IDs "01","02","03" match what BazaaratXLSXLoader produces
	slotsJSON := `[{"card_id":"01","orientation":"upright"},{"card_id":"02","orientation":"reversed"},{"card_id":"03","orientation":"upright"}]`
	spreadJSON := `[{"id":"01a","name":"Eins","number":"01","image":"","group":"","keywords":null,"meta":null,"orientation":"upright","user_name":"alice","question":"why","sequence_index":1}]`
	if err := rp.CreateRoomState(ctx, "bazaarat/savedroom", "bazaarat", "savedroom", "s3cret123", slotsJSON, spreadJSON); err != nil {
		t.Fatalf("CreateRoomState failed: %v", err)
	}

	f := newTestXLSXHelper(t, []testXLSXRow{
		{Number: "01", Name: "CardOne"},
		{Number: "02", Name: "CardTwo"},
		{Number: "03", Name: "CardThree"},
	})
	defer os.Remove(f)

	// Save & restore globals
	origManager := manager
	origPersistence := persistence
	origXlsxFile := xlsxFile
	origDBPath := os.Getenv("ERNEST_DB_PATH")
	defer func() {
		manager = origManager
		persistence = origPersistence
		xlsxFile = origXlsxFile
		os.Setenv("ERNEST_DB_PATH", origDBPath)
	}()

	xlsxFile = f
	os.Setenv("ERNEST_DB_PATH", dbPath)
	manager = nil
	persistence = nil

	if err := initManager(); err != nil {
		t.Fatalf("initManager failed: %v", err)
	}

	savedRoom := manager.GetRoom("bazaarat/savedroom")
	if savedRoom == nil {
		t.Fatal("expected saved room bazaarat/savedroom to exist after initManager")
	}

	if savedRoom.Secret != "s3cret123" {
		t.Errorf("Secret = %q, want s3cret123", savedRoom.Secret)
	}
	if len(savedRoom.availableSlots) != 3 {
		t.Errorf("availableSlots count = %d, want 3", len(savedRoom.availableSlots))
	}
	if savedRoom.availableSlots[0].CardID != "01" {
		t.Errorf("first slot CardID = %q, want 01", savedRoom.availableSlots[0].CardID)
	}
	if savedRoom.availableSlots[0].Orientation != "upright" {
		t.Errorf("first slot Orientation = %q, want upright", savedRoom.availableSlots[0].Orientation)
	}
	if savedRoom.availableSlots[1].CardID != "02" {
		t.Errorf("second slot CardID = %q, want 02", savedRoom.availableSlots[1].CardID)
	}
	if savedRoom.availableSlots[1].Orientation != "reversed" {
		t.Errorf("second slot Orientation = %q, want reversed", savedRoom.availableSlots[1].Orientation)
	}

	if len(savedRoom.spread) != 1 {
		t.Errorf("spread count = %d, want 1", len(savedRoom.spread))
	}
	if savedRoom.spread[0].UserName != "alice" {
		t.Errorf("spread[0].UserName = %q, want alice", savedRoom.spread[0].UserName)
	}
	if savedRoom.spread[0].SequenceIndex != 1 {
		t.Errorf("spread[0].SequenceIndex = %d, want 1", savedRoom.spread[0].SequenceIndex)
	}

	defaultRoom := manager.GetRoom("bazaarat/default")
	if defaultRoom == nil {
		t.Error("expected default room to exist")
	}
}

// TestStartupLoadDeterministicDraw verifies that after loading from DB,
// the next draw uses the stored slots deterministically (no RNG shuffle).
func TestStartupLoadDeterministicDraw(t *testing.T) {
	dbPath := t.TempDir() + "/deterministic_test.sqlite"

	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer rp.Close()

	// Use numeric card IDs that match BazaaratXLSXLoader output.
	slotsJSON := `[{"card_id":"07","orientation":"upright"},{"card_id":"08","orientation":"reversed"},{"card_id":"09","orientation":"upright"}]`
	spreadJSON := `[]`
	if err := rp.CreateRoomState(ctx, "bazaarat/drawtest", "bazaarat", "drawtest", "", slotsJSON, spreadJSON); err != nil {
		t.Fatalf("CreateRoomState failed: %v", err)
	}

	f := newTestXLSXHelper(t, []testXLSXRow{
		{Number: "07", Name: "Seven"},
		{Number: "08", Name: "Eight"},
		{Number: "09", Name: "Nine"},
	})
	defer os.Remove(f)

	origManager := manager
	origPersistence := persistence
	origXlsxFile := xlsxFile
	origDBPath := os.Getenv("ERNEST_DB_PATH")
	defer func() {
		manager = origManager
		persistence = origPersistence
		xlsxFile = origXlsxFile
		os.Setenv("ERNEST_DB_PATH", origDBPath)
	}()

	xlsxFile = f
	os.Setenv("ERNEST_DB_PATH", dbPath)
	manager = nil
	persistence = nil

	if err := initManager(); err != nil {
		t.Fatalf("initManager failed: %v", err)
	}

	room := manager.GetRoom("bazaarat/drawtest")
	if room == nil {
		t.Fatal("room not found after initManager")
	}

	// First draw picks slot[0] = 07, upright (deterministic from DB order)
	drawn1, err := manager.DrawCard("bazaarat/drawtest", "tester", "q1")
	if err != nil {
		t.Fatalf("first draw failed: %v", err)
	}
	if drawn1.ID != "07" {
		t.Errorf("first draw card ID = %q, want 07", drawn1.ID)
	}
	if drawn1.Orientation != "upright" {
		t.Errorf("first draw orientation = %q, want upright", drawn1.Orientation)
	}

	// Second draw picks slot[0] = 08, reversed (was slot[1], now shifted)
	drawn2, err := manager.DrawCard("bazaarat/drawtest", "tester", "q2")
	if err != nil {
		t.Fatalf("second draw failed: %v", err)
	}
	if drawn2.ID != "08" {
		t.Errorf("second draw card ID = %q, want 08", drawn2.ID)
	}
	if drawn2.Orientation != "reversed" {
		t.Errorf("second draw orientation = %q, want reversed", drawn2.Orientation)
	}

	// Remaining slots = 1 (card 09)
	room = manager.GetRoom("bazaarat/drawtest")
	room.mu.Lock()
	remaining := len(room.availableSlots)
	room.mu.Unlock()
	if remaining != 1 {
		t.Errorf("remaining slots = %d, want 1", remaining)
	}
}

// TestStartupLoadEmptyDB verifies that when no rooms exist in DB,
// initManager creates the default room normally.
func TestStartupLoadEmptyDB(t *testing.T) {
	dbPath := t.TempDir() + "/empty_test.sqlite"

	f := newTestXLSXHelper(t, []testXLSXRow{
		{Number: "01", Name: "Card"},
	})
	defer os.Remove(f)

	origManager := manager
	origPersistence := persistence
	origXlsxFile := xlsxFile
	origDBPath := os.Getenv("ERNEST_DB_PATH")
	defer func() {
		manager = origManager
		persistence = origPersistence
		xlsxFile = origXlsxFile
		os.Setenv("ERNEST_DB_PATH", origDBPath)
	}()

	xlsxFile = f
	os.Setenv("ERNEST_DB_PATH", dbPath)
	manager = nil
	persistence = nil

	if err := initManager(); err != nil {
		t.Fatalf("initManager failed: %v", err)
	}

	defaultRoom := manager.GetRoom("bazaarat/default")
	if defaultRoom == nil {
		t.Fatal("expected default room to exist when DB is empty")
	}
}

// TestManagerLoadRooms_Direct tests RoomManager.LoadRooms directly.
func TestManagerLoadRooms_Direct(t *testing.T) {
	t.Parallel()

	rm := NewRoomManager()
	cards := []Card{
		{ID: "01", Name: "Card One", Number: "01"},
		{ID: "02", Name: "Card Two", Number: "02"},
	}
	rm.RegisterDeck("testdeck", cards, DeckConfig{ID: "testdeck"})

	states := []LoadedRoomState{
		{
			RoomKey:   "testdeck/loaded",
			DeckID:    "testdeck",
			RoomID:    "loaded",
			Secret:    "secret1",
			Slots:     []AvailableSlot{{CardID: "01", Orientation: "reversed"}, {CardID: "02", Orientation: "upright"}},
			Spread:    []DrawnCard{{Card: Card{ID: "prev", Name: "Previous"}, Orientation: "upright", UserName: "bob", Question: "?", SequenceIndex: 1}},
			CreatedAt: "2026-01-01",
			UpdatedAt: "2026-01-01",
		},
	}

	if err := rm.LoadRooms(context.Background(), states); err != nil {
		t.Fatalf("LoadRooms failed: %v", err)
	}

	room := rm.GetRoom("testdeck/loaded")
	if room == nil {
		t.Fatal("room not found after LoadRooms")
	}
	if room.Secret != "secret1" {
		t.Errorf("Secret = %q, want secret1", room.Secret)
	}
	if len(room.availableSlots) != 2 {
		t.Errorf("availableSlots = %d, want 2", len(room.availableSlots))
	}
	if room.availableSlots[0].CardID != "01" || room.availableSlots[0].Orientation != "reversed" {
		t.Errorf("first slot = %+v, want 01/reversed", room.availableSlots[0])
	}
	if len(room.spread) != 1 || room.spread[0].UserName != "bob" {
		t.Errorf("spread = %+v, want bob", room.spread)
	}
}
