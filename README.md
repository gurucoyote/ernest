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
- **State:** In-memory deck and spread per room; no database required
- **Real-time:** SSE channel broadcasts drawn cards to all connected clients per room
- **Data source:** Pluggable `DeckLoader` interface. Ships with `BazaaratXLSXLoader` (Excel) and `JSONDeckLoader` (JSON)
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

# Run CLI
go run . draw-card "Will my ship return?"

# Run web server
go run . serve --port 8080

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
docker compose build ernest
docker compose up -d ernest
```

## Accessing a room

Navigate to `https://example.com/ernest/<deck>/<room>/`, for example:
`https://example.com/ernest/bazaarat/default/`

If the room has a secret set, you will be prompted to enter it. Once validated, your browser remembers the session via a signed cookie.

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

# Delete a room
curl -X POST https://example.com/ernest/api/admin/room/delete \
  -H 'Content-Type: application/json' \
  -d '{"room_id":"myroom"}'
```

## Accessibility

Built with screen-reader users in mind from day one:

- Every card is announced as a single line via a screen-reader-only `<img>` inside an `<h4>`
- Visual elements that duplicate information are hidden from assistive tech (`aria-hidden`)
- DOM order places cards before controls so navigation is logical
- Sticky (not fixed) bottom bar avoids mobile keyboard traps

## License

Code: feel free to borrow patterns, but the Bazaarat card data and images are proprietary and must not be redistributed.
