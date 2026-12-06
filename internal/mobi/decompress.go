package mobi

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

const (
	compressionNone     uint16 = 1
	compressionPalmDOC  uint16 = 2
	compressionHuffCDIC uint16 = 17480

	defaultMaxTextBytes = 128 * 1024 * 1024
	maxFontBytes        = 64 * 1024 * 1024
	maxHuffDepth        = 64
)

type decompressor func(raw []byte, maxOut int) ([]byte, error)

func (c *Container) loadRelativeRecord(index uint32) ([]byte, error) {
	target := uint64(c.StartRecord) + uint64(index)
	if target >= uint64(len(c.records)) {
		return nil, newError(ErrInvalidMobi, fmt.Sprintf("relative record index %d out of bounds", index), nil)
	}
	return c.LoadRecord(uint32(target))
}

func getVarLenFromEnd(raw []byte) int {
	start := len(raw) - 4
	if start < 0 {
		start = 0
	}
	val := 0
	for _, b := range raw[start:] {
		if (b & 0x80) != 0 {
			val = 0
		}
		val = (val << 7) | int(b&0x7f)
	}
	return val
}

func stripTrailingEntries(raw []byte, trailingFlags uint32) []byte {
	multibyte := (trailingFlags & 1) != 0
	numTrailing := bits.OnesCount32(trailingFlags >> 1)

	for range numTrailing {
		if len(raw) == 0 {
			return raw[:0]
		}
		length := getVarLenFromEnd(raw)
		if length <= 0 || length >= len(raw) {
			return raw[:0]
		}
		raw = raw[:len(raw)-length]
	}

	if multibyte {
		if len(raw) == 0 {
			return raw[:0]
		}
		length := int(raw[len(raw)-1]&0x03) + 1
		if length >= len(raw) {
			return raw[:0]
		}
		raw = raw[:len(raw)-length]
	}

	return raw
}

func decompressPalmDOC(raw []byte, maxOut int) ([]byte, error) {
	initCap := len(raw) * 2
	if maxOut > 0 && initCap > maxOut {
		initCap = maxOut
	}
	out := make([]byte, 0, initCap)

	for i := 0; i < len(raw); i++ {
		b := raw[i]
		switch {
		case b == 0:
			if maxOut > 0 && len(out)+1 > maxOut {
				return nil, newError(ErrFileTooLarge, "decompressed MOBI text exceeds size limit", nil)
			}
			out = append(out, 0)
		case b <= 8:
			count := int(b)
			if i+1+count > len(raw) {
				return nil, newError(ErrInvalidMobi, "truncated PalmDOC literal run", nil)
			}
			if maxOut > 0 && len(out)+count > maxOut {
				return nil, newError(ErrFileTooLarge, "decompressed MOBI text exceeds size limit", nil)
			}
			out = append(out, raw[i+1:i+1+count]...)
			i += count
		case b <= 0x7f:
			if maxOut > 0 && len(out)+1 > maxOut {
				return nil, newError(ErrFileTooLarge, "decompressed MOBI text exceeds size limit", nil)
			}
			out = append(out, b)
		case b <= 0xbf:
			if i+1 >= len(raw) {
				return nil, newError(ErrInvalidMobi, "truncated PalmDOC backreference", nil)
			}
			i++
			pair := (uint16(b) << 8) | uint16(raw[i])
			distance := int((pair & 0x3fff) >> 3)
			length := int(pair&0x07) + 3
			if distance == 0 || distance > len(out) {
				return nil, newError(ErrInvalidMobi, fmt.Sprintf("invalid PalmDOC backreference distance %d (output len %d)", distance, len(out)), nil)
			}
			if maxOut > 0 && len(out)+length > maxOut {
				return nil, newError(ErrFileTooLarge, "decompressed MOBI text exceeds size limit", nil)
			}
			for range length {
				out = append(out, out[len(out)-distance])
			}
		default:
			if maxOut > 0 && len(out)+2 > maxOut {
				return nil, newError(ErrFileTooLarge, "decompressed MOBI text exceeds size limit", nil)
			}
			out = append(out, ' ', b^0x80)
		}
	}

	return out, nil
}

