Ernest Refactor Spec -- Multi-Deck, Multi-Room, Admin Auth
===========================================================

Version: 1.0
Date: 2026-04-28
Scope: Refactor phase (no persistence, no multi-deck registry yet)


1. Goal
=======
Transform Ernest from a single-deck, single-room Bazaarat app into a
generic card-drawing platform that can serve multiple decks and isolated
rooms, with admin authentication and visitor access via room secrets.

After this refactor:
- Bazaarat still works end-to-end (draw, shuffle, SSE)
- RWS Tarot can be added later with minimal code changes
- Multiple rooms can coexist (each with isolated spread)
- Admin can create rooms via authenticated API
- Visitors enter a room secret once, then get a cookie/token


2. Data Model
=============

2.1 Card (generic core type)
----------------------------
type Card struct {
    ID       string                 `json:"id"`
    Name     string                 `json:"name"`
    Number   string                 `json:"number"`
    Image    string                 `json:"image"`
    Group    string                 `json:"group"`
    Keywords []string               `json:"keywords"`
    Meta     map[string]interface{} `json:"meta"`
}

- Meta contains deck-specific fields:
  Bazaarat: {"tier": "...", "ohtek": "...", "hell": {...}, "dunkel": {...}, "is_dragon": true}
  Tarot:    {"suite": "major", "description": "...", "interpretation": "..."}

2.2 Deck (read-only template)
-----------------------------
type Deck struct {
    ID      string `json:"id"`
    Name    string `json:"name"`
    Cards   []Card `json:"cards"`
    Config  DeckConfig `json:"config"`
}

type DeckConfig struct {
    ID              string            `json:"id"`
    Name            string            `json:"name"`
    HasOrientations bool              `json:"has_orientations"`
    OrientationLabels map[string]string `json:"orientation_labels"` // {"upright": "Bright", "reversed": "Dark"}
    Fields          []FieldConfig     `json:"fields"`
    // New 2026-11: drawn cards stay in the pile, which is reshuffled after
    // every draw. Used by the "partners" playing card deck.
    DrawWithReplacement bool          `json:"draw_with_replacement"`
}

type FieldConfig struct {
    Key     string `json:"key"`
    Label   string `json:"label"`
    Section string `json:"section"` // e.g. "upright", "reversed", "meta"
}

2.3 Room (mutable instance)
---------------------------
type Room struct {
    ID        string     `json:"id"`
    DeckID    string     `json:"deck_id"`
    Secret    string     `json:"-"` // never serialized to public
    Spread    []DrawnCard `json:"spread"`
    Available []Card     `json:"-"` // in-memory only
    Clients   map[chan SSEEvent]bool `json:"-"` // in-memory only
    mu        sync.Mutex `json:"-"`
    clientsMu sync.Mutex `json:"-"`
}

2.4 DrawnCard
-------------
type DrawnCard struct {
    Card
    Orientation   string `json:"orientation"` // "upright" | "reversed"
    UserName      string `json:"user_name"`
    Question      string `json:"question"`
    SequenceIndex int    `json:"sequence_index"`
}

2.5 SSE Event Envelope
type SSEEvent struct {
    Type    string      `json:"type"`
    Payload interface{} `json:"payload"`
}


2.6 Draw semantics
------------------
Default: the room's available pile is consumed. A drawn card leaves the pile and
is only returned when the pile is empty and gets reshuffled.

If a deck sets `draw_with_replacement: true`, every draw puts the card back:
after appending the drawn card to the spread, the pile is replaced by a fresh
shuffle of all deck cards. Consequence: the pile never shrinks, and the same card
can be drawn twice in a row. This is required by the "partners" deck (see
docs/partners-deck.md).

Note: the structs above describe the intended shape, not the exact current code
(Labels vs OrientationLabels, Fields vs FieldConfig). See docs/handoff.md for the
known drift.


3. URL Routing
==============
Base path: /ernest (or empty for local dev)

Pattern: <base-path>/<deck-id>/<room-id>/<api|events|...>

Examples:
    /ernest/bazaarat/default/           -> main page
    /ernest/bazaarat/default/api/draw   -> draw card
    /ernest/bazaarat/default/events     -> SSE
    /ernest/tarot/default/              -> tarot room

For backward compatibility during refactor:
    /ernest/  -> redirects to /ernest/bazaarat/default/
    /         -> redirects to /bazaarat/default/ (if no base-path)


4. API Endpoints (per room)
===========================

GET  /<base>/<deck>/<room>/           -> HTML page
GET  /<base>/<deck>/<room>/api/cards  -> full deck JSON
GET  /<base>/<deck>/<room>/api/drawn  -> current spread
POST /<base>/<deck>/<room>/api/draw   -> draw a card
POST /<base>/<deck>/<room>/api/shuffle -> reshuffle
GET  /<base>/<deck>/<room>/api/words?count=N -> N random words (1..10, default 1)
GET  /<base>/<deck>/<room>/events     -> SSE stream

