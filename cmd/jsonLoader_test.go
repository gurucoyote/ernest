package cmd

import (
	"os"
	"testing"
)

func TestJSONDeckLoader(t *testing.T) {
	loader := JSONDeckLoader{}
	// Try both relative paths since tests may run from different directories
	source := "../tarot_major_arcana.json"
	if _, err := os.Stat(source); err != nil {
		source = "tarot_major_arcana.json"
	}
	if _, err := os.Stat(source); err != nil {
		t.Skip("tarot_major_arcana.json not found")
	}
	cards, config, err := loader.Load(source)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if len(cards) != 22 {
		t.Errorf("expected 22 tarot cards, got %d", len(cards))
	}

	if config.ID != "tarot" {
		t.Errorf("config.ID = %q, want tarot", config.ID)
	}
	if config.Name != "Tarot Major Arcana" {
		t.Errorf("config.Name = %q, want Tarot Major Arcana", config.Name)
	}
	if !config.HasOrientations {
		t.Error("config.HasOrientations should be true")
	}

	// Check first card
	if cards[0].Name != "The Fool" {
		t.Errorf("first card name = %q, want The Fool", cards[0].Name)
	}
	if cards[0].Number != "00" {
		t.Errorf("first card number = %q, want 00", cards[0].Number)
	}
	if cards[0].Image != "/cards/tarot/00.jpg" {
		t.Errorf("first card image = %q, want /cards/tarot/00.jpg", cards[0].Image)
	}
	if cards[0].Group != "Major Arcana" {
		t.Errorf("first card group = %q, want Major Arcana", cards[0].Group)
	}

	// Check upright/reversed in meta
	if upright, ok := cards[0].Meta["upright"]; !ok || upright == "" {
		t.Error("first card should have upright text in meta")
	}
	if reversed, ok := cards[0].Meta["reversed"]; !ok || reversed == "" {
		t.Error("first card should have reversed text in meta")
	}

	// Check last card
	if cards[21].Name != "The World" {
		t.Errorf("last card name = %q, want The World", cards[21].Name)
	}
	if cards[21].Number != "21" {
		t.Errorf("last card number = %q, want 21", cards[21].Number)
	}
}