type huffEntry1 struct {
	found   bool
	codeLen uint8
	value   uint32
}

type huffEntry2 struct {
	minCode uint32
	maxCode uint32
}

type cdicEntry struct {
	data         []byte
	decompressed bool
}

func read32Bits(b []byte, bitPos int) uint32 {
	startByte := bitPos >> 3
	end := bitPos + 32
	endByte := end >> 3
	var acc uint64
	for i := startByte; i <= endByte; i++ {
		var v byte
		if i < len(b) {
			v = b[i]
		}
		acc = (acc << 8) | uint64(v)
	}
	return uint32((acc >> uint(8-(end&7))) & 0xffffffff)
}

func newHuffCDIC(c *Container) (decompressor, error) {
	huffIdx := c.Headers.Mobi.HuffCDIC
	numHuff := c.Headers.Mobi.NumHuffCDIC
	if huffIdx == noOffset || numHuff < 2 {
		return nil, newError(ErrInvalidMobi, "missing HUFF/CDIC records", nil)
	}

	huffRec, err := c.loadRelativeRecord(huffIdx)
	if err != nil {
		return nil, err
	}
	if len(huffRec) < 16 || string(huffRec[0:4]) != "HUFF" {
		return nil, newError(ErrInvalidMobi, "invalid HUFF record header", nil)
	}

	offset1 := binary.BigEndian.Uint32(huffRec[8:12])
	offset2 := binary.BigEndian.Uint32(huffRec[12:16])
	if uint64(offset1)+256*4 > uint64(len(huffRec)) {
		return nil, newError(ErrInvalidMobi, "HUFF table1 extends past end of record", nil)
	}
	if uint64(offset2)+32*8 > uint64(len(huffRec)) {
		return nil, newError(ErrInvalidMobi, "HUFF table2 extends past end of record", nil)
	}

	var table1 [256]huffEntry1
	for i := range 256 {
		off := int(offset1) + i*4
		x := binary.BigEndian.Uint32(huffRec[off : off+4])
		table1[i] = huffEntry1{
			found:   (x & 0x80) != 0,
			codeLen: uint8(x & 0x1f),
			value:   x >> 8,
		}
	}

	var table2 [33]huffEntry2
	for i := range 32 {
		off := int(offset2) + i*8
		table2[i+1] = huffEntry2{
			minCode: binary.BigEndian.Uint32(huffRec[off : off+4]),
			maxCode: binary.BigEndian.Uint32(huffRec[off+4 : off+8]),
		}
	}

	var dict []cdicEntry
	for i := uint32(1); i < numHuff; i++ {
		rec, err := c.loadRelativeRecord(huffIdx + i)
		if err != nil {
			return nil, err
		}
		if len(rec) < 16 || string(rec[0:4]) != "CDIC" {
			return nil, newError(ErrInvalidMobi, "invalid CDIC record header", nil)
		}
		cdicLen := binary.BigEndian.Uint32(rec[4:8])
		numEntries := binary.BigEndian.Uint32(rec[8:12])
		codeLength := binary.BigEndian.Uint32(rec[12:16])
		if cdicLen > uint32(len(rec)) {
			return nil, newError(ErrInvalidMobi, "CDIC header length out of bounds", nil)
		}
		if codeLength > 31 {
			return nil, newError(ErrInvalidMobi, fmt.Sprintf("invalid CDIC codeLength %d", codeLength), nil)
		}
		buf := rec[cdicLen:]

		maxInRec := uint32(1) << codeLength
		if uint32(len(dict)) >= numEntries {
			continue
		}
		n := numEntries - uint32(len(dict))
		if n > maxInRec {
			n = maxInRec
		}
		if uint64(n)*2 > uint64(len(buf)) {
			return nil, newError(ErrInvalidMobi, "CDIC offset table truncated", nil)
		}

		for j := uint32(0); j < n; j++ {
			off := int(binary.BigEndian.Uint16(buf[j*2 : j*2+2]))
			if off+2 > len(buf) {
				return nil, newError(ErrInvalidMobi, "CDIC entry offset out of bounds", nil)
			}
			x := binary.BigEndian.Uint16(buf[off : off+2])
			length := int(x & 0x7fff)
			decompressed := (x & 0x8000) != 0
			if off+2+length > len(buf) {
				return nil, newError(ErrInvalidMobi, "CDIC entry data out of bounds", nil)
			}
			val := make([]byte, length)
			copy(val, buf[off+2:off+2+length])
			dict = append(dict, cdicEntry{
				data:         val,
				decompressed: decompressed,
			})
		}
	}

	var decompress func(src []byte, depth int, maxOut int) ([]byte, error)
	decompress = func(src []byte, depth int, maxOut int) ([]byte, error) {
		if depth > maxHuffDepth {
			return nil, newError(ErrInvalidMobi, "HUFF/CDIC recursion depth limit exceeded", nil)
		}
		var out []byte
		bitLen := len(src) * 8
		for i := 0; i < bitLen; {
			b32 := read32Bits(src, i)
			e1 := table1[b32>>24]
			codeLen := int(e1.codeLen)
			value := e1.value
			if !e1.found {
				if codeLen <= 0 || codeLen > 32 {
					return nil, newError(ErrInvalidMobi, fmt.Sprintf("invalid HUFF code length %d", codeLen), nil)
				}
				for codeLen <= 32 && (b32>>uint(32-codeLen)) < table2[codeLen].minCode {
					codeLen++
				}
				if codeLen > 32 {
					return nil, newError(ErrInvalidMobi, "HUFF code length exceeded 32 bits", nil)
				}
				value = table2[codeLen].maxCode
			}
			if codeLen <= 0 || codeLen > 32 {
				return nil, newError(ErrInvalidMobi, fmt.Sprintf("invalid HUFF code length %d", codeLen), nil)
			}
			i += codeLen
			if i > bitLen {
				break
			}
			shifted := b32 >> uint(32-codeLen)
			if value < shifted {
				return nil, newError(ErrInvalidMobi, "HUFF dictionary index underflow", nil)
			}
			code := int(value - shifted)
			if code < 0 || code >= len(dict) {
				return nil, newError(ErrInvalidMobi, fmt.Sprintf("HUFF dictionary index %d out of bounds (len %d)", code, len(dict)), nil)
			}
			if !dict[code].decompressed {
				expanded, err := decompress(dict[code].data, depth+1, maxOut)
				if err != nil {
					return nil, err
				}
				dict[code].data = expanded
				dict[code].decompressed = true
			}
			if maxOut > 0 && len(out)+len(dict[code].data) > maxOut {
				return nil, newError(ErrFileTooLarge, "decompressed HUFF/CDIC text exceeds size limit", nil)
			}
			out = append(out, dict[code].data...)
		}
		return out, nil
	}

	return func(raw []byte, maxOut int) ([]byte, error) {
		return decompress(raw, 0, maxOut)
	}, nil
}

