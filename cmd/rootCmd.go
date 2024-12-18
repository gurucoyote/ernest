package cmd

import (
    "encoding/json"
    "fmt"
    "log"
    "math/rand"
    "os"
    "time"

    "github.com/spf13/cobra"
)

var RootCmd = &cobra.Command{
    Use:   "tarotapp",
    Short: "TarotApp is a CLI for drawing tarot cards",
    Run: func(cmd *cobra.Command, args []string) {
        fmt.Println("Welcome to TarotApp!")
        fmt.Println("Use 'draw-card' to draw a random tarot card.")
    },
}

var drawCardCmd = &cobra.Command{
    Use:   "draw-card",
    Short: "Draw a random tarot card",
    Run: func(cmd *cobra.Command, args []string) {
        drawRandomCard()
    },
}

func init() {
    RootCmd.AddCommand(exitCmd)
    RootCmd.AddCommand(drawCardCmd)
}

func init() {
	RootCmd.AddCommand(exitCmd)
}
func Execute() {
    if err := RootCmd.Execute(); err != nil {
        fmt.Println(err)
        os.Exit(1)
    }
}

func drawRandomCard() {
    file, err := os.Open("tarot_major_arcana.json")
    if err != nil {
        log.Fatalf("Failed to open JSON file: %v", err)
    }
    defer file.Close()

    var cards []struct {
        CardID      int    `json:"card_id"`
        CardName    string `json:"card_name"`
        TextNormal  string `json:"text_normal"`
        TextReversed string `json:"text_reversed"`
        ImageURL    string `json:"image_url"`
    }

    if err := json.NewDecoder(file).Decode(&cards); err != nil {
        log.Fatalf("Failed to decode JSON: %v", err)
    }

    rand.Seed(time.Now().UnixNano())
    card := cards[rand.Intn(len(cards))]

    fmt.Printf("Card Drawn: %s\n", card.CardName)
    if rand.Intn(2) == 0 {
        fmt.Printf("Description (Normal): %s\n", card.TextNormal)
    } else {
        fmt.Printf("Description (Reversed): %s\n", card.TextReversed)
    }
    fmt.Printf("Image URL: %s\n", card.ImageURL)
}
var exitCmd = &cobra.Command{
	Use:     "exit",
	Aliases: []string{"q", "Q", "bye"},
	Short:   "Exit the application",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Goodbye!")
		os.Exit(0)
	},
}
