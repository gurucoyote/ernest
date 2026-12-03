package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// cliOptions is everything a one-shot command needs. The commands fill it from
// flags; the run functions take it as an argument, so tests call them without
// touching the flag machinery.
type cliOptions struct {
	deckPath string
	dbPath   string
	room     string
	user     string
	question string
	count    int
	jsonOut  bool
}

// defaultRoom is the room a command works on when --room is not given.
const defaultRoom = "default"

// loadDeck reads a deck file through the same loader the service uses.
func loadDeck(source string) ([]Card, DeckConfig, error) {
	switch strings.ToLower(filepath.Ext(source)) {
	case ".json":
		return GenericJSONDeckLoader{}.Load(source)
	case ".xlsx":
		return BazaaratXLSXLoader{}.Load(source)
	default:
		return nil, DeckConfig{}, fmt.Errorf("unsupported deck format %q: expected .json or .xlsx", filepath.Ext(source))
	}
}

// resolveDeckPath picks the deck file: the flag, then cards.xlsx in the working
// directory (private content, gitignored), then the tarot deck that ships with
// the repo, so a fresh clone always has a working deck.
func resolveDeckPath(flag string) (string, error) {
	if flag != "" {
		if _, err := os.Stat(flag); err != nil {
			return "", fmt.Errorf("deck %s: %w", flag, err)
		}
		return flag, nil
	}
	for _, candidate := range []string{"cards.xlsx", tarotDeckFile} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("no deck found: pass --deck <file.xlsx|file.json>")
}

// deckIDFor names the deck in the room key. The deck config wins; a file
// without an id falls back to its base name.
func deckIDFor(source string, config DeckConfig) string {
	if config.ID != "" {
		return config.ID
	}
	base := filepath.Base(source)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// openCLI builds the manager a one-shot command works on: same loaders, same
// persistence code as the service, no HTTP.
func openCLI(o cliOptions) (*RoomManager, string, *RoomPersistence, error) {
	source, err := resolveDeckPath(o.deckPath)
	if err != nil {
		return nil, "", nil, err
	}
	cards, config, err := loadDeck(source)
	if err != nil {
		return nil, "", nil, err
	}

	deckID := deckIDFor(source, config)
	manager := NewRoomManager()
	manager.RegisterDeck(deckID, cards, config)

	dbPath := o.dbPath
	if dbPath == "" {
		dbPath = defaultDBPath()
	}

	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		return nil, "", nil, fmt.Errorf("persistence %s: %w", dbPath, err)
	}
	manager.SetPersistence(rp)

	states, err := rp.LoadAllRooms(ctx, manager)
	if err != nil {
		rp.Close()
		return nil, "", nil, fmt.Errorf("load rooms: %w", err)
	}
	if err := manager.LoadRooms(ctx, states); err != nil {
		rp.Close()
		return nil, "", nil, fmt.Errorf("restore rooms: %w", err)
	}

	return manager, deckID, rp, nil
}

// roomKey joins deck and room the way the service stores them.
func roomKeyFor(deckID, room string) string {
	if room == "" {
		room = defaultRoom
	}
	return deckID + "/" + room
}

// drawOnce is one complete draw: open, draw, persist, close. Two calls in a row
// see each other through the database - that is the whole point.
func drawOnce(o cliOptions) (DrawnCard, error) {
	manager, deckID, rp, err := openCLI(o)
	if err != nil {
		return DrawnCard{}, err
	}
	defer rp.Close()

	key := roomKeyFor(deckID, o.room)
	if manager.GetRoom(key) == nil {
		return DrawnCard{}, fmt.Errorf("room %s does not exist; create it with: ernest room create --room %s", key, o.room)
	}
	return manager.DrawCard(key, o.user, o.question)
}

// readDrawn lists the cards already drawn in a room.
func readDrawn(o cliOptions) ([]DrawnCard, error) {
	manager, deckID, rp, err := openCLI(o)
	if err != nil {
		return nil, err
	}
	defer rp.Close()

	key := roomKeyFor(deckID, o.room)
	if manager.GetRoom(key) == nil {
		return nil, fmt.Errorf("room %s does not exist; create it with: ernest room create --room %s", key, o.room)
	}
	return manager.ListDrawnCards(key), nil
}

