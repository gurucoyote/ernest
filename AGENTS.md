# AGENTS.md — Ernest

Go-Modul `ernest`. Tarot-Lesegerät im Bazaarat-Universum, läuft als Dienst.

## Bauen und Testen

- Bauen: `go build ./...`
- Testen: `go test ./...`
- Ein Container ist im Einsatz; `Dockerfile` liegt im Wurzelverzeichnis.

## Aufgaben

- `TASKS.md` und `TODO.md` sind die Aufgabenlisten, `SPEC.md` und `tech_spec.md` die
  Beschreibung des Verhaltens.
- `docs/handoff.md` ist der Übergabestand: was zuletzt geändert wurde, welche
  Mängel bekannt sind und in welcher Reihenfolge die Fertigstellung sinnvoll ist.
- Aufgaben, die dort stehen, sind die Wahrheit; neue Arbeit wird dort eingetragen,
  nicht nur im Chat besprochen.

## Entwicklungs-Prozess (für Agenten)

Jede Änderung läuft in dieser Reihenfolge, kein Schritt ist optional.

1. Planen: Code lesen, Absicht mit Martin klären. Noch kein Code, keine Delegation.
2. Spec und Aufgaben: was muss am Ende gelten, zerlegt in Aufgaben von 2 bis 5 Minuten,
   eine Sache pro Aufgabe, Blätter zuerst.
3. Delegieren: jede Aufgabe an ein frisches Kind mit vollem Kontext (Spec, vorhandene
   Helfer, Testbefehl, Konventionen). Danach prüft ein getrenntes Kind erst die Spec,
   dann die Qualität. Vor jedem Auftrag die Frage: hat das Kind den Auftrag gesehen?
   Perception: Wahrnehmung ausrichten. Motivation: Commitment und Ausreden-Tabelle.
   Capability: zerlegen oder anderes Modell.
4. Test zuerst: RED, GREEN, REFACTOR. Kein Produktivcode ohne fehlschlagenden Test.
5. Commit pro Aufgabe.

Details: Skill `delegate-agent-loop` (Rollen-Templates und `references/perception-first.md`),
Skill `test-driven-development`.

## Betrieb

Ernest wird oft aus `/root/testbild.tv` heraus bearbeitet, weil dort Deployment und
Betrieb liegen. Dort gilt zusätzlich: die Arbeit ist erst fertig, wenn der laufende
Dienst antwortet.

## Sprache

- Diese Regel gilt für CODE: Bezeichner, Funktionsnamen, Schalter,
  Fehlermeldungen, alles was das Programm auf stdout und stderr ausgibt, und
  Code-Kommentare sind englisch.
- Fortschritts- und Lernnotizen (progress.txt, learnings.txt) gelten als
  Code-Dokumentation und folgen der Projektsprache, also Englisch. Bestehende
  Einträge dürfen bleiben, wie sie sind; neue werden englisch geschrieben.
- INHALTE bleiben in ihrer Sprache, in der Regel Deutsch: Storys, Kanon,
  Coaching-Material, Bazaarat-Texte, Notizen, Design- und Plandokumente.
- Commit-Nachrichten dürfen deutsch bleiben.
