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
	Short: "Ernest - Draw Bazaarat cards",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Welcome to Ernest! Draw Bazaarat cards.")
		fmt.Println("Use 'draw-card' to draw, 'list' for drawn cards, 'serve' for the web server.")
	},
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "Show all drawn cards",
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
		fmt.Println("No cards drawn yet.")
		return
	}
	fmt.Println("Drawn cards:")
	for i, card := range spread {
		side := "Bright"
		if !card.Aufrecht {
			side = "Dark"
		}
		fmt.Printf("%d. %s (%s) - %s\n", i+1, card.Tier, card.Ohtek, side)
	}
}

var drawCardCmd = &cobra.Command{
	Use:   "draw-card",
	Short: "Draw a Bazaarat card",
	Run: func(cmd *cobra.Command, args []string) {
		userName := "admin"
		question := ""
		if len(args) > 0 {
			question = args[0]
		}
		_, err := drawRandomCard(userName, question)
		if err != nil {
			log.Printf("Error drawing: %v", err)
		}
	},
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
	RootCmd.PersistentFlags().StringVar(&xlsxFile, "deck", "cards.xlsx", "Path to the Excel file containing the cards")
}

func loadDeck() error {
	mu.Lock()
	defer mu.Unlock()

	if len(deck) > 0 {
		return nil
	}

	if err := loadDeckFromXLSX(xlsxFile); err != nil {
		return fmt.Errorf("failed to load Excel: %v", err)
	}

	fmt.Printf("Deck loaded: %d cards\n", len(deck))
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
		fmt.Printf("Deck reshuffled: %d cards\n", len(available))
	}

	card := available[0]
	available = available[1:]

	// Determine bright/dark - dragons are always bright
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

	side := "Bright"
	if !aufrecht {
		side = "Dark"
	}
	fmt.Printf("Drawn: %s (%s) - %s\n", card.Tier, card.Ohtek, side)
	if userName != "" {
		fmt.Printf("  Player: %s\n", userName)
	}
	if question != "" {
		fmt.Printf("  Question: %s\n", question)
	}

	return drawn, nil
}

var available []BazaaratCard
