package cmd

import (
	"os"
	"testing"
)

func TestGenericJSONDeckLoader_Partners(t *testing.T) {
	const path = "../static/partners_cards.json"
	if _, err := os.Stat(path); err != nil {
		t.Skipf("partners deck file not present: %v", err)
	}

	cards, config, err := GenericJSONDeckLoader{}.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if config.ID != "partners" {
		t.Errorf("config.ID = %q, want partners", config.ID)
	}
	if config.HasOrientations {
		t.Errorf("HasOrientations = true, want false for a standard playing card deck")
	}
	if len(cards) != 52 {
		t.Errorf("got %d cards, want 52", len(cards))
	}
	if !config.DrawWithReplacement {
		t.Errorf("DrawWithReplacement = false, want true for the Partners deck")
	}

	seen := map[string]bool{}
	// Card images are gitignored, so a fresh clone has none. The deck structure
	// below is still checked; only the image existence check is skipped, with a
	// reason, instead of failing the whole run.
	imageRoot := "../static"
	checkImages := true
	if _, err := os.Stat(imageRoot + "/cards/partners"); err != nil {
		checkImages = false
		t.Logf("card images absent under %s (%v): skipping image existence check", imageRoot, err)
	}

	for _, c := range cards {
		if seen[c.ID] {
			t.Errorf("duplicate card id %q", c.ID)
		}
		seen[c.ID] = true
		if c.Name == "" || c.Image == "" {
			t.Errorf("card %q missing name or image", c.ID)
		}
		if !checkImages {
			continue
		}
		if _, err := os.Stat(imageRoot + c.Image); err != nil {
			t.Errorf("card %q image not found at %s: %v", c.ID, c.Image, err)
		}
	}
}

func TestGenericJSONDeckLoader_RejectsEmptyDeck(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/empty.json"
	if err := os.WriteFile(path, []byte(`{"config":{"id":"x"},"cards":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (GenericJSONDeckLoader{}).Load(path); err == nil {
		t.Fatal("expected error for deck without cards")
	}
}
