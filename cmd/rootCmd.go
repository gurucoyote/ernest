package cmd

import (
	"fmt"
	"log"
	"os"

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
	if err := initManager(); err != nil {
		log.Printf("Error initializing manager: %v", err)
		return
	}
	cards := manager.ListDrawnCards("bazaarat/default")
	if len(cards) == 0 {
		fmt.Println("No cards drawn yet.")
		return
	}
	fmt.Println("Drawn cards:")
	for i, card := range cards {
		side := "Bright"
		if card.Orientation == "reversed" {
			side = "Dark"
		}
		fmt.Printf("%d. %s (%s) - %s\n", i+1, card.Name, card.Number, side)
	}
}

var drawCardCmd = &cobra.Command{
	Use:   "draw-card",
	Short: "Draw a Bazaarat card",
	Run: func(cmd *cobra.Command, args []string) {
		if err := initManager(); err != nil {
			log.Printf("Error initializing manager: %v", err)
			return
		}
		userName := "admin"
		question := ""
		if len(args) > 0 {
			question = args[0]
		}
		_, err := manager.DrawCard("bazaarat/default", userName, question)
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

var (
	manager  *RoomManager
	xlsxFile = "cards.xlsx"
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
		return fmt.Errorf("failed to load deck: %v", err)
	}
	manager.RegisterDeck("bazaarat", cards, config)
	if err := manager.CreateRoom("default", "bazaarat"); err != nil {
		return fmt.Errorf("failed to create default room: %v", err)
	}
	fmt.Printf("Deck loaded: %d cards\n", len(cards))
	return nil
}
