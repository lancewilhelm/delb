package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

const (
	maxDecodedStream = 32 << 20
	maxObjectEntries = 1 << 20
)

type xrefEntry struct {
	kind           byte
	offsetOrStream int
	genOrIndex     int
}

type document struct {
	data       []byte
	xrefOffset int
	xrefStream bool
	entries    map[int]xrefEntry
	trailer    map[string]value
	compressed map[int][]compressedObject
	loading    map[int]bool
	cacheBytes int
}

type compressedObject struct {
	id  int
	raw []byte
}

func open(data []byte) (*document, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, errSyntax
	}
	end := len(data)
	for end > 0 && space(data[end-1]) {
		end--
	}
	if !bytes.HasSuffix(data[:end], []byte("%%EOF")) {
		return nil, errSyntax
	}
	last := bytes.LastIndex(data[:end-5], []byte("startxref"))
	if last < 0 {
		return nil, errSyntax
	}
	p := parser{data: data[:end-5], pos: last + len("startxref")}
	offset, err := p.integer()
	p.skip()
	if err != nil || p.pos != len(p.data) {
		return nil, errSyntax
	}

	d := &document{
		data: data, xrefOffset: offset,
		entries: make(map[int]xrefEntry), trailer: make(map[string]value),
		compressed: make(map[int][]compressedObject),
		loading:    make(map[int]bool),
	}
	visited := make(map[int]bool)
	for {
		if visited[offset] || len(visited) >= 4096 || offset <= 0 || offset >= last {
			return nil, errSyntax
		}
		visited[offset] = true
		p := parser{data: data, pos: offset}
		entries := make(map[int]xrefEntry)
		var trailer map[string]value
		if p.take("xref") {
			trailer, err = readXrefTable(&p, entries)
			if err != nil {
				return nil, err
			}
			if hybrid := trailer["XRefStm"]; hybrid.present() {
				if hybrid.kind != 'i' || hybrid.num <= 0 || hybrid.num >= last || visited[hybrid.num] {
					return nil, errSyntax
				}
				visited[hybrid.num] = true
				supplement, err := d.readXrefStream(hybrid.num, entries)
				if err != nil {
					return nil, err
				}
				if supplement["Encrypt"].present() {
					return nil, ErrEncrypted
				}
				if offset == d.xrefOffset {
					d.xrefStream = true
				}
			}
		} else {
			trailer, err = d.readXrefStream(offset, entries)
			if err != nil {
				return nil, err
			}
			if offset == d.xrefOffset {
				d.xrefStream = true
			}
		}
		if trailer["Encrypt"].present() {
			return nil, ErrEncrypted
		}
		size := trailer["Size"]
		if size.kind != 'i' || size.num < 1 || size.num > math.MaxInt32-3 {
			return nil, errSyntax
		}
		for id, entry := range entries {
			if id >= size.num {
				return nil, errSyntax
			}
			if _, exists := d.entries[id]; !exists {
				d.entries[id] = entry
			}
		}
		if len(d.entries) > maxObjectEntries {
			return nil, errSyntax
		}
		for _, key := range []string{"Root", "Info", "ID", "Size"} {
			if _, exists := d.trailer[key]; !exists {
				if val, ok := trailer[key]; ok {
					d.trailer[key] = val
				}
			}
		}
		prev := trailer["Prev"]
		if !prev.present() {
			break
		}
		if prev.kind != 'i' {
			return nil, errSyntax
		}
		offset = prev.num
	}
	for id := range d.entries {
		if id >= d.trailer["Size"].num {
			return nil, errSyntax
		}
	}
	return d, nil
}

func readXrefTable(p *parser, entries map[int]xrefEntry) (map[string]value, error) {
	for !p.take("trailer") {
		first, firstErr := p.integer()
		count, countErr := p.integer()
		if firstErr != nil || countErr != nil || count > maxObjectEntries-len(entries) || first > math.MaxInt32-count {
			return nil, errSyntax
		}
		for i := 0; i < count; i++ {
			offset, offErr := p.integer()
			gen, genErr := p.integer()
			status := p.word()
			if offErr != nil || genErr != nil || gen > 65535 || (status != "n" && status != "f") {
				return nil, errSyntax
			}
			kind := byte(0)
			if status == "n" {
				kind = 1
			}
			entries[first+i] = xrefEntry{kind, offset, gen}
		}
	}
	v, err := p.read(0)
	if err != nil || v.kind != 'd' {
		return nil, errSyntax
	}
	return v.dict, nil
}

