package cmd

import (
	"encoding/json"
	"fmt"
	"os"
)

// genericDeckFile is the on-disk format for a self-contained deck definition.
// It lets a deck (cards plus metadata) be added without writing a new loader.
type genericDeckFile struct {
	Config DeckConfig `json:"config"`
	Cards  []Card     `json:"cards"`
}

// GenericJSONDeckLoader loads a deck from a JSON file shaped like genericDeckFile.
type GenericJSONDeckLoader struct{}

// Load implements the DeckLoader interface.
func (l GenericJSONDeckLoader) Load(source string) ([]Card, DeckConfig, error) {
	var deck genericDeckFile

	data, err := os.ReadFile(source)
	if err != nil {
		return nil, DeckConfig{}, fmt.Errorf("cannot read deck file %s: %w", source, err)
	}
	if err := json.Unmarshal(data, &deck); err != nil {
		return nil, DeckConfig{}, fmt.Errorf("cannot parse deck file %s: %w", source, err)
	}
	if len(deck.Cards) == 0 {
		return nil, deck.Config, fmt.Errorf("deck file %s contains no cards", source)
	}
	for i, c := range deck.Cards {
		if c.ID == "" {
			return nil, deck.Config, fmt.Errorf("deck file %s: card %d has no id", source, i)
		}
	}

	return deck.Cards, deck.Config, nil
}
