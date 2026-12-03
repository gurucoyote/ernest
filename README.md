# Ernest

> "The cards do not lie. They merely wait for someone brave enough to listen."
> -- Ernest Levi Cypress (probably)

## Who is Ernest?

This app is named after **Ernest Levi Cypress**, a venerable patron of the Pale Horse Tavern in the city of Bazaarat. A member of House Cypress and a known figure in the local card-reading scene, Ernest has a reputation for divining the future with a weathered deck and an even more weathered face. He is wise, he is kind, and he absolutely does not wear stripes.

In the lore of Bazaarat, seekers visit Ernest when they need guidance. He draws three cards. The meaning is always cryptic, occasionally alarming, and never boring.

This application tries to capture a little of that magic -- minus the actual magic, plus a Docker container.

## What does it do?

Ernest is a lightweight, generic web application for drawing cards from any deck. It is designed for shared tabletop or online sessions where multiple people want to see the same spread in real time.

- Draw a card from a deck (orientation randomly determined)
- Multiple isolated rooms, each with their own spread and SSE broadcast
- Optional question attached to each draw
- Live sync across browser tabs via Server-Sent Events (SSE)
- Card text overlay on click
- Screen-reader optimized with single-line card summaries and semantic headings
- Sticky input bar that stays reachable on mobile
- Optional admin authentication (password-protected room management)
- Optional room-level secret for visitor access

## Architecture

- **Backend:** Go, Cobra CLI framework
- **Frontend:** Single embedded HTML file (`cmd/index.html` via `go:embed`), no build step
- **State:** Deck and spread live in memory per room. SQLite persistence is always initialised (`ERNEST_DB_PATH`, default `/app/.ernest/ernest.sqlite`); if it cannot start, the service logs it and keeps running in memory only
- **Real-time:** SSE channel broadcasts drawn cards to all connected clients per room
- **Data source:** Pluggable `DeckLoader` interface. `BazaaratXLSXLoader` (Excel) and `GenericJSONDeckLoader` (self-contained deck JSON) are registered at startup
- **Decks:** `bazaarat` (proprietary) and `partners` (CC0 playing cards, 52 cards, draw with replacement). See `docs/partners-deck.md`
- **Multi-room:** Rooms are isolated by URL path (`/<deck>/<room>/`), each with independent spread and SSE
- **Auth:** KleinKai-style HMAC-SHA256 signed cookies, bcrypt for admin password hashes, per-room secret validation for visitors
- **Deployment:** Docker multi-stage build, supports `--base-path` for reverse-proxy setups

## Status

This is a **prototype**. It works and it is deployed, but it is still early software. Features may shift, the UI will likely evolve, and the codebase has not yet been battle-hardened by a million users. It is good enough for a tavern card reader. It is not yet good enough for a bank.

## Why this is not (yet) publishable

The repository contains proprietary Bazaarat intellectual property:

- `cards.xlsx` -- the card data (names, verses, descriptions)
- `static/cards/bazaarat/` -- the card artwork (original illustrations)

These assets are **not** licensed for public distribution. As long as they remain in the project, the source cannot be released as open source.

The code itself is generic enough that it could be adapted for any card-based system, but the Bazaarat content stays here.

## Quick start

```bash
# Build
go build -o ernest

# Run CLI (one command, then the interactive REPL; Ctrl-D exits)
go run . draw-card "Will my ship return?"

# Run web server (needs a deck file, see Decks below)
go run . serve --port 8080 --deck cards.xlsx

# Run behind a reverse proxy with a base path
go run . serve --port 8080 --base-path /ernest
```

### Admin setup (optional)
To enable admin authentication, set these environment variables:

In Docker deployments, the server also loads an optional env file at /app/.env (only these keys are accepted):
- ERNEST_ADMIN_USER
- ERNEST_ADMIN_PASSWORD_HASH

Notes:
- Credentials must never be committed to git.

```bash
# Generate a bcrypt password hash
./ernest hashpw "your-secret-password"

# Set env vars
export ERNEST_ADMIN_USER="admin"
export ERNEST_ADMIN_PASSWORD_HASH="$2a$..."  # output from hashpw
```

When enabled, admin endpoints (`/auth/login`, `/api/admin/room/create`, etc.) require authentication. Without these variables, admin endpoints are open.

### Docker

```bash
# The compose file lives in the deployment checkout (testbild.tv), not in this repo
docker compose build ernest
docker compose up -d ernest
```

The image has no HEALTHCHECK (the builder writes OCI media types, which cannot
carry one), so put the check in the compose file where it takes effect:

```yaml
healthcheck:
  test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
  interval: 30s
  timeout: 5s
  retries: 3
  start_period: 10s
```

## Accessing a room

Navigate to `https://example.com/ernest/<deck>/<room>/`, for example:
`https://example.com/ernest/bazaarat/default/`

