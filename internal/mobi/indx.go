package mobi

import (
	"encoding/binary"
	"fmt"
	"math/bits"
)

type indxHeader struct {
	length     uint32
	idxt       uint32
	numRecords uint32
	encoding   uint32
	numCncx    uint32
}

type tagxEntry struct {
	tag       uint8
	numValues uint8
	mask      uint8
	end       uint8
}

type indexEntry struct {
	Name   string
	TagMap map[uint8][]uint32
}

type indexData struct {
	Table []indexEntry
	CNCX  map[uint32]string
}

type ncxItem struct {
	Index           int
	Offset          uint32
	Size            uint32
	Label           string
	HeadingLevel    uint32
	HasHeadingLevel bool
	Pos             []uint32
	Parent          uint32
	HasParent       bool
	FirstChild      uint32
	HasFirstChild   bool
	LastChild       uint32
	Children        []ncxItem
}

func getVarLen(data []byte, pos int) (uint32, int, error) {
	if pos < 0 || pos >= len(data) {
		return 0, 0, newError(ErrInvalidMobi, "truncated varint in INDX record", nil)
	}
	maxEnd := pos + 4
	if maxEnd > len(data) {
		maxEnd = len(data)
	}
	var val uint32
	length := 0
	for i := pos; i < maxEnd; i++ {
		b := data[i]
		val = (val << 7) | uint32(b&0x7f)
		length++
		if (b & 0x80) != 0 {
			return val, length, nil
		}
	}
	return val, length, nil
}

func parseINDXHeader(buf []byte) (indxHeader, error) {
	if len(buf) < 56 || string(buf[0:4]) != "INDX" {
		return indxHeader{}, newError(ErrInvalidMobi, "invalid INDX record header", nil)
	}
	return indxHeader{
		length:     binary.BigEndian.Uint32(buf[4:8]),
		idxt:       binary.BigEndian.Uint32(buf[20:24]),
		numRecords: binary.BigEndian.Uint32(buf[24:28]),
		encoding:   binary.BigEndian.Uint32(buf[28:32]),
		numCncx:    binary.BigEndian.Uint32(buf[52:56]),
	}, nil
}

func parseIndexData(c *Container, indxIndex uint32) (*indexData, error) {
	indxRec, err := c.loadRelativeRecord(indxIndex)
	if err != nil {
		return nil, err
	}
	indx, err := parseINDXHeader(indxRec)
	if err != nil {
		return nil, err
	}

	if uint64(indx.length)+12 > uint64(len(indxRec)) {
		return nil, newError(ErrInvalidMobi, "INDX header extends past TAGX section", nil)
	}
	tagxBuf := indxRec[indx.length:]
	if string(tagxBuf[0:4]) != "TAGX" {
		return nil, newError(ErrInvalidMobi, "invalid TAGX section magic", nil)
	}
	tagxLen := binary.BigEndian.Uint32(tagxBuf[4:8])
	numControlBytes := binary.BigEndian.Uint32(tagxBuf[8:12])
	if tagxLen < 12 || uint64(tagxLen) > uint64(len(tagxBuf)) || (tagxLen-12)%4 != 0 {
		return nil, newError(ErrInvalidMobi, fmt.Sprintf("invalid TAGX length %d", tagxLen), nil)
	}

	numTags := int((tagxLen - 12) / 4)
	tagTable := make([]tagxEntry, numTags)
	for i := range numTags {
		base := 12 + i*4
		tagTable[i] = tagxEntry{
			tag:       tagxBuf[base],
			numValues: tagxBuf[base+1],
			mask:      tagxBuf[base+2],
			end:       tagxBuf[base+3],
		}
	}

	cncx := make(map[uint32]string)
	var cncxRecordOffset uint32
	for i := uint32(0); i < indx.numCncx; i++ {
		rec, err := c.loadRelativeRecord(indxIndex + indx.numRecords + i + 1)
		if err != nil {
			return nil, err
		}
		for pos := 0; pos < len(rec); {
			entryPos := pos
			strLen, l, err := getVarLen(rec, pos)
			if err != nil {
				return nil, err
			}
			pos += l
			if uint64(pos)+uint64(strLen) > uint64(len(rec)) {
				break
			}
			cncx[cncxRecordOffset+uint32(entryPos)] = decodeBytes(rec[pos:pos+int(strLen)], indx.encoding)
			pos += int(strLen)
		}
		cncxRecordOffset += 0x10000
	}

	type parsedTag struct {
		tag           uint8
		hasValueCount bool
		valueCount    int
		valueBytes    int
		numValues     int
	}

	var table []indexEntry
	for i := uint32(0); i < indx.numRecords; i++ {
		rec, err := c.loadRelativeRecord(indxIndex + 1 + i)
		if err != nil {
			return nil, err
		}
		sub, err := parseINDXHeader(rec)
		if err != nil {
			return nil, err
		}

		for j := uint32(0); j < sub.numRecords; j++ {
			offOff := uint64(sub.idxt) + 4 + 2*uint64(j)
			if offOff+2 > uint64(len(rec)) {
				return nil, newError(ErrInvalidMobi, "INDX IDXT offset table out of bounds", nil)
			}
			off := int(binary.BigEndian.Uint16(rec[offOff : offOff+2]))
			if off >= len(rec) {
				return nil, newError(ErrInvalidMobi, "INDX entry offset out of bounds", nil)
			}
			nameLen := int(rec[off])
			if off+1+nameLen > len(rec) {
				return nil, newError(ErrInvalidMobi, "INDX entry name extends past record", nil)
			}
			name := string(rec[off+1 : off+1+nameLen])
			startPos := off + 1 + nameLen
			pos := startPos + int(numControlBytes)
			if pos > len(rec) {
				return nil, newError(ErrInvalidMobi, "INDX control bytes extend past record", nil)
			}

			tags := make([]parsedTag, 0, len(tagTable))
			controlByteIndex := 0
			for _, te := range tagTable {
				if (te.end & 1) != 0 {
					controlByteIndex++
					continue
				}
				cbOff := startPos + controlByteIndex
				if cbOff >= len(rec) {
					return nil, newError(ErrInvalidMobi, "INDX control byte index out of bounds", nil)
				}
				v := rec[cbOff] & te.mask
				if v == te.mask {
					if bits.OnesCount8(te.mask) > 1 {
						vBytes, l, err := getVarLen(rec, pos)
						if err != nil {
							return nil, err
						}
						pos += l
						tags = append(tags, parsedTag{
							tag:        te.tag,
							valueBytes: int(vBytes),
							numValues:  int(te.numValues),
						})
					} else {
						tags = append(tags, parsedTag{
							tag:           te.tag,
							hasValueCount: true,
							valueCount:    1,
							numValues:     int(te.numValues),
						})
					}
				} else {
					shift := bits.TrailingZeros8(te.mask)
					tags = append(tags, parsedTag{
						tag:           te.tag,
						hasValueCount: true,
						valueCount:    int(v >> shift),
						numValues:     int(te.numValues),
					})
				}
			}

			tagMap := make(map[uint8][]uint32, len(tags))
			for _, pt := range tags {
				var values []uint32
				if pt.hasValueCount {
					totalVals := pt.valueCount * pt.numValues
					if totalVals > 0 {
						values = make([]uint32, 0, totalVals)
					}
					for range totalVals {
						v, l, err := getVarLen(rec, pos)
						if err != nil {
							return nil, err
						}
						pos += l
						values = append(values, v)
					}
				} else {
					consumed := 0
					for consumed < pt.valueBytes {
						v, l, err := getVarLen(rec, pos)
						if err != nil {
							return nil, err
						}
						pos += l
						consumed += l
						values = append(values, v)
					}
				}
				tagMap[pt.tag] = values
			}

			table = append(table, indexEntry{
				Name:   name,
				TagMap: tagMap,
			})
		}
	}

	return &indexData{
		Table: table,
		CNCX:  cncx,
	}, nil
}

