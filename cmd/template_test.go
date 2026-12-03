package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRoomTemplate(t *testing.T) {
	// Parsing the embedded template must succeed
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate failed: %v", err)
	}
	if roomTmpl == nil {
		t.Fatal("roomTmpl is nil after parsing")
	}
}

func TestRenderRoomIndex_AllFields(t *testing.T) {
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:         "/ernest",
		RoomPath:         "/bazaarat/default",
		RoomAuthRequired: "false",
		AdminLoggedIn:    "true",
		RoomExists:       "true",
		DeckIDsJSON:      `["bazaarat"]`,
		DeckConfigJSON:   `{"has_orientations":true,"labels":{"upright":"Hell","reversed":"Dunkel"}}`,
		DeckName:         "Bazaarat",
		PageTitle:        "Ernest - Bazaarat - default",
		Heading:          "Bazaarat - default",
	}

	w := httptest.NewRecorder()
	if err := renderRoomIndex(w, data); err != nil {
		t.Fatalf("renderRoomIndex: %v", err)
	}

	body := w.Body.String()

	// Check Content-Type header
	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}

	// Check every template substitution
	checks := []struct {
		want string
		desc string
	}{
		{`const BASE_PATH = "/ernest";`, "BasePath"},
		{`const ROOM_PATH = "/bazaarat/default";`, "RoomPath"},
		{"const ROOM_AUTH_REQUIRED = false;", "RoomAuthRequired"},
		{"const ADMIN_LOGGED_IN = true;", "AdminLoggedIn"},
		{"const ROOM_EXISTS = true;", "RoomExists"},
		{`const DECK_IDS = ["bazaarat"];`, "DeckIDs"},
		{`let DECK_CONFIG = {"has_orientations":true,"labels":{"upright":"Hell","reversed":"Dunkel"}};`, "DeckConfig"},
		{`<title>Ernest - Bazaarat - default</title>`, "PageTitle"},
		{`<h1>Bazaarat - default</h1>`, "Heading"},
	}

	for _, c := range checks {
		if !strings.Contains(body, c.want) {
			t.Errorf("%s: template output does not contain %q", c.desc, c.want)
		}
	}
}

func TestRenderRoomIndex_RoomAuthRequired(t *testing.T) {
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:         "",
		RoomPath:         "/bazaarat/secretroom",
		RoomAuthRequired: "true",
		AdminLoggedIn:    "false",
		RoomExists:       "true",
		DeckIDsJSON:      "[]",
		DeckConfigJSON:   "{}",
	}

	w := httptest.NewRecorder()
	if err := renderRoomIndex(w, data); err != nil {
		t.Fatalf("renderRoomIndex: %v", err)
	}

	body := w.Body.String()

	if !strings.Contains(body, "const ROOM_AUTH_REQUIRED = true;") {
		t.Error("ROOM_AUTH_REQUIRED should be true")
	}
	if !strings.Contains(body, "const ADMIN_LOGGED_IN = false;") {
		t.Error("ADMIN_LOGGED_IN should be false")
	}
}

func TestRenderRoomIndex_RoomDoesNotExist(t *testing.T) {
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:       "/ernest",
		RoomPath:       "/bazaarat/nonexistent",
		RoomExists:     "false",
		DeckIDsJSON:    "[]",
		DeckConfigJSON: "{}",
	}

	w := httptest.NewRecorder()
	if err := renderRoomIndex(w, data); err != nil {
		t.Fatalf("renderRoomIndex: %v", err)
	}

	body := w.Body.String()

	if !strings.Contains(body, "const ROOM_EXISTS = false;") {
		t.Error("ROOM_EXISTS should be false")
	}
}

func TestRenderRoomIndex_NoBasePath(t *testing.T) {
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:       "",
		RoomPath:       "/bazaarat/default",
		DeckIDsJSON:    "[]",
		DeckConfigJSON: "{}",
	}

	w := httptest.NewRecorder()
	if err := renderRoomIndex(w, data); err != nil {
		t.Fatalf("renderRoomIndex: %v", err)
	}

	body := w.Body.String()

	if !strings.Contains(body, `const BASE_PATH = "";`) {
		t.Error("BASE_PATH should be empty string")
	}
}

func TestMarshalJSON(t *testing.T) {
	tests := []struct {
		input    any
		expected string
	}{
		{map[string]string{"a": "b"}, `{"a":"b"}`},
		{[]string{"x"}, `["x"]`},
		{nil, "null"},
	}
	for _, tc := range tests {
		got := marshalJSON(tc.input)
		if got != tc.expected {
			t.Errorf("marshalJSON(%v) = %q, want %q", tc.input, got, tc.expected)
		}
	}
}

