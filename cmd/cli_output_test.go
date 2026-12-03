package cmd

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

// TestCardMeaning pins the meaning a reader sees under a drawn card: meta
// first (tarot decks), keywords as the fallback (the JSON card decks), and an
// empty string when the deck carries nothing - no placeholder text.
func TestCardMeaning(t *testing.T) {
	cases := []struct {
		name string
		card DrawnCard
		want string
	}{
		{
			name: "meta upright",
			card: DrawnCard{Orientation: "upright", Card: Card{Meta: map[string]any{"upright": "Hell", "reversed": "Dunkel"}}},
			want: "Hell",
		},
		{
			name: "meta reversed",
			card: DrawnCard{Orientation: "reversed", Card: Card{Meta: map[string]any{"upright": "Hell", "reversed": "Dunkel"}}},
			want: "Dunkel",
		},
		{
			name: "keywords upright",
			card: DrawnCard{Orientation: "upright", Card: Card{Keywords: []string{"kreuz", "dame"}}},
			want: "kreuz",
		},
		{
			name: "keywords reversed",
			card: DrawnCard{Orientation: "reversed", Card: Card{Keywords: []string{"kreuz", "dame"}}},
			want: "dame",
		},
		{
			name: "no meaning",
			card: DrawnCard{Orientation: "reversed", Card: Card{Keywords: []string{"nur-eins"}}},
			want: "",
		},
		{
			name: "empty meta falls through to keywords",
			card: DrawnCard{Orientation: "upright", Card: Card{Meta: map[string]any{"upright": ""}, Keywords: []string{"a", "b"}}},
			want: "a",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := cardMeaning(c.card); got != c.want {
				t.Errorf("cardMeaning = %q, want %q", got, c.want)
			}
		})
	}
}

// TestOrientationLabel pins the printed word. Anything that is not stored as
// "reversed" is upright, so an unknown value never leaks into the output.
func TestOrientationLabel(t *testing.T) {
	cases := map[string]string{
		"reversed": "reversed",
		"upright":  "upright",
		"":         "upright",
		"krumm":    "upright",
	}
	for in, want := range cases {
		if got := orientationLabel(in); got != want {
			t.Errorf("orientationLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestDrawLine pins the one-line output of `ernest draw`: name, number,
// orientation and - when the deck has one - the meaning.
func TestDrawLine(t *testing.T) {
	withMeaning := DrawnCard{
		Name: "Kreuz Dame", Number: "D", Keywords: []string{"kreuz", "dame"},
		Orientation: "reversed",
	}
	if got, want := drawLine(withMeaning), "Kreuz Dame (D) - reversed: dame"; got != want {
		t.Errorf("drawLine = %q, want %q", got, want)
	}

	plain := DrawnCard{
		Name: "Karte", Number: "7",
		Orientation: "upright",
	}
	if got, want := drawLine(plain), "Karte (7) - upright"; got != want {
		t.Errorf("drawLine without a meaning = %q, want %q", got, want)
	}
	if strings.Contains(drawLine(plain), ":") {
		t.Error("drawLine printed a meaning separator without a meaning")
	}
}

// TestPrintJSONRoundTrips captures stdout and checks that the encoder writes
// parseable JSON with the struct fields, indented for a human reader.
func TestPrintJSONRoundTrips(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	prev := os.Stdout
	os.Stdout = write
	t.Cleanup(func() { os.Stdout = prev })

	payload := map[string]any{"room": "bazaarat/default", "count": 2}
	if err := printJSON(payload); err != nil {
		t.Fatalf("printJSON: %v", err)
	}
	if err := write.Close(); err != nil {
		t.Fatalf("close pipe writer: %v", err)
	}
	raw, err := io.ReadAll(read)
	os.Stdout = prev
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("output is not JSON: %v (raw %q)", err, raw)
	}
	if got["room"] != "bazaarat/default" || got["count"] != float64(2) {
		t.Errorf("decoded payload = %v, want room and count", got)
	}
	if !strings.Contains(string(raw), "\n  ") {
		t.Errorf("output is not indented: %q", raw)
	}
}

// TestNewCLIOptionsReadsTheFlags keeps the flag variables and the struct the
// commands work on in step: a flag that is not copied is a flag that does
// nothing.
func TestNewCLIOptionsReadsTheFlags(t *testing.T) {
	prev := struct {
		deck, db, room, user, question string
		count                          int
		json                           bool
	}{cliDeck, cliDB, cliRoom, cliUser, cliQuestion, cliCount, cliJSON}
	t.Cleanup(func() {
		cliDeck, cliDB, cliRoom, cliUser, cliQuestion = prev.deck, prev.db, prev.room, prev.user, prev.question
		cliCount, cliJSON = prev.count, prev.json
	})

	cliDeck, cliDB, cliRoom, cliUser, cliQuestion = "deck.json", "/tmp/x.sqlite", "ann", "martin", "frage"
	cliCount, cliJSON = 4, true

	o := newCLIOptions()
	if o.deckPath != "deck.json" || o.dbPath != "/tmp/x.sqlite" || o.room != "ann" ||
		o.user != "martin" || o.question != "frage" || o.count != 4 || !o.jsonOut {
		t.Errorf("newCLIOptions = %+v, want every flag value", o)
	}
}
