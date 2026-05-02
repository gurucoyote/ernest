# SQLite Persistenz Strategie (Rooms, Secrets, Spreads)

Ziel
- Nach einem Prozess-Neustart muessen Rooms und ihre Spiel- und Zuglogik-Zustaende wiederhergestellt werden.
- Persistiert werden muessen:
  - Room-Existenz
  - Room-Secret (plaintext, kompatibel mit dem bestehenden stateless Cookie-Verifikations-Design)
  - Spread (voller DrawnCard Snapshot in Reihenfolge inkl. Orientation, UserName, Question, SequenceIndex)
  - available-Stapel in Misch-Reihenfolge inkl. Orientation pro Slot (card_id + orientation)

Nicht-Ziel
- Admin-Session-„Sessions“ persistieren: bleibt stateless.
- SSE-Events persistieren: keine Notwendigkeit.


1. Architektur-Skizze

1.1 Aktuelles In-Memory Modell (Status quo)
- RoomManager haelt:
  - rooms: map[room_key]*Room
  - decks: map[deck_name]*Deck
- Room haelt:
  - spread []DrawnCard
  - available []Card
  - deckName string
  - Secret string
  - mu sync.Mutex (pro Room)

1.2 Aenderung wegen available (Orientation muss schon beim Shuffle/Create festliegen)
- Tausche Room.available von []Card zu einer Slot-Liste:
  - availableSlots []AvailableSlot
- AvailableSlot:
  - CardID string
  - Orientation string ("upright" | "reversed")
  - (optional: intern nur CardID/Orientation, Card-Felder werden erst beim Draw oder beim Laden rekonstruiert)

1.3 Draw Card Flow nach Aenderung
- DrawCard entnimmt:
  - slot := availableSlots[0]
  - Card := Deck.Cards Lookup fuer slot.CardID
- Dann:
  - orientation := slot.Orientation
  - draw := DrawnCard{Card: full Card snapshot, Orientation: orientation, UserName, Question, SequenceIndex}
  - spread = append(spread, draw)
  - availableSlots = availableSlots[1:]


2. SQLite Persistenz (Go-native, pure Go)

2.1 Driver
- modernc.org/sqlite

2.2 Aktivierung und Pfad
- Default: Persistenz ist aktiv.
- DB-Pfad Default: /app/.ernest/ernest.sqlite
- Env optional:
  - ERNEST_DB_PATH

2.3 Fehlerpolicy (deine Entscheidung)
- Fail-fast (HTTP 500) fuer kritische Mutationen:
  - CreateRoom
  - DeleteRoom
  - SetRoomSecret
- Best-effort fuer nicht-kritische Mutationen:
  - DrawCard
  - ShuffleRoom
  - ClearDrawnCards

Wichtig: Die In-Memory Aenderung wird immer zuerst unter dem Room.mu Mutex gemacht.
Dann wird DB geschrieben.
- Bei best-effort: Fehler werden geloggt, aber Request erfolgreich.
- Bei fail-fast: Fehler brechen ab und muessen dem In-Memory Zustand entsprechend behandelt werden (siehe Abschnitt 5.4).


3. DB Schema (Option A, pro Room eine Zeile)

Tabelle: room_state
- room_key TEXT PRIMARY KEY
  - Format: deck_id + "/" + room_id (z.B. bazaarat/default)
- deck_id TEXT NOT NULL
- room_id TEXT NOT NULL
- secret TEXT NOT NULL
  - open room wird als "" gespeichert (plaintext)
- available_json TEXT NOT NULL
  - JSON Array in Reihenfolge
  - Element: {"card_id":"...","orientation":"upright"|"reversed"}
- spread_json TEXT NOT NULL
  - JSON Array von DrawnCard Objekten (voller Snapshot)
- created_at TEXT NOT NULL
- updated_at TEXT NOT NULL


4. Serialisierung

4.1 available_json
- availableSlots wird serialisiert als Liste von:
  - type AvailableSlot struct {
      CardID string `json:"card_id"`
      Orientation string `json:"orientation"` // "upright"|"reversed"
    }

4.2 spread_json
- spread wird als []DrawnCard serialisiert.
- DrawnCard Definition bleibt kompatibel.
- Wichtig: spread_json speichert voll:
  - Card fields (id/name/number/image/group/keywords/meta)
  - Orientation, UserName, Question, SequenceIndex


5. Implementationsstrategie (fuer weitere Experten)

5.1 Ziel: Adapter-Design
- Fuehre eine Persistence-Komponente ein, z.B. interface:
  - type RoomPersistence interface {
      Init(ctx context.Context, dbPath string) error
      Close() error

      LoadAllRooms(deckRegistry DeckRegistry) ([]LoadedRoomState, error)

      CreateRoom(ctx context.Context, state RoomState) error
      DeleteRoom(ctx context.Context, roomKey string) error
      SetRoomSecret(ctx context.Context, roomKey string, secret string) error

      UpdateAfterShuffle(ctx context.Context, roomKey string, availableSlots []AvailableSlot, spread []DrawnCard) error
      UpdateAfterDraw(ctx context.Context, roomKey string, availableSlots []AvailableSlot, spread []DrawnCard) error
      UpdateAfterClearDrawn(ctx context.Context, roomKey string, availableSlots []AvailableSlot, spread []DrawnCard) error
  }

