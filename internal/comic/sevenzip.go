package comic

import (
	"bytes"
	"compress/bzip2"
	"compress/flate"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"time"
	"unicode/utf16"

	"github.com/stangelandcl/ppmd"
	"github.com/ulikunitz/xz/lzma"
)

// This is a small reader for 7z archives. The Go libraries for 7z reserve as
// much memory as a file asks for, so a tiny crafted file can end the server.
// Here every count is checked against the bytes that are left to describe it,
// and a dictionary is never larger than the data that comes out.
//
// The format is described in DOC/7zFormat.txt of the 7-Zip source code.

const (
	max7zHeaderBytes = 32 << 20
	max7zCoders      = 4
)

var (
	err7zFormat = errors.New("the 7z archive is damaged")
	err7zMethod = errors.New("the 7z archive uses a password or an unknown compression method")
	err7zMemory = errors.New("the 7z archive is too large or needs too much memory")
)

const (
	id7zEnd           = 0x00
	id7zHeader        = 0x01
	id7zProperties    = 0x02
	id7zMoreStreams   = 0x03
	id7zMainStreams   = 0x04
	id7zFiles         = 0x05
	id7zPackInfo      = 0x06
	id7zUnpackInfo    = 0x07
	id7zSubStreams    = 0x08
	id7zSize          = 0x09
	id7zCRC           = 0x0a
	id7zFolder        = 0x0b
	id7zUnpackSize    = 0x0c
	id7zStreamCounts  = 0x0d
	id7zEmptyStream   = 0x0e
	id7zNames         = 0x11
	id7zModified      = 0x14
	id7zEncodedHeader = 0x17
)

type coder7z struct {
	method     string
	properties []byte
	in, out    int
	size       uint64
}

// folder7z is one compressed stream, which holds one or more files.
type folder7z struct {
	coders []coder7z
	// next maps an output to the input that reads it.
	next  map[int]int
	first int
	packs int
	pack  []byte
	size  uint64
	files []stream7z
}

type stream7z struct {
	size   uint64
	crc    uint32
	hasCRC bool
}

type file7z struct {
	name     string
	modified time.Time
	hasData  bool
}

// header7z reads the header. The first error stays, and every read after it
// returns zero.
type header7z struct {
	data []byte
	err  error
}

func (h *header7z) fail() {
	if h.err == nil {
		h.err = err7zFormat
	}
	h.data = nil
}

func (h *header7z) bytes(n uint64) []byte {
	if n > uint64(len(h.data)) {
		h.fail()
		return nil
	}
	out := h.data[:n]
	h.data = h.data[n:]
	return out
}

func (h *header7z) byte() byte {
	if b := h.bytes(1); len(b) == 1 {
		return b[0]
	}
	return 0
}

// number reads an integer of one to nine bytes.
func (h *header7z) number() uint64 {
	first, value := h.byte(), uint64(0)
	for i, mask := 0, byte(0x80); i < 8; i, mask = i+1, mask>>1 {
		if first&mask == 0 {
			return value | uint64(first&(mask-1))<<(8*i)
		}
		value |= uint64(h.byte()) << (8 * i)
	}
	return value
}

// count reads how many items follow. Each item takes at least one byte.
func (h *header7z) count() int {
	n := h.number()
	if n > uint64(len(h.data)) {
		h.fail()
		return 0
	}
	return int(n)
}

func (h *header7z) expect(id byte) {
	if h.byte() != id {
		h.fail()
	}
}

func (h *header7z) bits(n int) []bool {
	raw := h.bytes(uint64(n+7) / 8)
	if raw == nil {
		return make([]bool, 0)
	}
	out := make([]bool, n)
	for i := range out {
		out[i] = raw[i/8]&(0x80>>(i%8)) != 0
	}
	return out
}

// defined reads which of n items have a value.
func (h *header7z) defined(n int) []bool {
	if h.byte() == 0 {
		return h.bits(n)
	}
	// Every value takes four bytes or more.
	if n > len(h.data) {
		h.fail()
		return nil
	}
	out := make([]bool, n)
	for i := range out {
		out[i] = true
	}
	return out
}

func (h *header7z) checksums(streams []*stream7z) {
	for i, ok := range h.defined(len(streams)) {
		if !ok {
			continue
		}
		if raw := h.bytes(4); raw != nil {
			streams[i].crc, streams[i].hasCRC = binary.LittleEndian.Uint32(raw), true
		}
	}
}

