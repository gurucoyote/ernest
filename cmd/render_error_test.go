package cmd

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// failingWriter is a ResponseWriter that answers the first writes normally and
// then fails, like a client that closed the connection in the middle of the
// page. The status it recorded is the one that reached the wire.
type failingWriter struct {
	header   http.Header
	status   int
	statuses []int
	written  int
	failAt   int
}

func newFailingWriter(failAt int) *failingWriter {
	return &failingWriter{header: http.Header{}, failAt: failAt}
}

func (w *failingWriter) Header() http.Header { return w.header }

func (w *failingWriter) WriteHeader(code int) {
	w.statuses = append(w.statuses, code)
	if w.status == 0 {
		w.status = code
	}
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.written >= w.failAt {
		return 0, errors.New("client went away")
	}
	w.written++
	return len(p), nil
}

// TestRoomPageReportsARenderError pins what happens when the page cannot be
// written: the failure is logged with its cause and the handler tries the 500.
// Without the check the error vanishes and a broken page looks like a quiet
// success.
func TestRoomPageReportsARenderError(t *testing.T) {
	_, mux := newRoomsIndexServer(t)

	w := newFailingWriter(0) // every write fails
	req := httptest.NewRequest(http.MethodGet, "/ernest/partners/ann/", nil)
	req.AddCookie(&http.Cookie{Name: "unused", Value: "x"})
	buf := captureLog(t)

	mux.ServeHTTP(w, req)

	if !strings.Contains(buf.String(), "Template render error") {
		t.Errorf("render error was not logged: %q", buf.String())
	}
	if w.status != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.status, http.StatusInternalServerError)
	}
}

// TestRoomPageServesAPageOnAWorkingWriter is the positive control for the test
// above: the same request with a writer that works must answer 200 and carry
// the page, so a "500" cannot come from the fixture itself.
func TestRoomPageServesAPageOnAWorkingWriter(t *testing.T) {
	_, mux := newRoomsIndexServer(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ernest/bazaarat/default/", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<h1>") {
		t.Error("the page has no heading")
	}
	if !strings.Contains(body, "const DECK_IDS = [") {
		t.Error("the page carries no deck id list")
	}
}

// TestRoomPageCarriesParsableDeckJSON pins the two JSON values the page hands
// to its script. The fallbacks ("[]" and "{}") exist for a failing marshal; the
// claim is that the real output parses, not that it is non-empty.
func TestRoomPageCarriesParsableDeckJSON(t *testing.T) {
	_, mux := newRoomsIndexServer(t)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ernest/bazaarat/default/", nil))
	body := rec.Body.String()

	ids := pageValue(t, body, "DECK_IDS")
	var deckIDs []string
	if err := json.Unmarshal([]byte(ids), &deckIDs); err != nil {
		t.Fatalf("DECK_IDS = %q is not JSON: %v", ids, err)
	}
	if len(deckIDs) != 2 {
		t.Errorf("DECK_IDS = %v, want bazaarat and partners", deckIDs)
	}

	cfg := pageValue(t, body, "DECK_CONFIG")
	var config map[string]any
	if err := json.Unmarshal([]byte(cfg), &config); err != nil {
		t.Fatalf("DECK_CONFIG = %q is not JSON: %v", cfg, err)
	}
	if _, ok := config["id"]; !ok {
		t.Error("DECK_CONFIG carries no id key")
	}
	if config["name"] != "Bazaarat Karten" {
		t.Errorf("DECK_CONFIG name = %v, want the deck name", config["name"])
	}
}

// pageValue reads the raw text of `const <name> = ...;` from the page.
func pageValue(t *testing.T, body, name string) string {
	t.Helper()
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		for _, keyword := range []string{"const ", "let "} {
			prefix := keyword + name + " = "
			if !strings.HasPrefix(line, prefix) {
				continue
			}
			rest := strings.TrimPrefix(line, prefix)
			return strings.TrimSuffix(strings.TrimSpace(rest), ";")
		}
	}
	t.Fatalf("constant %s not found in the page", name)
	return ""
}