Admin endpoints (require admin cookie when auth is configured):
POST /<base>/api/admin/room/create    -> create room (body: deck_id, room_id, secret)
POST /<base>/api/admin/room/delete    -> delete room
GET  /<base>/api/admin/rooms          -> list rooms
GET  /<base>/api/admin/rooms/detail   -> list rooms with details
POST /<base>/api/admin/room/set-secret -> set or change room secret
POST /<base>/api/admin/room/clear-drawn -> clear drawn cards for a room

Auth endpoints:
GET  /<base>/auth/status              -> check auth state
POST /<base>/auth/login               -> admin login (body: password)
POST /<base>/auth/logout              -> clear cookie

POST /<base>/<deck>/<room>/auth/enter -> visitor enters room secret


5. Auth Flow
============

5.1 Admin (KleinKai-style)
--------------------------
- Credentials in .env: ERNEST_ADMIN_USER, ERNEST_ADMIN_PASSWORD_HASH
- Password hash: bcrypt
- Cookie: signed with HMAC-SHA256, HttpOnly, SameSite=Lax
- Middleware checks cookie on admin endpoints when auth is configured

5.2 Visitor Room Access
-----------------------
- Visitor visits room URL
- If no room-access cookie for this room: show secret input overlay
- POST secret to /auth/enter
- Server validates against room.Secret
- On success: set room-access cookie (signed, HttpOnly, SameSite=Lax)
- Subsequent requests carry cookie, no re-entry needed

5.3 Room Creation (Admin only)
------------------------------
- Admin logs in via /auth/login
- Admin POSTs to /api/admin/room/create with deck_id, room_id, secret
- UI paths also use the same direct create call for secret-protected room creation
- Room is created in-memory (v2: persisted to SQLite)


6. Frontend Config Injection
============================
The server injects a DECK_CONFIG object into the HTML:

const DECK_CONFIG = {
  id: "bazaarat",
  name: "Bazaarat",
  has_orientations: true,
  orientation_labels: { upright: "Bright", reversed: "Dark" },
  fields: [
    { key: "tier", label: "Creature", section: "meta" },
    { key: "ohtek", label: "Ohtek", section: "meta" },
    { key: "hell.verb", label: "Verb", section: "upright" },
    { key: "hell.spruch", label: "Saying", section: "upright" },
    { key: "dunkel.verb", label: "Verb", section: "reversed" },
    { key: "dunkel.spruch", label: "Saying", section: "reversed" }
  ]
};

The JS uses this config to build card text dynamically instead of
hardcoded Bazaarat logic.


7. Loader Interface
===================
type DeckLoader interface {
    Load(source string) ([]Card, DeckConfig, error)
}

Implementations:
- BazaaratXLSXLoader: loads cards.xlsx, returns Bazaarat cards + config
- JSONDeckLoader: loads tarot.json, returns Tarot cards + config

Registry:
var loaders = map[string]DeckLoader{
    "xlsx": &BazaaratXLSXLoader{},
    "json": &JSONDeckLoader{},
}


8. Manager Pattern
==================
type RoomManager struct {
    rooms map[string]*Room  // key: "deck_id/room_id"
    decks map[string]*Deck  // key: deck_id
    mu    sync.RWMutex
}

Methods:
- LoadDeck(deckID string, loader DeckLoader, source string) error
- CreateRoom(deckID, roomID, secret string) (*Room, error)
- GetRoom(deckID, roomID string) (*Room, error)
- DeleteRoom(deckID, roomID string) error

For now, only one deck is loaded at startup (Bazaarat), one room exists
("default"). The pattern supports multiple decks/rooms later.


9. Asset Paths
==============
Images live at: static/cards/<deck-id>/<filename>
Bazaarat: static/cards/bazaarat/00.jpg, 01.jpg, ...
Tarot:    static/cards/tarot/RWS_Tarot_00_Fool.jpg, ...

.gitignore:
    static/cards/bazaarat/  # proprietary Bazaarat images
    # tarot images are public domain, can be committed


10. Deployment Notes
====================
- Admin credentials go into .env on the server, NEVER into git
- SQLite DB path: /data/ernest.db (host-mounted Docker volume)
- For v1 (no persistence): no DB needed, all state in memory


11. Acceptance Criteria
=======================
- [x] All existing tests pass with generic types
- [x] Bazaarat deck works end-to-end (draw, shuffle, SSE)
- [x] No global mutable state for deck/spread/clients
- [x] Frontend renders Bazaarat cards via injected DECK_CONFIG
- [x] SSE uses envelope format {"type":"draw","payload":{...}}
- [x] Admin can create a room via authenticated API
- [x] Visitor can enter room secret and draw cards
- [x] Two rooms of same deck have isolated spreads
- [x] Code compiles, deploys, health endpoint responds
- [x] README updated to reflect generic architecture
