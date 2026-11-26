Ernest Spec -- Multi-Deck, Multi-Room, Admin Auth, SQLite Persistence
=====================================================================

Version: 2.0
Date: 2026-11-26
Scope: describes the current implementation. Version 1.0 (2026-04-28) was the
refactor plan; every type and call below was checked against `cmd/` on the date
above. When code and this file disagree, the code wins and this file is wrong.

Handoff state, open defects and the completion order: `docs/handoff.md`.


1. Goal
=======

Ernest is a generic card-drawing service. A deck is registered at startup, rooms
are created per deck, and every room keeps its own pile, its own spread and its
own SSE stream. Admin authentication and per-room visitor secrets are optional.

Built-in decks: `bazaarat` (proprietary Excel deck) and `partners` (CC0 playing
cards, drawn with replacement).


2. Data Model
=============

2.1 Card (generic core type)
----------------------------
type Card struct {
    ID       string         `json:"id"`
    Name     string         `json:"name"`
    Number   string         `json:"number"`
    Image    string         `json:"image"`
    Group    string         `json:"group"`
    Keywords []string       `json:"keywords"`
    Meta     map[string]any `json:"meta"`
}

Meta holds deck-specific fields. Bazaarat:
{"tier": "...", "ohtek": "...", "hell": {"verb","spruch"}, "dunkel": {"verb","spruch"}, "is_dragon": bool}

Group is filled from the group header rows of the Excel (for example
"8: Horns - Phaerian Bloodline: Unicorn - blue") and stays empty for decks
without group headers.

2.2 DeckConfig and Deck
-----------------------
type DeckConfig struct {
    ID                  string            `json:"id"`
    Name                string            `json:"name"`
    Description         string            `json:"description"`
    Labels              map[string]string `json:"labels"`              // {"upright": "Bright", "reversed": "Dark"}
    Fields              []string          `json:"fields"`              // ["tier","ohtek","hell","dunkel","is_dragon"]
    OrientationRules    string            `json:"orientation_rules"`   // e.g. "dragon_always_upright"
    HasOrientations     bool              `json:"has_orientations"`
    DrawWithReplacement bool              `json:"draw_with_replacement"`
}

type Deck struct {
    Cards  []Card
    Config DeckConfig
}

The deck registry keys decks by the name passed to RegisterDeck ("bazaarat",
"partners"), which is also the first URL segment.

2.3 Room
--------
type Room struct {
    spread         []DrawnCard
    availableSlots []AvailableSlot
    clients        map[chan DrawnCard]bool
    deckName       string
    Secret         string // empty = open room
    mu             sync.Mutex
    clientsMu      sync.Mutex
}

type AvailableSlot struct {
    CardID      string `json:"card_id"`
    Orientation string `json:"orientation"` // "upright" | "reversed"
}

The orientation of a slot is fixed when the room is created or shuffled, not
when the card is drawn. Room fields are unexported except Secret, so a Room is
not a JSON payload; the API serialises cards and spreads explicitly.

2.4 DrawnCard
-------------
type DrawnCard struct {
    Card
    Orientation   string `json:"orientation"` // "upright" | "reversed"
    UserName      string `json:"user_name"`
    Question      string `json:"question"`
    SequenceIndex int    `json:"sequence_index"`
}

2.5 SSE envelope
----------------
type SSEEvent struct {
    Type    string `json:"type"`
    Payload any    `json:"payload"`
}

2.6 Draw semantics
------------------
Default: the pile is consumed. A drawn card leaves the pile and only comes back
when the pile is empty and gets reshuffled.

With `draw_with_replacement: true` every draw puts the card back: after
appending to the spread, the pile is replaced by a fresh shuffle of all deck
cards. Consequence: the pile never shrinks and the same card can come up twice
in a row. Required by the `partners` deck, see `docs/partners-deck.md`.


3. URL Routing
==============

Base path: `/ernest` in the container, empty for local use. The base path is a
flag (`--base-path`), not an environment variable.

Pattern: `<base>/<deck-id>/<room-id>/<api|events|...>`

    /ernest/bazaarat/default/            main page
    /ernest/bazaarat/default/api/draw    draw a card
    /ernest/bazaarat/default/events      SSE stream
    /ernest/                             -> redirect to /ernest/bazaarat/default/
    /                                    -> redirect to /bazaarat/default/ (no base path)

The dispatcher is a single wildcard route `<base>/{deck}/{rest...}`; static
files under `/cards/` are served inside it. A room that does not exist answers
with index.html and ROOM_EXISTS=false, so the UI can offer to create it.