func (h *header7z) folder() *folder7z {
	f := &folder7z{next: map[int]int{}}
	n := h.count()
	if n == 0 || n > max7zCoders {
		h.fail()
		return f
	}
	in, out := 0, 0
	for range n {
		flags := h.byte()
		c := coder7z{method: string(h.bytes(uint64(flags & 0x0f))), in: 1, out: 1}
		if flags&0x10 != 0 {
			c.in, c.out = h.count(), h.count()
		}
		if flags&0x20 != 0 {
			c.properties = h.bytes(h.number())
		}
		if flags&0xc0 != 0 || c.in < 1 || c.in > max7zCoders || c.out != 1 {
			h.fail()
			return f
		}
		in, out = in+c.in, out+c.out
		f.coders = append(f.coders, c)
	}
	bound := map[int]bool{}
	for range out - 1 {
		to, from := h.count(), h.count()
		if to >= in || from >= out {
			h.fail()
			return f
		}
		f.next[from], bound[to] = to, true
	}
	f.packs = in - (out - 1)
	if f.packs == 1 {
		for bound[f.first] {
			f.first++
		}
	} else {
		for range f.packs {
			h.number()
		}
	}
	return f
}

// streams reads where the compressed data is and how to unpack it.
func (h *header7z) streams(archive []byte) []*folder7z {
	var folders []*folder7z
	var packs []uint64
	position := uint64(0)
	id := h.byte()
	if id == id7zPackInfo {
		position = h.number()
		packs = make([]uint64, h.count())
		for id = h.byte(); id != id7zEnd && h.err == nil; id = h.byte() {
			switch id {
			case id7zSize:
				for i := range packs {
					packs[i] = h.number()
				}
			case id7zCRC:
				h.checksums(pointers(make([]stream7z, len(packs))))
			default:
				h.fail()
			}
		}
		id = h.byte()
	}
	if id == id7zUnpackInfo {
		h.expect(id7zFolder)
		n := h.count()
		h.expect(0) // The folders are not in another stream.
		for range n {
			if h.err != nil {
				return nil
			}
			folders = append(folders, h.folder())
		}
		h.expect(id7zUnpackSize)
		for _, f := range folders {
			for i := range f.coders {
				f.coders[i].size = h.number()
				if _, ok := f.next[i]; !ok {
					f.size = f.coders[i].size
				}
			}
			f.files = []stream7z{{size: f.size}}
		}
		id = h.byte()
		if id == id7zCRC {
			whole := make([]*stream7z, len(folders))
			for i, f := range folders {
				whole[i] = &f.files[0]
			}
			h.checksums(whole)
			id = h.byte()
		}
		if id != id7zEnd {
			h.fail()
		}
		id = h.byte()
	}
	if id == id7zSubStreams {
		h.subStreams(folders)
		id = h.byte()
	}
	if id != id7zEnd {
		h.fail()
	}
	if h.err != nil {
		return nil
	}
	h.locate(archive, position, packs, folders)
	return folders
}

func pointers(streams []stream7z) []*stream7z {
	out := make([]*stream7z, len(streams))
	for i := range streams {
		out[i] = &streams[i]
	}
	return out
}

// subStreams reads how the files share the folders.
func (h *header7z) subStreams(folders []*folder7z) {
	id := h.byte()
	if id == id7zStreamCounts {
		for _, f := range folders {
			// All but one size of a folder follow in the header.
			if n := h.count(); n != 1 {
				f.files = make([]stream7z, n)
			}
		}
		id = h.byte()
	}
	if h.err != nil {
		return
	}
	for _, f := range folders {
		rest := f.size
		for i := range f.files {
			size := rest
			if i < len(f.files)-1 {
				if id != id7zSize {
					h.fail()
					return
				}
				size = h.number()
			}
			if size > rest {
				h.fail()
				return
			}
			f.files[i].size = size
			rest -= size
		}
	}
	if id == id7zSize {
		id = h.byte()
	}
	if id == id7zCRC {
		var unknown []*stream7z
		for _, f := range folders {
			for i := range f.files {
				if !f.files[i].hasCRC {
					unknown = append(unknown, &f.files[i])
				}
			}
		}
		h.checksums(unknown)
		id = h.byte()
	}
	if id != id7zEnd {
		h.fail()
	}
}

