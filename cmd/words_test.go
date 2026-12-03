package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func decodeWords(t *testing.T, body []byte) wordsResponse {
	t.Helper()
	var resp wordsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, body)
	}
	return resp
}

func TestServeWordsDefault(t *testing.T) {
	srv := setupTestManager()
	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/words", nil)
	w := httptest.NewRecorder()
	srv.serveRoomWords(w, req, defaultRoomKey)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	resp := decodeWords(t, w.Body.Bytes())
	if resp.Count != 1 || len(resp.Words) != 1 {
		t.Fatalf("got count=%d words=%v, want one word", resp.Count, resp.Words)
	}
	if resp.Words[0] == "" {
		t.Error("word is empty")
	}
}

func TestServeWordsCount(t *testing.T) {
	srv := setupTestManager()
	req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/words?count=3", nil)
	w := httptest.NewRecorder()
	srv.serveRoomWords(w, req, defaultRoomKey)

	resp := decodeWords(t, w.Body.Bytes())
	if resp.Count != 3 {
		t.Errorf("count = %d, want 3", resp.Count)
	}
}

func TestServeWordsClampsCount(t *testing.T) {
	srv := setupTestManager()
	cases := []struct {
		query string
		want  int
	}{
		{"?count=0", 1},
		{"?count=-5", 1},
		{"?count=999", maxWordCount},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/words"+tc.query, nil)
		w := httptest.NewRecorder()
		srv.serveRoomWords(w, req, defaultRoomKey)
		resp := decodeWords(t, w.Body.Bytes())
		if resp.Count != tc.want {
			t.Errorf("%s: count = %d, want %d", tc.query, resp.Count, tc.want)
		}
	}
}

func TestServeWordsRejectsBadCountAndMethod(t *testing.T) {
	srv := setupTestManager()

	bad := httptest.NewRequest(http.MethodGet, "/bazaarat/default/api/words?count=abc", nil)
	w := httptest.NewRecorder()
	srv.serveRoomWords(w, bad, defaultRoomKey)
	if w.Code != http.StatusBadRequest {
		t.Errorf("bad count status = %d, want 400", w.Code)
	}

	post := httptest.NewRequest(http.MethodPost, "/bazaarat/default/api/words", nil)
	w = httptest.NewRecorder()
	srv.serveRoomWords(w, post, defaultRoomKey)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want 405", w.Code)
	}
}

// TestPickWordsHonoursItsBounds pins the shared entry point of CLI and HTTP:
// the count is clamped and the caller really gets that many words. The old
// test only checked clampWordCount, so a pickWords that ignored it stayed
// green.
func TestPickWordsHonoursItsBounds(t *testing.T) {
	cases := []struct {
		in   int
		want int
	}{
		{0, defaultWordCount},
		{-5, defaultWordCount},
		{3, 3},
		{99, maxWordCount},
	}
	for _, c := range cases {
		got := pickWords(c.in)
		if len(got) != c.want {
			t.Errorf("pickWords(%d) returned %d words, want %d", c.in, len(got), c.want)
		}
		for _, w := range got {
			if strings.TrimSpace(w) == "" {
				t.Errorf("pickWords(%d) returned an empty word: %q", c.in, got)
			}
		}
	}
}
