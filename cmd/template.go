package cmd

import (
	"encoding/json"
	"io/fs"
	"net/http"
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
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return roomTmpl.Execute(w, data)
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
