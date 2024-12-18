package cmd

import (
    "fmt"
    "log"
    "net/http"

    "github.com/spf13/cobra"
)

var port int

var serveCmd = &cobra.Command{
    Use:   "serve",
    Short: "Start an HTTP server",
    Run: func(cmd *cobra.Command, args []string) {
        go startServer()
    },
}

func init() {
    RootCmd.AddCommand(serveCmd)
    serveCmd.Flags().IntVarP(&port, "port", "p", 8080, "Port to run the HTTP server on")
}

func startServer() {
    http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        fmt.Fprintln(w, "<html><body><h1>Welcome to the Tarot App!</h1>")
        fmt.Fprintln(w, "<h2>Drawn Cards:</h2><ul>")
        if len(spread) == 0 {
            fmt.Fprintln(w, "<li>No cards have been drawn yet.</li>")
        } else {
            for i, card := range spread {
                fmt.Fprintf(w, "<li>%d. %s (%s)</li>", i+1, card.CardName, card.DrawnPosition)
            }
        }
        fmt.Fprintln(w, "</ul></body></html>")
    })

    addr := fmt.Sprintf(":%d", port)
    fmt.Printf("Starting server on port %d...\n", port)
    if err := http.ListenAndServe(addr, nil); err != nil {
        log.Fatalf("Failed to start server: %v", err)
    }
}
