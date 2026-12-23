// Command build makes ../wordnet.zip from the JSON release of Open English
// WordNet (https://github.com/globalwordnet/english-wordnet/releases).
//
//	go run ./internal/dictionary/build <directory with the .json files>
package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lancewilhelm/delb/internal/dictionary"
)

const (
	output  = "internal/dictionary/wordnet.zip"
	license = "internal/dictionary/WORDNET_LICENSE.txt"
	// Words such as "run" have dozens of senses. The common ones come first.
	maxSenses = 8
)

var partsOfSpeech = map[string]string{"n": "noun", "v": "verb", "a": "adjective", "s": "adjective", "r": "adverb"}

type synset struct {
	Definition []string `json:"definition"`
	Example    []any    `json:"example"`
}

type word struct {
	Form  []string `json:"form"`
	Sense []struct {
		Synset string `json:"synset"`
	} `json:"sense"`
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: build <directory with the .json files>")
	}
	if err := build(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func build(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return err
	}
	synsets := map[string]synset{}
	words := map[string]map[string]word{}
	for _, file := range files {
		name := filepath.Base(file)
		switch {
		case name == "frames.json":
			continue
		case strings.HasPrefix(name, "entries-"):
			err = readJSON(file, &words)
		default:
			err = readJSON(file, &synsets)
		}
		if err != nil {
			return err
		}
	}
	if len(words) == 0 || len(synsets) == 0 {
		return fmt.Errorf("no WordNet files in %s", dir)
	}

	shards := map[string][]string{}
	add := func(key, pos, value string) {
		shard := dictionary.ShardName(key)
		shards[shard] = append(shards[shard], key+"\t"+pos+"\t"+value+"\n")
	}
	for lemma, parts := range words {
		key := dictionary.Key(lemma)
		// "n-1" and "n-2" are nouns that are pronounced differently.
		for tag, w := range parts {
			pos := partsOfSpeech[tag[:1]]
			entry := dictionary.Entry{Word: lemma, PartOfSpeech: pos}
			for _, s := range w.Sense {
				found, ok := synsets[s.Synset]
				if !ok || len(found.Definition) == 0 {
					return fmt.Errorf("%s: no definition for %s", lemma, s.Synset)
				}
				sense := dictionary.Sense{Definition: found.Definition[0]}
				// Examples with a source are quotations from other works.
				for _, example := range found.Example {
					if text, ok := example.(string); ok && strings.Contains(strings.ToLower(text), key) {
						sense.Example = text
						break
					}
				}
				entry.Senses = append(entry.Senses, sense)
				if len(entry.Senses) == maxSenses {
					break
				}
			}
			value, err := json.Marshal(entry)
			if err != nil {
				return err
			}
			add(key, pos, string(value))
			for _, form := range w.Form {
				if form := dictionary.Key(form); form != key {
					add(form, "="+pos, key)
				}
			}
		}
	}

	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	archive.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestCompression)
	})
	// The license asks for its notice in every copy, so the binary carries it.
	notice, err := os.ReadFile(license)
	if err != nil {
		return err
	}
	w, err := archive.CreateHeader(&zip.FileHeader{Name: filepath.Base(license), Method: zip.Store})
	if err != nil {
		return err
	}
	if _, err := w.Write(notice); err != nil {
		return err
	}
	names := make([]string, 0, len(shards))
	for name := range shards {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		lines := shards[name]
		slices.Sort(lines)
		w, err := archive.Create(name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, strings.Join(slices.Compact(lines), "")); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return os.WriteFile(output, out.Bytes(), 0o644)
}
