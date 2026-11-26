// Command wordlist builds a German noun list from public-domain prose.
//
// It downloads a fixed set of Project Gutenberg texts, extracts capitalised
// words that never appear in lowercase (the usual German noun heuristic),
// counts them, applies a blocklist and writes one word per line.
//
// Usage:
//
//	go run ./tools/wordlist -out data/words_de.txt
//
// The generated file is committed; the tool only runs when the list changes.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

type source struct {
	ID    int
	Title string
}

// All authors died before 1956, so the texts are public domain in Germany.
var sources = []source{
	{5323, "Theodor Fontane, Effi Briest (1895)"},
	{34811, "Thomas Mann, Buddenbrooks (1901)"},
	{22367, "Franz Kafka, Die Verwandlung (1915)"},
}

func main() {
	out := flag.String("out", "data/words_de.txt", "output file")
	blockPath := flag.String("block", "data/words_de.blocklist.txt", "blocklist file, one word per line")
	cacheDir := flag.String("cache", "", "directory to cache downloaded texts in (reused if present)")
	maxWords := flag.Int("max", 1200, "maximum number of words in the output")
	minCount := flag.Int("min-count", 2, "minimum occurrences in the corpus")
	flag.Parse()

	block := readBlocklist(*blockPath)

	counts := map[string]int{}
	lowerSeen := map[string]bool{}
	firstUpper := map[string]string{} // lower form -> most frequent capitalised form

	for _, src := range sources {
		text, err := loadSource(src, *cacheDir)
		if err != nil {
			log.Fatalf("%s: %v", src.Title, err)
		}
		text = stripGutenbergBoilerplate(text)
		scanNouns(text, counts, lowerSeen, firstUpper)
		fmt.Printf("%-45s %d capitalised tokens\n", src.Title, len(counts))
	}

	// Merge inflected forms into a base form when that base form exists in the
	// corpus and is at least as frequent (Hause -> Haus, Jahres -> Jahr,
	// Jahren -> Jahr, Herren -> Herr). The frequency guard stops rare junk
	// stems like "Glock" (from "Glocken") from swallowing the real word.
	baseCounts := make(map[string]int, len(counts))
	for lower, n := range counts {
		baseCounts[lower] = n
	}
	suffixes := []string{"en", "es", "e", "s", "n"}
	type move struct {
		from, to string
		count    int
	}
	var moves []move
	for lower, n := range baseCounts {
		if lowerSeen[lower] {
			continue
		}
		for _, suf := range suffixes {
			if len(lower) <= len(suf)+3 || !strings.HasSuffix(lower, suf) {
				continue
			}
			stem := strings.TrimSuffix(lower, suf)
			if baseCounts[stem] >= n && n > 0 && !lowerSeen[stem] {
				moves = append(moves, move{lower, stem, n})
				break
			}
		}
	}
	for _, m := range moves {
		counts[m.to] += m.count
		delete(counts, m.from)
		delete(firstUpper, m.from)
	}

	type entry struct {
		Word  string
		Count int
	}
	var entries []entry
	for lower, n := range counts {
		word := firstUpper[lower]
		if lowerSeen[lower] {
			continue // appears in lowercase somewhere: adjective, verb or sentence-start artefact
		}
		if len([]rune(word)) < 4 || len([]rune(word)) > 12 {
			continue
		}
		if n < *minCount {
			continue
		}
		if block[strings.ToLower(word)] {
			continue
		}
		entries = append(entries, entry{word, n})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Count != entries[j].Count {
			return entries[i].Count > entries[j].Count
		}
		return entries[i].Word < entries[j].Word
	})
	if len(entries) > *maxWords {
		entries = entries[:*maxWords]
	}

	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Word)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %d words to %s\n", len(entries), *out)
}

// loadSource returns the text of a source, from cacheDir if present.
func loadSource(src source, cacheDir string) (string, error) {
	if cacheDir != "" {
		path := filepath.Join(cacheDir, fmt.Sprintf("pg%d.txt", src.ID))
		if data, err := os.ReadFile(path); err == nil && len(data) > 5000 {
			fmt.Printf("%-45s cached %s\n", src.Title, path)
			return string(data), nil
		}
		text, err := fetch(src.ID)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return "", err
		}
		return text, nil
	}
	return fetch(src.ID)
}

// mirrors are tried in order; gutenberg.org is regularly down for maintenance.
var mirrors = []string{
	"https://www.gutenberg.org",
	"https://gutenberg.pglaf.org",
}

func fetch(id int) (string, error) {
	path := fmt.Sprintf("/cache/epub/%d/pg%d.txt", id, id)
	var lastErr error
	for _, base := range mirrors {
		text, err := fetchURL(base + path)
		if err == nil {
			return text, nil
		}
		lastErr = err
		fmt.Fprintf(os.Stderr, "  %s: %v (trying next mirror)\n", base, err)
	}
	return "", lastErr
}

