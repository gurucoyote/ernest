package cmd

import (
	"testing"
)

func TestIsNumeric(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"0", true},
		{"42", true},
		{"88", true},
		{"", false},
		{"abc", false},
		{"8:", false},
		{"8: Horns", false},
		{"  ", false},
	}

	for _, tt := range tests {
		got := isNumeric(tt.input)
		if got != tt.expected {
			t.Errorf("isNumeric(%q) = %v, want %v", tt.input, got, tt.expected)
		}
	}
}

func TestShuffleDeck(t *testing.T) {
	// Setup a mock deck
	original := []BazaaratCard{
		{Nr: "01", Tier: "Eins"},
		{Nr: "02", Tier: "Zwei"},
		{Nr: "03", Tier: "Drei"},
		{Nr: "04", Tier: "Vier"},
		{Nr: "05", Tier: "Fuenf"},
	}
	deck = original

	shuffled := shuffleDeck()

	if len(shuffled) != len(original) {
		t.Fatalf("shuffleDeck returned %d cards, want %d", len(shuffled), len(original))
	}

	// Verify all original cards are present
	seen := make(map[string]bool)
	for _, c := range shuffled {
		seen[c.Nr] = true
	}
	for _, c := range original {
		if !seen[c.Nr] {
			t.Errorf("shuffleDeck missing card %s", c.Nr)
		}
	}
}

func TestDrawRandomCard(t *testing.T) {
	// Setup
	deck = []BazaaratCard{
		{Nr: "01", Tier: "Eins", IsDragon: false},
		{Nr: "02", Tier: "Zwei", IsDragon: false},
	}
	available = shuffleDeck()
	spread = nil

	card, err := drawRandomCard("testuser", "testquestion")
	if err != nil {
		t.Fatalf("drawRandomCard failed: %v", err)
	}

	if card.UserName != "testuser" {
		t.Errorf("UserName = %q, want %q", card.UserName, "testuser")
	}
	if card.Question != "testquestion" {
		t.Errorf("Question = %q, want %q", card.Question, "testquestion")
	}
	if card.SequenceIndex != 1 {
		t.Errorf("SequenceIndex = %d, want 1", card.SequenceIndex)
	}

	// Draw another card
	card2, err := drawRandomCard("", "")
	if err != nil {
		t.Fatalf("drawRandomCard second draw failed: %v", err)
	}
	if card2.SequenceIndex != 2 {
		t.Errorf("SequenceIndex = %d, want 2", card2.SequenceIndex)
	}

	// Third draw should reshuffle
	card3, err := drawRandomCard("", "")
	if err != nil {
		t.Fatalf("drawRandomCard third draw failed: %v", err)
	}
	if card3.SequenceIndex != 3 {
		t.Errorf("SequenceIndex = %d, want 3", card3.SequenceIndex)
	}
}
