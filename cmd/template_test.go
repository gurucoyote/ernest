package cmd

import (
	"bytes"
	"html/template"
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
		BasePath:         template.JS(`"/ernest"`),
		RoomPath:         template.JS(`"/bazaarat/default"`),
		RoomAuthRequired: template.JS("false"),
		AdminLoggedIn:    template.JS("true"),
		RoomExists:       template.JS("true"),
		DeckIDsJSON:      template.JS(`["bazaarat"]`),
		DeckConfigJSON:   template.JS(`{"has_orientations":true,"labels":{"upright":"Hell","reversed":"Dunkel"}}`),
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

	// Check all 7 template substitutions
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
	}

	// Debug: print actual lines containing BASE_PATH/ROOM_PATH
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, "BASE_PATH") || strings.Contains(line, "ROOM_PATH") {
			t.Logf("ACTUAL line: %q", line)
		}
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
		BasePath:     "/ernest",
		RoomPath:     "/bazaarat/nonexistent",
		RoomExists:   "false",
		DeckIDsJSON:  "[]",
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
		BasePath:     template.JS(`""`),
		RoomPath:     template.JS(`"/bazaarat/default"`),
		DeckIDsJSON:  template.JS("[]"),
		DeckConfigJSON: template.JS("{}"),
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
		input    interface{}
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
	if boolToJS(true) != template.JS("true") {
		t.Error("boolToJS(true) should be 'true'")
	}
	if boolToJS(false) != template.JS("false") {
		t.Error("boolToJS(false) should be 'false'")
	}
}

func TestRenderRoomIndex_NoStalePlaceholders(t *testing.T) {
	// Ensure no old placeholder patterns survive rendering
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parseRoomTemplate: %v", err)
	}

	data := PageData{
		BasePath:     "/ernest",
		RoomPath:     "/bazaarat/default",
		DeckIDsJSON:  "[]",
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
			for _, line := range strings.Split(body, "\n") {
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
		BasePath:       "/ernest",
		RoomPath:       "/bazaarat/sr26",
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