func fetchURL(url string) (string, error) {
	client := &http.Client{Timeout: 90 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ernest-wordlist/1.0 (+https://testbild.tv)")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if len(data) < 5000 {
		return "", fmt.Errorf("GET %s: response too short (%d bytes), maintenance page?", url, len(data))
	}
	return string(data), nil
}

// stripGutenbergBoilerplate removes the Project Gutenberg header and footer.
func stripGutenbergBoilerplate(text string) string {
	if i := strings.Index(text, "*** START OF"); i >= 0 {
		if nl := strings.IndexByte(text[i:], '\n'); nl >= 0 {
			text = text[i+nl+1:]
		}
	}
	if i := strings.Index(text, "*** END OF"); i >= 0 {
		text = text[:i]
	}
	return text
}

// nounTriggers are words that typically precede a noun in German: articles,
// possessives, quantifiers and prepositions. Requiring one of them in front of
// a capitalised word separates nouns from the proper names that flood a novel
// corpus.
var nounTriggers = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`der die das den dem des ein eine einen einem einer eines
		kein keine keinen keinem keiner keines mein meine meinen meinem meiner meines
		dein deine deinen deinem deiner deines sein seine seinen seinem seiner seines
		ihr ihre ihren ihrem ihrer ihres unser unsere unseren unserem unserer unseres
		euer eure euren eurem eurer eures dieser diese diesen diesem dieser dieses
		jeder jede jeden jedem jeder jedes alle allen aller alles beide beiden
		zwei drei vier fünf sechs sieben acht neun zehn hundert tausend
		mit ohne für gegen über unter von vom zu zum zur bei beim nach aus vor vorm
		hinter vor auf in im an am neben zwischen durch um entlang trotz wegen
		statt während innerhalb außerhalb diesseits jenseits` + "\n") {
		nounTriggers[w] = true
	}
}

// scanNouns counts capitalised words that follow a determiner or preposition
// and never appear in lowercase. A newline is treated as a space (Project
// Gutenberg wraps lines), a blank line as a paragraph start.
func scanNouns(text string, counts map[string]int, lowerSeen map[string]bool, firstUpper map[string]string) {
	sentenceStart := true
	var token []rune
	prev := ""
	prevNewline := false

	flush := func() {
		if len(token) == 0 {
			return
		}
		word := string(token)
		token = token[:0]
		if !isWord(word) {
			return
		}
		lower := strings.ToLower(word)
		if fixed, ok := spellingFixes[lower]; ok {
			lower = fixed
			r := []rune(fixed)
			word = string(unicode.ToUpper(r[0])) + string(r[1:])
		}
		switch {
		case sentenceStart:
			// Says nothing about the word type: neither counted nor used as
			// evidence against it.
		case !unicode.IsUpper([]rune(word)[0]):
			lowerSeen[lower] = true
		case nounTriggers[prev]:
			counts[lower]++
			if _, ok := firstUpper[lower]; !ok {
				firstUpper[lower] = word
			}
		}
		prev = lower
		sentenceStart = false
	}

	for _, r := range text {
		if unicode.IsLetter(r) || r == '-' || r == '\'' || r == '\u2019' {
			token = append(token, r)
			prevNewline = false
			continue
		}

		flush()

		switch {
		case r == '\n':
			if prevNewline {
				sentenceStart = true
				prev = ""
			}
			prevNewline = true
			continue
		case strings.ContainsRune(".!?;:", r):
			sentenceStart = true
			prev = ""
		case unicode.IsSpace(r):
			// keeps prev
		default:
			prev = ""
		}
		prevNewline = false
	}
	flush()
}

// spellingFixes modernises a handful of pre-1996 spellings that appear in the
// corpus. Everything else keeps the spelling of its source text.
var spellingFixes = map[string]string{
	"bewußtsein": "bewusstsein",
	"entschluß":  "entschluss",
	"schluß":     "schluss",
	"schluße":    "schluss",
	"fluß":       "fluss",
	"mißtrauen":  "misstrauen",
	"prozeß":     "prozess",
	"einfluß":    "einfluss",
	"überfluß":   "überfluss",
	"imbiß":      "imbiss",
	"eßzimmer":   "esszimmer",
	"eßsaal":     "esssaal",
	"eßsaale":    "esssaal",
	"genuß":      "genuss",
	"kuß":        "kuss",
	"schloß":     "schloss",
	"verhältniß": "verhältnis",
	"numerirten": "nummerierten",
}

func isWord(w string) bool {
	if strings.HasPrefix(w, "-") || strings.HasSuffix(w, "-") {
		return false
	}
	for _, r := range w {
		if !unicode.IsLetter(r) && r != '-' && r != '\'' && r != '’' {
			return false
		}
	}
	return true
}

func readBlocklist(path string) map[string]bool {
	block := map[string]bool{}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return block
		}
		log.Fatalf("blocklist: %v", err)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		block[strings.ToLower(line)] = true
	}
	if err := s.Err(); err != nil {
		log.Fatalf("blocklist: %v", err)
	}
	return block
}
