package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"strings"
	"sync"
)

// Card represents a generic card from any deck
type Card struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Number   string         `json:"number"`
	Image    string         `json:"image"`
	Group    string         `json:"group"`
	Keywords []string       `json:"keywords"`
	Meta     map[string]any `json:"meta"`
}

// DrawnCard is a card that has been drawn in a session
type DrawnCard struct {
	Card
	Orientation   string `json:"orientation"` // "upright" | "reversed"
	UserName      string `json:"user_name"`
	Question      string `json:"question"`
	SequenceIndex int    `json:"sequence_index"`
}

// SSEEvent is the envelope sent over SSE
type SSEEvent struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// DeckConfig holds deck metadata returned by a loader
type DeckConfig struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Labels           map[string]string `json:"labels"`
	Fields           []string          `json:"fields"`
	OrientationRules string            `json:"orientation_rules"`
	HasOrientations  bool              `json:"has_orientations"`
	// DrawWithReplacement keeps every drawn card in the pile: the pile is
	// reshuffled after each draw. Needed for games like Partners, where the
	// same card may come up again immediately.
	DrawWithReplacement bool `json:"draw_with_replacement"`
}

// Deck holds read-only cards and their configuration
type Deck struct {
	Cards  []Card
	Config DeckConfig
}

// AvailableSlot represents one position in the available pile.
// Orientation is determined at shuffle/create time, not at draw time.
type AvailableSlot struct {
	CardID      string `json:"card_id"`
	Orientation string `json:"orientation"` // "upright" | "reversed"
}

// Room holds the state for a single game room
type Room struct {
	spread         []DrawnCard
	availableSlots []AvailableSlot
	clients        map[chan DrawnCard]bool
	deckName       string
	Secret         string // empty = open room, non-empty = requires secret to enter
	mu             sync.Mutex
	clientsMu      sync.Mutex
}

// RoomManager manages multiple rooms and decks
type RoomManager struct {
	rooms       map[string]*Room
	decks       map[string]*Deck
	mu          sync.RWMutex
	persistence *RoomPersistence
}

var (
	errPersistenceFailure = errors.New("persistence failure")
)

func wrapPersistenceError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", errPersistenceFailure, err)
}

func isPersistenceError(err error) bool {
	return errors.Is(err, errPersistenceFailure)
}

// DeckLoader is the interface for loading card decks
type DeckLoader interface {
	Load(source string) ([]Card, DeckConfig, error)
}

// NewRoomManager creates a new RoomManager
func NewRoomManager() *RoomManager {
	return &RoomManager{
		rooms: make(map[string]*Room),
		decks: make(map[string]*Deck),
	}
}

// DeckExists implements the DeckRegistry interface for persistence loading.
func (m *RoomManager) DeckExists(deckID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.decks[deckID]
	return ok
}

// GetDeckCardIDs implements the DeckRegistry interface for persistence loading.
// Returns the card IDs for a given deck in their original order.
func (m *RoomManager) GetDeckCardIDs(deckID string) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	deck, ok := m.decks[deckID]
	if !ok {
		return nil
	}
	ids := make([]string, len(deck.Cards))
	for i, c := range deck.Cards {
		ids[i] = c.ID
	}
	return ids
}

// SetPersistence attaches a persistence adapter to the manager.
func (m *RoomManager) SetPersistence(rp *RoomPersistence) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.persistence = rp
}

// LoadRooms reconstructs rooms from persisted state. Called during startup
// after all decks have been registered. No RNG/shuffle is performed; state
// is derived deterministically from the loaded room_state records.
func (m *RoomManager) LoadRooms(ctx context.Context, states []LoadedRoomState) error {
	for _, s := range states {
		m.mu.Lock()
		if _, ok := m.decks[s.DeckID]; !ok {
			m.mu.Unlock()
			log.Printf("load rooms: deck %q not found for room %q, skipping", s.DeckID, s.RoomKey)
			continue
		}
		room := &Room{
			spread:         s.Spread,
			availableSlots: s.Slots,
			clients:        make(map[chan DrawnCard]bool),
			deckName:       s.DeckID,
			Secret:         s.Secret,
		}
		m.rooms[s.RoomKey] = room
		m.mu.Unlock()
	}
	log.Printf("load rooms: reconstructed %d rooms from persistence", len(states))
	return nil
}

// RegisterDeck registers a loaded deck under a name
func (m *RoomManager) RegisterDeck(name string, cards []Card, config DeckConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.decks[name] = &Deck{Cards: cards, Config: config}
}

