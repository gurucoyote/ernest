package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// probeDeck writes a small self-contained deck so a CLI test needs no private
// content and no card images.
func probeDeck(t *testing.T) (deckPath, dbPath string) {
	t.Helper()
	dir := t.TempDir()

	deck := map[string]any{
		"config": map[string]any{
			"id":                    "probe",
			"name":                  "Probe",
			"has_orientations":      true,
			"draw_with_replacement": false,
		},
		"cards": []map[string]any{
			{"id": "k1", "name": "King", "number": "01", "image": ""},
			{"id": "k2", "name": "Queen", "number": "02", "image": ""},
			{"id": "k3", "name": "Jack", "number": "03", "image": ""},
		},
	}
	raw, err := json.Marshal(deck)
	if err != nil {
		t.Fatal(err)
	}
	deckPath = filepath.Join(dir, "probe_cards.json")
	if err := os.WriteFile(deckPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return deckPath, filepath.Join(dir, "probe.sqlite")
}

// TestRunDraw_KeepsHistoryAcrossCalls is the agent contract: two separate
// invocations, one room, the history grows and no card comes twice.
func TestRunDraw_KeepsHistoryAcrossCalls(t *testing.T) {
	deckPath, dbPath := probeDeck(t)
	opts := cliOptions{deckPath: deckPath, dbPath: dbPath, room: "default", user: "probe"}

	if _, err := runRoomCreate(opts); err != nil {
		t.Fatalf("runRoomCreate: %v", err)
	}

	first, err := drawOnce(opts)
	if err != nil {
		t.Fatalf("first draw: %v", err)
	}
	second, err := drawOnce(opts)
	if err != nil {
		t.Fatalf("second draw: %v", err)
	}
	if first.Card.ID == second.Card.ID {
		t.Errorf("both calls drew %q; the history did not carry over", first.Card.ID)
	}

	cards, err := readDrawn(opts)
	if err != nil {
		t.Fatalf("readDrawn: %v", err)
	}
	if len(cards) != 2 {
		t.Errorf("history holds %d cards, want 2", len(cards))
	}
}

// TestRunDraw_WithoutReplacementNoRepeatInOneCycle proves the deck rule is
// honoured: a three card deck hands out its three cards once before the pile is
// reshuffled, so a cycle never repeats a card.
func TestRunDraw_WithoutReplacementNoRepeatInOneCycle(t *testing.T) {
	deckPath, dbPath := probeDeck(t)
	opts := cliOptions{deckPath: deckPath, dbPath: dbPath, room: "default", user: "probe"}

	if _, err := runRoomCreate(opts); err != nil {
		t.Fatalf("runRoomCreate: %v", err)
	}
	seen := map[string]bool{}
	for i := range 3 {
		card, err := drawOnce(opts)
		if err != nil {
			t.Fatalf("draw %d: %v", i+1, err)
		}
		if seen[card.Card.ID] {
			t.Errorf("card %q came twice within one cycle", card.Card.ID)
		}
		seen[card.Card.ID] = true
	}
}

// TestRunCards_MatchesAPIArray keeps the JSON contract: the CLI prints the same
// array the API prints, no wrapper object.
func TestRunCards_MatchesAPIArray(t *testing.T) {
	deckPath, dbPath := probeDeck(t)
	opts := cliOptions{deckPath: deckPath, dbPath: dbPath, room: "default"}

	out, err := cardsJSON(opts)
	if err != nil {
		t.Fatalf("cardsJSON: %v", err)
	}
	var cards []Card
	if err := json.Unmarshal(out, &cards); err != nil {
		t.Fatalf("output is not a card array: %v (%s)", err, out)
	}
	if len(cards) != 3 {
		t.Errorf("got %d cards, want 3", len(cards))
	}
}

// TestRunDraw_UnknownRoomAnswersWithHint keeps the CLI from inventing a room
// silently; the message names the command that creates it.
func TestRunDraw_UnknownRoomAnswersWithHint(t *testing.T) {
	deckPath, dbPath := probeDeck(t)
	opts := cliOptions{deckPath: deckPath, dbPath: dbPath, room: "nope", user: "probe"}

	_, err := drawOnce(opts)
	if err == nil {
		t.Fatal("draw on a missing room returned no error")
	}
	if !strings.Contains(err.Error(), "room create") {
		t.Errorf("error %q does not name the creating command", err)
	}
}

// TestRunWords_ClampsCount pins the same bounds the API uses.
func TestRunWords_ClampsCount(t *testing.T) {
	for _, c := range []struct{ in, want int }{{0, 1}, {-3, 1}, {3, 3}, {99, maxWordCount}} {
		got := clampWordCount(c.in)
		if got != c.want {
			t.Errorf("clampWordCount(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}