Legacy endpoints without a room segment (`<base>/api/cards`, `/api/draw`,
`/api/drawn`, `/api/shuffle`, `<base>/events`) map to `bazaarat/default`.

`/healthz` answers "ok" at the root and, when a base path is set, also beneath
it. It is registered outside the room dispatcher on purpose: the container
health check must not depend on a room.


4. API Endpoints
================

Per room (all under `<base>/<deck>/<room>/`):
    GET  /                          HTML page
    GET  /api/cards                 full deck as JSON
    GET  /api/drawn                 current spread
    POST /api/draw                  draw a card
    POST /api/shuffle               reshuffle
    GET  /api/words?count=N         N random words (1..10, default 1)
    GET  /events                    SSE stream
    POST /auth/enter                visitor enters the room secret

Room endpoints answer 403 when the room has a secret and the caller has neither
a valid room cookie nor an admin session. `/api/words` is answered before the
room lookup, so it works even when the room does not exist yet.

Admin endpoints (require the admin cookie when auth is configured):
    POST <base>/api/admin/room/create      body: {"deck_id","room_id","secret"?}
    POST <base>/api/admin/room/delete      body: {"room_id"} -- full key "deck/room"
    GET  <base>/api/admin/rooms            {"rooms": ["deck/room", ...]}
    GET  <base>/api/admin/rooms/detail     room list with deck_id, room_id, secret_set, card_count, drawn_count
    POST <base>/api/admin/room/set-secret  body: {"deck_id","room_id","secret"}
    POST <base>/api/admin/room/clear-drawn body: {"deck_id","room_id"}

`room/create` takes deck_id and room_id separately and answers
{"status":"ok","room_id":"<room>"}. Every other room endpoint takes the combined
key, because the manager stores rooms under "deck/room". A bare room id in
`room/delete` answers 404.

Auth endpoints:
    GET  <base>/auth/status     {"authenticated":bool,"user":...}
    POST <base>/auth/login      body: {"password"}
    POST <base>/auth/logout     clears the admin cookie

Without ERNEST_ADMIN_USER and ERNEST_ADMIN_PASSWORD_HASH the admin endpoints are
open (backward compatible); /auth/status then reports enabled=false.


5. Auth
=======

5.1 Admin
---------
- Credentials: ERNEST_ADMIN_USER and ERNEST_ADMIN_PASSWORD_HASH, from the
  environment or from `/app/.env` (only these two keys are read).
- Password hash: bcrypt ($2a$, $2b$, $2y$) or KleinKai format
  kk1$sha256$<iterations>$<salt>$<hexdigest>. Both are accepted natively.
- Cookie `ernest_admin_session`, HttpOnly, SameSite=Lax, path = base path,
  value = base64url(payload) + "." + hex(HMAC-SHA256) with the signing key
  derived from the hash string.
- Admin middleware checks the cookie only when auth is enabled.

5.2 Visitor room access
-----------------------
- Cookie per room: name from the room key, path scoped to the room.
- POST /auth/enter validates the secret and sets a signed room cookie with a
  TTL. There is no room logout endpoint; the cookie expires on its own.

5.3 Room creation
-----------------
Admin posts deck_id, room_id and an optional secret to room/create. The UI uses
the same call, so no follow-up /auth/enter is needed during creation.


6. Frontend Config Injection
============================

`cmd/index.html` is embedded and rendered with text/template (never
html/template, which escapes inline script and breaks the page). PageData:

    BasePath         "/ernest"            string literal in JS
    RoomPath         "/bazaarat/default"  string literal in JS
    RoomAuthRequired "true" | "false"     raw JS literal
    AdminLoggedIn    "true" | "false"     raw JS literal
    RoomExists       "true" | "false"     raw JS literal
    DeckIDsJSON      ["bazaarat","partners"]
    DeckConfigJSON   the deck's DeckConfig as a JSON object
    DeckID           deck id, used for deck-specific controls

Quotes belong in the template, not in the Go values. Tests in
`cmd/template_test.go` compare exact strings, so a format change updates them.


7. Loaders
==========

type DeckLoader interface {
    Load(source string) ([]Card, DeckConfig, error)
}

Used:
- BazaaratXLSXLoader -- cards.xlsx via `--deck`. Column headers drive the
  mapping (Nummer, Tier, Ohtek-Name, neg/pos Verb, negative/positive
  Redewendung). Group header rows carry text only in column A and start a group
  for the rows below. A row without a number and with a name is a dragon card:
  it has no dark side.
- GenericJSONDeckLoader -- self-contained deck JSON
  ({"config":{...},"cards":[...]}), used by `tarot` (default) and `partners`.

