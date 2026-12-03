# Third-party notices: images, card text, game reference

This file covers what is not a Go module: the card images and card text that
ship with the repository. The software notices are in NOTICE; the project
licence is in LICENSE (BSD-3-Clause).

A short version for the impatient:

- Tarot deck: public domain (artwork 1909, Waite's keywords 1911).
- Partners standard deck data: CC0 1.0, no attribution required.
- Bazaarat deck: proprietary, not in this repository, not redistributable.
- "Partners" is a game by Tin Star Games. The name is used descriptively.

---

## 1. Rider-Waite-Smith tarot deck, 78 images

Path: `static/cards/tarot/*.jpg` (78 files, about 7.9 MB)

Artwork: Pamela Colman Smith, drawn 1909 for A. E. Waite's deck, first
published by William Rider & Son, London 1909. The scans come from Wikimedia
Commons and were scaled down to 420 px width for this project.

Status: the artwork was published in 1909, which puts it in the public domain
in the United States. Pamela Colman Smith died in 1951, so the European term
(70 years after the author's death) ran out at the end of 2021. The scans
themselves are reproductions of a two-dimensional work and add no copyright
of their own.

Obligation: none. Attribution is given here because the deck deserves it, not
because a licence demands it.

## 2. Tarot meanings

File: `static/tarot_cards.json`

Source: A. E. Waite, *The Pictorial Key to the Tarot*, London 1911. Waite died
in 1942, so the text is public domain. The full text is available at
sacred-texts.com/tarot/pkt and at archive.org.

What this project did: the German entries are a condensed paraphrase of
Waite's keywords, not a translation of his prose. Where Waite gives no
reversed meaning for a card, the entry says so instead of inventing one.
The transcription lives in `docs/tarot-quelle-waite.md`.

Obligation: none. The wording in this repository is our own condensation.

## 3. Partners standard deck (52 cards, French suits, no jokers)

Data: `static/partners_cards.json` (tracked). Metadata plus 52 cards with
name, number, suit, colour, value and a fit-any-deck JSON layout.

Images: `static/cards/partners/*.png` (52 files, 1500 x 2100 px, about 13 MB).
These are NOT part of the git repository: `.gitignore` excludes
`static/cards/*` except the tarot folder, and the images are copied to a
deployment separately. If they are ever added, the notice below applies
unchanged, because CC0 has no conditions.

Source of the images: the CC0 set in
https://github.com/AustinGabriel/Public-Domain-and-CC0-Playing-Cards
The originals go back to Byron Knoll's vector playing cards, also released
into the public domain:
http://byronknoll.blogspot.com/2011/03/vector-playing-cards.html

Licence: CC0 1.0 Universal (public domain dedication). Use, modification,
printing and redistribution are allowed without attribution.

Local changes: the set is cut to the 52 standard cards (no jokers) and the
deck definition sets `draw_with_replacement`, because Partners draws with the
card going back into the deck. See `docs/partners-deck.md`.

## 4. Partners, the game

"Partners" is a two-player storytelling game by Steve Dee, published by Tin
Star Games. This repository is an independent card drawer that happens to
support the 52-card French deck Partners needs; it is not affiliated with,
endorsed by, or derived from Tin Star Games. The game name is used
descriptively. The game's text and rules are not included here.

## 5. Bazaarat deck

The deck in `cards.xlsx` and its card images under `static/cards/bazaarat/`
belong to the Bazaarat setting and are not redistributable. Both are excluded
by `.gitignore`; the repository is therefore complete without them, and a
fresh clone runs with the tarot deck and, when the images are placed next to
it, the Partners standard deck.

## 6. What a redistribution has to carry

If you publish a build or a copy of this repository, keep LICENSE, NOTICE and
this file together with it. The Go modules named in NOTICE ask for their
copyright lines and, for the Apache-2.0 ones, for the licence text; the card
assets ask for nothing, but the provenance above is the honest record of where
they came from.
