package cmd

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

// buildBazaaratSheet writes a minimal workbook with the header row and row
// layout the Bazaarat loader expects: a group header, a numbered card and a
// dragon card without a number.
func buildBazaaratSheet(t *testing.T) string {
	t.Helper()

	f := excelize.NewFile()
	defer f.Close()

	sheet := f.GetSheetName(0)
	rows := [][]string{
		{"Nummer", "Tier", "Ohtek-Name", "", "neg Verb", "", "negative Redewendung", "pos Verb", "", "positive Redewendung"},
		{"8: Horns - Phaerian Bloodline: Unicorn - blue", "", "", "", "", "", "", "", "", ""},
		{"8", "Horns", "Ohtek der Hoerner", "", "verliert", "", "Der Pfad verliert sich.", "findet", "", "Der Pfad findet sich."},
		{"", "Bazaarat", "Der grosse Drache", "", "verliert", "", "Der Drache verliert.", "findet", "", "Der Drache findet."},
	}
	for r, row := range rows {
		for c, value := range row {
			if value == "" {
				continue
			}
			cell, err := excelize.CoordinatesToCellName(c+1, r+1)
			if err != nil {
				t.Fatalf("cell name: %v", err)
			}
			if err := f.SetCellValue(sheet, cell, value); err != nil {
				t.Fatalf("set %s: %v", cell, err)
			}
		}
	}

	path := filepath.Join(t.TempDir(), "probe_cards.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save workbook: %v", err)
	}
	return path
}

// TestBazaaratXLSXLoader_MapsSheet pins the loader behaviour that must survive
// dependency upgrades: numbered cards, group headers and the dragon special.
func TestBazaaratXLSXLoader_MapsSheet(t *testing.T) {
	path := buildBazaaratSheet(t)

	cards, config, err := BazaaratXLSXLoader{}.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if config.ID != "bazaarat" {
		t.Errorf("config.ID = %q, want bazaarat", config.ID)
	}
	if len(cards) != 2 {
		t.Fatalf("len(cards) = %d, want 2", len(cards))
	}

	numbered := cards[0]
	if numbered.ID != "08" {
		t.Errorf("card ID = %q, want zero-padded 08", numbered.ID)
	}
	if numbered.Name != "Horns" {
		t.Errorf("card name = %q, want Horns", numbered.Name)
	}
	if numbered.Image != "/cards/bazaarat/08.jpg" {
		t.Errorf("card image = %q, want /cards/bazaarat/08.jpg", numbered.Image)
	}
	if numbered.Group != "8: Horns - Phaerian Bloodline: Unicorn - blue" {
		t.Errorf("card group = %q, want the group header row", numbered.Group)
	}
	if _, ok := numbered.Meta["dunkel"]; !ok {
		t.Error("numbered card has no dunkel side")
	}
	hell, ok := numbered.Meta["hell"].(map[string]string)
	if !ok {
		t.Fatalf("hell side type = %T, want map[string]string", numbered.Meta["hell"])
	}
	if hell["verb"] != "findet" {
		t.Errorf("hell verb = %q, want findet", hell["verb"])
	}

	dragon := cards[1]
	if dragon.ID != "bazaarat" {
		t.Errorf("dragon ID = %q, want bazaarat", dragon.ID)
	}
	if isDragon, _ := dragon.Meta["is_dragon"].(bool); !isDragon {
		t.Error("dragon card not marked is_dragon")
	}
	if _, ok := dragon.Meta["dunkel"]; ok {
		t.Error("dragon card must not have a dunkel side")
	}
}

// TestBazaaratXLSXLoader_MissingFile keeps the failure path honest.
func TestBazaaratXLSXLoader_MissingFile(t *testing.T) {
	_, _, err := BazaaratXLSXLoader{}.Load(filepath.Join(t.TempDir(), "nope.xlsx"))
	if err == nil {
		t.Fatal("Load of a missing file returned no error")
	}
}
