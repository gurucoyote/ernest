package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// tarotJSON represents a single card from tarot.json
type tarotJSON struct {
	CardID       int    `json:"card_id"`
	CardName     string `json:"card_name"`
	TextNormal   string `json:"text_normal"`
	TextReversed string `json:"text_reversed"`
	ImageURL     string `json:"image_url"`
}

// JSONDeckLoader loads card decks from JSON files (e.g. tarot.json)
type JSONDeckLoader struct{}

// Load implements the DeckLoader interface
func (l JSONDeckLoader) Load(source string) ([]Card, DeckConfig, error) {
	var cards []Card
	config := DeckConfig{
		ID:               "tarot",
		Name:             "Tarot Major Arcana",
		Description:      "Standard tarot major arcana with upright/reversed meanings",
		Labels: map[string]string{
			"upright":  "Upright",
			"reversed": "Reversed",
		},
		OrientationRules: "full_reversal",
		HasOrientations:  true,
		Fields:           []string{"name", "number", "upright", "reversed"},
	}

	data, err := os.ReadFile(source)
	if err != nil {
		return nil, config, fmt.Errorf("cannot read tarot file: %v", err)
	}

	var tarotCards []tarotJSON
	if err := json.Unmarshal(data, &tarotCards); err != nil {
		return nil, config, fmt.Errorf("cannot parse tarot JSON: %v", err)
	}

	for _, tc := range tarotCards {
		nr := fmt.Sprintf("%02d", tc.CardID)
		name := tc.CardName
		image := tc.ImageURL
		// Use relative path for images if they exist under static/cards/tarot/
		if strings.HasPrefix(image, "https://example.com") {
			image = fmt.Sprintf("/cards/tarot/%s.jpg", nr)
		}

		meta := make(map[string]interface{})
		meta["name"] = name
		meta["number"] = nr
		meta["upright"] = tc.TextNormal
		meta["reversed"] = tc.TextReversed

		cards = append(cards, Card{
			ID:       nr,
			Name:     name,
			Number:   nr,
			Image:    image,
			Group:    "Major Arcana",
			Keywords: nil,
			Meta:     meta,
		})
	}

	return cards, config, nil
}