// locate finds the compressed data of each folder.
func (h *header7z) locate(archive []byte, position uint64, packs []uint64, folders []*folder7z) {
	take := func(n uint64) []byte {
		if position > uint64(len(archive)) || n > uint64(len(archive))-position {
			h.fail()
			return nil
		}
		out := archive[position : position+n]
		position += n
		return out
	}
	for _, f := range folders {
		if f.packs > len(packs) {
			h.fail()
			return
		}
		for i, size := range packs[:f.packs] {
			if data := take(size); i == 0 {
				f.pack = data
			}
		}
		packs = packs[f.packs:]
	}
}

func (h *header7z) files() []file7z {
	n := h.count()
	// A name takes two bytes or more.
	if n > len(h.data)/2 {
		h.fail()
		return nil
	}
	files := make([]file7z, n)
	for i := range files {
		files[i].hasData = true
	}
	for id := h.byte(); id != id7zEnd && h.err == nil; id = h.byte() {
		property := &header7z{data: h.bytes(h.number())}
		switch id {
		case id7zEmptyStream:
			for i, empty := range property.bits(n) {
				files[i].hasData = !empty
			}
		case id7zNames:
			property.expect(0)
			for i := range files {
				var name []uint16
				for {
					raw := property.bytes(2)
					if raw == nil || raw[0]|raw[1] == 0 {
						break
					}
					name = append(name, binary.LittleEndian.Uint16(raw))
				}
				files[i].name = string(utf16.Decode(name))
			}
		case id7zModified:
			defined := property.defined(n)
			property.expect(0)
			for i, ok := range defined {
				if !ok {
					continue
				}
				if raw := property.bytes(8); raw != nil {
					// The time counts steps of 100 ns since the year 1601.
					ticks := int64(binary.LittleEndian.Uint64(raw)>>1) * 2
					files[i].modified = time.Unix(ticks/1e7-11644473600, 0).UTC()
				}
			}
		}
		if property.err != nil {
			h.fail()
		}
	}
	return files
}

// read7z lists the folders and the files of an archive.
func read7z(data []byte) ([]*folder7z, []file7z, error) {
	const start = 32
	if len(data) < start {
		return nil, nil, err7zFormat
	}
	offset, size := binary.LittleEndian.Uint64(data[12:]), binary.LittleEndian.Uint64(data[20:])
	body := data[start:]
	if offset > uint64(len(body)) || size > uint64(len(body))-offset {
		return nil, nil, err7zFormat
	}
	raw := body[offset : offset+size]
	if crc32.ChecksumIEEE(raw) != binary.LittleEndian.Uint32(data[28:]) {
		return nil, nil, err7zFormat
	}
	h := &header7z{data: raw}
	id := h.byte()
	// The header is usually compressed too.
	for range max7zCoders {
		if id != id7zEncodedHeader {
			break
		}
		folders := h.streams(body)
		if h.err != nil {
			return nil, nil, h.err
		}
		if len(folders) != 1 || len(folders[0].files) != 1 {
			return nil, nil, err7zFormat
		}
		if folders[0].size > max7zHeaderBytes {
			return nil, nil, err7zMemory
		}
		var unpacked bytes.Buffer
		if err := folders[0].unpack(func(_ int, r io.Reader) error {
			_, err := io.Copy(&unpacked, r)
			return err
		}); err != nil {
			return nil, nil, err
		}
		h = &header7z{data: unpacked.Bytes()}
		id = h.byte()
	}
	if id != id7zHeader {
		return nil, nil, err7zFormat
	}
	var folders []*folder7z
	var files []file7z
	for id = h.byte(); id != id7zEnd && h.err == nil; id = h.byte() {
		switch id {
		case id7zProperties:
			for h.byte() != id7zEnd {
				h.bytes(h.number())
			}
		case id7zMoreStreams:
			h.streams(body)
		case id7zMainStreams:
			folders = h.streams(body)
		case id7zFiles:
			files = h.files()
		default:
			h.fail()
		}
	}
	return folders, files, h.err
}