func decodeFont(buf []byte) ([]byte, error) {
	if len(buf) < 24 || string(buf[0:4]) != "FONT" {
		return nil, newError(ErrInvalidMobi, "invalid FONT record header", nil)
	}
	flags := binary.BigEndian.Uint32(buf[8:12])
	dataStart := binary.BigEndian.Uint32(buf[12:16])
	keyLength := binary.BigEndian.Uint32(buf[16:20])
	keyStart := binary.BigEndian.Uint32(buf[20:24])

	if uint64(dataStart) > uint64(len(buf)) {
		return nil, newError(ErrInvalidMobi, "FONT data start out of bounds", nil)
	}
	data := make([]byte, len(buf)-int(dataStart))
	copy(data, buf[dataStart:])

	if (flags & 0x02) != 0 {
		if keyLength == 0 || uint64(keyStart)+uint64(keyLength) > uint64(len(buf)) {
			return nil, newError(ErrInvalidMobi, "FONT XOR key out of bounds", nil)
		}
		key := buf[keyStart : keyStart+keyLength]
		limit := 1040
		if keyLength == 16 {
			limit = 1024
		}
		if limit > len(data) {
			limit = len(data)
		}
		for i := range limit {
			data[i] ^= key[i%len(key)]
		}
	}

	if (flags & 0x01) != 0 {
		zr, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, newError(ErrInvalidMobi, "failed to open zlib stream for FONT record", err)
		}
		decoded, readErr := io.ReadAll(io.LimitReader(zr, maxFontBytes+1))
		closeErr := zr.Close()
		if readErr != nil {
			return nil, newError(ErrInvalidMobi, "failed to decompress FONT record", readErr)
		}
		if closeErr != nil {
			return nil, newError(ErrInvalidMobi, "failed to finalize FONT zlib stream", closeErr)
		}
		if len(decoded) > maxFontBytes {
			return nil, newError(ErrFileTooLarge, "decompressed FONT exceeds size limit", nil)
		}
		return decoded, nil
	}

	return data, nil
}