func parseNCX(c *Container, indxIndex uint32) ([]ncxItem, error) {
	data, err := parseIndexData(c, indxIndex)
	if err != nil {
		return nil, err
	}

	items := make([]ncxItem, len(data.Table))
	for idx, entry := range data.Table {
		item := ncxItem{Index: idx}
		if vals := entry.TagMap[1]; len(vals) > 0 {
			item.Offset = vals[0]
		}
		if vals := entry.TagMap[2]; len(vals) > 0 {
			item.Size = vals[0]
		}
		if vals := entry.TagMap[3]; len(vals) > 0 {
			item.Label = data.CNCX[vals[0]]
		}
		if vals := entry.TagMap[4]; len(vals) > 0 {
			item.HeadingLevel = vals[0]
			item.HasHeadingLevel = true
		}
		if vals := entry.TagMap[6]; len(vals) > 0 {
			item.Pos = vals
		}
		if vals := entry.TagMap[21]; len(vals) > 0 {
			item.Parent = vals[0]
			item.HasParent = true
		}
		if vals := entry.TagMap[22]; len(vals) > 0 {
			item.FirstChild = vals[0]
			item.HasFirstChild = true
		}
		if vals := entry.TagMap[23]; len(vals) > 0 {
			item.LastChild = vals[0]
		}
		items[idx] = item
	}

	childrenByParent := make(map[int][]int)
	for i := range items {
		if items[i].HasParent {
			p := int(items[i].Parent)
			childrenByParent[p] = append(childrenByParent[p], i)
		}
	}

	var buildTree func(idx int, visiting map[int]bool) ncxItem
	buildTree = func(idx int, visiting map[int]bool) ncxItem {
		item := items[idx]
		if !item.HasFirstChild || visiting[idx] {
			return item
		}
		visiting[idx] = true
		for _, childIdx := range childrenByParent[idx] {
			if !visiting[childIdx] {
				item.Children = append(item.Children, buildTree(childIdx, visiting))
			}
		}
		delete(visiting, idx)
		return item
	}

	var roots []ncxItem
	for i := range items {
		if items[i].HasHeadingLevel && items[i].HeadingLevel == 0 {
			roots = append(roots, buildTree(i, make(map[int]bool)))
		}
	}
	if len(roots) == 0 && len(items) > 0 {
		for i := range items {
			if !items[i].HasParent {
				roots = append(roots, buildTree(i, make(map[int]bool)))
			}
		}
	}

	return roots, nil
}
