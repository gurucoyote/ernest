package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// DeckProblem is one finding of a deck check. CardID is empty when the finding
// belongs to the deck as a whole.
type DeckProblem struct {
	CardID  string
	Message string
}

// deckImageRoot is where card images are expected, relative to the working
// directory. `validate-deck --image-root` overrides it.
var deckImageRoot = "static"

var validateDeckCmd = &cobra.Command{
	Use:          "validate-deck <deck file>",
	Short:        "Check a deck file before deploying it",
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		source := args[0]
		_, problems, err := validateDeckFile(source, deckImageRoot)
		if err != nil {
			return err
		}
		for _, p := range problems {
			if p.CardID == "" {
				fmt.Printf("%s\n", p.Message)
				continue
			}
			fmt.Printf("%s: %s\n", p.CardID, p.Message)
		}
		if len(problems) > 0 {
			word := "problems"
			if len(problems) == 1 {
				word = "problem"
			}
			return fmt.Errorf("deck %s: %d %s", source, len(problems), word)
		}
		fmt.Printf("deck ok: %s\n", source)
		return nil
	},
}

func init() {
	RootCmd.AddCommand(validateDeckCmd)
	validateDeckCmd.Flags().StringVar(&deckImageRoot, "image-root", "static", "Directory the card image paths are resolved against")
}

// validateDeckFile loads a deck and reports what would break a session: a
// duplicate id, an image that is not there. Loader errors (missing file, card
// without an id, empty deck) are returned as an error, because the deck cannot
// be checked at all.
func validateDeckFile(source, imageRoot string) ([]Card, []DeckProblem, error) {
	var cards []Card
	var err error

	switch strings.ToLower(filepath.Ext(source)) {
	case ".json":
		cards, _, err = GenericJSONDeckLoader{}.Load(source)
	case ".xlsx":
		cards, _, err = BazaaratXLSXLoader{}.Load(source)
	default:
		return nil, nil, fmt.Errorf("unsupported deck format %q: expected .json or .xlsx", filepath.Ext(source))
	}
	if err != nil {
		return nil, nil, err
	}

	var problems []DeckProblem
	seen := make(map[string]bool, len(cards))
	for _, c := range cards {
		if seen[c.ID] {
			problems = append(problems, DeckProblem{c.ID, "duplicate card id"})
		}
		seen[c.ID] = true

		if c.Image == "" {
			problems = append(problems, DeckProblem{c.ID, "card has no image path"})
			continue
		}
		if _, statErr := os.Stat(filepath.Join(imageRoot, c.Image)); statErr != nil {
			problems = append(problems, DeckProblem{c.ID, "image not found: " + c.Image})
		}
	}
	return cards, problems, nil
}
