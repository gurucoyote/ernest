package cmd

import (
	"log"
	"os"
	"path/filepath"
)

// missingDeckImages returns the image paths of cards that do not exist under
// root. Card images are gitignored, so a fresh clone or a deploy without the
// manual copy step has none; nothing else reports that, and the page simply
// shows empty cards.
func missingDeckImages(root string, cards []Card) []string {
	var missing []string
	for _, c := range cards {
		if c.Image == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, c.Image)); err != nil {
			missing = append(missing, c.Image)
		}
	}
	return missing
}

// warnMissingImages logs one line when a deck's images are incomplete. It stays
// silent when every image is present, so a normal start keeps its output.
func warnMissingImages(root, deckName string, cards []Card) {
	missing := missingDeckImages(root, cards)
	if len(missing) == 0 {
		return
	}
	sample := missing[0]
	if len(missing) > 1 {
		sample = missing[0] + ", ..."
	}
	log.Printf("deck %q: %d of %d card images missing under %s (e.g. %s)",
		deckName, len(missing), len(cards), root, sample)
}
