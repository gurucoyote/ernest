# Zufallswörter für Partners

Stand: 2026-11-26

## Wozu

`Partners` braucht in jeder Szene ein oder mehrere zufällige Wörter. Der Wild
Card redet scheinbar am Thema vorbei, der Straight Shooter macht daraus den
nächsten Gedanken. Die Regeln nennen als Quelle ausdrücklich nur einen
Zufallswortgenerator oder ein Wörterbuch, ohne Genre-Vorgabe: Der Reiz liegt
gerade darin, dass das Wort nicht passt.

Damit das ohne Netzzugriff und ohne fremde Webseite geht, liegt im Repo eine
deutsche Wortliste. Sie ist noch nicht an die Oberfläche angeschlossen, siehe
`docs/handoff.md`.

## Dateien

| Datei | Inhalt |
|---|---|
| `data/words_de.txt` | 1200 Substantive, ein Wort pro Zeile |
| `data/words_de.blocklist.txt` | gesperrte Wörter (Namen, Orte, Fremdwörter) |
| `tools/wordlist/main.go` | erzeugt die Liste aus den Quelltexten |

## Quellen

Alle drei Texte stehen bei Project Gutenberg als deutsche E-Books:

| Autor | Text | Gutenberg-Nr. | gestorben | gemeinfrei in DE seit |
|---|---|---|---|---|
| Theodor Fontane | Effi Briest (1895) | 5323 | 1898 | 1969 |
| Thomas Mann | Buddenbrooks (1901) | 34811 | 1955 | 2026 |
| Franz Kafka | Die Verwandlung (1915) | 22367 | 1924 | 1995 |

Begründung: drei verschiedene Welten (Gesellschaft, Handel und Familie,
Bürokratie und Unheimliches), erzählende Prosa mit vielen konkreten Dingen,
keine Lyrik, keine Übersetzungen. Alle Autoren sind seit mehr als 70 Jahren tot,
die Texte sind damit in Deutschland gemeinfrei. Project Gutenberg selbst stellt
die Dateien unter US-Recht bereit; der Gutenberg-Kopf und -Fuß wird beim Einlesen
entfernt, wie es die dortigen Bedingungen verlangen.

Bewusst nicht verwendet: Wiktionary und Wikipedia (CC BY-SA), Wikisource
(Transkription CC BY-SA), Projekt Gutenberg-DE und Zeno.org (Rechte an den
Transkriptionen), sowie Autoren, die noch nicht 70 Jahre tot sind.

## Verfahren

`go run ./tools/wordlist -out data/words_de.txt`

1. Die drei Texte werden geladen (mit `-cache <dir>` aus einem lokalen Verzeichnis,
   sonst von gutenberg.org, ersatzweise vom Spiegel gutenberg.pglaf.org).
2. Kopf und Fuß der Gutenberg-Datei werden entfernt.
3. Nur großgeschriebene Wörter mitten im Satz zählen. Wörter am Satzanfang
   werden ignoriert, weil dort jedes Wort groß ist.
4. Zusätzlich muss das Wort nach Artikel, Possessiv, Zahlwort oder Präposition
   stehen (der, die, das, ein, mein, dieser, alle, mit, von, auf, ...). Das
   trennt Substantive von Eigennamen, die in einem Roman sonst die Liste fluten.
5. Wörter, die irgendwo auch klein geschrieben vorkommen, fliegen raus
   (Adjektive, Verben).
6. Beugungsformen werden auf die Grundform gezogen, wenn diese im Korpus
   mindestens genauso häufig ist: Hause zu Haus, Jahres zu Jahr, Herren zu Herr.
   Die Häufigkeitsbedingung verhindert, dass ein seltener Rest wie "Glock" das
   echte Wort "Glocke" schluckt.
7. Eine kleine Tabelle modernisiert alte Schreibweisen (Bewußtsein, Schluß,
   Prozeß).
8. Die Blockliste entfernt Namen, Orte und Fremdwörter. Sie ist von Hand aus der
   Ausgabe gepflegt und muss bei neuen Quellen nachgezogen werden.
9. Ausgabe: 1200 Wörter, sortiert nach Häufigkeit, bei Gleichstand alphabetisch.

Die Liste ist reproduzierbar: gleiche Quellen und gleiche Blockliste ergeben
dieselbe Datei.

## Grenzen

- Keine Lemmatisierung. Manche Wörter stehen in einer flektierten Form in der
  Liste (Augen, Hände, Söhne), wenn die Grundform seltener ist.
- Restnamen sind möglich, besonders erfundene Figuren aus den Romanen, die in
  keiner Namensliste stehen. Sie fallen beim Durchsehen der Ausgabe auf und
  gehören dann in die Blockliste.
- Der Wortschatz ist bewusst zeitgenössisch um 1900. Wörter wie Kontor,
  Equipage oder Droschke sind Absicht, sie geben der Runde Farbe.
- Die Liste ersetzt kein Wörterbuch für Spezialfälle. Wer ein bestimmtes Wort
  braucht, nimmt es direkt.

## Anschluss an Ernest

Die Liste ist eingebettet (`data/words.go`, `//go:embed words_de.txt`) und über
eine Route erreichbar:

    GET /<base>/<deck>/<room>/api/words?count=3
    -> {"words":["Kissen","Gedanke","Überfluss"],"count":3}

`count` ist auf 1 bis 10 begrenzt, ohne Angabe wird ein Wort geliefert. Wörter
dürfen sich wiederholen, das entspricht dem Ziehen mit Zurücklegen beim Kartendeck.

In der Oberfläche erscheint bei Deck `partners` ein Knopf "Wort" neben "Draw".
Er holt ein Wort und schreibt es in eine Zeile über der Bedienleiste; die Zeile
ist eine Live-Region (`role="status"`, `aria-live="polite"`), der Screenreader
liest das neue Wort also von selbst vor. Bei anderen Decks bleibt der Knopf weg.

## Lizenz

Die Quelltexte sind gemeinfrei. Die daraus abgeleitete Wortliste enthält keine
geschützten Bestandteile und kann frei verwendet werden. Die Blockliste ist
eigene Arbeit. Beim Weitergeben genügt ein Hinweis auf die drei Romane, wie er
in dieser Datei steht.