If the room has a secret set, you will be prompted to enter it. Once validated, your browser remembers the session via a signed cookie.

## Command line (one call, no server)

Every read and write the API offers is also a single command. Each call opens
the room database, does its work and exits, so an agent can use Ernest without a
running service:

```bash
ernest room create --deck static/partners_cards.json --room default
ernest draw --deck static/partners_cards.json --room default --question "Was jetzt?" --json
ernest drawn --deck static/partners_cards.json --room default --json
ernest cards --deck static/partners_cards.json --json
ernest shuffle --room default
ernest words --count 3 --json
ernest room list
```

- `--json` prints exactly the structure the API prints; without it one line per
  entry. Errors go to stderr with exit status 1.
- The drawn cards stay in the room between calls. Whether a card comes back is
  the deck's rule (`draw_with_replacement`).
- `--deck` takes a `.json` or `.xlsx` deck. Without it, `cards.xlsx` in the
  working directory, then the tarot deck.
- `--db` picks the database. Default: `$ERNEST_DB_PATH`, otherwise
  `$HOME/.local/share/ernest/ernest.sqlite`.
- `./scripts/cli-probe.sh` runs the whole loop against a temporary database.

## Decks

A deck is registered at startup. Three are built in:

| ID | Source | Notes |
|---|---|---|
| `bazaarat` | `cards.xlsx` via `--deck` | Proprietary content, gitignored, not part of the project |
| `tarot` | `static/tarot_cards.json` | Rider-Waite-Smith 1909, public domain, 78 cards, the default; meanings condensed from Waite 1911 (`docs/tarot-quelle-waite.md`) |
| `partners` | `static/partners_cards.json` | CC0 standard playing cards, 52 cards, no jokers |

Without `--deck` the CLI uses `cards.xlsx` when it is in the working directory
and falls back to the tarot deck, so a clone with no private file has content.
The service does the same and additionally registers every deck it finds.

The `partners` deck sets `draw_with_replacement: true` in its config: the pile is
reshuffled after every draw, so a card can come up again immediately (this is how
the tabletop game of the same name works). Decks without that flag consume the
pile and reshuffle only when it is empty.

Self-contained deck file format (`GenericJSONDeckLoader`):

```json
{
  "config": {"id": "...", "name": "...", "has_orientations": false, "draw_with_replacement": true},
  "cards": [{"id": "...", "name": "...", "number": "...", "image": "/cards/<deck>/<file>.png", "group": "...", "meta": {}}]
}
```

Card images are served from `static/cards/<deck>/`. Private and third-party sets stay out of Git; the public domain tarot images ship with the repo.
See `docs/partners-deck.md` for the full rationale of the playing card deck.

### Checking a deck

```bash
# Duplicate ids and missing card images, before a deploy
./ernest validate-deck static/partners_cards.json
./ernest validate-deck cards.xlsx --image-root /srv/ernest/static
```

One line per finding, exit 1 when anything is wrong, `deck ok` and exit 0
otherwise. `.json` goes through the generic loader, `.xlsx` through the Bazaarat
loader.

## Room lifecycle (admin)

```bash
# List all rooms
curl https://example.com/ernest/api/admin/rooms

# Create a new room
curl -X POST https://example.com/ernest/api/admin/room/create \
  -H 'Content-Type: application/json' \
  -d '{"deck_id":"bazaarat","room_id":"myroom"}'

# Create a secret-protected room
curl -X POST https://example.com/ernest/api/admin/room/create \
  -H 'Content-Type: application/json' \
  -d '{"deck_id":"bazaarat","room_id":"private-room","secret":"open-sesame"}'

# Delete a room. Rooms are stored under the combined key "deck/room",
# so a bare room id answers 404.
curl -X POST https://example.com/ernest/api/admin/room/delete \
  -H 'Content-Type: application/json' \
  -d '{"room_id":"bazaarat/myroom"}'
```

## Accessibility

Built with screen-reader users in mind from day one:

- Every card is announced as a single line via a screen-reader-only `<img>` inside an `<h4>`
- Visual elements that duplicate information are hidden from assistive tech (`aria-hidden`)
- DOM order places cards before controls so navigation is logical
- Sticky (not fixed) bottom bar avoids mobile keyboard traps

## License

Code: feel free to borrow patterns, but the Bazaarat card data and images are proprietary and must not be redistributed.

The `partners` deck (52 playing cards in `static/cards/partners/`, plus `static/partners_cards.json`) is CC0 / public domain and free to redistribute; see `static/cards/partners/LICENSE.txt`.

## Licence

BSD-3-Clause, see LICENSE. The Go modules that end up in the binary are listed
in NOTICE; the card images and card text, with their provenance, in
THIRD_PARTY_NOTICES.md. The Bazaarat deck itself is not part of this
repository.
