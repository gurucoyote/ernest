# Partners-Deck: Standard-Spielkarten in Ernest

Stand: 2026-11-26

## Warum es dieses Deck gibt

`Partners` (Tin Star Games, Steve Dee) ist ein Erzählspiel für zwei Personen, das
Polizeiserien im Fernsehen nachbildet. Es braucht dafür ein ganz normales
Kartenspiel mit 52 Karten, französische Farben, ohne Joker. Die Karten werden
für Tatort, Todesart, Verdächtige, Beweise, Motive und am Ende für den Mörder
gezogen.

Ernest ist eigentlich ein Kartenzieher für beliebige Decks. Bisher gab es nur
das Bazaarat-Deck aus `cards.xlsx`, das an das Bazaarat-Universum gebunden und
nicht frei verteilbar ist. Für eine Runde `Partners` am Tisch oder über
Bildschirmfreigabe fehlte ein freies, generisches Blatt. Deshalb liegt jetzt ein
zweites Deck im Projekt: `partners`.

Zwei Eigenschaften des Spiels weichen vom bisherigen Verhalten von Ernest ab und
sind der eigentliche Grund für die Code-Änderungen:

1. Keine Joker. Das Blatt hat genau 52 Karten.
2. Ziehen mit Zurücklegen. Nach jedem Zug wird das ganze Blatt neu gemischt, die
   gezogene Karte ist sofort wieder im Stapel. Dieselbe Karte kann direkt
   hintereinander kommen. Das ist beim Original so vorgesehen und für `Partners`
   wichtig, weil pro Episode 17 Szenen gezogen werden, aber nur 12 Beweis-Szenen
   mit bestimmten Kartenwerten zusammenpassen müssen.

## Wo die Dateien liegen

| Datei / Ordner | Inhalt | Versioniert |
|---|---|---|
| `static/partners_cards.json` | Deck-Definition: Metadaten plus 52 Karten | ja |
| `static/cards/partners/*.png` | Kartenbilder, 1500 x 2100 px | nein (gitignored) |
| `docs/partners_kartensatz_druck.pdf` | A4-Druckvorlage, 6 Seiten, 3 x 3 Karten | nein (gitignored) |
| `static/cards/partners/LICENSE.txt` | Quelle und Lizenz | nein (gitignored) |
| `cmd/genericJSONLoader.go` | allgemeiner JSON-Loader für Deckdateien | ja |
| `cmd/rootCmd.go` | registriert das Deck `partners` beim Start | ja |

Die Bilder liegen bewusst unter `static/cards/`, weil dieser Ordner schon wegen
der Bazaarat-Bilder per `.gitignore` ausgenommen ist. Beim Deploy müssen sie
deshalb separat kopiert werden, die Deckdatei dagegen geht über Git.

Das Druck-PDF liegt absichtlich nicht unter `static/`: Es ist kein Bestandteil
der Anwendung und wird nicht ausgeliefert. Es liegt lokal in `docs/` und ist
ebenfalls per `.gitignore` ausgenommen.

## Lizenz

Quelle: <https://github.com/AustinGabriel/Public-Domain-and-CC0-Playing-Cards>

