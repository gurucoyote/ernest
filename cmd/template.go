package cmd

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"sync"
	"text/template"
)

// PageData holds all dynamic values injected into the room index page.
// Every field here replaces a former strings.Replace call.
// Fields are plain strings inserted raw by text/template (no auto-escaping).
type PageData struct {
	BasePath         string // string literal inside JS, e.g. "/ernest"
	RoomPath         string // string literal inside JS, e.g. "/bazaarat/default"
	RoomAuthRequired string // "true" or "false" raw JS literal
	AdminLoggedIn    string // "true" or "false" raw JS literal
	RoomExists       string // "true" or "false" raw JS literal
	DeckIDsJSON      string // pre-marshalled JSON array like ["bazaarat"]
	DeckConfigJSON   string // pre-marshalled JSON object
	DeckID           string // deck id, used for deck-specific controls
	DeckName         string // HTML-escaped deck name for title and heading
	PageTitle        string // HTML-escaped page title: deck and room
	Heading          string // HTML-escaped h1: deck and room
}

// roomTmpl is the parsed template, initialised once at server start.
var roomTmpl *template.Template

// parseRoomTemplate parses the embedded index.html as a Go template.
// Must be called once after the embed FS is available (i.e. at init or server start).
func parseRoomTemplate(fsys fs.FS) error {
	var err error
	roomTmpl, err = template.New("index.html").ParseFS(fsys, "index.html")
	return err
}

// renderRoomIndex executes the parsed template with the given PageData and writes to w.
func renderRoomIndex(w http.ResponseWriter, data PageData) error {
	if roomTmpl == nil {
		return fmt.Errorf("room template not parsed")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return roomTmpl.Execute(w, data)
}

// RoomsPageData holds the values for the entry page that lists every room.
// Values inserted by text/template are plain strings without auto-escaping, so
// everything that comes from user input (deck, room) is escaped in the handler.
type RoomsPageData struct {
	BasePath      string
	DeckGroups    []DeckGroup
	AdminLoggedIn bool
	AdminEntry    string // link into the admin area, "" to hide it
}

// DeckGroup is one deck heading on the entry page with its rooms.
type DeckGroup struct {
	Name  string
	Rooms []RoomRow
}

// RoomRow is a single room entry on the entry page.
type RoomRow struct {
	ID        string
	Link      string
	SecretSet bool
}

// roomsTmpl is the parsed template for the entry page. It is written once,
// through ensureRoomsTemplate, so two concurrent first requests cannot parse
// into the same variable at the same time.
var roomsTmpl *template.Template

var (
	roomsTmplOnce sync.Once
	roomsTmplErr  error
)

// ensureRoomsTemplate parses the entry page exactly once, whoever asks first.
func ensureRoomsTemplate() error {
	roomsTmplOnce.Do(func() {
		roomsTmplErr = parseRoomsTemplate(templateFS)
	})
	return roomsTmplErr
}

// parseRoomsTemplate parses the embedded rooms.html as a Go template.
func parseRoomsTemplate(fsys fs.FS) error {
	var err error
	roomsTmpl, err = template.New("rooms.html").ParseFS(fsys, "rooms.html")
	return err
}

// renderRoomsPage executes the parsed entry-page template.
func renderRoomsPage(w http.ResponseWriter, data RoomsPageData) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return roomsTmpl.Execute(w, data)
}

// marshalJSON is a small helper that returns the JSON representation of v,
// or fallback on error.
func marshalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// boolToJS converts a Go bool to a JS "true" or "false" string literal.
func boolToJS(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