There is no loader registry map; `initManager` (cmd/rootCmd.go) calls the
loaders directly and registers the decks. `cards.xlsx` is private content and
gitignored; when it is missing, the tarot deck in `static/tarot_cards.json`
becomes the primary deck, so the service and the CLI always have content. The
tarot images live under `static/cards/tarot/` and are tracked (public domain,
Rider-Waite-Smith 1909); every other set under `static/cards/` stays local. The
card texts are a German condensation of A. E. Waite, The Pictorial Key to the
Tarot (1911, public domain); the English source per card is kept in
`docs/tarot-quelle-waite.md`.


8. RoomManager
==============

type RoomManager struct {
    rooms       map[string]*Room // key "deck/room"
    decks       map[string]*Deck
    mu          sync.RWMutex
    persistence *RoomPersistence
}

Methods: RegisterDeck, DeckExists, GetDeckCardIDs, GetDeckConfig, ListDecks,
CreateRoom(name, deckName), GetRoom(key), GetRoomByDeck(deck, room),
DeleteRoom(key), ListRooms, DrawCard, ShuffleRoom, ListDrawnCards, AllCards,
SetRoomSecret, VerifyRoomSecret, GetRoomDetails, ClearDrawnCards, SetPersistence,
LoadRooms.

Persistence calls are fail-fast with an in-memory undo where the state changed;
draw, shuffle and clear persist best-effort and log on failure.


9. Persistence
==============

SQLite via modernc.org/sqlite (pure Go, CGO_ENABLED=0 works). Path from
ERNEST_DB_PATH, default `/app/.ernest/ernest.sqlite` (a Docker volume).

    CREATE TABLE room_state (
        room_key TEXT PRIMARY KEY NOT NULL,
        deck_id TEXT NOT NULL,
        room_id TEXT NOT NULL,
        secret TEXT NOT NULL DEFAULT '',
        available_json TEXT NOT NULL DEFAULT '[]',
        spread_json TEXT NOT NULL DEFAULT '[]',
        created_at TEXT NOT NULL,
        updated_at TEXT NOT NULL
    );

If initialisation fails the service logs and continues in memory only. Rooms are
loaded at startup; an unknown card id in a persisted pile is dropped with a log
line (self-healing).


10. Command line
================

One command per API function, no server:

| Command | Effect |
|---|---|
| `cards` | list the deck's cards |
| `drawn`, alias `list` | list the cards drawn in a room |
| `draw [question]`, alias `draw-card` | draw one card into the room |
| `shuffle` | reshuffle the room, forget its drawn cards |
| `words` | 1 to 10 random words from the German list |
| `room create`, `room list`, `room clear-drawn` | room lifecycle |

Flags: `--deck` (`.json` or `.xlsx`), `--db`, `--room` (default `default`),
`--json`; plus `--user` and `--question` for `draw`, `--count` for `words`.

Behaviour:

- `--json` prints the API structure (array of cards, array of drawn cards,
  `{"words":[],"count":n}`). Without it, one line per entry.
- Errors go to stderr with exit status 1, and no usage dump follows.
- The database is the same table format the service uses, so both read the same
  file; they do not write at the same time.
- Default path: `$ERNEST_DB_PATH`, else `$HOME/.local/share/ernest/ernest.sqlite`.
  The container pins the env var to the mounted volume.
- The interactive loop starts only for a bare `ernest`; any argument is a
  one-shot call that exits on its own.
- `scripts/cli-probe.sh` runs the whole loop against a temporary database.

11. Assets and Deployment
=========================


Images: `static/cards/<deck>/<file>`, served under `<base>/cards/...`. They are
gitignored, so a fresh clone has none; the service logs how many are missing per
deck at startup. The printed PDF and other local artefacts stay in `docs/`.

Container: multi-stage build (golang:1.27-alpine, then alpine:3.21), user 10001,
volume /app/.ernest, ENV ERNEST_PORT=8080, CMD ./ernest serve -p 8080.
`--base-path /ernest` is set by the deployment, not by the image.

The image carries no HEALTHCHECK: this builder writes OCI media types, and OCI
images cannot hold a health check (docker drops it with a warning, `--load` does
not help, `docker inspect` has no Healthcheck field). The check therefore lives
where it takes effect - a `healthcheck:` in the compose file and the curl on
`/healthz` in the deploy path.

Admin credentials go into `/app/.env` mounted read-only and are parsed by the
app itself; Docker Compose `env_file` corrupts hashes containing `$`.


12. Acceptance Criteria (v1.0 refactor, historical)
===================================================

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
