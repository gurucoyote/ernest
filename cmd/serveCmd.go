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
	    // TODO: use generic json marshalling instead of  this  Prinf statement
        _, err := fmt.Fprintf(w, "data: {\"card_id\": %d, \"card_name\": \"%s\", \"text_normal\": \"%s\", \"text_reversed\": \"%s\", \"image_url\": \"%s\", \"UserName\": \"%s\", \"Question\": \"%s\", \"drawn_position\": \"%s\", \"sequence_index\": %d}\n\n", card.CardID, card.CardName, card.TextNormal, card.TextReversed, card.ImageURL, card.UserName, card.Question, card.DrawnPosition, card.SequenceIndex)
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
    http.HandleFunc("/drawncards", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
	// TODO: why are we using a Map here, instead of a proper go struct?
        var cards []map[string]interface{}
        for _, card := range spread {
            cardMap := map[string]interface{}{
                "card_id":        card.CardID,
                "card_name":      card.CardName,
                "text_normal":    card.TextNormal,
                "text_reversed":  card.TextReversed,
                "image_url":      card.ImageURL,
                "UserName":      card.UserName,
                "Question":       card.Question,
                "drawn_position": card.DrawnPosition,
                "sequence_index": card.SequenceIndex,
            }
            cards = append(cards, cardMap)
        }
        json.NewEncoder(w).Encode(cards)
    })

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
        Question := r.FormValue("Question")

        card := drawRandomCard(userName, Question)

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
                fetch('/drawncards')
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
                                        const data = JSON.parse(text);
                                        data.forEach(card => {
                                            const newElement = document.createElement('li');
                                            newElement.innerHTML = card.UserName + ": " + card.Question + "<br />" + card.sequence_index + " " + card.card_name + " (" + card.drawn_position + ") " + (card.drawn_position === "Normal" ? card.text_normal : card.text_reversed);
                                            document.querySelector('ul').appendChild(newElement);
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
                    newElement.innerHTML = data.UserName + ": " + data.Question + "<br />" + data.sequence_index + " " + data.card_name + " (" + data.drawn_position + ") " + (data.drawn_position === "Normal" ? data.text_normal : data.text_reversed);
                    document.querySelector('ul').appendChild(newElement);
                };
                eventSource.onerror = function(error) {
                    console.error('EventSource failed:', error);
                };

                window.eventSourceInitialized = true;
            }
        </script>
        <form id="drawCardForm">
            <label for="userName">User Name (required):</label>
            <input type="text" id="userName" name="userName" required>
            <label for="Question">Question (optional):</label>
            <input type="text" id="Question" name="Question">
            <button type="submit">Draw</button>
        </form>
        <script>
            document.getElementById('drawCardForm').addEventListener('submit', function(event) {
                event.preventDefault();
                const userName = document.getElementById('userName').value;
                const Question = document.getElementById('Question').value;
                const formData = new URLSearchParams();
                formData.append('username', userName);
                formData.append('Question', Question);

                fetch('/draw-card', {
                    method: 'POST',
                    body: formData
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
