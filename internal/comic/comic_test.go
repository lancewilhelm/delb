package comic

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func page(t *testing.T, width, height int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func archive(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, file := range files {
		w, err := zw.Create(file[0])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(file[1]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const info = `<?xml version="1.0"?><ComicInfo>
<Title> The Paper Fleet </Title><Series>Harbor Lights</Series><Number>2.5</Number>
<Writer>Mira Example, Second Writer</Writer><Publisher>Example Press</Publisher><Genre>Adventure, Sea</Genre>
<Summary>Boats.</Summary><Year>2021</Year><Month>4</Month><LanguageISO>en</LanguageISO>
<Manga>YesAndRightToLeft</Manga><GTIN>978-0-00-000000-2</GTIN>
<Pages><Page Image="0"/><Page Image="1" Type="FrontCover" Bookmark="One"/><Page Image="99" Bookmark="Nowhere"/></Pages>
</ComicInfo>`

func TestOpenAndReadPages(t *testing.T) {
	file := filepath.Join(t.TempDir(), "comic.cbz")
	write := func(data []byte) {
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(archive(t,
		[2]string{"ch 1b/1.png", page(t, 5, 5)},
		[2]string{"ch 1/page10.PNG", page(t, 40, 20)},
		[2]string{"ch 1/page2.png", page(t, 20, 30)},
		[2]string{"ch 1/page003.png", "broken"},
		[2]string{"__MACOSX/ch 1/._page2.png", "x"},
		[2]string{"ch 1/.hidden.png", "x"},
		[2]string{"notes.txt", "x"},
		[2]string{"ComicInfo.xml", info},
	))
	got, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range got.Pages {
		names = append(names, p.name)
	}
	if want := []string{"ch 1/page2.png", "ch 1/page003.png", "ch 1/page10.PNG", "ch 1b/1.png"}; !slices.Equal(names, want) {
		t.Fatalf("pages = %q, want %q", names, want)
	}
	if got.Pages[0].Width != 20 || got.Pages[0].Height != 30 || got.Pages[1].Width != 0 {
		t.Fatalf("page sizes = %+v", got.Pages)
	}
	if !got.RightToLeft || !slices.Equal(got.Bookmarks, []Bookmark{{Label: "One", Page: 2}}) {
		t.Fatalf("comic = %+v", got)
	}
	data, mediaType, err := ReadPage(file, 3)
	if err != nil || mediaType != "image/png" || string(data) != page(t, 40, 20) {
		t.Fatalf("ReadPage = %d bytes, %q, %v", len(data), mediaType, err)
	}
	for _, number := range []int{0, 5} {
		if _, _, err := ReadPage(file, number); !errors.Is(err, ErrPageNotFound) {
			t.Fatalf("ReadPage(%d) error = %v", number, err)
		}
	}
	for _, data := range [][]byte{[]byte("not a zip"), archive(t, [2]string{"notes.txt", "x"})} {
		write(data)
		if _, err := Open(file); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Open error = %v, want ErrInvalid", err)
		}
		if _, err := ReadUpload(data, "x", true); !errors.Is(err, ErrInvalid) {
			t.Fatalf("ReadUpload error = %v, want ErrInvalid", err)
		}
	}
}

func TestReadUpload(t *testing.T) {
	first, second := page(t, 2, 3), page(t, 4, 6)
	got, err := ReadUpload(archive(t, [2]string{"1.png", first}, [2]string{"2.png", second}, [2]string{"ComicInfo.xml", info}), "file name", true)
	if err != nil {
		t.Fatal(err)
	}
	m := got.Metadata
	if m.Title != "The Paper Fleet" || m.Author != "Mira Example" || m.Series != "Harbor Lights" || m.SeriesIndex == nil || *m.SeriesIndex != 2.5 ||
		m.Published != "2021-04" || m.Language != "en" || m.ISBN != "9780000000002" || m.Description != "Boats." ||
		!slices.Equal(m.Subjects, []string{"Adventure", "Sea"}) {
		t.Fatalf("metadata = %+v", m)
	}
	if got.Cover == nil || string(got.Cover.Data) != second || got.Cover.MediaType != "image/png" {
		t.Fatal("the cover is not the page marked FrontCover")
	}

	for name, tc := range map[string]struct{ info, title string }{
		"no metadata":     {"", "file name"},
		"broken metadata": {"<ComicInfo><Series>x", "file name"},
		"series only":     {"<ComicInfo><Series>Tide</Series><Volume>3</Volume></ComicInfo>", "Tide #3"},
	} {
		files := [][2]string{{"1.png", first}}
		if tc.info != "" {
			files = append(files, [2]string{"ComicInfo.xml", tc.info})
		}
		got, err := ReadUpload(archive(t, files...), "file name", true)
		if err != nil || got.Metadata.Title != tc.title || got.Metadata.Author != "Unknown Author" || string(got.Cover.Data) != first {
			t.Errorf("%s: %+v, %v", name, got.Metadata, err)
		}
	}
}
