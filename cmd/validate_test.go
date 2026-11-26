package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeProbeDeck writes a self-contained deck file plus the image files the
// deck references, so a check has something complete to look at.
func writeProbeDeck(t *testing.T, dir string, cards []map[string]string) (deckPath, imageRoot string) {
	t.Helper()

	deck := map[string]any{
		"config": map[string]any{"id": "probe", "name": "Probe"},
		"cards":  cards,
	}
	raw, err := json.Marshal(deck)
	if err != nil {
		t.Fatal(err)
	}
	deckPath = filepath.Join(dir, "probe_cards.json")
	if err := os.WriteFile(deckPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	imageRoot = filepath.Join(dir, "static")
	return deckPath, imageRoot
}

func touchImage(t *testing.T, imageRoot, image string) {
	t.Helper()
	path := filepath.Join(imageRoot, image)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestValidateDeckFile_AcceptsCompleteDeck is the quiet path: no findings, no
// noise for the operator.
func TestValidateDeckFile_AcceptsCompleteDeck(t *testing.T) {
	dir := t.TempDir()
	deckPath, imageRoot := writeProbeDeck(t, dir, []map[string]string{
		{"id": "ace", "name": "Ace", "image": "/cards/probe/ace.png"},
		{"id": "king", "name": "King", "image": "/cards/probe/king.png"},
	})
	touchImage(t, imageRoot, "/cards/probe/ace.png")
	touchImage(t, imageRoot, "/cards/probe/king.png")

	cards, problems, err := validateDeckFile(deckPath, imageRoot)
	if err != nil {
		t.Fatalf("validateDeckFile: %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
	if len(cards) != 2 {
		t.Errorf("got %d cards, want 2", len(cards))
	}
}

// TestValidateDeckFile_ReportsEveryFinding pins the findings a deploy must not
// miss: duplicate id and missing image. A card without an id is refused by the
// loader itself, which lands in the error return (next test).
func TestValidateDeckFile_ReportsEveryFinding(t *testing.T) {
	dir := t.TempDir()
	deckPath, imageRoot := writeProbeDeck(t, dir, []map[string]string{
		{"id": "ace", "name": "Ace", "image": "/cards/probe/ace.png"},
		{"id": "ace", "name": "Ace again", "image": "/cards/probe/ace.png"},
		{"id": "king", "name": "King", "image": "/cards/probe/king.png"},
	})
	touchImage(t, imageRoot, "/cards/probe/ace.png")

	_, problems, err := validateDeckFile(deckPath, imageRoot)
	if err != nil {
		t.Fatalf("validateDeckFile: %v", err)
	}

	var messages []string
	for _, p := range problems {
		messages = append(messages, p.CardID+": "+p.Message)
	}
	joined := strings.Join(messages, "\n")

	for _, want := range []string{"duplicate card id", "image not found"} {
		if !strings.Contains(joined, want) {
			t.Errorf("findings %q do not mention %q", joined, want)
		}
	}
}

// TestValidateDeckFile_RejectsCardWithoutID keeps the loader's own refusal
// visible: it is an error, not a finding, and the command exits non-zero.
func TestValidateDeckFile_RejectsCardWithoutID(t *testing.T) {
	dir := t.TempDir()
	deckPath, imageRoot := writeProbeDeck(t, dir, []map[string]string{
		{"name": "Nameless", "image": "/cards/probe/ace.png"},
	})

	if _, _, err := validateDeckFile(deckPath, imageRoot); err == nil {
		t.Fatal("validateDeckFile accepted a card without an id")
	}
}

// TestValidateDeckCmd_ExitsWithError keeps the command contract: a deck with
// findings answers with an error, so the shell sees a non-zero exit.
func TestValidateDeckCmd_ExitsWithError(t *testing.T) {
	dir := t.TempDir()
	deckPath, _ := writeProbeDeck(t, dir, []map[string]string{
		{"id": "ace", "name": "Ace", "image": "/cards/probe/ace.png"},
	})

	if err := validateDeckCmd.RunE(validateDeckCmd, []string{deckPath}); err == nil {
		t.Fatal("validateDeck run on a deck without images returned no error")
	}
}

// TestValidateDeckCmd_UsesExtension proves the loader choice: a JSON deck goes
// through GenericJSONDeckLoader, an unknown extension is refused.
func TestValidateDeckCmd_UsesExtension(t *testing.T) {
	dir := t.TempDir()
	unknown := filepath.Join(dir, "deck.yaml")
	if err := os.WriteFile(unknown, []byte("cards: []"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateDeckFile(unknown, dir); err == nil {
		t.Fatal("validateDeckFile accepted an unsupported deck format")
	}
}
