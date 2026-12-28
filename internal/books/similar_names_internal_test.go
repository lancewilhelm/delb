package books

import (
	"slices"
	"testing"
)

func groupedNames(kind entityKind, names ...string) [][]string {
	rows := make([]similarName, len(names))
	for i, name := range names {
		rows[i] = similarName{ID: name, Name: name, BookCount: len(names) - i}
	}
	var out [][]string
	for _, group := range groupSimilarNames(kind, rows, nil) {
		var found []string
		for _, name := range group.Names {
			found = append(found, name.Name)
		}
		out = append(out, found)
	}
	return out
}

func TestGroupSimilarNames(t *testing.T) {
	alike := map[entityKind][][]string{
		entityAuthors: {
			{"Maren Oldacre", "M. Oldacre", "Oldacre, Maren"},
			{"J. T. Vance", "JT Vance", "J.T. Vance", "Vance, J. T."},
			{"Ursa K. Le Quill", "Ursa Le Quill", "Le Quill, Ursa K."},
			{"Zoë Brandt", "Zoe Brandt", "ZOE BRANDT"},
			{"Tom Reed, Jr.", "Tom Reed Jr"},
			{"Siobhan O'Dell", "Siobhan O’Dell"},
		},
		entitySeries: {
			{"Hollis & Wren", "Hollis and Wren"},
			{"The Salt Cycle", "Salt Cycle", "Salt-Cycle"},
			{"Orbital", "Orbital Series"},
		},
		entityPublishers: {
			{"Tallow & Finch", "Tallow and Finch Ltd", "Tallow & Finch, Ltd."},
			{"Lantern", "Lantern Books", "The Lantern Press"},
			{"Finch & Co.", "Finch"},
		},
	}
	for kind, groups := range alike {
		for _, want := range groups {
			if got := groupedNames(kind, want...); len(got) != 1 || !slices.Equal(got[0], want) {
				t.Errorf("%s %q grouped as %q", kind, want, got)
			}
		}
	}

	apart := map[entityKind][][]string{
		entityAuthors: {
			{"Maren Oldacre", "Mark Oldacre"},
			{"Maren Oldacre", "Oldacre"},
			{"Maren Oldacre", "Maren Vance"},
			{"Tom A. Reed", "Tom B. Reed"},
			{"かみ", "がみ"},
			{"...", "???"},
		},
		entitySeries:     {{"Salt Cycle", "Salt Cycle 2"}, {"The Series", "Orbital Series"}},
		entityPublishers: {{"Press", "Books"}, {"Lantern House", "Lantern"}},
	}
	for kind, groups := range apart {
		for _, names := range groups {
			if got := groupedNames(kind, names...); len(got) != 0 {
				t.Errorf("%s %q grouped as %q, want apart", kind, names, got)
			}
		}
	}

	// An initial that fits two people joins one of them, never both.
	got := groupedNames(entityAuthors, "Maren Oldacre", "Mark Oldacre", "M. Oldacre")
	if len(got) != 1 || !slices.Equal(got[0], []string{"Maren Oldacre", "M. Oldacre"}) {
		t.Errorf("ambiguous initial grouped as %q", got)
	}
}
