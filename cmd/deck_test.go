package cmd

import (
	"encoding/json"
	"testing"
)

func TestNewRoomManager(t *testing.T) {
	rm := NewRoomManager()
	if rm == nil {
		t.Fatal("NewRoomManager returned nil")
	}
	if rm.rooms == nil {
		t.Error("rooms map is nil")
	}
	if rm.decks == nil {
		t.Error("decks map is nil")
	}
}

func TestRegisterDeck(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Test Card", Number: "01"},
	}
	config := DeckConfig{Name: "Test"}
	rm.RegisterDeck("test", cards, config)

	if _, ok := rm.decks["test"]; !ok {
		t.Error("deck not registered")
	}
}

func TestCreateRoom(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Test Card", Number: "01"},
	}
	rm.RegisterDeck("test", cards, DeckConfig{})

	err := rm.CreateRoom("myroom", "test")
	if err != nil {
		t.Fatalf("CreateRoom failed: %v", err)
	}

	room := rm.GetRoom("test/myroom")
	if room == nil {
		t.Fatal("room not found after creation")
	}
	if len(room.availableSlots) != 1 {
		t.Errorf("expected 1 available slot, got %d", len(room.availableSlots))
	}
}

func TestCreateRoomMissingDeck(t *testing.T) {
	rm := NewRoomManager()
	err := rm.CreateRoom("myroom", "missing")
	if err == nil {
		t.Error("expected error for missing deck")
	}
}

func TestRoomManagerIsolation(t *testing.T) {
	rm1 := NewRoomManager()
	rm2 := NewRoomManager()

	cards := []Card{
		{ID: "1", Name: "Card 1", Number: "01"},
		{ID: "2", Name: "Card 2", Number: "02"},
	}

	rm1.RegisterDeck("d", cards, DeckConfig{})
	rm2.RegisterDeck("d", cards, DeckConfig{})

	rm1.CreateRoom("r", "d")
	rm2.CreateRoom("r", "d")

	_, err := rm1.DrawCard("d/r", "user1", "q1")
	if err != nil {
		t.Fatalf("DrawCard in manager A failed: %v", err)
	}

	if len(rm1.ListDrawnCards("d/r")) != 1 {
		t.Errorf("manager A spread = %d, want 1", len(rm1.ListDrawnCards("d/r")))
	}
	if len(rm2.ListDrawnCards("d/r")) != 0 {
		t.Errorf("manager B spread = %d, want 0", len(rm2.ListDrawnCards("d/r")))
	}
}

func TestRoomManagerDrawSequence(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Card 1", Number: "01"},
		{ID: "2", Name: "Card 2", Number: "02"},
	}
	rm.RegisterDeck("d", cards, DeckConfig{})
	rm.CreateRoom("r", "d")

	card1, err := rm.DrawCard("d/r", "u", "")
	if err != nil {
		t.Fatalf("first draw failed: %v", err)
	}
	if card1.SequenceIndex != 1 {
		t.Errorf("sequence1 = %d, want 1", card1.SequenceIndex)
	}

	card2, err := rm.DrawCard("d/r", "u", "")
	if err != nil {
		t.Fatalf("second draw failed: %v", err)
	}
	if card2.SequenceIndex != 2 {
		t.Errorf("sequence2 = %d, want 2", card2.SequenceIndex)
	}
}

func TestRoomManagerReshuffle(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Card 1", Number: "01"},
	}
	rm.RegisterDeck("d", cards, DeckConfig{})
	rm.CreateRoom("r", "d")

	// Draw the only card
	_, err := rm.DrawCard("d/r", "u", "")
	if err != nil {
		t.Fatalf("first draw failed: %v", err)
	}

	// Draw again should reshuffle
	_, err = rm.DrawCard("d/r", "u", "")
	if err != nil {
		t.Fatalf("second draw (reshuffle) failed: %v", err)
	}

	if len(rm.ListDrawnCards("d/r")) != 2 {
		t.Errorf("drawn count = %d, want 2", len(rm.ListDrawnCards("d/r")))
	}
}

func TestRoomManagerShuffleRoom(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Card 1", Number: "01"},
		{ID: "2", Name: "Card 2", Number: "02"},
	}
	rm.RegisterDeck("d", cards, DeckConfig{})
	rm.CreateRoom("r", "d")

	_, _ = rm.DrawCard("d/r", "u", "")
	if len(rm.ListDrawnCards("d/r")) != 1 {
		t.Fatalf("expected 1 drawn card")
	}

	rm.ShuffleRoom("d/r")

	if len(rm.ListDrawnCards("d/r")) != 0 {
		t.Errorf("spread not cleared, len=%d", len(rm.ListDrawnCards("d/r")))
	}
}

