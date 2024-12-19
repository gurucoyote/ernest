package cmd

import (
    "fmt"
    "encoding/json"
    "log"
    "net/http"

    "github.com/spf13/cobra"
)

var clients = make(map[chan Card]bool)

var port int

var serveCmd = &cobra.Command{
    Use:   "serve",
    Short: "Start an HTTP server",
    Run: func(cmd *cobra.Command, args []string) {
        go startServer()
    },
}

func sseHandler(w http.ResponseWriter, r *http.Request) {
    log.Println("New client connected")

    // Set headers for SSE
    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("Connection", "keep-alive")

    // Create a channel to detect client disconnection
    clientGone := w.(http.CloseNotifier).CloseNotify()

    // Check if the client requested all events
    if r.URL.Query().Get("events") == "all" {
        // Send all previously drawn cards to the new client
        for _, card := range spread {
            _, err := fmt.Fprintf(w, "data: {\"card_name\": \"%s\", \"drawn_position\": \"%s\", \"sequence_index\": %d, \"text_normal\": \"%s\", \"text_reversed\": \"%s\", \"image_url\": \"%s\"}\n\n", card.CardName, card.DrawnPosition, card.SequenceIndex, card.TextNormal, card.TextReversed, card.ImageURL)
            if err != nil {
                return
            }
        }
        w.(http.Flusher).Flush()
    }
    w.(http.Flusher).Flush()

    // Create a channel for this client
    clientChan := make(chan Card)
    clients[clientChan] = true

    go func() {
        <-clientGone
        log.Println("Client disconnected")
        delete(clients, clientChan)
        close(clientChan)
    }()

    for card := range clientChan {
        _, err := fmt.Fprintf(w, "data: {\"card_name\": \"%s\", \"drawn_position\": \"%s\", \"sequence_index\": %d, \"text_normal\": \"%s\", \"text_reversed\": \"%s\", \"image_url\": \"%s\"}\n\n", card.CardName, card.DrawnPosition, card.SequenceIndex, card.TextNormal, card.TextReversed, card.ImageURL)
        if err != nil {
            return
        }
        w.(http.Flusher).Flush()
    }
}

func init() {
    RootCmd.AddCommand(serveCmd)
    serveCmd.Flags().IntVarP(&port, "port", "p", 8080, "Port to run the HTTP server on")
}

func startServer() {
    http.HandleFunc("/events", sseHandler)
    http.HandleFunc("/draw-card", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
            http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
            return
        }

        // Parse form data
        if err := r.ParseForm(); err != nil {
            http.Error(w, "Failed to parse form", http.StatusBadRequest)
            return
        }

        userName := r.FormValue("username")
        question := r.FormValue("question")

        card := drawRandomCard(userName, question)

        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(card)
    })

    http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        fmt.Fprintln(w, "<html><body><h1>Welcome to the Tarot App!</h1>")
        fmt.Fprintln(w, "<h2>Drawn Cards:</h2><ul>")
        fmt.Fprintln(w, "</ul>")
        fmt.Fprintln(w, `<script>
            if (!window.eventSourceInitialized) {
                // Fetch all previously drawn cards
                fetch('/events?events=all')
                    .then(response => response.body)
                    .then(rb => {
                        const reader = rb.getReader();
                        return new ReadableStream({
                            start(controller) {
                                function push() {
                                    reader.read().then(({ done, value }) => {
                                        if (done) {
                                            controller.close();
                                            return;
                                        }
                                        const text = new TextDecoder().decode(value);
                                        const lines = text.trim().split('\n');
                                        lines.forEach(line => {
                                            if (line.startsWith('data: ')) {
                                                const data = JSON.parse(line.slice(6));
                                                const newElement = document.createElement('li');
                                                newElement.textContent = "x" + data.sequence_index + " " + data.card_name + " (" + data.drawn_position + ") " + (data.drawn_position === "Normal" ? data.text_normal : data.text_reversed);
                                                document.querySelector('ul').appendChild(newElement);
                                            }
                                        });
                                        push();
                                    });
                                }
                                push();
                            }
                        })
                    });

                // Set up a persistent connection for new card events
                const eventSource = new EventSource('/events');
                eventSource.onmessage = function(event) {
                    const data = JSON.parse(event.data);
                    const newElement = document.createElement('li');
                    newElement.textContent = data.sequence_index + " " + data.card_name + " (" + data.drawn_position + ") " + (data.drawn_position === "Normal" ? data.text_normal : data.text_reversed);
                    document.querySelector('ul').appendChild(newElement);
                };
                eventSource.onerror = function(error) {
                    console.error('EventSource failed:', error);
                };

                window.eventSourceInitialized = true;
            }
        </script>
        <form id="drawCardForm">
            <button type="submit">Draw</button>
        </form>
        <script>
            document.getElementById('drawCardForm').addEventListener('submit', function(event) {
                event.preventDefault();
                fetch('/draw-card', {
                    method: 'POST'
                })
                .then(response => {
                    if (!response.ok) {
                        throw new Error('Network response was not ok');
                    }
                })
                .catch(error => console.error('Error drawing card:', error));
            });
        </script>
        </body></html>`)
    })

    addr := fmt.Sprintf(":%d", port)
    fmt.Printf("Starting server on port %d...\n", port)
    if err := http.ListenAndServe(addr, nil); err != nil {
        log.Fatalf("Failed to start server: %v", err)
    }
}