// deckCards lists the cards of the deck. It needs no room and no database,
// because the deck is a file.
func deckCards(o cliOptions) ([]Card, error) {
	source, err := resolveDeckPath(o.deckPath)
	if err != nil {
		return nil, err
	}
	cards, _, err := loadDeck(source)
	return cards, err
}

// cardsJSON is what --json prints for `cards`: the same array the API prints.
func cardsJSON(o cliOptions) ([]byte, error) {
	cards, err := deckCards(o)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(cards, "", "  ")
}

// clampWordCount keeps the word request inside the bounds the API uses.
func clampWordCount(n int) int {
	if n < defaultWordCount {
		return defaultWordCount
	}
	if n > maxWordCount {
		return maxWordCount
	}
	return n
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// cardMeaning returns the text for the side the card was drawn with. Decks
// carry it in meta (upright/reversed) or, failing that, in keywords[0]/[1], so
// one helper covers tarot and the JSON decks.
func cardMeaning(c DrawnCard) string {
	if side, ok := c.Meta[c.Orientation].(string); ok && side != "" {
		return side
	}
	if len(c.Keywords) >= 2 {
		if c.Orientation == "reversed" {
			return c.Keywords[1]
		}
		return c.Keywords[0]
	}
	return ""
}

// orientationLabel turns the stored orientation into the word a reader expects.
func orientationLabel(o string) string {
	if o == "reversed" {
		return "reversed"
	}
	return "upright"
}

// drawLine is the one-line output of `ernest draw`: name, number, orientation
// and the meaning when the deck carries one.
func drawLine(card DrawnCard) string {
	line := fmt.Sprintf("%s (%s) - %s", card.Name, card.Number, orientationLabel(card.Orientation))
	if meaning := cardMeaning(card); meaning != "" {
		line += ": " + meaning
	}
	return line
}

// --- commands ---------------------------------------------------------------

func newCLIOptions() cliOptions {
	return cliOptions{
		deckPath: cliDeck,
		dbPath:   cliDB,
		room:     cliRoom,
		user:     cliUser,
		question: cliQuestion,
		count:    cliCount,
		jsonOut:  cliJSON,
	}
}

var (
	cliRoom     string
	cliUser     string
	cliQuestion string
	cliCount    int
	cliJSON     bool
	cliDeck     string
	cliDB       string
)

func addDeckFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&cliDeck, "deck", "", "Deck file (.xlsx or .json); default cards.xlsx, then the tarot deck")
	cmd.Flags().StringVar(&cliDB, "db", "", "Room database; default $ERNEST_DB_PATH, then ~/.local/share/ernest/ernest.sqlite")
}

var cardsCmd = &cobra.Command{
	Use:   "cards",
	Short: "List the cards of a deck",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		o := newCLIOptions()
		cards, err := deckCards(o)
		if err != nil {
			return err
		}
		if o.jsonOut {
			return printJSON(cards)
		}
		for _, c := range cards {
			fmt.Printf("%s  %s\n", c.Number, c.Name)
		}
		return nil
	},
}

var drawnCmd = &cobra.Command{
	Use:     "drawn",
	Aliases: []string{"list"},
	Short:   "List the cards drawn in a room",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		o := newCLIOptions()
		cards, err := readDrawn(o)
		if err != nil {
			return err
		}
		if o.jsonOut {
			return printJSON(cards)
		}
		if len(cards) == 0 {
			fmt.Println("no cards drawn yet")
			return nil
		}
		for i, c := range cards {
			fmt.Printf("%d. %s (%s) - %s\n", i+1, c.Name, c.Number, orientationLabel(c.Orientation))
		}
		return nil
	},
}

var drawCmd = &cobra.Command{
	Use:     "draw [question]",
	Aliases: []string{"draw-card"},
	Short:   "Draw a card from a room",
	RunE: func(cmd *cobra.Command, args []string) error {
		o := newCLIOptions()
		if o.question == "" && len(args) > 0 {
			o.question = strings.Join(args, " ")
		}
		card, err := drawOnce(o)
		if err != nil {
			return err
		}
		if o.jsonOut {
			return printJSON(card)
		}
		fmt.Println(drawLine(card))
		return nil
	},
}

