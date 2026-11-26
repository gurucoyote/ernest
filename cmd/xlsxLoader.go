package cmd

import (
	"fmt"
	"log"
	"strings"

	"github.com/xuri/excelize/v2"
)

// BazaaratXLSXLoader loads Bazaarat card decks from Excel files
type BazaaratXLSXLoader struct{}

// Load implements the DeckLoader interface
func (l BazaaratXLSXLoader) Load(source string) ([]Card, DeckConfig, error) {
	var cards []Card
	config := DeckConfig{
		ID:          "bazaarat",
		Name:        "Bazaarat",
		Description: "Bazaarat card deck",
		Labels: map[string]string{
			"upright":  "Bright",
			"reversed": "Dark",
		},
		Fields:           []string{"tier", "ohtek", "hell", "dunkel", "is_dragon"},
		OrientationRules: "dragon_always_upright",
		HasOrientations:  true,
	}

	f, err := excelize.OpenFile(source)
	if err != nil {
		return nil, config, fmt.Errorf("Excel-Datei nicht gefunden: %v", err)
	}
	defer f.Close()

	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, config, fmt.Errorf("Fehler beim Lesen der Excel-Tabelle: %v", err)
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
		numStr := getCol(row, "Nummer")
		tierName := getCol(row, "Tier")
		ohtekOrDesc := getCol(row, "Ohtek-Name")

		// Group header rows carry text only in column A, so they must be
		// recognised before the empty-row guard drops the short row:
		// "8: Horns - Phaerian Bloodline: Unicorn - blue"
		if strings.Contains(numStr, ":") && !isNumeric(numStr) {
			currentGroup = numStr
			continue
		}

		// Skip completely empty rows
		if numStr == "" && tierName == "" {
			continue
		}

		// Skip "Cover" and "Rueckseite" rows
		if tierName == "Cover" || tierName == "Rueckseite" {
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

		meta := make(map[string]interface{})
		meta["tier"] = tierName
		meta["ohtek"] = ohtekOrDesc
		meta["is_dragon"] = isDragon

		// Read verb/spruch columns dynamically by header name
		negVerb := getCol(row, "neg Verb")
		negSpruch := getCol(row, "negative Redewendung")
		posVerb := getCol(row, "pos Verb")
		posSpruch := getCol(row, "positive Redewendung")

		meta["hell"] = map[string]string{
			"verb":   posVerb,
			"spruch": posSpruch,
		}

		if !isDragon && negVerb != "" {
			meta["dunkel"] = map[string]string{
				"verb":   negVerb,
				"spruch": negSpruch,
			}
		}

		card := Card{
			ID:     nr,
			Name:   tierName,
			Number: nr,
			Image:  fmt.Sprintf("/cards/bazaarat/%s.jpg", nr),
			Group:  currentGroup,
			Meta:   meta,
		}

		cards = append(cards, card)
	}

	log.Printf("Stapel geladen: %d Karten aus %s", len(cards), source)
	if len(cards) == 0 {
		return nil, config, fmt.Errorf("keine Karten aus %s geladen", source)
	}
	return cards, config, nil
}

func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}
