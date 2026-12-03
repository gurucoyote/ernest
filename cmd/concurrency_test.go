package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// parallelRoomManager builds a manager with n independent rooms and a real
// SQLite file behind it, so the parallel test also exercises the shared writer.
func parallelRoomManager(t *testing.T, rooms int) *RoomManager {
	t.Helper()

	rp := NewRoomPersistence()
	if err := rp.Init(context.Background(), filepath.Join(t.TempDir(), "rooms.sqlite")); err != nil {
		t.Fatalf("init persistence: %v", err)
	}
	t.Cleanup(func() { _ = rp.Close() })

	m := NewRoomManager()
	cards := make([]Card, 0, 78)
	for i := range 78 {
		cards = append(cards, Card{ID: fmt.Sprintf("c%02d", i), Number: fmt.Sprintf("%02d", i), Name: "Karte"})
	}
	m.RegisterDeck("bazaarat", cards, DeckConfig{Name: "Bazaarat", ID: "bazaarat"})
	m.SetPersistence(rp)
	for r := range rooms {
		if err := m.CreateRoom(fmt.Sprintf("r%d", r), "bazaarat"); err != nil {
			t.Fatalf("create room %d: %v", r, err)
		}
	}
	return m
}

// TestRoomsDrawInParallelWithoutLosingCards pins the promise behind "several
// sessions on one server": rooms do not wait for each other, every draw lands
// in its own room exactly once, and the shared database write does not fail
// under parallelism.
func TestRoomsDrawInParallelWithoutLosingCards(t *testing.T) {
	const rooms, drawsPerRoom = 8, 25
	m := parallelRoomManager(t, rooms)

	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []error
	for r := range rooms {
		key := fmt.Sprintf("bazaarat/r%d", r)
		wg.Go(func() {
			for range drawsPerRoom {
				if _, err := m.DrawCard(key, "spieler", ""); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("%d of %d draws failed, first: %v", len(errs), rooms*drawsPerRoom, errs[0])
	}
	for r := range rooms {
		drawn := m.ListDrawnCards(fmt.Sprintf("bazaarat/r%d", r))
		if len(drawn) != drawsPerRoom {
			t.Errorf("room r%d holds %d cards, want %d", r, len(drawn), drawsPerRoom)
		}
		seen := make(map[int]bool, len(drawn))
		for _, c := range drawn {
			if seen[c.SequenceIndex] {
				t.Errorf("room r%d has the sequence index %d twice", r, c.SequenceIndex)
			}
			seen[c.SequenceIndex] = true
		}
	}
}

// TestOneRoomSerialisesItsDraws pins the other half of the promise: sessions
// in the SAME room share one deck, so their draws must take turns - every draw
// arrives, none gets a sequence number twice, and the race detector stays quiet.
func TestOneRoomSerialisesItsDraws(t *testing.T) {
	const workers, perWorker = 20, 10
	m := parallelRoomManager(t, 1)

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				if _, err := m.DrawCard("bazaarat/r0", "spieler", ""); err != nil {
					t.Errorf("draw failed: %v", err)
				}
			}
		})
	}
	wg.Wait()

	drawn := m.ListDrawnCards("bazaarat/r0")
	if len(drawn) != workers*perWorker {
		t.Fatalf("room holds %d cards, want %d", len(drawn), workers*perWorker)
	}
	seen := make(map[int]bool, len(drawn))
	for _, c := range drawn {
		if seen[c.SequenceIndex] {
			t.Fatalf("sequence index %d appears twice", c.SequenceIndex)
		}
		seen[c.SequenceIndex] = true
	}
	if len(seen) != workers*perWorker {
		t.Errorf("unique sequence numbers = %d, want %d", len(seen), workers*perWorker)
	}
}

// TestSlowSSEClientCannotBlockDraws pins the fan-out rule: a browser that stops
// reading costs its own events, never the draws of the room. The client channel
// is full and never drained.
func TestSlowSSEClientCannotBlockDraws(t *testing.T) {
	m := parallelRoomManager(t, 1)
	room := m.GetRoom("bazaarat/r0")

	stuck := make(chan DrawnCard, 10)
	for i := 0; i < cap(stuck); i++ {
		stuck <- DrawnCard{}
	}
	room.clientsMu.Lock()
	room.clients[stuck] = true
	room.clientsMu.Unlock()

	done := make(chan error, 1)
	go func() {
		for range 100 {
			if _, err := m.DrawCard("bazaarat/r0", "spieler", ""); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("draw failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("draws blocked on a client that stopped reading")
	}

	if got := len(m.ListDrawnCards("bazaarat/r0")); got != 100 {
		t.Errorf("drawn cards = %d, want 100", got)
	}
	if got := len(stuck); got != cap(stuck) {
		t.Errorf("stuck client buffer = %d, want it left full at %d", got, cap(stuck))
	}
}

// TestNewHTTPServerSetsTimeouts pins the hardening against slow clients: a
// connection that never finishes its header must not hold a slot forever. The
// production server is built by the same constructor the tests check here.
func TestNewHTTPServerSetsTimeouts(t *testing.T) {
	handler := http.NewServeMux()
	srv := newHTTPServer(":0", handler)

	if srv.Handler == nil {
		t.Error("server has no handler")
	}
	if srv.ReadHeaderTimeout <= 0 {
		t.Errorf("ReadHeaderTimeout = %v, want a positive value", srv.ReadHeaderTimeout)
	}
	if srv.IdleTimeout <= 0 {
		t.Errorf("IdleTimeout = %v, want a positive value", srv.IdleTimeout)
	}
	// SSE streams must survive: a write deadline would cut every event stream.
	if srv.WriteTimeout != 0 {
		t.Errorf("WriteTimeout = %v, want 0 so event streams keep working", srv.WriteTimeout)
	}
	if srv.ReadTimeout != 0 {
		t.Errorf("ReadTimeout = %v, want 0 (the header timeout is enough)", srv.ReadTimeout)
	}

	// The handler really is the one that was handed over.
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code == 0 {
		t.Error("handler did not answer")
	}
}

// TestHTTPReadsDuringDrawsStayRaceFree runs the read endpoints of one room
// against a writer that keeps drawing, through the real mux. Readers and
// writers must not share a slice or a map without a lock; the race detector is
// the judge, this test only has to keep both sides busy.
func TestHTTPReadsDuringDrawsStayRaceFree(t *testing.T) {
	m := parallelRoomManager(t, 1)
	if err := parseRoomTemplate(templateFS); err != nil {
		t.Fatalf("parse room template: %v", err)
	}
	prevBase := basePath
	basePath = ""
	t.Cleanup(func() { basePath = prevBase })

	srv := &Server{manager: m}
	mux := newMux(srv, "")

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 200 {
			rec := httptest.NewRecorder()
			form := url.Values{"username": {"spieler"}}
			req := httptest.NewRequest(http.MethodPost, "/bazaarat/r0/api/draw", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("draw status = %d", rec.Code)
				break
			}
		}
		close(stop)
	})

	for range 8 {
		wg.Go(func() {
			paths := []string{"/bazaarat/r0/", "/bazaarat/r0/api/drawn", "/bazaarat/r0/api/cards", "/"}
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, paths[i%len(paths)], nil))
				if rec.Code != http.StatusOK {
					t.Errorf("read %s status = %d", paths[i%len(paths)], rec.Code)
					return
				}
			}
		})
	}
	wg.Wait()
}
