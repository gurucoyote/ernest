package cmd

import (
	"fmt"
	"log"
	"math/rand"
	"os"
	"sync"

	"github.com/spf13/cobra"
)

var RootCmd = &cobra.Command{
	Use:   "ernest",
	Short: "Ernest - Bazaarat Karten ziehen",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Willkommen bei Ernest! Bazaarat Karten ziehen.")
		fmt.Println("'draw-card' zum Ziehen, 'list' fuer gezogene Karten, 'serve' fuer den Server.")
	},
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "Alle gezogenen Karten anzeigen",
	Run: func(cmd *cobra.Command, args []string) {
		listDrawnCards()
	},
}

func init() {
	RootCmd.AddCommand(exitCmd)
	RootCmd.AddCommand(drawCardCmd)
	RootCmd.AddCommand(listCmd)
}

func listDrawnCards() {
	mu.Lock()
	defer mu.Unlock()
	if len(spread) == 0 {
		fmt.Println("Noch keine Karten gezogen.")
		return
	}
	fmt.Println("Gezogene Karten:")
	for i, card := range spread {
		seite := "Hell"
		if !card.Aufrecht {
			seite = "Dunkel"
		}
		fmt.Printf("%d. %s (%s) - %s\n", i+1, card.Tier, card.Ohtek, seite)
	}
}

var drawCardCmd = &cobra.Command{
	Use:   "draw-card",
	Short: "Eine Bazaarat-Karte ziehen",
	Run: func(cmd *cobra.Command, args []string) {
		userName := "admin"
		question := ""
		if len(args) > 0 {
			question = args[0]
		}
		_, err := drawRandomCard(userName, question)
		if err != nil {
			log.Printf("Fehler beim Ziehen: %v", err)
		}
	},
}

var exitCmd = &cobra.Command{
	Use:     "exit",
	Aliases: []string{"q", "Q", "bye"},
	Short:   "Ernest beenden",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Tschuess!")
		os.Exit(0)
	},
}

func Execute() {
	if err := RootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// BazaaratCard represents a single card from the deck
type BazaaratCard struct {
	Nr       string `json:"nr"`
	Tier     string `json:"tier"`
	Ohtek    string `json:"ohtek"`
	Group    string `json:"group"`
	IsDragon bool   `json:"is_dragon"`
	Image    string `json:"image"`
	Hell     struct {
		Verb   string `json:"verb"`
		Spruch string `json:"spruch"`
	} `json:"hell"`
	Dunkel *struct {
		Verb   string `json:"verb"`
		Spruch string `json:"spruch"`
	} `json:"dunkel"`
}

// DrawnCard is a card that has been drawn in a session
type DrawnCard struct {
	BazaaratCard
	Aufrecht      bool   `json:"aufrecht"` // true = hell, false = dunkel
	UserName      string `json:"user_name"`
	Question      string `json:"question"`
	SequenceIndex int    `json:"sequence_index"`
}

var (
	deck      []BazaaratCard
	spread    []DrawnCard
	mu        sync.Mutex
	clients   = make(map[chan DrawnCard]bool)
	clientsMu sync.Mutex
	xlsxFile  = "cards.xlsx" // same convention as bzcsimple
)

func init() {
	RootCmd.PersistentFlags().StringVar(&xlsxFile, "deck", "cards.xlsx", "Pfad zur Excel-Datei mit den Karten")
}

func loadDeck() error {
	mu.Lock()
	defer mu.Unlock()

	if len(deck) > 0 {
		return nil
	}

	if err := loadDeckFromXLSX(xlsxFile); err != nil {
		return fmt.Errorf("Excel-Laden fehlgeschlagen: %v", err)
	}

	fmt.Printf("Stapel geladen: %d Karten\n", len(deck))
	return nil
}

func shuffleDeck() []BazaaratCard {
	shuffled := make([]BazaaratCard, len(deck))
	copy(shuffled, deck)
	rand.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})
	return shuffled
}

func drawRandomCard(userName string, question string) (DrawnCard, error) {
	if err := loadDeck(); err != nil {
		return DrawnCard{}, err
	}

	mu.Lock()
	defer mu.Unlock()

	// Reshuffle if deck is empty
	if len(available) == 0 {
		available = shuffleDeck()
		fmt.Printf("Stapel neu gemischt: %d Karten\n", len(available))
	}

	card := available[0]
	available = available[1:]

	// Determine hell/dunkel - dragons are always hell
	aufrecht := true
	if !card.IsDragon {
		aufrecht = rand.Intn(2) == 1
	}

	drawn := DrawnCard{
		BazaaratCard:  card,
		Aufrecht:      aufrecht,
		UserName:      userName,
		Question:      question,
		SequenceIndex: len(spread) + 1,
	}

	spread = append(spread, drawn)

	// Broadcast to SSE clients
	clientsMu.Lock()
	for clientChan := range clients {
		select {
		case clientChan <- drawn:
		default:
			// client channel full, skip
		}
	}
	clientsMu.Unlock()

	seite := "Hell"
	if !aufrecht {
		seite = "Dunkel"
	}
	fmt.Printf("Gezogen: %s (%s) - %s\n", card.Tier, card.Ohtek, seite)
	if userName != "" {
		fmt.Printf("  Spieler: %s\n", userName)
	}
	if question != "" {
		fmt.Printf("  Frage: %s\n", question)
	}

	return drawn, nil
}

var available []BazaaratCard