func (c *Container) LoadResourceDecoded(index uint32) ([]byte, error) {
	buf, err := c.LoadResource(index)
	if err != nil {
		return nil, err
	}
	if len(buf) >= 4 {
		magic := string(buf[0:4])
		if magic == "FONT" {
			return decodeFont(buf)
		}
		if magic == "VIDE" || magic == "AUDI" {
			if len(buf) < 12 {
				return nil, newError(ErrInvalidMobi, "truncated VIDE/AUDI resource header", nil)
			}
			out := make([]byte, len(buf)-12)
			copy(out, buf[12:])
			return out, nil
		}
	}
	return buf, nil
}

func (c *Container) loadTextBytes(maxTotalBytes int) ([]byte, error) {
	if maxTotalBytes <= 0 {
		maxTotalBytes = defaultMaxTextBytes
	}

	var decomp decompressor
	switch c.Headers.PalmDOC.Compression {
	case compressionNone:
		decomp = func(raw []byte, maxOut int) ([]byte, error) {
			if maxOut > 0 && len(raw) > maxOut {
				return nil, newError(ErrFileTooLarge, "MOBI text exceeds size limit", nil)
			}
			return raw, nil
		}
	case compressionPalmDOC:
		decomp = decompressPalmDOC
	case compressionHuffCDIC:
		var err error
		decomp, err = newHuffCDIC(c)
		if err != nil {
			return nil, err
		}
	default:
		return nil, newError(ErrUnsupportedFormat, fmt.Sprintf("unsupported MOBI compression %d", c.Headers.PalmDOC.Compression), nil)
	}

	var out bytes.Buffer
	numText := uint32(c.Headers.PalmDOC.NumTextRecords)
	for i := uint32(0); i < numText; i++ {
		raw, err := c.loadRelativeRecord(i + 1)
		if err != nil {
			return nil, err
		}
		stripped := stripTrailingEntries(raw, c.Headers.Mobi.TrailingFlags)
		remaining := maxTotalBytes - out.Len()
		if remaining <= 0 && len(stripped) > 0 {
			return nil, newError(ErrFileTooLarge, "decompressed MOBI text exceeds size limit", nil)
		}
		chunk, err := decomp(stripped, remaining)
		if err != nil {
			return nil, err
		}
		if out.Len()+len(chunk) > maxTotalBytes {
			return nil, newError(ErrFileTooLarge, "decompressed MOBI text exceeds size limit", nil)
		}
		out.Write(chunk)
	}

	return out.Bytes(), nil
}

func decodeBytes(data []byte, encoding uint32) string {
	if len(data) == 0 {
		return ""
	}
	if encoding == encodingCP1252 {
		if decoded, err := charmap.Windows1252.NewDecoder().Bytes(data); err == nil {
			return string(decoded)
		}
	}
	return strings.ToValidUTF8(string(data), "\uFFFD")
}