func TestBoolToJS(t *testing.T) {
	if boolToJS(true) != "true" {
		t.Error("boolToJS(true) should be 'true'")
	}
	if boolToJS(false) != "false" {
		t.Error("boolToJS(false) should be 'false'")
	}
}

func TestRenderRoomIndex_NoStalePlaceholders(t *testing.T) {
	// Ensure no old placeholder patterns survive rendering
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:       "/ernest",
		RoomPath:       "/bazaarat/default",
		DeckIDsJSON:    "[]",
		DeckConfigJSON: "{}",
	}

	w := httptest.NewRecorder()
	if err := renderRoomIndex(w, data); err != nil {
		t.Fatalf("renderRoomIndex: %v", err)
	}

	body := w.Body.String()

	// None of these stale patterns should appear
	stale := []string{
		"=***",
		"{{.",
	}
	for _, s := range stale {
		if strings.Contains(body, s) {
			for line := range strings.SplitSeq(body, "\n") {
				if strings.Contains(line, s) {
					t.Errorf("Stale pattern %q found in output: %q", s, strings.TrimSpace(line))
				}
			}
		}
	}
}

// Verify the template still produces valid HTML with a realistic full-data scenario
func TestRenderRoomIndex_FullIntegration(t *testing.T) {
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:         "/ernest",
		RoomPath:         "/bazaarat/sr26",
		RoomAuthRequired: "true",
		AdminLoggedIn:    "true",
		RoomExists:       "true",
		DeckIDsJSON:      `["bazaarat","other_deck"]`,
		DeckConfigJSON:   `{"has_orientations":true,"fields":["tier","ohtek","hell","dunkel","is_dragon"],"labels":{"upright":"Hell","reversed":"Dunkel"}}`,
	}

	w := httptest.NewRecorder()
	if err := renderRoomIndex(w, data); err != nil {
		t.Fatalf("renderRoomIndex: %v", err)
	}

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	body := w.Body.String()

	// The page should contain actual JS logic, not just constants
	jsMarkers := []string{
		"function drawCard()",
		"function shuffleDeck()",
		"function addCardToHand(card)",
		"evtSource",
	}
	for _, marker := range jsMarkers {
		if !strings.Contains(body, marker) {
			t.Errorf("Full page missing JS marker: %q", marker)
		}
	}

	// The page should contain CSS
	if !strings.Contains(body, "card-wrapper") {
		t.Error("Full page missing CSS class card-wrapper")
	}

	// The page should contain HTML structure
	if !bytes.Contains(w.Body.Bytes(), []byte("<!DOCTYPE html>")) {
		t.Error("Full page missing DOCTYPE")
	}
}

func TestRenderRoomIndex_CreateRoomOverlayUsesConsistentSecretFieldID(t *testing.T) {
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:       "/ernest",
		RoomPath:       "/bazaarat/nonexistent",
		RoomExists:     "false",
		DeckIDsJSON:    `[]`,
		DeckConfigJSON: `{}`,
	}

	w := httptest.NewRecorder()
	if err := renderRoomIndex(w, data); err != nil {
		t.Fatalf("renderRoomIndex: %v", err)
	}

	body := w.Body.String()
	if !strings.Contains(body, "overlayCreateRoomSecret") {
		t.Fatal("overlay secret field id should be present in rendered template")
	}

	start := strings.Index(body, "function createRoom() {")
	if start < 0 {
		t.Fatal("function createRoom() not found")
	}
	end := strings.Index(body[start:], "function removeOverlay() {")
	if end < 0 {
		t.Fatal("function removeOverlay() not found after createRoom()")
	}
	createRoomBlock := body[start : start+end]

	if strings.Contains(createRoomBlock, "document.getElementById('createRoomSecret').value") {
		t.Fatal("overlay createRoom() must not read from the admin panel secret field")
	}
	if !strings.Contains(createRoomBlock, "document.getElementById('overlayCreateRoomSecret').value") {
		t.Fatal("overlay createRoom() should read from overlayCreateRoomSecret")
	}
	if !strings.Contains(createRoomBlock, "body: JSON.stringify({") || !strings.Contains(createRoomBlock, "secret: secret") {
		t.Fatal("overlay createRoom() should send secret in the create-room request")
	}
}
