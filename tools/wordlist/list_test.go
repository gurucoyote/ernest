package main

import (
	"os"
	"strings"
	"testing"
	"unicode"
)

// TestCommittedWordlist checks the generated file that ships with the repo.
func TestCommittedWordlist(t *testing.T) {
	const path = "../../data/words_de.txt"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("word list not present: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 1000 {
		t.Errorf("word list has %d entries, want at least 1000", len(lines))
	}

	block, err := os.ReadFile("../../data/words_de.blocklist.txt")
	if err != nil {
		t.Fatalf("blocklist: %v", err)
	}
	blocked := map[string]bool{}
	for l := range strings.SplitSeq(string(block), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "#") {
			blocked[strings.ToLower(l)] = true
		}
	}

	seen := map[string]bool{}
	for _, w := range lines {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		lower := strings.ToLower(w)
		if seen[lower] {
			t.Errorf("duplicate entry %q", w)
		}
		seen[lower] = true
		if blocked[lower] {
			t.Errorf("blocklisted word leaked into the list: %q", w)
		}
		if r := []rune(w)[0]; !unicode.IsUpper(r) {
			t.Errorf("entry does not start with an uppercase letter: %q", w)
		}
	}
}