var shuffleCmd = &cobra.Command{
	Use:   "shuffle",
	Short: "Shuffle a room and forget its drawn cards",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		o := newCLIOptions()
		manager, deckID, rp, err := openCLI(o)
		if err != nil {
			return err
		}
		defer rp.Close()

		key := roomKeyFor(deckID, o.room)
		if manager.GetRoom(key) == nil {
			return fmt.Errorf("room %s does not exist; create it with: ernest room create --room %s", key, o.room)
		}
		manager.ShuffleRoom(key)
		if o.jsonOut {
			return printJSON(map[string]string{"room": key, "status": "shuffled"})
		}
		fmt.Printf("shuffled: %s\n", key)
		return nil
	},
}

var wordsCmd = &cobra.Command{
	Use:   "words",
	Short: "Draw random words from the German list",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		count := clampWordCount(cliCount)
		words := pickWords(count)
		if cliJSON {
			return printJSON(wordsResponse{Words: words, Count: len(words)})
		}
		fmt.Println(strings.Join(words, " "))
		return nil
	},
}

var roomCmd = &cobra.Command{
	Use:   "room",
	Short: "Create, list and clear rooms",
}

var roomCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a room for a deck",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		o := newCLIOptions()
		key, err := runRoomCreate(o)
		if err != nil {
			return err
		}
		if o.jsonOut {
			return printJSON(map[string]string{"room": key, "status": "created"})
		}
		fmt.Printf("room created: %s\n", key)
		return nil
	},
}

var roomListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all rooms",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		o := newCLIOptions()
		manager, _, rp, err := openCLI(o)
		if err != nil {
			return err
		}
		defer rp.Close()

		rooms := manager.ListRooms()
		if o.jsonOut {
			return printJSON(rooms)
		}
		for _, r := range rooms {
			fmt.Println(r)
		}
		return nil
	},
}

var roomClearDrawnCmd = &cobra.Command{
	Use:   "clear-drawn",
	Short: "Delete the drawn cards of a room",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		o := newCLIOptions()
		manager, deckID, rp, err := openCLI(o)
		if err != nil {
			return err
		}
		defer rp.Close()

		key := roomKeyFor(deckID, o.room)
		if err := manager.ClearDrawnCards(key); err != nil {
			return err
		}
		if o.jsonOut {
			return printJSON(map[string]string{"room": key, "status": "cleared"})
		}
		fmt.Printf("drawn cards cleared: %s\n", key)
		return nil
	},
}

// runRoomCreate creates the room for the resolved deck and answers its key.
func runRoomCreate(o cliOptions) (string, error) {
	manager, deckID, rp, err := openCLI(o)
	if err != nil {
		return "", err
	}
	defer rp.Close()

	room := o.room
	if room == "" {
		room = defaultRoom
	}
	key := roomKeyFor(deckID, room)
	if manager.GetRoom(key) != nil {
		return key, nil
	}
	if err := manager.CreateRoom(room, deckID); err != nil {
		return "", err
	}
	return key, nil
}

func init() {
	addDeckFlags(cardsCmd)
	addDeckFlags(drawnCmd)
	addDeckFlags(drawCmd)
	addDeckFlags(shuffleCmd)
	addDeckFlags(roomCreateCmd)
	addDeckFlags(roomListCmd)
	addDeckFlags(roomClearDrawnCmd)

	for _, cmd := range []*cobra.Command{cardsCmd, drawnCmd, drawCmd, shuffleCmd, roomCreateCmd, roomListCmd, roomClearDrawnCmd} {
		cmd.Flags().StringVar(&cliRoom, "room", defaultRoom, "Room to work on")
		cmd.Flags().BoolVar(&cliJSON, "json", false, "Print the same JSON the API returns")
	}

	drawCmd.Flags().StringVar(&cliUser, "user", "admin", "Name recorded with the drawn card")
	drawCmd.Flags().StringVar(&cliQuestion, "question", "", "Question recorded with the drawn card")

	wordsCmd.Flags().IntVar(&cliCount, "count", defaultWordCount, "Number of words (1 to 10)")
	wordsCmd.Flags().BoolVar(&cliJSON, "json", false, "Print the same JSON the API returns")

	roomCmd.AddCommand(roomCreateCmd, roomListCmd, roomClearDrawnCmd)
	RootCmd.AddCommand(cardsCmd, drawnCmd, drawCmd, shuffleCmd, wordsCmd, roomCmd)
}
