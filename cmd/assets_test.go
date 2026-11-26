package cmd

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMissingDeckImages pins the check that tells an operator why a page loads
// but the cards stay empty: the images are gitignored, so a fresh clone has
// none and nothing else reports it.
func TestMissingDeckImages(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "cards", "partners"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cards", "partners", "ace.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cards := []Card{
		{ID: "ace", Image: "/cards/partners/ace.png"},
		{ID: "king", Image: "/cards/partners/king.png"},
		{ID: "noimage", Image: ""},
	}

	missing := missingDeckImages(root, cards)
	if len(missing) != 1 {
		t.Fatalf("missing = %v, want exactly the king image", missing)
	}
	if missing[0] != "/cards/partners/king.png" {
		t.Errorf("missing[0] = %q, want /cards/partners/king.png", missing[0])
	}
}

// TestWarnMissingImagesIsQuietWhenComplete makes sure the log line only fires
// when something is actually absent.
func TestWarnMissingImagesIsQuietWhenComplete(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "cards", "bazaarat"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cards", "bazaarat", "08.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	warnMissingImages(root, "bazaarat", []Card{{ID: "08", Image: "/cards/bazaarat/08.jpg"}})
	if buf.Len() != 0 {
		t.Errorf("log output = %q, want none when every image exists", buf.String())
	}
}

// TestWarnMissingImagesReports keeps the operator message checkable: one line,
// deck name, count and a sample.
func TestWarnMissingImagesReports(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	warnMissingImages(t.TempDir(), "partners", []Card{
		{ID: "ace", Image: "/cards/partners/ace.png"},
		{ID: "king", Image: "/cards/partners/king.png"},
	})

	out := buf.String()
	for _, want := range []string{"partners", "2 of 2", "/cards/partners/ace.png"} {
		if !strings.Contains(out, want) {
			t.Errorf("log output %q does not contain %q", out, want)
		}
	}
}
