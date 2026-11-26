package cmd

import "testing"

func TestDrawCard_WithReplacementKeepsPileFull(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "a", Name: "A", Number: "1"},
		{ID: "b", Name: "B", Number: "2"},
		{ID: "c", Name: "C", Number: "3"},
	}
	rm.RegisterDeck("d", cards, DeckConfig{ID: "d", DrawWithReplacement: true})
	if err := rm.CreateRoom("r", "d"); err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	for i := 0; i < 10; i++ {
		if _, err := rm.DrawCard("d/r", "u", ""); err != nil {
			t.Fatalf("draw %d: %v", i, err)
		}
		room := rm.GetRoom("d/r")
		room.mu.Lock()
		n := len(room.availableSlots)
		room.mu.Unlock()
		if n != len(cards) {
			t.Fatalf("after draw %d: pile has %d cards, want %d", i, n, len(cards))
		}
	}

	room := rm.GetRoom("d/r")
	if got := len(room.spread); got != 10 {
		t.Errorf("spread has %d cards, want 10", got)
	}
}

func TestDrawCard_WithoutReplacementConsumesPile(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{ID: "a", Name: "A", Number: "1"},
		{ID: "b", Name: "B", Number: "2"},
	}
	rm.RegisterDeck("d", cards, DeckConfig{ID: "d"})
	if err := rm.CreateRoom("r", "d"); err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	if _, err := rm.DrawCard("d/r", "u", ""); err != nil {
		t.Fatalf("draw: %v", err)
	}
	room := rm.GetRoom("d/r")
	room.mu.Lock()
	n := len(room.availableSlots)
	room.mu.Unlock()
	if n != 1 {
		t.Errorf("pile has %d cards, want 1", n)
	}
}
