package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAdminCreateRejectsTheLegacyDefaultRoom pins the backward-compat guard:
// an old database carries the room under the bare key "default", and the same
// room must not be created a second time under "bazaarat/default". Without the
// guard the board exists twice and a draw lands in the wrong one.
func TestAdminCreateRejectsTheLegacyDefaultRoom(t *testing.T) {
	m := NewRoomManager()
	m.RegisterDeck("bazaarat", []Card{
		{ID: "01", Number: "01", Name: "Eins"},
		{ID: "02", Number: "02", Name: "Zwei"},
	}, DeckConfig{Name: "Bazaarat"})
	if err := m.LoadRooms(context.Background(), []LoadedRoomState{
		{RoomKey: "default", DeckID: "bazaarat", RoomID: "default"},
	}); err != nil {
		t.Fatalf("load legacy room: %v", err)
	}
	if m.GetRoom("default") == nil {
		t.Fatal("legacy room was not loaded")
	}

	prevBase := basePath
	basePath = ""
	t.Cleanup(func() { basePath = prevBase })
	srv := &Server{manager: m}
	mux := newMux(srv, "")

	body := `{"room_id":"default","deck_id":"bazaarat"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/room/create", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, http.StatusConflict, rec.Body.String())
	}
	if m.GetRoom("bazaarat/default") != nil {
		t.Error("the duplicate room was created anyway")
	}
}

// TestValidateDeckCommandReportsCounts pins the operator-facing summary: the
// exit relies on the returned error, and a single finding must not be reported
// in the plural.
func TestValidateDeckCommandReportsCounts(t *testing.T) {
	cases := []struct {
		name  string
		cards []map[string]string
		want  string
	}{
		{
			name: "one problem",
			cards: []map[string]string{
				{"id": "ace", "name": "Ace", "image": "/cards/probe/ace.png"},
				{"id": "ace", "name": "Ace again", "image": "/cards/probe/ace.png"},
			},
			want: "1 problem",
		},
		{
			name: "two problems",
			cards: []map[string]string{
				{"id": "ace", "name": "Ace", "image": "/cards/probe/ace.png"},
				{"id": "ace", "name": "Ace again", "image": "/cards/probe/ace.png"},
				{"id": "king", "name": "King", "image": "/cards/probe/king.png"},
				{"id": "king", "name": "King again", "image": "/cards/probe/king.png"},
			},
			want: "2 problems",
		},
	}

	prevRoot := deckImageRoot
	t.Cleanup(func() { deckImageRoot = prevRoot })

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			deckPath, imageRoot := writeProbeDeck(t, dir, c.cards)
			for _, card := range c.cards {
				touchImage(t, imageRoot, card["image"])
			}
			deckImageRoot = imageRoot

			err := validateDeckCmd.RunE(validateDeckCmd, []string{deckPath})
			if err == nil {
				t.Fatalf("validate-deck returned no error, want %q", c.want)
			}
			msg := err.Error()
			if !strings.Contains(msg, c.want) {
				t.Errorf("error = %q, want it to contain %q", msg, c.want)
			}
			if c.want == "1 problem" && strings.Contains(msg, "1 problems") {
				t.Errorf("error = %q reports a single finding in the plural", msg)
			}
		})
	}

	t.Run("clean deck", func(t *testing.T) {
		dir := t.TempDir()
		deckPath, imageRoot := writeProbeDeck(t, dir, []map[string]string{
			{"id": "ace", "name": "Ace", "image": "/cards/probe/ace.png"},
		})
		touchImage(t, imageRoot, "/cards/probe/ace.png")
		deckImageRoot = imageRoot

		if err := validateDeckCmd.RunE(validateDeckCmd, []string{deckPath}); err != nil {
			t.Fatalf("clean deck reported %v, want no error", err)
		}
	})
}
