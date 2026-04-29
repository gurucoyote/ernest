package cmd

import (
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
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

func TestShuffleCards(t *testing.T) {
	original := []Card{
		{Number: "01", Name: "Eins"},
		{Number: "02", Name: "Zwei"},
		{Number: "03", Name: "Drei"},
		{Number: "04", Name: "Vier"},
		{Number: "05", Name: "Fuenf"},
	}

	shuffled := shuffleCards(original)

	if len(shuffled) != len(original) {
		t.Fatalf("shuffleCards returned %d cards, want %d", len(shuffled), len(original))
	}

	seen := make(map[string]bool)
	for _, c := range shuffled {
		seen[c.Number] = true
	}
	for _, c := range original {
		if !seen[c.Number] {
			t.Errorf("shuffleCards missing card %s", c.Number)
		}
	}
}

func TestRoomManagerDrawCard(t *testing.T) {
	rm := NewRoomManager()
	cards := []Card{
		{Number: "01", Name: "Eins"},
		{Number: "02", Name: "Zwei"},
	}
	rm.RegisterDeck("bazaarat", cards, DeckConfig{})
	rm.CreateRoom("default", "bazaarat")

	card, err := rm.DrawCard("bazaarat/default", "testuser", "testquestion")
	if err != nil {
		t.Fatalf("DrawCard failed: %v", err)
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
	card2, err := rm.DrawCard("bazaarat/default", "", "")
	if err != nil {
		t.Fatalf("DrawCard second draw failed: %v", err)
	}
	if card2.SequenceIndex != 2 {
		t.Errorf("SequenceIndex = %d, want 2", card2.SequenceIndex)
	}

	// Third draw should reshuffle
	card3, err := rm.DrawCard("bazaarat/default", "", "")
	if err != nil {
		t.Fatalf("DrawCard third draw failed: %v", err)
	}
	if card3.SequenceIndex != 3 {
		t.Errorf("SequenceIndex = %d, want 3", card3.SequenceIndex)
	}
}

func TestCLIInitManager(t *testing.T) {
	// Create a temporary xlsx file with one card
	f := excelize.NewFile()
	_ = f.SetCellValue("Sheet1", "A1", "Nummer")
	_ = f.SetCellValue("Sheet1", "B1", "Tier")
	_ = f.SetCellValue("Sheet1", "C1", "Ohtek-Name")
	_ = f.SetCellValue("Sheet1", "A2", "01")
	_ = f.SetCellValue("Sheet1", "B2", "TestCard")
	_ = f.SetCellValue("Sheet1", "C2", "TestDesc")

	tmpFile, err := os.CreateTemp("", "test-*.xlsx")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()

	if err := f.SaveAs(tmpPath); err != nil {
		os.Remove(tmpPath)
		t.Fatalf("failed to save xlsx: %v", err)
	}
	defer os.Remove(tmpPath)

	// Save original globals and restore after test
	origManager := manager
	origXlsxFile := xlsxFile
	defer func() {
		manager = origManager
		xlsxFile = origXlsxFile
	}()

	xlsxFile = tmpPath

	t.Run("drawCardCmd initializes manager", func(t *testing.T) {
		manager = nil
		drawCardCmd.Run(drawCardCmd, []string{"test question"})
		if manager == nil {
			t.Fatal("drawCardCmd.Run did not initialize manager")
		}
	})

	t.Run("listDrawnCards initializes manager", func(t *testing.T) {
		manager = nil
		listDrawnCards()
		if manager == nil {
			t.Fatal("listDrawnCards did not initialize manager")
		}
	})
}