- Alternativ (einfacher): nur eine generische Methode UpdateRoomState(ctx, roomKey, deck_id, room_id, secret, availableSlots, spread)

5.2 Load-AllRooms Integration in den Start
- Beim Serverstart:
  1) Init DB + migrate/create table
  2) Load all room_state rows
  3) Hole Deck Registry (decks laden)
  4) Fuer jede row:
     - deck_id muss existieren, sonst loggen und row ueberspringen
     - Room im Memory anlegen:
       - Room.deckName = deck_id
       - Room.Secret = secret
       - Room.availableSlots aus available_json laden
         - Jede availableSlot.card_id muss in deck.Cards existieren
         - Wenn card_id im Deck fehlt: „skip“ (Slots werden entfernt)
       - Room.spread aus spread_json laden
         - Die spreaddaten sind Voll-Snapshots, daher kein Rekonstruktionsproblem
     - wichtig: keine ShuffleRoom Seitenwirkung beim Load

5.3 Mutationen Integration in RoomManager/Handlers
- KISS: DB write innerhalb des bestehenden Room.mu Locks.
- D.h. entweder:
  - RoomManager Methoden erweitern, sodass sie Persistence aufrufen
  - oder Persistence schreiben in den Handlern, die wissen wie Room aktualisiert wurde.

Empfohlen:
- Persistence Calls direkt in den RoomManager Methoden einbauen,
  weil dort der finale Zustand (availableSlots/spread) sicher unter lock ist.

5.4 fail-fast: In-Memory Undo oder „calculate first then commit“
- Da du KISS willst und best-effort/fail-fast trennst, gilt:
  - Bei kritischen Mutationen, die DB fehlschlagen:
    - Einfachste Robustheit: In-Memory state Aenderung zuerst erstellen, dann DB schreiben, dann In-Memory commit.
    - Das wuerde aber die aktuelle Struktur aendern.
  - Minimaler Aenderungsaufwand:
    - In-Memory Aenderung machen, DB schreibt, bei error muss man In-Memory zurueckrollen.

Empfehlung fuer Implementationsauftrag:
- Fuer CreateRoom/DeleteRoom/SetRoomSecret:
  - Entweder Undo implementieren oder vorher DB write planen.
- KISS bevorzugt Undo klein halten:
  - CreateRoom: wenn DB fehlschlaegt, Room aus map loeschen.
  - DeleteRoom: wenn DB fehlschlaegt, Room wieder einfuegen (oder vorher snapshot nehmen).
  - SetRoomSecret: wenn DB fehlschlaegt, secret in memory wiederherstellen.

5.5 Null/Empty-Secret Konvention
- open room: secret stored as "".
- room_key cookie ableitung nutzt Secret string.
- Daher: im Memory muss Secret exakt mit DB Wert matchen.


6. Tests (Minimaler Testplan)

- DB roundtrip Tests
  1) CreateRoom -> Neustart Load -> Spread empty, availableSlots vorhanden, secret korrekt
  2) DrawCard (mehrere draws) -> Neustart Load -> spread length/contents und next Draw deterministisch
  3) ShuffleRoom -> Neustart Load -> spread leer, availableSlots neu (aber deterministisch bzgl. DB gespeicherten Reihenfolge)
  4) SetRoomSecret -> Neustart Load -> bestehende room cookie Werte funktionieren (funktional, via existing cookie unit tests)

- Failure-path Tests (nur wenn time)
  - DB path read-only -> CreateRoom soll fail-fast.

- Driver-Regression:
  - modernc.org/sqlite erfordert passende build tags/Umgebungsparameter: pruefen.


7. Docker Deployment (bind mount)
- Binde DB-Datei persistent:
  - Beispiel:
    - host: ./state/ernest/ernest.sqlite
    - container: /app/.ernest/ernest.sqlite
  - Container startet mit DB Zugriff.
- Sicherstellen: file permissions fuer UID 10001.


8. Offene Punkte (fuer Implementierung)
- Wie soll das DB Init/Load auf „keine Rooms vorhanden“ reagieren?
  - Erwartung: Start ohne Rooms, normale Admin Actions koennen Rooms erstellen.
- Logging Konventionen.
- JSON Marshal/Unmarshal Performance.


Kurzfassung (Implementierungsauftrag)
- Add availableSlots (card_id + orientation) zu Room
- Shuffle/Create erzeugen orientation pro slot
- DrawCard baut DrawnCard aus slot + deck card snapshot
- Add RoomPersistence SQLite Adapter mit room_state Tabelle
- Load DB on startup und fuelle RoomManager ohne Shuffle
- Mutation writes nach KISS innerhalb Room.mu
- fail-fast fuer Create/Delete/SetSecret, best-effort fuer Draw/Shuffle/ClearDrawnCards
