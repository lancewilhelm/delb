package epub_test

import (
	"encoding/binary"
	"testing"

	"github.com/lancewilhelm/delb/internal/epub"
)

// zip64Archive is a minimal ZIP64 tail whose offsets the test controls.
func zip64Archive(recordOffset, centralOffset uint64) []byte {
	record := make([]byte, 56)
	binary.LittleEndian.PutUint32(record, 0x06064b50)
	binary.LittleEndian.PutUint64(record[32:], 1)
	binary.LittleEndian.PutUint64(record[48:], centralOffset)
	locator := make([]byte, 20)
	binary.LittleEndian.PutUint32(locator, 0x07064b50)
	binary.LittleEndian.PutUint64(locator[8:], recordOffset)
	end := make([]byte, 22)
	binary.LittleEndian.PutUint32(end, 0x06054b50)
	binary.LittleEndian.PutUint16(end[10:], 0xffff)
	binary.LittleEndian.PutUint32(end[16:], 0xffffffff)
	return append(append(record, locator...), end...)
}

func TestZip64OffsetsThatWrapAreRejected(t *testing.T) {
	for name, input := range map[string][]byte{
		"directory record":  zip64Archive(1<<64-16, 0),
		"central directory": zip64Archive(0, 1<<64-16),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := epub.ReadArchive(input, nil); err == nil {
				t.Fatal("ReadArchive accepted an offset outside the file")
			}
		})
	}
}
