package comic

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"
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

func TestFromCBR(t *testing.T) {
	first, second := page(t, 2, 3), page(t, 4, 6)
	cbz, err := FromCBR(rarArchive(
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
	if same, err := FromCBR(zipped); err != nil || !bytes.Equal(same, zipped) {
		t.Fatalf("a ZIP named CBR changed: %v", err)
	}

	broken := rarArchive([2]string{"1.png", first})
	broken[len(broken)-20] ^= 0xff
	for name, data := range map[string][]byte{
		"text": []byte("not an archive"), "wrong checksum": broken, "cut short": rarArchive([2]string{"1.png", first})[:60],
	} {
		if _, err := FromCBR(data); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}
