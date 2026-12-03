package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// cardIDs joins the ids of a card slice for readable failure messages.
func cardIDs(cards []Card) string {
	ids := make([]string, 0, len(cards))
	for _, c := range cards {
		ids = append(ids, c.ID)
	}
	return strings.Join(ids, ",")
}

// writeProbeXLSX builds a small workbook with the columns the Bazaarat loader
// reads. Rows are given as cells of the first sheet.
func writeProbeXLSX(t *testing.T, rows [][]any) string {
	t.Helper()

	f := excelize.NewFile()
	t.Cleanup(func() { _ = f.Close() })
	sheet := f.GetSheetName(0)
	for i, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			t.Fatalf("cell name: %v", err)
		}
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatalf("set row %d: %v", i+1, err)
		}
	}
	path := filepath.Join(t.TempDir(), "cards.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save workbook: %v", err)
	}
	return path
}

// TestXLSXLoaderSkipsEmptyAndCoverRows pins what a real Bazaarat sheet carries:
// empty filler rows and the cover/back rows must not become cards, while the
// numbered rows around them must.
func TestXLSXLoaderSkipsEmptyAndCoverRows(t *testing.T) {
	path := writeProbeXLSX(t, [][]any{
		{"Nummer", "Tier", "Ohtek-Name", "", "neg Verb", "", "negative Redewendung", "pos Verb", "", "positive Redewendung"},
		{"1", "Tier Eins", "Ohtek eins", "", "verliert", "", "Der Pfad verliert sich.", "findet", "", "Der Pfad findet sich."},
		{},
		{"", "Cover", "", "", "", "", "", "", "", ""},
		{"2", "Tier Zwei", "Ohtek zwei", "", "verliert", "", "Der Pfad verliert sich.", "findet", "", "Der Pfad findet sich."},
	})

	cards, _, err := BazaaratXLSXLoader{}.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cards) != 2 {
		t.Fatalf("cards = %d, want 2 (%v)", len(cards), cardIDs(cards))
	}
	if got := cardIDs(cards); got != "01,02" {
		t.Errorf("card ids = %s, want 01,02", got)
	}
}

// TestXLSXLoaderWithHeaderOnlyIsRejected pins the awkward sheet: a header and
// no cards. The operator gets an error naming the file, not a deck that starts
// and deals from an empty stack.
func TestXLSXLoaderWithHeaderOnlyIsRejected(t *testing.T) {
	path := writeProbeXLSX(t, [][]any{
		{"Nummer", "Tier", "Ohtek-Name"},
	})

	cards, _, err := BazaaratXLSXLoader{}.Load(path)
	if err == nil {
		t.Fatalf("header-only sheet loaded %d cards, want an error", len(cards))
	}
	if !strings.Contains(err.Error(), "no cards loaded") {
		t.Errorf("error = %q, want it to name the empty deck", err)
	}
}

// TestXLSXLoaderWithEmptySheetIsAnErrorNotAPanic pins the sheet without a
// single row: the column map is built from row zero, so an empty slice must be
// handled before it is indexed.
func TestXLSXLoaderWithEmptySheetIsAnErrorNotAPanic(t *testing.T) {
	path := writeProbeXLSX(t, nil)

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("loader panicked on an empty sheet: %v", r)
		}
	}()
	cards, _, err := BazaaratXLSXLoader{}.Load(path)
	if err == nil {
		t.Fatalf("empty sheet loaded %d cards, want an error", len(cards))
	}
}

// TestInitManagerFallsBackToTheTarotDeck pins the promise that a checkout
// without the private Bazaarat workbook still serves a usable deck: the tarot
// deck becomes the primary and gets its default room.
func TestInitManagerFallsBackToTheTarotDeck(t *testing.T) {
	prevManager, prevXLSX := manager, xlsxFile
	prevDB, hadDB := os.LookupEnv("ERNEST_DB_PATH")
	manager = nil
	t.Cleanup(func() {
		manager = prevManager
		xlsxFile = prevXLSX
		if hadDB {
			os.Setenv("ERNEST_DB_PATH", prevDB)
		} else {
			os.Unsetenv("ERNEST_DB_PATH")
		}
	})

	// The deck file names are relative to the repository root.
	t.Chdir("..")
	xlsxFile = filepath.Join(t.TempDir(), "cards.xlsx") // intentionally missing
	os.Setenv("ERNEST_DB_PATH", filepath.Join(t.TempDir(), "rooms.sqlite"))

	if err := initManager(); err != nil {
		t.Fatalf("initManager: %v", err)
	}
	if len(manager.GetDeckCardIDs("tarot")) == 0 {
		t.Fatal("the tarot deck was not registered as the fallback")
	}
	if room := manager.GetRoom("tarot/default"); room == nil {
		t.Fatal("the default room of the fallback deck is missing")
	} else if len(room.availableSlots) == 0 {
		t.Error("the fallback room has no cards")
	}
	if manager.GetRoom("partners/default") != nil {
		t.Error("an extra deck must not get a default room")
	}
	_ = context.Background()
}