// unpack calls use with the content of each file in the folder, in order.
func (f *folder7z) unpack(use func(index int, r io.Reader) error) error {
	r, err := f.open()
	if err != nil {
		return err
	}
	for i, file := range f.files {
		sum := crc32.NewIEEE()
		content := &io.LimitedReader{R: r, N: int64(file.size)}
		if err := use(i, io.TeeReader(content, sum)); err != nil {
			return err
		}
		if content.N != 0 || (file.hasCRC && sum.Sum32() != file.crc) {
			return err7zFormat
		}
	}
	return nil
}

func (f *folder7z) open() (io.Reader, error) {
	if f.packs != 1 {
		return nil, err7zMethod
	}
	var r io.Reader = bytes.NewReader(f.pack)
	at, more := f.first, true
	for range f.coders {
		// With one input for each coder, an input has the number of its coder.
		if at >= len(f.coders) || f.coders[at].in != 1 {
			return nil, err7zMethod
		}
		var err error
		if r, err = f.coders[at].open(r); err != nil {
			return nil, err
		}
		if at, more = f.next[at]; !more {
			return r, nil
		}
	}
	return nil, err7zFormat
}

func (c coder7z) open(r io.Reader) (io.Reader, error) {
	if c.size > maxUnpackedBytes {
		return nil, err7zMemory
	}
	dictionary := func(stated uint64) int { return int(max(lzma.MinDictCap, min(stated, c.size))) }
	switch c.method {
	case "\x00":
		return r, nil
	case "\x03\x01\x01": // LZMA
		if len(c.properties) != 5 {
			return nil, err7zFormat
		}
		size := dictionary(uint64(binary.LittleEndian.Uint32(c.properties[1:])))
		header := binary.LittleEndian.AppendUint32([]byte{c.properties[0]}, uint32(size))
		header = binary.LittleEndian.AppendUint64(header, c.size)
		return lzma.ReaderConfig{DictCap: size}.NewReader(io.MultiReader(bytes.NewReader(header), r))
	case "\x21": // LZMA2
		if len(c.properties) != 1 || c.properties[0] > 40 {
			return nil, err7zFormat
		}
		stated := (2 | uint64(c.properties[0]&1)) << (c.properties[0]/2 + 11)
		return lzma.Reader2Config{DictCap: dictionary(stated)}.NewReader2(r)
	case "\x03\x04\x01": // PPMd
		if len(c.properties) != 5 {
			return nil, err7zFormat
		}
		memory := binary.LittleEndian.Uint32(c.properties[1:])
		if memory > maxDictionaryBytes {
			return nil, err7zMemory
		}
		out, err := ppmd.NewH7zReader(r, int(c.properties[0]), int(memory), int(c.size))
		return &out, err
	case "\x04\x01\x08":
		return flate.NewReader(r), nil
	case "\x04\x02\x02":
		return bzip2.NewReader(r), nil
	case "\x03\x03\x01\x03", "\x04": // The x86 filter
		data, err := io.ReadAll(io.LimitReader(r, int64(c.size)))
		undoX86(data)
		return bytes.NewReader(data), err
	}
	return nil, err7zMethod
}

// undoX86 reverses the filter for x86 programs, which some tools apply to
// every file. It turns the absolute targets of jumps back into relative ones.
func undoX86(data []byte) {
	edge := func(b byte) bool { return b == 0 || b == 0xff }
	mask, last := uint32(0), -5
	for at := 0; at+5 <= len(data); {
		if data[at] != 0xe8 && data[at] != 0xe9 {
			at++
			continue
		}
		if distance := at - last; distance > 5 {
			mask = 0
		} else {
			for range distance {
				mask = mask & 0x77 << 1
			}
		}
		last = at
		high := data[at+4]
		before := mask >> 1
		if !edge(high) || before > 4 || before == 3 {
			at++
			mask |= 1
			if edge(high) {
				mask |= 0x10
			}
			continue
		}
		value := binary.LittleEndian.Uint32(data[at+1:])
		for {
			value -= uint32(at + 5)
			if mask == 0 {
				break
			}
			shift := 24 - 8*[]int{0, 1, 2, 2, 3}[before]
			if !edge(byte(value >> shift)) {
				break
			}
			value ^= 1<<(shift+8) - 1
		}
		value &= 0x01ffffff
		value |= -(value & 0x01000000)
		binary.LittleEndian.PutUint32(data[at+1:], value)
		at += 5
		mask = 0
	}
}
