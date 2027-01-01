package comic

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"
)

// rarArchive writes a RAR 4 archive whose files are stored, not compressed.
func rarArchive(files ...[2]string) []byte {
	out := bytes.NewBufferString("Rar!\x1a\x07\x00")
	block := func(kind byte, flags uint16, body, data []byte) {
		head := []byte{kind}
		head = binary.LittleEndian.AppendUint16(head, flags)
		head = binary.LittleEndian.AppendUint16(head, uint16(len(body)+7))
		head = append(head, body...)
		_ = binary.Write(out, binary.LittleEndian, uint16(crc32.ChecksumIEEE(head)))
		out.Write(head)
		out.Write(data)
	}
	block(0x73, 0, make([]byte, 6), nil)
	for _, file := range files {
		name, data := file[0], []byte(file[1])
		body := binary.LittleEndian.AppendUint32(nil, uint32(len(data)))
		body = binary.LittleEndian.AppendUint32(body, uint32(len(data)))
		body = append(body, 0)
		body = binary.LittleEndian.AppendUint32(body, crc32.ChecksumIEEE(data))
		body = binary.LittleEndian.AppendUint32(body, 0x5a210000)
		body = append(body, 29, 0x30)
		body = binary.LittleEndian.AppendUint16(body, uint16(len(name)))
		body = binary.LittleEndian.AppendUint32(body, 0x20)
		block(0x74, 0x8000, append(body, name...), data)
	}
	block(0x7b, 0, nil, nil)
	return out.Bytes()
}