func (d *document) readXrefStream(offset int, entries map[int]xrefEntry) (map[string]value, error) {
	_, v, p, err := d.indirect(offset)
	if err != nil || !v.dict["Type"].isName("XRef") {
		return nil, errSyntax
	}
	data, err := d.stream(p, v.dict)
	if err != nil {
		return nil, err
	}
	widths, total := v.dict["W"], 0
	if widths.kind != '[' || len(widths.array) != 3 {
		return nil, errSyntax
	}
	for _, w := range widths.array {
		if w.kind != 'i' || w.num < 0 || w.num > 8 {
			return nil, errSyntax
		}
		total += w.num
	}
	if total == 0 {
		return nil, errSyntax
	}
	index := v.dict["Index"]
	if !index.present() {
		index = value{kind: '[', array: []value{{kind: 'i'}, v.dict["Size"]}}
	}
	if index.kind != '[' || len(index.array)%2 != 0 {
		return nil, errSyntax
	}
	var streamEntries int
	for i := 0; i < len(index.array); i += 2 {
		first, count := index.array[i], index.array[i+1]
		if first.kind != 'i' || count.kind != 'i' || first.num < 0 || count.num < 0 ||
			first.num > math.MaxInt32-count.num || count.num > maxObjectEntries-streamEntries ||
			count.num > len(data)/total {
			return nil, errSyntax
		}
		streamEntries += count.num
		for id := first.num; id < first.num+count.num; id++ {
			fields := [3]int{1, 0, 0}
			for j, width := range widths.array {
				if width.num == 0 {
					continue
				}
				var buf [8]byte
				copy(buf[8-width.num:], data[:width.num])
				n := binary.BigEndian.Uint64(buf[:])
				if n > math.MaxInt {
					return nil, errSyntax
				}
				fields[j] = int(n)
				data = data[width.num:]
			}
			if fields[0] > 2 {
				// Unknown entry types are treated as free (ISO 32000-1 §7.5.8.3).
				fields[0] = 0
			}
			entries[id] = xrefEntry{byte(fields[0]), fields[1], fields[2]}
		}
	}
	if len(data) != 0 {
		return nil, errSyntax
	}
	return v.dict, nil
}

func (d *document) indirect(offset int) (reference, value, parser, error) {
	if offset <= 0 || offset >= len(d.data) {
		return reference{}, value{}, parser{}, errSyntax
	}
	p := parser{data: d.data, pos: offset}
	id, idErr := p.integer()
	gen, genErr := p.integer()
	if idErr != nil || genErr != nil || id == 0 || gen > 65535 || !p.take("obj") {
		return reference{}, value{}, parser{}, errSyntax
	}
	v, err := p.read(0)
	return reference{id, gen}, v, p, err
}

func (d *document) object(ref reference) (value, parser, error) {
	entry := d.entries[ref.id]
	switch entry.kind {
	case 1:
		got, v, p, err := d.indirect(entry.offsetOrStream)
		if err != nil || got != ref || got.generation != entry.genOrIndex {
			return value{}, parser{}, errSyntax
		}
		return v, p, nil
	case 2:
		if ref.generation != 0 {
			return value{}, parser{}, errSyntax
		}
		objects, err := d.objectStream(entry.offsetOrStream)
		if err != nil || entry.genOrIndex >= len(objects) || objects[entry.genOrIndex].id != ref.id {
			return value{}, parser{}, errSyntax
		}
		p := parser{data: objects[entry.genOrIndex].raw}
		v, err := p.read(0)
		p.skip()
		if err != nil || p.pos != len(p.data) {
			return value{}, parser{}, errSyntax
		}
		return v, parser{}, nil
	default:
		return value{}, parser{}, errSyntax
	}
}

func (d *document) resolve(v value) (value, error) {
	for range 16 {
		if v.kind != 'r' {
			return v, nil
		}
		var err error
		v, _, err = d.object(v.ref)
		if err != nil {
			return value{}, err
		}
	}
	return value{}, errSyntax
}

func (d *document) objectStream(id int) ([]compressedObject, error) {
	if cached, ok := d.compressed[id]; ok {
		return cached, nil
	}
	entry := d.entries[id]
	if entry.kind != 1 || entry.genOrIndex != 0 || d.loading[id] || len(d.loading) >= 16 {
		return nil, errSyntax
	}
	v, p, err := d.object(reference{id, 0})
	if err != nil || !v.dict["Type"].isName("ObjStm") {
		return nil, errSyntax
	}
	d.loading[id] = true
	defer delete(d.loading, id)
	v.dict["Length"], err = d.resolve(v.dict["Length"])
	if err != nil {
		return nil, err
	}
	data, err := d.stream(p, v.dict)
	if err != nil {
		return nil, err
	}
	n, first := v.dict["N"], v.dict["First"]
	if n.kind != 'i' || first.kind != 'i' || n.num < 1 || n.num > maxObjectEntries ||
		first.num < 0 || first.num > len(data) || n.num > first.num/3 {
		return nil, errSyntax
	}
	header := parser{data: data[:first.num]}
	content := data[first.num:]
	offsets := make([]int, n.num)
	objects := make([]compressedObject, n.num)
	for i := range objects {
		obj, objErr := header.integer()
		off, offErr := header.integer()
		if objErr != nil || offErr != nil || obj == 0 || off >= len(content) || (i > 0 && off <= offsets[i-1]) {
			return nil, errSyntax
		}
		objects[i].id, offsets[i] = obj, off
	}
	header.skip()
	if header.pos != len(header.data) {
		return nil, errSyntax
	}
	for i, off := range offsets {
		end := len(content)
		if i+1 < len(offsets) {
			end = offsets[i+1]
		}
		objects[i].raw = content[off:end]
	}
	// Keep only a bounded cache when walking all active objects for signatures.
	cost := len(data) + len(objects)*40
	if d.cacheBytes+cost > maxDecodedStream*2 {
		clear(d.compressed)
		d.cacheBytes = 0
	}
	d.compressed[id] = objects
	d.cacheBytes += cost
	return objects, nil
}

