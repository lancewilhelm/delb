package testfixture

import (
	"bytes"
	"encoding/binary"
	"strings"
)

type testEXTH struct {
	typ  uint32
	data []byte
}

func buildTestPDB(name string, records [][]byte) []byte {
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

func MOBI6(title, author, bodyHTML string, encryption uint16, coverPNG []byte) []byte {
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

	exthRecs := []testEXTH{
		{typ: 100, data: []byte(author)},
		{typ: 503, data: []byte(title)},
	}
	extra := [][]byte{[]byte(bodyHTML)}
	if len(coverPNG) > 0 {
		binary.BigEndian.PutUint32(rec[108:112], 2)
		coverOff := make([]byte, 4)
		binary.BigEndian.PutUint32(coverOff, 0)
		exthRecs = append(exthRecs, testEXTH{typ: 201, data: coverOff})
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
	return buildTestPDB("SyntheticM6", records)
}

func encodeTestVarLen(v uint32) []byte {
	var tmp [4]byte
	n := 0
	for {
		tmp[n] = byte(v & 0x7f)
		n++
		v >>= 7
		if v == 0 || n == 4 {
			break
		}
	}
	out := make([]byte, n)
	for i := range n {
		out[i] = tmp[n-1-i]
	}
	out[n-1] |= 0x80
	return out
}

func buildTestINDX(tagDefs [][4]byte, entries []struct {
	name string
	ctrl []byte
	vals []uint32
}, cncxStrings []string) ([][]byte, []uint32) {
	var cncxRec []byte
	cncxOffsets := make([]uint32, len(cncxStrings))
	for i, s := range cncxStrings {
		cncxOffsets[i] = uint32(len(cncxRec))
		cncxRec = append(cncxRec, encodeTestVarLen(uint32(len(s)))...)
		cncxRec = append(cncxRec, []byte(s)...)
	}

	subHeaderLen := uint32(56)
	var dataBuf bytes.Buffer
	dataBuf.Write(make([]byte, subHeaderLen))
	entryOffsets := make([]uint16, len(entries))
	for i, e := range entries {
		entryOffsets[i] = uint16(dataBuf.Len())
		dataBuf.WriteByte(byte(len(e.name)))
		dataBuf.WriteString(e.name)
		dataBuf.Write(e.ctrl)
		for _, v := range e.vals {
			dataBuf.Write(encodeTestVarLen(v))
		}
	}
	idxtOff := uint32(dataBuf.Len())
	dataBuf.WriteString("IDXT")
	for _, off := range entryOffsets {
		_ = binary.Write(&dataBuf, binary.BigEndian, off)
	}
	subBytes := dataBuf.Bytes()
	copy(subBytes[0:4], "INDX")
	binary.BigEndian.PutUint32(subBytes[4:8], subHeaderLen)
	binary.BigEndian.PutUint32(subBytes[20:24], idxtOff)
	binary.BigEndian.PutUint32(subBytes[24:28], uint32(len(entries)))
	binary.BigEndian.PutUint32(subBytes[28:32], 65001)

	masterHeaderLen := uint32(56)
	tagxLen := uint32(12 + len(tagDefs)*4)
	master := make([]byte, masterHeaderLen+tagxLen)
	copy(master[0:4], "INDX")
	binary.BigEndian.PutUint32(master[4:8], masterHeaderLen)
	binary.BigEndian.PutUint32(master[24:28], 1)
	binary.BigEndian.PutUint32(master[28:32], 65001)
	if len(cncxStrings) > 0 {
		binary.BigEndian.PutUint32(master[52:56], 1)
	}
	copy(master[masterHeaderLen:masterHeaderLen+4], "TAGX")
	binary.BigEndian.PutUint32(master[masterHeaderLen+4:masterHeaderLen+8], tagxLen)
	numCtrl := uint32(1)
	for _, td := range tagDefs {
		if (td[3] & 1) != 0 {
			numCtrl++
		}
	}
	binary.BigEndian.PutUint32(master[masterHeaderLen+8:masterHeaderLen+12], numCtrl)
	for i, td := range tagDefs {
		copy(master[masterHeaderLen+12+uint32(i*4):], td[:])
	}

	recs := [][]byte{master, subBytes}
	if len(cncxStrings) > 0 {
		recs = append(recs, cncxRec)
	}
	return recs, cncxOffsets
}

func AZW3(title, author, paragraph string, coverPNG []byte) []byte {
	skelHTML := `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>S</title></head><body aid="B0"></body></html>`
	insertOff := uint32(strings.Index(skelHTML, `</body>`))
	fragHTML := `<p id="p1">` + paragraph + `</p>`
	textStream := []byte(skelHTML + fragHTML)

	fdstRec := make([]byte, 12+8)
	copy(fdstRec[0:4], "FDST")
	binary.BigEndian.PutUint32(fdstRec[8:12], 1)
	binary.BigEndian.PutUint32(fdstRec[12:16], 0)
	binary.BigEndian.PutUint32(fdstRec[16:20], uint32(len(textStream)))

	skelRecs, _ := buildTestINDX(
		[][4]byte{
			{1, 1, 0x01, 0},
			{6, 2, 0x02, 0},
		},
		[]struct {
			name string
			ctrl []byte
			vals []uint32
		}{
			{
				name: "SKEL0000000000",
				ctrl: []byte{0x03},
				vals: []uint32{1, 0, uint32(len(skelHTML))},
			},
		},
		nil,
	)

	fragRecs, _ := buildTestINDX(
		[][4]byte{
			{2, 1, 0x01, 0},
			{4, 1, 0x02, 0},
			{6, 2, 0x04, 0},
		},
		[]struct {
			name string
			ctrl []byte
			vals []uint32
		}{
			{
				name: string([]byte{
					byte('0' + (insertOff/100)%10),
					byte('0' + (insertOff/10)%10),
					byte('0' + insertOff%10),
				}),
				ctrl: []byte{0x07},
				vals: []uint32{0, 0, 0, uint32(len(fragHTML))},
			},
		},
		[]string{"body[@aid='B0']"},
	)

	// Record layout:
	// 0: rec0, 1: textStream, 2: fdstRec, 3..4: skelRecs, 5..7: fragRecs, 8: coverPNG
	headerLen := uint32(248)
	rec := make([]byte, 16+headerLen)
	binary.BigEndian.PutUint16(rec[0:2], 1)
	binary.BigEndian.PutUint16(rec[8:10], 1)
	binary.BigEndian.PutUint16(rec[10:12], 4096)
	copy(rec[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec[20:24], headerLen)
	binary.BigEndian.PutUint32(rec[24:28], 2)
	binary.BigEndian.PutUint32(rec[28:32], 65001)
	binary.BigEndian.PutUint32(rec[36:40], 8)
	rec[95] = 9
	binary.BigEndian.PutUint32(rec[108:112], 8)
	binary.BigEndian.PutUint32(rec[112:116], 0xffffffff)
	binary.BigEndian.PutUint32(rec[192:196], 2)
	binary.BigEndian.PutUint32(rec[196:200], 1)
	binary.BigEndian.PutUint32(rec[244:248], 0xffffffff)
	binary.BigEndian.PutUint32(rec[248:252], 5)
	binary.BigEndian.PutUint32(rec[252:256], 3)
	binary.BigEndian.PutUint32(rec[260:264], 0xffffffff)

	exthRecs := []testEXTH{
		{typ: 100, data: []byte(author)},
		{typ: 503, data: []byte(title)},
	}
	if len(coverPNG) > 0 {
		coverOff := make([]byte, 4)
		binary.BigEndian.PutUint32(coverOff, 0)
		exthRecs = append(exthRecs, testEXTH{typ: 201, data: coverOff})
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

	records := [][]byte{rec0, textStream, fdstRec}
	records = append(records, skelRecs...)
	records = append(records, fragRecs...)
	if len(coverPNG) > 0 {
		records = append(records, coverPNG)
	}
	return buildTestPDB("SyntheticKF8", records)
}
