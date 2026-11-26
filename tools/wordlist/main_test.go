package main

import "testing"

func TestStripGutenbergBoilerplate(t *testing.T) {
	text := "header text\n*** START OF THE PROJECT GUTENBERG EBOOK\nInhalt hier\n*** END OF THE PROJECT GUTENBERG EBOOK\nfooter"
	got := stripGutenbergBoilerplate(text)
	if got != "Inhalt hier\n" {
		t.Errorf("got %q, want %q", got, "Inhalt hier\n")
	}
}

func TestScanNouns(t *testing.T) {
	text := "Der Mann ging über die Straße. Ein Hund bellte laut. Der Mann sah den Hund."
	counts := map[string]int{}
	lowerSeen := map[string]bool{}
	firstUpper := map[string]string{}

	scanNouns(text, counts, lowerSeen, firstUpper)

	if counts["mann"] != 2 {
		t.Errorf("mann = %d, want 2", counts["mann"])
	}
	// "Ein Hund bellte" is mid-sentence after "Ein", "den Hund" is the second hit.
	if counts["hund"] != 2 {
		t.Errorf("hund = %d, want 2", counts["hund"])
	}
	if counts["straße"] != 1 {
		t.Errorf("straße = %d, want 1", counts["straße"])
	}
	if lowerSeen["der"] {
		t.Error("sentence-start word 'Der' must not mark lowerSeen")
	}
	if counts["der"] != 0 {
		t.Errorf("sentence-start 'Der' counted %d times, want 0", counts["der"])
	}
	if lowerSeen["mann"] {
		t.Error("'Mann' must not be marked as lowercase")
	}
	if firstUpper["mann"] != "Mann" {
		t.Errorf("firstUpper[mann] = %q, want Mann", firstUpper["mann"])
	}
}

func TestScanNounsLowercaseAdjectiveIsExcluded(t *testing.T) {
	text := "Das Wetter war gut. Ein guter Tag folgte."
	counts := map[string]int{}
	lowerSeen := map[string]bool{}
	firstUpper := map[string]string{}

	scanNouns(text, counts, lowerSeen, firstUpper)

	if counts["guter"] != 0 {
		t.Errorf("guter counted %d times, want 0", counts["guter"])
	}
	if !lowerSeen["guter"] {
		t.Error("lowercase 'guter' should be marked in lowerSeen")
	}
}
