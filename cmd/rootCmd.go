package cmd

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var RootCmd = &cobra.Command{
	Use:   "ernest",
	Short: "Ernest - Draw Bazaarat cards",
	// A failing command answers with its error and exit status 1; the usage
	// text belongs to a wrong invocation, not to a runtime failure.
	SilenceUsage: true,
	// Execute prints the error itself, so cobra must not print it again.
	SilenceErrors: true,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Welcome to Ernest! Draw Bazaarat cards.")
		fmt.Println("Use 'draw' to draw, 'drawn' for drawn cards, 'serve' for the web server.")
	},
}

func init() {
	RootCmd.AddCommand(exitCmd)
}

var exitCmd = &cobra.Command{
	Use:     "exit",
	Aliases: []string{"q", "Q", "bye"},
	Short:   "Exit Ernest",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Goodbye!")
		os.Exit(0)
	},
}

func Execute() {
	if err := RootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

var (
	manager     *RoomManager
	persistence *RoomPersistence
	xlsxFile    = "cards.xlsx"
	// partnersDeckFile holds the JSON deck definition for the CC0 playing card set.
	partnersDeckFile = "static/partners_cards.json"
)

func init() {
	RootCmd.PersistentFlags().StringVar(&xlsxFile, "deck", "cards.xlsx", "Path to the Excel file containing the cards")
}

func initManager() error {
	if manager != nil {
		return nil
	}

	manager = NewRoomManager()
	loader := BazaaratXLSXLoader{}
	cards, config, err := loader.Load(xlsxFile)
	if err != nil {
		return fmt.Errorf("failed to load deck: %w", err)
	}
	manager.RegisterDeck("bazaarat", cards, config)
	warnMissingImages("static", "bazaarat", cards)

	// Additional, self-contained deck: a CC0 standard playing card set used by
	// the "Partners" tabletop game. Missing assets are not fatal, so a checkout
	// without the (gitignored) card images still starts.
	if _, statErr := os.Stat(partnersDeckFile); statErr == nil {
		pcards, pconfig, perr := GenericJSONDeckLoader{}.Load(partnersDeckFile)
		if perr != nil {
			log.Printf("partners deck: %v (skipped)", perr)
		} else {
			manager.RegisterDeck("partners", pcards, pconfig)
			warnMissingImages("static", "partners", pcards)
			fmt.Printf("Partners deck loaded: %d cards\n", len(pcards))
		}
	}

	// Initialize persistence and load existing rooms
	dbPath := defaultDBPath()

	rp := NewRoomPersistence()
	ctx := context.Background()
	if err := rp.Init(ctx, dbPath); err != nil {
		// Persistence init failure is non-fatal — log and continue with in-memory only
		absPath, _ := filepath.Abs(dbPath)
		log.Printf("persistence: init failed (%v); continuing without persistence db=%s", err, absPath)
	} else {
		persistence = rp
		manager.SetPersistence(rp)

		// Load all persisted rooms (requires deck registry to be valid first)
		states, err := rp.LoadAllRooms(ctx, manager)
		if err != nil {
			log.Printf("persistence: LoadAllRooms failed: %v", err)
		} else if len(states) > 0 {
			if err := manager.LoadRooms(ctx, states); err != nil {
				log.Printf("persistence: LoadRooms failed: %v", err)
			}
		}
	}

	// Create default room only if it doesn't already exist from persistence
	if manager.GetRoom("bazaarat/default") == nil {
		if err := manager.CreateRoom("default", "bazaarat"); err != nil {
			return fmt.Errorf("failed to create default room: %w", err)
		}
	}
	fmt.Printf("Deck loaded: %d cards\n", len(cards))
	return nil
}
