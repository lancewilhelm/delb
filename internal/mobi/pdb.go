package mobi

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

const (
	MaxFileSize  = 512 * 1024 * 1024
	pdbHeaderLen = 78
)

type PDBHeader struct {
	Name       string
	Type       string
	Creator    string
	NumRecords uint16
}

type recordRange struct {
	Start uint32
	End   uint32
}

func checkFileSize(size int) error {
	if size > MaxFileSize {
		return newError(ErrFileTooLarge, "MOBI/AZW3 exceeds the 512 MiB file limit", nil)
	}
	return nil
}

func parsePDB(input []byte) (PDBHeader, []recordRange, error) {
	if err := checkFileSize(len(input)); err != nil {
		return PDBHeader{}, nil, err
	}
	if len(input) < pdbHeaderLen {
		return PDBHeader{}, nil, newError(ErrInvalidMobi, "file is shorter than the 78-byte PalmDB header", nil)
	}

	hdr := PDBHeader{
		Name:       string(bytes.TrimRight(input[0:32], "\x00")),
		Type:       string(input[60:64]),
		Creator:    string(input[64:68]),
		NumRecords: binary.BigEndian.Uint16(input[76:78]),
	}

	magic := hdr.Type + hdr.Creator
	if magic != "BOOKMOBI" && magic != "TEXtREAd" {
		return PDBHeader{}, nil, newError(ErrInvalidMobi, fmt.Sprintf("unexpected PalmDB type/creator %q", magic), nil)
	}
	if hdr.NumRecords == 0 {
		return PDBHeader{}, nil, newError(ErrInvalidMobi, "PalmDB contains zero records", nil)
	}

	tableEnd := pdbHeaderLen + int(hdr.NumRecords)*8
	if tableEnd > len(input) {
		return PDBHeader{}, nil, newError(ErrInvalidMobi, "PalmDB record table is truncated", nil)
	}

	fileLen := uint32(len(input))
	minOffset := uint32(tableEnd)
	offsets := make([]uint32, hdr.NumRecords)
	for i := range int(hdr.NumRecords) {
		entryStart := pdbHeaderLen + i*8
		off := binary.BigEndian.Uint32(input[entryStart : entryStart+4])
		if off < minOffset || off > fileLen {
			return PDBHeader{}, nil, newError(ErrInvalidMobi, fmt.Sprintf("record %d offset %d is out of bounds", i, off), nil)
		}
		if i > 0 && off < offsets[i-1] {
			return PDBHeader{}, nil, newError(ErrInvalidMobi, fmt.Sprintf("record %d offset %d precedes record %d offset %d", i, off, i-1, offsets[i-1]), nil)
		}
		offsets[i] = off
	}

	records := make([]recordRange, hdr.NumRecords)
	for i := range int(hdr.NumRecords) {
		end := fileLen
		if i+1 < int(hdr.NumRecords) {
			end = offsets[i+1]
		}
		records[i] = recordRange{
			Start: offsets[i],
			End:   end,
		}
	}
	if records[0].End <= records[0].Start {
		return PDBHeader{}, nil, newError(ErrInvalidMobi, "record 0 is empty", nil)
	}

	return hdr, records, nil
}

// rebuildPDB keeps the PalmDB header and each record's attributes and ID.
func (c *Container) rebuildPDB(name []byte, replacements map[uint32][]byte) ([]byte, error) {
	size := len(c.data)
	for index, replacement := range replacements {
		record := c.records[index]
		size += len(replacement) - int(record.End-record.Start)
	}
	if size > MaxFileSize {
		return nil, newError(ErrFileTooLarge, "updating MOBI/AZW3 metadata would exceed the 512 MiB file limit", nil)
	}

	out := make([]byte, 0, size)
	out = append(out, c.data[:c.records[0].Start]...)
	clear(out[:32])
	// Reserve the terminator without splitting a UTF-8 character.
	if len(name) > 31 {
		end := 31
		if c.Record0.Mobi.Encoding == encodingUTF8 {
			for !utf8.RuneStart(name[end]) {
				end--
			}
		}
		name = name[:end]
	}
	copy(out[:32], name)
	for i, record := range c.records {
		entry := pdbHeaderLen + i*8
		binary.BigEndian.PutUint32(out[entry:entry+4], uint32(len(out)))
		if replacement, ok := replacements[uint32(i)]; ok {
			out = append(out, replacement...)
		} else {
			out = append(out, c.data[record.Start:record.End]...)
		}
	}
	return out, nil
}