Alles CC0 1.0, also gemeinfrei. Nutzung, Veränderung, Druck und Weitergabe sind
ohne Namensnennung erlaubt. Die Vorlagen gehen auf Byron Knoll zurück, der seine
Vektorspielkarten 2011 ebenfalls in die Public Domain gestellt hat
(<http://byronknoll.blogspot.com/2011/03/vector-playing-cards.html>).

Die Bilder sind unbearbeitet übernommen. Angepasst ist nur die Auswahl: keine
Joker, und die Namen in der Deckdatei sind deutsch.

## Aufbau der Deckdatei

`static/partners_cards.json` besteht aus `config` und `cards`:

```json
{
  "config": {
    "id": "partners",
    "name": "Partners – Standardblatt",
    "description": "...",
    "labels": {"upright": "Offen", "reversed": "Umgekehrt"},
    "fields": ["name", "number", "suit", "rank"],
    "orientation_rules": "none",
    "has_orientations": false,
    "draw_with_replacement": true
  },
  "cards": [
    {
      "id": "spades_ace",
      "name": "Pik Ass",
      "number": "A",
      "image": "/cards/partners/ace_of_spades.png",
      "group": "Pik",
      "keywords": ["pik", "ass"],
      "meta": {"suit": "Pik", "rank": "Ass", "color": "schwarz", "value": 14}
    }
  ]
}
```

Eigene Felder:

- `has_orientations: false` – Spielkarten haben keine umgekehrte Bedeutung. Die
  Oberfläche zeigt deshalb keine Hell/Dunkel-Markierung und keinen Badge.
- `draw_with_replacement: true` – nach jedem Zug wird der Stapel neu gemischt
  statt die Karte zu entfernen. Siehe unten.
- `meta.value` – Zahlenwert nach Bridge-Ordnung (Ass 14, König 13, Dame 12,
  Bube 11). Damit lassen sich später Sets und Reihen prüfen, wie sie die
  Sherlock-Variante von `Partners` braucht.
- `meta.color` – `rot` für Herz und Karo, `schwarz` für Pik und Kreuz. Das
  Grundspiel nutzt die Kartenfarbe, um Geschlecht und Wohlstand zu bestimmen.

## Was im Code geändert wurde

1. `DeckConfig` hat ein neues Feld:

   ```go
   // DrawWithReplacement keeps every drawn card in the pile: the pile is
   // reshuffled after each draw.
   DrawWithReplacement bool `json:"draw_with_replacement"`
   ```

2. `RoomManager.DrawCard` wertet es aus. Bisher wurde nach dem Ziehen
   `room.availableSlots = room.availableSlots[1:]` gemacht. Jetzt gilt:

   ```go
   if deck.Config.DrawWithReplacement {
       room.availableSlots = shuffleCardsToSlots(deck.Cards)
   } else {
       room.availableSlots = room.availableSlots[1:]
   }
   ```

   Damit ist der Stapel nach jedem Zug wieder voll und neu gemischt. Für alle
   anderen Decks bleibt das Verhalten unverändert.

3. `GenericJSONDeckLoader` in `cmd/genericJSONLoader.go` liest eine Deckdatei der
   obigen Form. Der bisherige `JSONDeckLoader` ist auf Tarot festgenagelt
   (feste IDs, feste Feldnamen) und bleibt für `tarot.json` bestehen.

4. `initManager` in `cmd/rootCmd.go` registriert `partners`, wenn
   `static/partners_cards.json` existiert. Fehlt die Datei, startet der Dienst
   trotzdem, es gibt nur eine Log-Zeile. Damit bleiben Checkouts ohne die
   (gitignorierten) Bilder lauffähig.

## Druckvorlage erzeugen

Das PDF ist mit Python und Pillow gebaut, nicht mit einem Layout-Programm. Ein
Skript dafür liegt noch nicht im Repo (siehe `docs/handoff.md`). Die verwendeten
Parameter sind:

- A4 bei 300 dpi, 3 Spalten und 3 Reihen, Karten 63 x 88 mm, 2 mm Abstand.
- Karten werden auf weißem Hintergrund zusammengesetzt (die PNG haben
  Transparenz).
- Dünne graue Linie um jede Karte als Schnitthilfe.
- 52 Karten ergeben 6 Seiten, die letzte mit 7 Karten.

## Prüfen

- `go test ./cmd/ -run 'GenericJSON|DrawCard' -v`
- Die Tests decken ab: 52 Karten, eindeutige IDs, vorhandene Bilddateien,
  `draw_with_replacement` gesetzt, Stapel bleibt nach zehn Zügen voll, anderes
  Deck verbraucht weiterhin Karten.

## Offene Punkte

- Die Bilder sind nicht versioniert. Ein frischer Clone hat das Deck erst nach
  dem Kopieren der PNG.
- Das Deck ist noch nicht deployt.
- Die Oberfläche zeigt weiterhin den Titel „Ernest - Bazaarat Cards“, auch für
  `partners`. Das ist ein allgemeiner Punkt für den Fertigstellungs-Durchgang,
  siehe `docs/handoff.md`.
