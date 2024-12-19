package cmd

import (
    "fmt"
    "time"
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

func sseHandler(w http.ResponseWriter, r *http.Request) {
    // Set headers for SSE
    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("Connection", "keep-alive")

    // Create a channel to detect client disconnection
    clientGone := w.(http.CloseNotifier).CloseNotify()

    for {
        select {
        case <-clientGone:
            log.Println("Client disconnected")
            return
        default:
            // Send the current number of drawn cards
            _, err := fmt.Fprintf(w, "data: %d\n\n", len(spread))
            if err != nil {
                return
            }
            w.(http.Flusher).Flush()
            // Sleep for a while before sending the next update
            time.Sleep(1 * time.Second)
        }
    }
}

func init() {
    RootCmd.AddCommand(serveCmd)
    serveCmd.Flags().IntVarP(&port, "port", "p", 8080, "Port to run the HTTP server on")
}

func startServer() {
    http.HandleFunc("/events", sseHandler)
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
