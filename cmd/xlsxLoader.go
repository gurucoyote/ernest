package cmd

import (
	"fmt"
	"log"
	"strings"

	"github.com/xuri/excelize/v2"
)

// loadDeckFromXLSX reads the card data directly from the Excel file
// using excelize (same library as Ebenezer)
// Caller must hold mu.Lock
func loadDeckFromXLSX(path string) error {
	if len(deck) > 0 {
		return nil
	}

	f, err := excelize.OpenFile(path)
	if err != nil {
		return fmt.Errorf("Excel-Datei nicht gefunden: %v", err)
	}
	defer f.Close()

	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		return fmt.Errorf("Fehler beim Lesen der Excel-Tabelle: %v", err)
	}

	// Column layout from the Excel:
	// A=Nummer, B=Tiername, C=Ohtek-Name/Beschreibung, D=leer,
	// E=neg Verb, F=leer, G=negative Redewendung, H=pos Verb, I=leer, J=positive Redewendung

	// Build column index map from header row
	colMap := make(map[string]int)
	if len(rows) > 0 {
		for i, h := range rows[0] {
			colMap[strings.TrimSpace(strings.ToLower(h))] = i
		}
	}

	// Helper to safely get a column value by header name
	getCol := func(row []string, name string) string {
		if idx, ok := colMap[strings.ToLower(name)]; ok && idx < len(row) {
			return strings.TrimSpace(row[idx])
		}
		return ""
	}

	currentGroup := ""
	for i, row := range rows {
		if i == 0 {
			continue // skip header
		}
		if len(row) < 2 {
			continue
		}

		numStr := getCol(row, "Nummer")
		tierName := getCol(row, "Tier")
		ohtekOrDesc := getCol(row, "Ohtek-Name")

		// Skip completely empty rows
		if numStr == "" && tierName == "" {
			continue
		}

		// Skip "Cover" and "Rueckseite" rows
		if tierName == "Cover" || tierName == "Rueckseite" {
			continue
		}

		// Group header rows: "8: Horns - Phaerian Bloodline: Unicorn - blue"
		if strings.Contains(numStr, ":") && !isNumeric(numStr) {
			currentGroup = numStr
			continue
		}

		// Determine if this is a regular card or a dragon special
		isDragon := false
		nr := ""

		if isNumeric(numStr) {
			// Regular card (00-88) - ALL have hell+dunkel sides
			if len(numStr) == 1 {
				nr = "0" + numStr
			} else {
				nr = numStr
			}
			isDragon = false
		} else if numStr == "" && tierName != "" {
			// Dragon special cards (Bazaarat, Zaa, Bjelden, Den, Beixl, Xl)
			// These have no number in column A, name in column B, description in C
			isDragon = true
			nr = strings.ToLower(tierName)
		} else {
			// Some other row (like notes), skip
			continue
		}

		card := BazaaratCard{
			Nr:       nr,
			Tier:     tierName,
			Ohtek:    ohtekOrDesc,
			Group:    currentGroup,
			IsDragon: isDragon,
			Image:    fmt.Sprintf("/cards/%s.jpg", nr),
		}

		// Read verb/spruch columns dynamically by header name
		negVerb := getCol(row, "neg Verb")
		negSpruch := getCol(row, "negative Redewendung")
		posVerb := getCol(row, "pos Verb")
		posSpruch := getCol(row, "positive Redewendung")

		card.Hell.Verb = posVerb
		card.Hell.Spruch = posSpruch

		if !isDragon && negVerb != "" {
			card.Dunkel = &struct {
				Verb   string `json:"verb"`
				Spruch string `json:"spruch"`
			}{
				Verb:   negVerb,
				Spruch: negSpruch,
			}
		}

		deck = append(deck, card)
	}

	log.Printf("Stapel geladen: %d Karten aus %s", len(deck), path)
	if len(deck) == 0 {
		return fmt.Errorf("keine Karten aus %s geladen", path)
	}
	return nil
}

func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}
