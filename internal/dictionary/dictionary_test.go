package dictionary

import (
	"strings"
	"testing"
)

func TestLookup(t *testing.T) {
	for _, tc := range []struct {
		word string
		want string // The first entry, or one that must be found.
		pos  string
	}{
		{"lantern", "lantern", "noun"},
		{"Lantern", "lantern", "noun"},
		{"  hot\n dog ", "hot dog", "noun"},
		{"houses", "house", "noun"},
		{"cities", "city", "noun"},
		{"women", "woman", "noun"},
		{"ran", "run", "verb"},
		{"zipped", "zip", "verb"},
		{"baking", "bake", "verb"},
		{"happiest", "happy", "adjective"},
		{"sailor’s", "sailor", "noun"},
		{"har­bor", "harbor", "noun"},
	} {
		entries, err := Lookup(tc.word)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, e := range entries {
			if e.Word == tc.want && e.PartOfSpeech == tc.pos && len(e.Senses) > 0 && e.Senses[0].Definition != "" {
				found = true
			}
		}
		if !found {
			t.Errorf("Lookup(%q) = %+v, want %s (%s)", tc.word, entries, tc.want, tc.pos)
		}
	}
}

func TestLookupPutsTheWrittenCaseFirst(t *testing.T) {
	for _, word := range []string{"Polish", "polish"} {
		entries, err := Lookup(word)
		if err != nil || len(entries) < 2 {
			t.Fatalf("Lookup(%q) = %+v, %v", word, entries, err)
		}
		if entries[0].Word != word {
			t.Errorf("Lookup(%q) starts with %q", word, entries[0].Word)
		}
	}
}

func TestLookupWithoutAMatch(t *testing.T) {
	for _, word := range []string{"", "  ", "qzxv", "漢字", "../../etc", strings.Repeat("a", 200)} {
		entries, err := Lookup(word)
		if err != nil || entries == nil || len(entries) != 0 {
			t.Errorf("Lookup(%.20q) = %+v, %v; want an empty list", word, entries, err)
		}
	}
}

func BenchmarkLookup(b *testing.B) {
	for b.Loop() {
		if _, err := Lookup("containers"); err != nil {
			b.Fatal(err)
		}
	}
}
