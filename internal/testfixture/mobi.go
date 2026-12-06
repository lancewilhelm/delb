package testfixture

import (
	"bytes"
	"encoding/binary"
)

type exthRecord struct {
	typ  uint32
	data []byte
}

func BuildMOBIPDB(name string, records [][]byte) []byte {
	hdr := make([]byte, 78)
	copy(hdr[0:32], name)
	copy(hdr[60:64], "BOOK")
	copy(hdr[64:68], "MOBI")
	binary.BigEndian.PutUint16(hdr[76:78], uint16(len(records)))

	table := make([]byte, len(records)*8)
	offset := uint32(78 + len(table) + 2)
	for i, r := range records {
		binary.BigEndian.PutUint32(table[i*8:i*8+4], offset)
		offset += uint32(len(r))
	}

	var out bytes.Buffer
	out.Write(hdr)
	out.Write(table)
	out.Write([]byte{0, 0})
	for _, r := range records {
		out.Write(r)
	}
	return out.Bytes()
}

func BuildMOBI6(title, author, bodyHTML string, encryption uint16, coverPNG []byte) []byte {
	headerLen := uint32(232)
	rec := make([]byte, 16+headerLen)
	binary.BigEndian.PutUint16(rec[0:2], 1) // uncompressed
	binary.BigEndian.PutUint16(rec[8:10], 1)
	binary.BigEndian.PutUint16(rec[10:12], 4096)
	binary.BigEndian.PutUint16(rec[12:14], encryption)
	copy(rec[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec[20:24], headerLen)
	binary.BigEndian.PutUint32(rec[24:28], 2)
	binary.BigEndian.PutUint32(rec[28:32], 65001)
	binary.BigEndian.PutUint32(rec[36:40], 6)
	rec[95] = 9 // English

	exthRecs := []exthRecord{
		{typ: 100, data: []byte(author)},
		{typ: 503, data: []byte(title)},
	}
	extra := [][]byte{[]byte(bodyHTML)}
	if len(coverPNG) > 0 {
		binary.BigEndian.PutUint32(rec[108:112], 2)
		coverOff := make([]byte, 4)
		binary.BigEndian.PutUint32(coverOff, 0)
		exthRecs = append(exthRecs, exthRecord{typ: 201, data: coverOff})
		extra = append(extra, coverPNG)
	} else {
		binary.BigEndian.PutUint32(rec[108:112], 0xffffffff)
	}

	binary.BigEndian.PutUint32(rec[128:132], 0x40)
	var body bytes.Buffer
	for _, r := range exthRecs {
		_ = binary.Write(&body, binary.BigEndian, r.typ)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(r.data)))
		body.Write(r.data)
	}
	exth := make([]byte, 12+body.Len())
	copy(exth[0:4], "EXTH")
	binary.BigEndian.PutUint32(exth[4:8], uint32(len(exth)))
	binary.BigEndian.PutUint32(exth[8:12], uint32(len(exthRecs)))
	copy(exth[12:], body.Bytes())

	rec0 := append(rec, exth...)
	titleOff := uint32(len(rec0))
	binary.BigEndian.PutUint32(rec0[84:88], titleOff)
	binary.BigEndian.PutUint32(rec0[88:92], uint32(len(title)))
	rec0 = append(rec0, []byte(title)...)

	records := append([][]byte{rec0}, extra...)
	return BuildMOBIPDB("SyntheticM6", records)
}
