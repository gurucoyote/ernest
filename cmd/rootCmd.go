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

var listCmd = &cobra.Command{
    Use:   "list",
    Short: "List all drawn cards",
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
    if len(spread) == 0 {
        fmt.Println("No cards have been drawn yet.")
        return
    }
    fmt.Println("Drawn Cards:")
    for i, card := range spread {
        fmt.Printf("%d. %s (%s)\n", i+1, card.CardName, card.DrawnPosition)
    }
}

var drawCardCmd = &cobra.Command{
    Use:   "draw-card",
    Short: "Draw a random tarot card",
    Run: func(cmd *cobra.Command, args []string) {
        userName := "admin"
        question := ""
        if len(args) > 0 {
            question = args[0]
        }
        drawRandomCard(userName, question)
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

type Card struct {
    CardID      int    `json:"card_id"`
    CardName    string `json:"card_name"`
    TextNormal  string `json:"text_normal"`
    TextReversed string `json:"text_reversed"`
    ImageURL    string `json:"image_url"`
    UserName      string `json:"user_name"`
    Question      string `json:"question"`
    DrawnPosition string `json:"drawn_position"`
    SequenceIndex int    `json:"sequence_index"`
}

var availableCards []Card
var spread []Card

func drawRandomCard(userName string, question string) Card {
    if len(availableCards) == 0 {
        file, err := os.Open("tarot_major_arcana.json")
        if err != nil {
            log.Fatalf("Failed to open JSON file: %v", err)
        }
        defer file.Close()

        if err := json.NewDecoder(file).Decode(&availableCards); err != nil {
            log.Fatalf("Failed to decode JSON: %v", err)
        }
        fmt.Printf("Shuffling the deck... %d cards added.\n", len(availableCards))
    }

    rand.Seed(time.Now().UnixNano())
    index := rand.Intn(len(availableCards))
    card := availableCards[index]

    // Remove the drawn card from available cards
    availableCards = append(availableCards[:index], availableCards[index+1:]...)

    // Determine the drawn position
    drawnPosition := "Normal"
    if rand.Intn(2) == 1 {
        drawnPosition = "Reversed"
    }

    // Optionally log the user and question
    if userName != "" {
        fmt.Printf("User: %s\n", userName)
    }
    if question != "" {
        fmt.Printf("Question: %s\n", question)
    }

    // Add the card to the spread
    card.DrawnPosition = drawnPosition
    card.SequenceIndex = len(spread) + 1
    card.UserName = userName
    card.Question = question
    spread = append(spread, card)

    // Signal that a card has been drawn with the card data
    for clientChan := range clients {
        clientChan <- card
    }

    fmt.Printf("Card Drawn: %s\n", card.CardName)
    if drawnPosition == "Normal" {
        fmt.Printf("Description (Normal): %s\n", card.TextNormal)
    } else {
        fmt.Printf("Description (Reversed): %s\n", card.TextReversed)
    }
    // fmt.Printf("Image URL: %s\n", card.ImageURL)
    return card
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
