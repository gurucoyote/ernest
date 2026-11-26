# CLI-Modus fuer Ernest

Status: Auftrag erteilt 2026-11-26 (ernest-6t6). Umsetzung offen.

Tickets:

| Kennung | Inhalt |
|---|---|
| ernest-6t6 | Epic CLI-Modus |
| ernest-6t6.1 | Bestandsaufnahme der API-Flaechen |
| ernest-6t6.2 | Service-Schicht, Logik von HTTP trennen |
| ernest-6t6.3 | CLI lesend: cards, drawn, words, room list |
| ernest-6t6.4 | CLI schreibend: draw, shuffle, room pflegen |
| ernest-6t6.5 | Probe ohne laufenden Dienst |
| ernest-6t6.6 | Doku |

## Anlass

Ernest ist heute ein Dienst: Karten, Ziehungen, Raeume und Zufallsworte gibt es
nur ueber HTTP. Fuer Proben, zum Drucken, fuer Skripte und fuer Arbeit ohne
laufenden Container braucht es dieselben Faehigkeiten als Kommandozeile - mit
derselben Persistenz, aber unabhaengig von der Live-Installation.

## Was die API heute kann

Je Deck und Raum (`/<base>/<deck>/<room>/...`):

| Route | Art | Wirkung |
|---|---|---|
| `api/cards` | GET | Karten des Decks samt Metadaten |
| `api/drawn` | GET | bisher gezogene Karten mit Fragetext |
| `api/draw` | POST | Karte ziehen, mit Zuruecklegen wenn das Deck es so will |
| `api/shuffle` | POST | neu mischen, Ziehungshistorie loeschen |
| `api/words` | GET | 1 bis 10 Zufallsworte |
| `events` | GET | SSE-Strom der Ziehungen (nur im Dienst sinnvoll) |

Ohne Raum (`/<base>/...`):

| Route | Art | Wirkung |
|---|---|---|
| `api/admin/room/create` | POST | Raum anlegen, optional mit Secret |
| `api/admin/room/set-secret` | POST | Secret setzen |
| `api/admin/room/clear-drawn` | POST | Ziehungen eines Raums loeschen |
| `api/admin/rooms/detail` | GET | Uebersicht aller Raeume |
| `healthz` | GET | Lebenszeichen |

Dazu die Deck-Auswahl beim Start (`--deck`, `DECK_IDS`), die Loader fuer XLSX
und JSON, und die Auth (Admin-Passwort, Raum-Secret, Cookies).

## Bauform

Eine Wurzel `cmd/` bleibt fuer die Cobra-Kommandos. Ein eigenes Paket
`internal/core` wird es nicht geben: `RoomManager` ist die Schicht. Er haelt
Deck, Raeume, Ziehungen, Persistenz - und genau ihn rufen heute schon die
HTTP-Handler. Zwei Stellen stecken noch im Handler und wandern in eigene
Funktionen, die beide Wege benutzen:

    cmd/words.go      die Wortauswahl (randomWords) ohne net/http
    cmd/path.go       das Zerlegen von "deck/room" aus einem Raumschluessel

Damit gibt es genau einen Codepfad fuer Regeln und Persistenz, ohne dass
produktiver Code umziehen muss.

Kommandos (Vorschlag, Namen beim Bauen pruefen):

    ernest cards   --deck partners --db <pfad> [--json]
    ernest room    create --deck partners --room default [--secret s]
    ernest room    list
    ernest room    clear-drawn --deck partners --room default
    ernest draw    --deck partners --room default [--question "..."]
    ernest drawn   --deck partners --room default
    ernest shuffle --deck partners --room default
    ernest words   [--count 3]

Regeln:

- `--db` zeigt auf die Persistenz-Datei. Standard ist der Ort im
  Benutzerprofil: `$ERNEST_DB_PATH`, sonst `$HOME/.local/share/ernest/ernest.sqlite`.
  Damit schreibt ein Aufruf auf dem Laptop in eine eigene Datei und nicht
  stillschweigend in den reinen Speicher. Der Dienst benutzt denselben Standard;
  im Container setzt das Dockerfile `ERNEST_DB_PATH=/app/.ernest/ernest.sqlite`,
  und genau dieser Pfad ist das Volume. Ein Standard im Code, ein Mount im
  Betrieb.
- Die Ziehungshistorie gehoert zum Raum, wie heute im Dienst. Ob eine gezogene
  Karte zurueckkommt, entscheidet das Deck: `draw_with_replacement` im
  Deckconfig (Partners zieht immer vom gemischten Stapel, Bazaarat ohne
  Zuruecklegen). Ein Aufruf setzt die Historie fort statt sie zu vergessen.
- `--json` gibt genau die Struktur aus, die die API liefert. Ohne `--json` eine
  Zeile pro Karte beziehungsweise ein kurzer Satz.
- Exitcode 0 bei Erfolg, 1 bei Fehler mit Meldung auf stderr.
- `events` bekommt kein CLI-Gegenstueck; ein SSE-Strom ist an einen Client
  gebunden. Stattdessen `ernest drawn` zum Nachlesen.
- Auth: die CLI arbeitet lokal am Datentraeger und braucht kein Passwort. Wo ein
  Secret gesetzt wird, ist es ein Flag.
- Das Deck kommt ueber `--deck`; ohne Angabe wird `cards.xlsx` im
  Arbeitsverzeichnis versucht, dann `static/partners_cards.json`. Fuer die
  Bazaarat-Karten liegt die Datei lokal unter `/root/bzcsimple/cards.xlsx`
  (Stand 26.11.; die Datei ist nicht versioniert).

## Risiken

- Der Umbau beruehrt die Stellen, die heute produktiv laufen. Deshalb zuerst
  eine Bestandsaufnahme und Tests auf dem heutigen Verhalten, dann das
  Verschieben, dann die CLI.
- Zwei Schreibwege auf dieselbe Datei (Dienst und CLI gleichzeitig) sind bei
  SQLite/LevelDB heikel. Die CLI oeffnet die Datei im selben Modus wie der
  Dienst; gleichzeitiger Zugriff wird im Ticket zur Probe ausdruecklich geprueft.
- Das Deck muss auch ohne Dienst gefunden werden. Loesung: dieselben Loader,
  Pfade per Flag.

## Reihenfolge

1. Bestandsaufnahme (was genau steckt in welchem Handler, welche Persistenz).
2. Service-Schicht herausziehen, HTTP-Handler darauf umstellen, Tests gruen.
3. CLI fuer lesende Kommandos.
4. CLI fuer schreibende Kommandos.
5. Probe: kompletter Ablauf ohne gestarteten Server, dieselbe Datenbank.
6. Doku: README, SPEC, Handoff.
