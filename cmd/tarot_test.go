package cmd

import (
	"strings"
	"testing"
)

// TestTarotDeckIsUsable pins the default deck: it ships with the repo, so a
// clone without the private Bazaarat file still has content. 78 cards, both
// sides, two distinct keywords each.
func TestTarotDeckIsUsable(t *testing.T) {
	cards, config, err := loadDeck("../" + tarotDeckFile)
	if err != nil {
		t.Fatalf("tarot deck: %v", err)
	}
	if config.ID != "tarot" {
		t.Errorf("deck id = %q, want tarot", config.ID)
	}
	if !config.HasOrientations {
		t.Error("tarot deck has no orientations")
	}
	if len(cards) != 78 {
		t.Fatalf("got %d cards, want 78", len(cards))
	}

	groups := map[string]int{}
	ids := map[string]bool{}
	for _, c := range cards {
		if c.ID == "" || c.Name == "" {
			t.Errorf("card %q has no id or no name", c.Name)
		}
		if ids[c.ID] {
			t.Errorf("duplicate card id %q", c.ID)
		}
		ids[c.ID] = true
		groups[c.Group]++
		if len(c.Keywords) != 2 || c.Keywords[0] == "" || c.Keywords[1] == "" {
			t.Errorf("card %q needs an upright and a reversed keyword, got %v", c.Name, c.Keywords)
		}
		if c.Keywords[0] == c.Keywords[1] {
			t.Errorf("card %q has the same text on both sides", c.Name)
		}
		// The API, the CLI and the web page read the sides from meta; a deck
		// that only fills keywords would draw blank meanings.
		for _, side := range []string{"upright", "reversed"} {
			if s, _ := c.Meta[side].(string); s == "" {
				t.Errorf("card %q has no meta.%s text", c.Name, side)
			}
		}
	}

	want := map[string]int{"Große Arkana": 22, "Stäbe": 14, "Kelche": 14, "Schwerter": 14, "Münzen": 14}
	for group, n := range want {
		if groups[group] != n {
			t.Errorf("group %q has %d cards, want %d", group, groups[group], n)
		}
	}
}

// TestTarotDeckFirstCard checks the file itself, not only the count: a deck of
// 78 placeholders would pass the test above.
func TestTarotDeckFirstCard(t *testing.T) {
	cards, _, err := loadDeck("../" + tarotDeckFile)
	if err != nil {
		t.Fatalf("tarot deck: %v", err)
	}
	if cards[0].Name != "Der Narr" || cards[0].Number != "00" {
		t.Errorf("first card = %q (%q), want Der Narr (00)", cards[0].Name, cards[0].Number)
	}
	if !strings.Contains(cards[0].Image, "/cards/tarot/") {
		t.Errorf("first card image = %q, want a path under /cards/tarot/", cards[0].Image)
	}
}
