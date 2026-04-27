# Ernest

> "The cards do not lie. They merely wait for someone brave enough to listen."
> -- Ernest Levi Cypress (probably)

## Who is Ernest?

This app is named after **Ernest Levi Cypress**, a venerable patron of the Pale Horse Tavern in the city of Bazaarat. A member of House Cypress and a known figure in the local card-reading scene, Ernest has a reputation for divining the future with a weathered deck and an even more weathered face. He is wise, he is kind, and he absolutely does not wear stripes.

In the lore of Bazaarat, seekers visit Ernest when they need guidance. He draws three cards. The meaning is always cryptic, occasionally alarming, and never boring.

This application tries to capture a little of that magic -- minus the actual magic, plus a Docker container.

## What does it do?

Ernest is a lightweight web application for drawing cards from the Bazaarat deck. It is designed for shared tabletop or online sessions where multiple people want to see the same spread in real time.

- Draw a card (Bright or Dark side up, randomly determined)
- Optional question attached to each draw
- Live sync across browser tabs via Server-Sent Events (SSE)
- Card text overlay on click
- Screen-reader optimized with single-line card summaries and semantic headings
- Sticky input bar that stays reachable on mobile

## Architecture

- **Backend:** Go 1.23, Cobra CLI framework
- **Frontend:** Single embedded HTML file (`cmd/index.html` via `go:embed`), no build step
- **State:** In-memory deck and spread; no database required
- **Real-time:** SSE channel broadcasts drawn cards to all connected clients
- **Data source:** Excel file (`cards.xlsx`) loaded at startup
- **Deployment:** Docker multi-stage build, supports `--base-path` for reverse-proxy setups

## Status

This is a **prototype**. It works, it is deployed, and it has survived actual play sessions, but it is still early software. Features may shift, the UI will likely evolve, and the codebase has not yet been battle-hardened by a million users. It is good enough for a tavern card reader. It is not yet good enough for a bank.

## Why this is not (yet) publishable

The repository contains proprietary Bazaarat intellectual property:

- `cards.xlsx` -- the card data (names, verses, descriptions)
- `static/cards/` -- the card artwork (original illustrations)

These assets are **not** licensed for public distribution. As long as they remain in the project, the source cannot be released as open source. If you want to run your own instance, you would need to supply your own card images and rebuild the Excel sheet with your own data.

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

## Docker

```bash
docker compose build ernest
docker compose up -d ernest
```

## Accessibility

Built with screen-reader users in mind from day one:

- Every card is announced as a single line via a screen-reader-only `<img>` inside an `<h4>`
- Visual elements that duplicate information are hidden from assistive tech (`aria-hidden`)
- DOM order places cards before controls so navigation is logical
- Sticky (not fixed) bottom bar avoids mobile keyboard traps

## License

Code: feel free to borrow patterns, but the Bazaarat card data and images are proprietary and must not be redistributed.