func TestToCBZFromRAR(t *testing.T) {
	first, second := page(t, 2, 3), page(t, 4, 6)
	cbz, err := ToCBZ(rarArchive(
		[2]string{`ch\2.png`, second}, [2]string{`ch\1.png`, first},
		[2]string{"setup.exe", "MZ"}, [2]string{"ComicInfo.xml", info},
	))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadUpload(cbz, "x", true)
	if err != nil || got.Metadata.Title != "The Paper Fleet" || string(got.Cover.Data) != second {
		t.Fatalf("converted comic = %+v, %v", got.Metadata, err)
	}
	if bytes.Contains(cbz, []byte("setup.exe")) {
		t.Fatal("a file that is not a page was kept")
	}

	zipped := archive(t, [2]string{"1.png", first})
	if same, err := ToCBZ(zipped); err != nil || !bytes.Equal(same, zipped) {
		t.Fatalf("a ZIP named CBR changed: %v", err)
	}

	broken := rarArchive([2]string{"1.png", first})
	broken[len(broken)-20] ^= 0xff
	for name, data := range map[string][]byte{
		"text": []byte("not an archive"), "wrong checksum": broken, "cut short": rarArchive([2]string{"1.png", first})[:60],
	} {
		if _, err := ToCBZ(data); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

// The files in testdata hold the synthetic pages of review/comic-fixture.mjs,
// a BMP page, and a text file, packed by
// libarchive, and by py7zr for the x86 filter.
func TestToCBZFrom7z(t *testing.T) {
	for _, name := range []string{"lzma1", "lzma2", "ppmd", "x86"} {
		data, err := os.ReadFile(filepath.Join("testdata", name+".cb7"))
		if err != nil {
			t.Fatal(err)
		}
		cbz, err := ToCBZ(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		file := filepath.Join(t.TempDir(), "comic.cbz")
		if err := os.WriteFile(file, cbz, 0o600); err != nil {
			t.Fatal(err)
		}
		parsed, err := Open(file)
		if err != nil || len(parsed.Pages) != 7 || parsed.Pages[4].Width != 1200 || parsed.Pages[6].Height != 900 {
			t.Fatalf("%s: comic = %+v, %v", name, parsed, err)
		}
		if _, mediaType, err := ReadPage(file, 7); err != nil || mediaType != "image/bmp" {
			t.Fatalf("%s: last page is %q, %v", name, mediaType, err)
		}
		if bytes.Contains(cbz, []byte("notes.txt")) {
			t.Fatalf("%s: a file that is not a page was kept", name)
		}
		for i := 40; i < len(data); i += 97 {
			broken := bytes.Clone(data)
			broken[i] ^= 0xff
			if got, err := ToCBZ(broken); err == nil && !bytes.Equal(got, cbz) {
				t.Fatalf("%s: damage at byte %d changed the comic without an error", name, i)
			}
		}
		if _, err := ToCBZ(data[:len(data)/2]); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: half a file: %v", name, err)
		}
	}
}

func Test7zLimitsMemory(t *testing.T) {
	stream := bytes.NewReader(make([]byte, 64))
	huge := []byte{0x5d, 0xff, 0xff, 0xff, 0xff}
	for name, c := range map[string]coder7z{
		"LZMA":  {method: "\x03\x01\x01", properties: huge, size: maxUnpackedBytes + 1},
		"LZMA2": {method: "\x21", properties: []byte{40}, size: maxUnpackedBytes + 1},
		"PPMd":  {method: "\x03\x04\x01", properties: huge, size: 100},
	} {
		if _, err := c.open(stream); !errors.Is(err, err7zMemory) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Four billion files, in a header of a few bytes.
	many := []byte{0xf0, 0xff, 0xff, 0xff, 0xff}
	for name, header := range map[string][]byte{
		"files":   append([]byte{id7zHeader, id7zFiles}, many...),
		"streams": append([]byte{id7zHeader, id7zMainStreams, id7zPackInfo, 0}, many...),
		"folders": append([]byte{id7zHeader, id7zMainStreams, id7zUnpackInfo, id7zFolder}, many...),
	} {
		header = append(header, make([]byte, 16)...)
		data := append([]byte("7z\xbc\xaf\x27\x1c\x00\x04"), make([]byte, 12)...)
		data = binary.LittleEndian.AppendUint64(data, uint64(len(header)))
		data = binary.LittleEndian.AppendUint32(data, crc32.ChecksumIEEE(header))
		if _, err := ToCBZ(append(data, header...)); !errors.Is(err, err7zFormat) {
			t.Errorf("many %s: %v", name, err)
		}
	}
}

func TestToCBZFromTar(t *testing.T) {
	first := page(t, 2, 3)
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	for _, file := range []tar.Header{
		{Name: "ch/", Typeflag: tar.TypeDir}, {Name: "ch/2.png", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
		{Name: "ch/1.png", Typeflag: tar.TypeReg, Size: int64(len(first))}, {Name: "ComicInfo.xml", Typeflag: tar.TypeReg, Size: int64(len(info))},
	} {
		if err := tw.WriteHeader(&file); err != nil {
			t.Fatal(err)
		}
		if file.Size > 0 {
			_, _ = tw.Write([]byte(map[bool]string{true: first, false: info}[file.Name == "ch/1.png"]))
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var packed bytes.Buffer
	gz := gzip.NewWriter(&packed)
	_, _ = gz.Write(plain.Bytes())
	_ = gz.Close()
	for name, data := range map[string][]byte{"tar": plain.Bytes(), "tar.gz": packed.Bytes()} {
		cbz, err := ToCBZ(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := ReadUpload(cbz, "x", true)
		if err != nil || got.Metadata.Title != "The Paper Fleet" || string(got.Cover.Data) != first {
			t.Fatalf("%s: converted comic = %+v, %v", name, got.Metadata, err)
		}
		if bytes.Contains(cbz, []byte("2.png")) {
			t.Fatalf("%s: a link was kept", name)
		}
	}
	if _, err := ToCBZ(packed.Bytes()[:packed.Len()/2]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("half a file: %v", err)
	}
}

// A limit that falls between two files must not look like the end of the archive.
func TestTarLimitIsNotTheEnd(t *testing.T) {
	var data bytes.Buffer
	tw := tar.NewWriter(&data)
	for _, file := range [][2]string{
		{"1.png", page(t, 2, 3)}, {"notes.txt", string(make([]byte, 1024))}, {"2.png", page(t, 4, 6)},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: file[0], Typeflag: tar.TypeReg, Size: int64(len(file[1]))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(file[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	convert := func(limit int) (int, error) {
		pages := &pageWriter{zip: zip.NewWriter(io.Discard)}
		err := pages.addTar(data.Bytes(), int64(limit))
		return pages.entries, err
	}
	// Tar files start and end on 512-byte blocks, so this covers every boundary.
	for limit := 512; limit < data.Len(); limit += 512 {
		if pages, err := convert(limit); err == nil {
			t.Errorf("a limit of %d bytes gave %d pages and no error", limit, pages)
		}
	}
	if pages, err := convert(data.Len()); err != nil || pages != 2 {
		t.Fatalf("an archive of exactly the limit gave %d pages, %v", pages, err)
	}
}

func TestBMPCoverBecomesPNG(t *testing.T) {
	var raw bytes.Buffer
	if err := bmp.Encode(&raw, image.NewGray(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	got, err := ReadUpload(archive(t, [2]string{"1.bmp", raw.String()}), "x", true)
	if err != nil || got.Cover == nil || got.Cover.MediaType != "image/png" || !bytes.HasPrefix(got.Cover.Data, []byte("\x89PNG")) {
		t.Fatalf("cover = %+v, %v", got.Cover, err)
	}
}
