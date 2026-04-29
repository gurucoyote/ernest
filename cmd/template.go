package cmd

import (
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
)

// PageData holds all dynamic values injected into the room index page.
// Every field here replaces a former strings.Replace call.
// Fields typed as template.JS are inserted raw into <script> blocks
// without HTML-escaping (html/template trusts template.JS values).
type PageData struct {
	BasePath         template.JS // string literal inside JS, e.g. "/ernest"
	RoomPath         template.JS // string literal inside JS, e.g. "/bazaarat/default"
	RoomAuthRequired template.JS // "true" or "false" raw JS literal
	AdminLoggedIn    template.JS // "true" or "false" raw JS literal
	RoomExists       template.JS // "true" or "false" raw JS literal
	DeckIDsJSON      template.JS // pre-marshalled JSON array like ["bazaarat"]
	DeckConfigJSON   template.JS // pre-marshalled JSON object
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
func marshalJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// boolToJS converts a Go bool to a template.JS "true" or "false".
func boolToJS(b bool) template.JS {
	if b {
		return "true"
	}
	return "false"
}