func (d *document) streamBytes(p parser, length value) ([]byte, error) {
	if !p.take("stream") || p.pos == len(p.data) {
		return nil, errSyntax
	}
	switch p.data[p.pos] {
	case '\r':
		p.pos++
		p.skipLF()
	case '\n':
		p.pos++
	default:
		return nil, errSyntax
	}
	if length.kind != 'i' || length.num < 0 || length.num > len(p.data)-p.pos {
		return nil, errSyntax
	}
	data := p.data[p.pos : p.pos+length.num]
	p.pos += length.num
	if !p.take("endstream") || !p.take("endobj") {
		return nil, errSyntax
	}
	return data, nil
}

func (d *document) stream(p parser, dict map[string]value) ([]byte, error) {
	data, err := d.streamBytes(p, dict["Length"])
	if err != nil {
		return nil, err
	}
	if len(data) > maxDecodedStream {
		return nil, errSyntax
	}
	filter := dict["Filter"]
	params := dict["DecodeParms"]
	filters := filter.array
	if filter.kind == '/' {
		filters = []value{filter}
	} else if filter.present() && filter.kind != '[' {
		return nil, errSyntax
	}
	for i, f := range filters {
		parms := params
		if params.kind == '[' {
			if i >= len(params.array) {
				return nil, errSyntax
			}
			parms = params.array[i]
		}
		switch {
		case f.isName("FlateDecode"):
			reader, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, err
			}
			data, err = io.ReadAll(io.LimitReader(reader, maxDecodedStream+1))
			_ = reader.Close()
			if err != nil || len(data) > maxDecodedStream {
				return nil, errSyntax
			}
			data, err = undoPredictor(data, parms.dict)
			if err != nil {
				return nil, err
			}
		case f.isName("ASCIIHexDecode"):
			p := parser{data: data}
			decoded, err := p.hexString()
			if err != nil {
				return nil, err
			}
			data = []byte(decoded)
		case f.isName("ASCII85Decode"):
			input := bytes.TrimSpace(data)
			if !bytes.HasSuffix(input, []byte("~>")) {
				return nil, errSyntax
			}
			decoded, err := io.ReadAll(io.LimitReader(ascii85.NewDecoder(bytes.NewReader(input[:len(input)-2])), maxDecodedStream+1))
			if err != nil || len(decoded) > maxDecodedStream {
				return nil, errSyntax
			}
			data = decoded
		default:
			return nil, fmt.Errorf("unsupported PDF stream filter %q", f.text)
		}
	}
	return data, nil
}

func undoPredictor(data []byte, params map[string]value) ([]byte, error) {
	param := func(key string, fallback int) int {
		if v, ok := params[key]; ok {
			if v.kind != 'i' {
				return -1
			}
			return v.num
		}
		return fallback
	}
	predictor := param("Predictor", 1)
	if predictor == 1 {
		return data, nil
	}
	colors, columns, bits := param("Colors", 1), param("Columns", 1), param("BitsPerComponent", 8)
	if colors != 1 || bits != 8 || columns < 1 || columns > maxDecodedStream {
		return nil, errSyntax
	}
	if predictor == 2 && len(data)%columns == 0 {
		for i := range data {
			if i%columns != 0 {
				data[i] += data[i-1]
			}
		}
		return data, nil
	}
	if predictor < 10 || predictor > 15 || len(data)%(columns+1) != 0 {
		return nil, errSyntax
	}
	out := make([]byte, 0, len(data)/(columns+1)*columns)
	for len(data) > 0 {
		filter := data[0]
		if filter > 4 {
			return nil, errSyntax
		}
		start := len(out)
		for x, b := range data[1 : columns+1] {
			var left, above, upperLeft byte
			if x > 0 {
				left = out[start+x-1]
			}
			if start > 0 {
				above = out[start-columns+x]
				if x > 0 {
					upperLeft = out[start-columns+x-1]
				}
			}
			switch filter {
			case 1:
				b += left
			case 2:
				b += above
			case 3:
				b += byte((int(left) + int(above)) / 2)
			case 4:
				b += paeth(left, above, upperLeft)
			}
			out = append(out, b)
		}
		data = data[columns+1:]
	}
	return out, nil
}

func paeth(left, above, upperLeft byte) byte {
	abs := func(n int) int { return max(n, -n) }
	a, b, c := int(left), int(above), int(upperLeft)
	distA, distB, distC := abs(b-c), abs(a-c), abs(a+b-2*c)
	switch {
	case distA <= distB && distA <= distC:
		return left
	case distB <= distC:
		return above
	default:
		return upperLeft
	}
}