// CreateRoom creates a new room using the named deck.
// If persistence is attached, writes to DB under m.mu.
// On DB error: removes room from map (undo) and returns error (fail-fast).
func (m *RoomManager) CreateRoom(name string, deckName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	deck, ok := m.decks[deckName]
	if !ok {
		return fmt.Errorf("deck %q not found", deckName)
	}

	room := &Room{
		spread:         make([]DrawnCard, 0),
		availableSlots: shuffleCardsToSlots(deck.Cards),
		clients:        make(map[chan DrawnCard]bool),
		deckName:       deckName,
	}
	key := deckName + "/" + name
	m.rooms[key] = room

	// Persistence write (fail-fast with undo)
	if m.persistence != nil {
		availableJSON, spreadJSON, jsonErr := roomStateJSON(room, deckName)
		if jsonErr != nil {
			delete(m.rooms, key)
			return wrapPersistenceError(fmt.Errorf("serialize room state: %w", jsonErr))
		}
		if err := m.persistence.CreateRoomState(context.Background(), key, deckName, name, room.Secret, availableJSON, spreadJSON); err != nil {
			delete(m.rooms, key) // undo
			return wrapPersistenceError(err)
		}
	}

	return nil
}

// GetRoom returns a room by name
func (m *RoomManager) GetRoom(name string) *Room {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rooms[name]
}

// GetRoomByDeck returns a room by deck and room IDs
func (m *RoomManager) GetRoomByDeck(deckID, roomID string) *Room {
	return m.GetRoom(deckID + "/" + roomID)
}

// DeleteRoom removes a room by name.
// If persistence is attached, writes to DB under m.mu.
// On DB error: restores room in map (undo) and returns error (fail-fast).
func (m *RoomManager) DeleteRoom(name string) error {
	m.mu.Lock()
	room, ok := m.rooms[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("room %q not found", name)
	}
	// Snapshot room for undo
	delete(m.rooms, name)

	// Persistence delete (fail-fast with undo)
	if m.persistence != nil {
		if err := m.persistence.DeleteRoomState(context.Background(), name); err != nil {
			m.rooms[name] = room // undo
			m.mu.Unlock()
			return wrapPersistenceError(err)
		}
	}
	m.mu.Unlock()
	return nil
}

