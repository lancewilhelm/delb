// Package dictionary looks up English words in the copy of Open English
// WordNet that the binary carries, so a lookup never leaves the server.
package dictionary

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	_ "embed"
)

// Run build/main.go to make this file from a WordNet release.
//
//go:embed wordnet.zip
var wordnet string

var openArchive = sync.OnceValues(func() (*zip.Reader, error) {
	return zip.NewReader(strings.NewReader(wordnet), int64(len(wordnet)))
})

// Sense is one meaning of a word.
type Sense struct {
	Definition string `json:"definition"`
	Example    string `json:"example,omitempty"`
}

// Entry is a word as one part of speech.
type Entry struct {
	Word         string  `json:"word"`
	PartOfSpeech string  `json:"partOfSpeech"`
	Senses       []Sense `json:"senses"`
}

// MaxWordLength is the longest text, in bytes, that Lookup accepts.
const MaxWordLength = 100

const maxEntries = 6

// The archive has one file for each pair of first letters. Its lines are
// either an entry (key, tab, part of speech, tab, Entry) or an irregular form
// (key, tab, "=" and the part of speech, tab, the key of the base word).

// Key is the form of a word that the archive is sorted by.
func Key(word string) string {
	word = strings.NewReplacer("’", "'", "‘", "'", "­", "", "_", " ").Replace(word)
	return strings.ToLower(strings.Join(strings.Fields(word), " "))
}

// ShardName is the archive file that holds a key.
func ShardName(key string) string {
	name := []byte("__")
	for i := 0; i < len(name) && i < len(key); i++ {
		if c := key[i]; c >= 'a' && c <= 'z' {
			name[i] = c
		}
	}
	return string(name)
}

type line struct{ pos, value string }

func readLines(key string) ([]line, error) {
	archive, err := openArchive()
	if err != nil {
		return nil, fmt.Errorf("open dictionary: %w", err)
	}
	file, err := archive.Open(ShardName(key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open dictionary shard: %w", err)
	}
	defer file.Close()
	var lines []line
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		rest, ok := strings.CutPrefix(scanner.Text(), key+"\t")
		if !ok {
			if len(lines) > 0 {
				break // The lines are sorted by key.
			}
			continue
		}
		pos, value, _ := strings.Cut(rest, "\t")
		lines = append(lines, line{pos, value})
	}
	return lines, scanner.Err()
}

// Regular endings, by part of speech. Irregular forms are in the archive.
var endings = []struct{ pos, ending, base string }{
	{"noun", "s", ""}, {"noun", "ses", "s"}, {"noun", "xes", "x"}, {"noun", "zes", "z"},
	{"noun", "ches", "ch"}, {"noun", "shes", "sh"}, {"noun", "men", "man"}, {"noun", "ies", "y"},
	{"verb", "s", ""}, {"verb", "ies", "y"}, {"verb", "es", "e"}, {"verb", "es", ""},
	{"verb", "ied", "y"}, {"verb", "ed", "e"}, {"verb", "ed", ""}, {"verb", "ing", "e"}, {"verb", "ing", ""},
	{"adjective", "er", ""}, {"adjective", "est", ""}, {"adjective", "er", "e"}, {"adjective", "est", "e"},
}

// Lookup finds a word or a short phrase. A changed form, such as "ran" or
// "houses", also finds the word that it comes from. It returns no entries
// for a word that the dictionary does not have.
func Lookup(word string) ([]Entry, error) {
	entries := []Entry{}
	key := Key(word)
	if key == "" || len(key) > MaxWordLength {
		return entries, nil
	}
	seen := map[string]bool{}
	// add appends the entries of a key, only as pos unless it is empty.
	add := func(key, pos string) ([]line, error) {
		lines, err := readLines(key)
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			if strings.HasPrefix(l.pos, "=") || (pos != "" && l.pos != pos) || seen[l.value] {
				continue
			}
			seen[l.value] = true
			var entry Entry
			if err := json.Unmarshal([]byte(l.value), &entry); err != nil {
				return nil, fmt.Errorf("read dictionary entry: %w", err)
			}
			entries = append(entries, entry)
		}
		return lines, nil
	}

	lines, err := add(key, "")
	if err != nil {
		return nil, err
	}
	// "Polish" and "polish" share a key. The one that was asked for goes first.
	written := strings.TrimSpace(word)
	slices.SortStableFunc(entries, func(a, b Entry) int {
		switch {
		case (a.Word == written) == (b.Word == written):
			return 0
		case a.Word == written:
			return -1
		default:
			return 1
		}
	})
	for _, l := range lines {
		if pos, ok := strings.CutPrefix(l.pos, "="); ok {
			if _, err := add(l.value, pos); err != nil {
				return nil, err
			}
		}
	}
	if owner, ok := strings.CutSuffix(key, "'s"); ok {
		key = owner
		if _, err := add(key, ""); err != nil {
			return nil, err
		}
	}
	for _, e := range endings {
		stem, ok := strings.CutSuffix(key, e.ending)
		if !ok || len(stem) < 2 {
			continue
		}
		if _, err := add(stem+e.base, e.pos); err != nil {
			return nil, err
		}
	}
	return entries[:min(len(entries), maxEntries)], nil
}