func TestRoomManagerOrientation(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Card 1", Number: "01", Meta: map[string]interface{}{"is_dragon": false}},
	}
	rm.RegisterDeck("d", cards, DeckConfig{})
	rm.CreateRoom("r", "d")

	// Just verify orientation field is set
	card, err := rm.DrawCard("d/r", "u", "")
	if err != nil {
		t.Fatalf("draw failed: %v", err)
	}
	if card.Orientation != "upright" && card.Orientation != "reversed" {
		t.Errorf("orientation = %q, want upright or reversed", card.Orientation)
	}
}

func TestRoomManagerDragonAlwaysUpright(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Dragon", Number: "d", Meta: map[string]interface{}{"is_dragon": true}},
	}
	rm.RegisterDeck("d", cards, DeckConfig{})
	rm.CreateRoom("r", "d")

	// Draw many times, dragon should always be upright
	for i := 0; i < 20; i++ {
		card, err := rm.DrawCard("d/r", "u", "")
		if err != nil {
			t.Fatalf("draw failed: %v", err)
		}
		if card.Orientation != "upright" {
			t.Fatalf("dragon orientation = %q on draw %d, want upright", card.Orientation, i+1)
		}
	}
}

// TestAvailableSlotOrientationAtShuffle verifies that orientation is determined
// at shuffle/create time and stored in the slot, not at draw time.
func TestAvailableSlotOrientationAtShuffle(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Normal1", Number: "01", Meta: map[string]interface{}{"is_dragon": false}},
		{ID: "2", Name: "Normal2", Number: "02", Meta: map[string]interface{}{"is_dragon": false}},
		{ID: "3", Name: "Dragon", Number: "d", Meta: map[string]interface{}{"is_dragon": true}},
	}
	rm.RegisterDeck("d", cards, DeckConfig{})
	rm.CreateRoom("r", "d")

	room := rm.GetRoom("d/r")
	if room == nil {
		t.Fatal("room not found")
	}
	if len(room.availableSlots) != 3 {
		t.Fatalf("expected 3 slots, got %d", len(room.availableSlots))
	}

	// All slots must have orientations already set
	for i, slot := range room.availableSlots {
		if slot.Orientation != "upright" && slot.Orientation != "reversed" {
			t.Errorf("slot %d has invalid orientation %q", i, slot.Orientation)
		}
	}

	// Dragon card must have upright orientation regardless of shuffle position
	dragonSlot := -1
	for i, slot := range room.availableSlots {
		if slot.CardID == "3" {
			dragonSlot = i
			break
		}
	}
	if dragonSlot < 0 {
		t.Fatal("dragon card slot not found")
	}
	if room.availableSlots[dragonSlot].Orientation != "upright" {
		t.Errorf("dragon slot orientation = %q, want upright", room.availableSlots[dragonSlot].Orientation)
	}

	// Verify the same behavior survives a shuffle
	rm.ShuffleRoom("d/r")
	room = rm.GetRoom("d/r")
	for i, slot := range room.availableSlots {
		if slot.Orientation != "upright" && slot.Orientation != "reversed" {
			t.Errorf("after shuffle, slot %d has invalid orientation %q", i, slot.Orientation)
		}
		if slot.CardID == "3" && slot.Orientation != "upright" {
			t.Errorf("after shuffle, dragon slot orientation = %q, want upright", slot.Orientation)
		}
	}
}

func TestRoomManagerAllCards(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "1", Name: "Card 1", Number: "01"},
		{ID: "2", Name: "Card 2", Number: "02"},
	}
	rm.RegisterDeck("bazaarat", cards, DeckConfig{})
	rm.CreateRoom("r", "bazaarat")

	all := rm.AllCards("bazaarat/r")
	if len(all) != 2 {
		t.Errorf("AllCards returned %d cards, want 2", len(all))
	}
}

func TestSSEEventMarshal(t *testing.T) {
	card := DrawnCard{
		Card:          Card{ID: "1", Name: "Test", Number: "01"},
		Orientation:   "upright",
		UserName:      "user",
		Question:      "q",
		SequenceIndex: 1,
	}
	event := SSEEvent{Type: "draw", Payload: card}
	data, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if decoded["type"] != "draw" {
		t.Errorf("type = %v, want draw", decoded["type"])
	}
	payload, ok := decoded["payload"].(map[string]interface{})
	if !ok {
		t.Fatal("payload not an object")
	}
	if payload["name"] != "Test" {
		t.Errorf("payload.name = %v, want Test", payload["name"])
	}
}
