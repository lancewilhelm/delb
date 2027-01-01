package storage

import (
	"path"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBookFolderKeepsIDAndFitsFilesystem(t *testing.T) {
	const id = "12345678-aaaa-bbbb-cccc-ddddeeeeffff"
	for _, tc := range []struct{ name, title, wantTitle string }{
		{"short", "The Dune", "The Dune"},
		{"longest title that fits", strings.Repeat("a", 69), strings.Repeat("a", 69)},
		{"one over", strings.Repeat("a", 70), strings.Repeat("a", 69)},
		{"over 80 runes", strings.Repeat("a", 200), strings.Repeat("a", 69)},
		{"cut at a space", strings.Repeat("a", 68) + " bcd", strings.Repeat("a", 68)},
		{"CJK", strings.Repeat("書", 100), strings.Repeat("書", 69)},
		{"emoji", strings.Repeat("📚", 100), strings.Repeat("📚", 57)},
		{"empty", "", "Untitled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.wantTitle + " (12345678)"
			if got := MakeBookFolderName(tc.title, id); got != want {
				t.Fatalf("MakeBookFolderName = %q, want %q", got, want)
			}
			dir := CanonicalBookDir([]string{tc.title}, tc.title, id)
			if got := path.Base(dir); got != want {
				t.Fatalf("CanonicalBookDir folder = %q, want %q", got, want)
			}
			file := BuildBookStorageRelativePath([]string{tc.title}, tc.title, id, tc.title+".epub")
			for _, segment := range strings.Split(file, "/") {
				if len(segment) > 255 || utf8.RuneCountInString(segment) > 80 || !utf8.ValidString(segment) {
					t.Fatalf("segment %q has %d bytes", segment, len(segment))
				}
			}
		})
	}
}

func TestBookFolderCleansID(t *testing.T) {
	if got := CanonicalBookDir([]string{"Ada"}, "Book", "a/../b"); got != "library/Ada/Book (a . b)" {
		t.Fatalf("CanonicalBookDir = %q", got)
	}
}