// ListRooms returns a sorted list of room names
func (m *RoomManager) ListRooms() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.rooms))
	for name := range m.rooms {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ListDecks returns a sorted list of registered deck names
func (m *RoomManager) ListDecks() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.decks))
	for name := range m.decks {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// DrawCard draws a random card from the room's available pile
func (m *RoomManager) DrawCard(roomName, userName, question string) (DrawnCard, error) {
	m.mu.RLock()
	room := m.rooms[roomName]
	m.mu.RUnlock()

	if room == nil {
		return DrawnCard{}, fmt.Errorf("room %q not found", roomName)
	}

	room.mu.Lock()
	defer room.mu.Unlock()

	// Get deck from manager to reshuffle if needed
	m.mu.RLock()
	deck := m.decks[room.deckName]
	m.mu.RUnlock()

	if len(room.availableSlots) == 0 {
		if deck == nil {
			return DrawnCard{}, fmt.Errorf("no deck available")
		}
		room.availableSlots = shuffleCardsToSlots(deck.Cards)
		fmt.Printf("Deck reshuffled: %d cards\n", len(room.availableSlots))
	}

	slot := room.availableSlots[0]

	// Look up the full card from the deck before consuming the slot
	var card Card
	found := false
	for _, c := range deck.Cards {
		if c.ID == slot.CardID {
			card = c
			found = true
			break
		}
	}
	if !found {
		return DrawnCard{}, fmt.Errorf("card %q not found in deck %q", slot.CardID, deck.Config.ID)
	}

	if deck.Config.DrawWithReplacement {
		// Card goes back into the pile and the whole pile is reshuffled.
		room.availableSlots = shuffleCardsToSlots(deck.Cards)
	} else {
		room.availableSlots = room.availableSlots[1:]
	}

	// Use pre-assigned orientation from the slot
	orientation := slot.Orientation

	drawn := DrawnCard{
		Card:          card,
		Orientation:   orientation,
		UserName:      userName,
		Question:      question,
		SequenceIndex: len(room.spread) + 1,
	}

	room.spread = append(room.spread, drawn)

	// Persistence update (best-effort: log but don't fail)
	if m.persistence != nil {
		availableJSON, spreadJSON, jsonErr := roomStateJSON(room, room.deckName)
		if jsonErr != nil {
			log.Printf("persistence: serialize room state for draw failed (best-effort): %v", jsonErr)
		} else if err := m.persistence.UpdateRoomState(context.Background(), roomName, availableJSON, spreadJSON); err != nil {
			log.Printf("persistence: update after draw failed (best-effort): %v", err)
		}
	}

	// Broadcast to SSE clients
	room.clientsMu.Lock()
	for clientChan := range room.clients {
		select {
		case clientChan <- drawn:
		default:
			// client channel full, skip
		}
	}
	room.clientsMu.Unlock()

	return drawn, nil
}

// ShuffleRoom resets the room's available pile and clears the spread
func (m *RoomManager) ShuffleRoom(roomName string) {
	m.mu.RLock()
	room := m.rooms[roomName]
	m.mu.RUnlock()

	if room == nil {
		return
	}

	m.mu.RLock()
	deck := m.decks[room.deckName]
	m.mu.RUnlock()

	if deck == nil {
		return
	}

	room.mu.Lock()
	room.availableSlots = shuffleCardsToSlots(deck.Cards)
	room.spread = nil
	room.mu.Unlock()

	// Persistence update (best-effort)
	if m.persistence != nil {
		room.mu.Lock()
		availableJSON, spreadJSON, jsonErr := roomStateJSON(room, room.deckName)
		if jsonErr != nil {
			log.Printf("persistence: serialize room state for shuffle failed (best-effort): %v", jsonErr)
		} else if err := m.persistence.UpdateRoomState(context.Background(), roomName, availableJSON, spreadJSON); err != nil {
			log.Printf("persistence: update after shuffle failed (best-effort): %v", err)
		}
		room.mu.Unlock()
	}
}

// ListDrawnCards returns the drawn cards for a room
func (m *RoomManager) ListDrawnCards(roomName string) []DrawnCard {
	m.mu.RLock()
	room := m.rooms[roomName]
	m.mu.RUnlock()

	if room == nil {
		return nil
	}

	room.mu.Lock()
	defer room.mu.Unlock()
	result := make([]DrawnCard, len(room.spread))
	copy(result, room.spread)
	return result
}

// AllCards returns all cards in the deck used by a room
func (m *RoomManager) AllCards(roomName string) []Card {
	m.mu.RLock()
	defer m.mu.RUnlock()
	room := m.rooms[roomName]
	if room == nil {
		return nil
	}
	if deck, ok := m.decks[room.deckName]; ok {
		result := make([]Card, len(deck.Cards))
		copy(result, deck.Cards)
		return result
	}
	return nil
}

// GetDeckConfig returns the config for a deck by name
func (m *RoomManager) GetDeckConfig(deckName string) (DeckConfig, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if deck, ok := m.decks[deckName]; ok {
		return deck.Config, true
	}
	return DeckConfig{}, false
}

// SetRoomSecret sets or clears a secret for a room.
// If persistence is attached, writes to DB under room.mu.
// On DB error: rolls back secret in memory (undo) and returns error (fail-fast).
func (m *RoomManager) SetRoomSecret(roomKey, secret string) error {
	m.mu.RLock()
	room := m.rooms[roomKey]
	m.mu.RUnlock()
	if room == nil {
		return fmt.Errorf("room %q not found", roomKey)
	}
	room.mu.Lock()
	oldSecret := room.Secret
	room.Secret = secret

	// Persistence write (fail-fast with undo)
	if m.persistence != nil {
		if err := m.persistence.SetRoomSecretState(context.Background(), roomKey, secret); err != nil {
			room.Secret = oldSecret // undo
			room.mu.Unlock()
			return wrapPersistenceError(err)
		}
	}
	room.mu.Unlock()
	return nil
}

// GetRoomDetails returns detailed info about a room.
func (m *RoomManager) GetRoomDetails(roomKey string) map[string]any {
	m.mu.RLock()
	room := m.rooms[roomKey]
	m.mu.RUnlock()
	if room == nil {
		return nil
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	parts := strings.SplitN(roomKey, "/", 2)
	deckID := ""
	roomID := roomKey
	if len(parts) == 2 {
		deckID = parts[0]
		roomID = parts[1]
	}
	return map[string]any{
		"deck_id":     deckID,
		"room_id":     roomID,
		"secret_set":  room.Secret != "",
		"card_count":  len(m.decks[room.deckName].Cards),
		"drawn_count": len(room.spread),
	}
}

// RenameRoom moves a room to a new room id within the same deck. The state
// (spread, available cards, secret) travels with the room; only the key and
// the stored room_id change. Fail-fast on the persistence write with undo, so
// memory and database cannot drift apart.
func (m *RoomManager) RenameRoom(deckID, roomID, newRoomID string) error {
	newRoomID = strings.TrimSpace(newRoomID)
	if newRoomID == "" {
		return fmt.Errorf("new room id must not be empty")
	}
	if strings.Contains(newRoomID, "/") {
		return fmt.Errorf("new room id %q must not contain a slash", newRoomID)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.decks[deckID]; !ok {
		return fmt.Errorf("deck %q not found", deckID)
	}

	oldKey := deckID + "/" + roomID
	newKey := deckID + "/" + newRoomID
	room, ok := m.rooms[oldKey]
	if !ok {
		return fmt.Errorf("room %q not found", oldKey)
	}
	if existing, taken := m.rooms[newKey]; taken && existing != room {
		return fmt.Errorf("room %q already exists", newKey)
	}

	if newKey == oldKey {
		return nil
	}

	delete(m.rooms, oldKey)
	m.rooms[newKey] = room

	if m.persistence != nil {
		if err := m.persistence.RenameRoomState(context.Background(), oldKey, newKey, deckID, newRoomID); err != nil {
			delete(m.rooms, newKey) // undo
			m.rooms[oldKey] = room
			return wrapPersistenceError(err)
		}
	}
	return nil
}

// ClearDrawnCards clears drawn cards but preserves the available deck state.
// If persistence is attached, writes to DB (best-effort).
func (m *RoomManager) ClearDrawnCards(roomKey string) error {
	m.mu.RLock()
	room := m.rooms[roomKey]
	m.mu.RUnlock()
	if room == nil {
		return fmt.Errorf("room %q not found", roomKey)
	}
	room.mu.Lock()
	room.spread = nil

	// Persistence update (best-effort)
	if m.persistence != nil {
		availableJSON, spreadJSON, jsonErr := roomStateJSON(room, room.deckName)
		if jsonErr != nil {
			log.Printf("persistence: serialize room state for clear failed (best-effort): %v", jsonErr)
		} else if err := m.persistence.UpdateRoomState(context.Background(), roomKey, availableJSON, spreadJSON); err != nil {
			log.Printf("persistence: update after clear failed (best-effort): %v", err)
		}
	}
	room.mu.Unlock()
	return nil
}

// VerifyRoomSecret checks if a secret matches the room's secret
func (m *RoomManager) VerifyRoomSecret(roomKey, secret string) bool {
	m.mu.RLock()
	room := m.rooms[roomKey]
	m.mu.RUnlock()
	if room == nil {
		return false
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.Secret == "" {
		return true // open room
	}
	return room.Secret == secret
}

// roomStateJSON produces the available_json and spread_json strings from a Room.
// This is the single helper used by all persistence update/create calls (Task 7).
func roomStateJSON(room *Room, deckID string) (availableJSON, spreadJSON string, err error) {
	availableJSON, err = SerializeAvailableSlots(room.availableSlots)
	if err != nil {
		return "", "", fmt.Errorf("serialize available slots: %w", err)
	}
	spreadJSON, err = SerializeSpread(room.spread)
	if err != nil {
		return "", "", fmt.Errorf("serialize spread: %w", err)
	}
	return availableJSON, spreadJSON, nil
}

// shuffleCardsToSlots returns a shuffled slice of AvailableSlots from the given cards.
// Orientation is determined at shuffle time:
//   - is_dragon cards always get "upright"
//   - all other cards get 50/50 random
func shuffleCardsToSlots(cards []Card) []AvailableSlot {
	slots := make([]AvailableSlot, len(cards))
	for i, c := range cards {
		slots[i] = AvailableSlot{CardID: c.ID}
	}
	rand.Shuffle(len(slots), func(i, j int) {
		slots[i], slots[j] = slots[j], slots[i]
	})
	// Assign orientations based on each slot's card
	for i, slot := range slots {
		isDragon := false
		for _, c := range cards {
			if c.ID == slot.CardID {
				if meta, ok := c.Meta["is_dragon"]; ok {
					isDragon, _ = meta.(bool)
				}
				break
			}
		}
		if isDragon {
			slots[i].Orientation = "upright"
		} else {
			if rand.Intn(2) == 1 {
				slots[i].Orientation = "reversed"
			} else {
				slots[i].Orientation = "upright"
			}
		}
	}
	return slots
}

// shuffleCards returns a shuffled copy of the given cards (kept for backward compat and potential non-SQLite use)
func shuffleCards(cards []Card) []Card {
	shuffled := make([]Card, len(cards))
	copy(shuffled, cards)
	rand.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})
	return shuffled
}
