package mobi

import (
	"encoding/binary"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/lancewilhelm/delb/internal/epub"
	"golang.org/x/text/encoding/charmap"
)

const (
	exthAuthor      = 100
	exthPublisher   = 101
	exthDescription = 103
	exthISBN        = 104
	exthSubject     = 105
	exthPublished   = 106
	exthBoundary    = 121
	exthTitle       = 503
	exthLanguage    = 524

	MetadataDRMError = "DRM-protected MOBI/AZW3 files cannot have metadata updated."
)

// ReadMetadata reads the embedded metadata, preferring KF8 in a combo file.
func ReadMetadata(input []byte) (Metadata, error) {
	c, err := Open(input)
	if err != nil {
		return Metadata{}, err
	}
	return c.Metadata(), nil
}

// InspectMetadata reads the catalog fields that MOBI and AZW3 can store.
func InspectMetadata(input []byte) (epub.CatalogMetadata, error) {
	c, err := openMetadataContainer(input)
	if err != nil {
		return epub.CatalogMetadata{}, err
	}
	for _, header := range c.metadataHeaders() {
		if _, err := c.metadataRecord(header, nil); err != nil {
			return epub.CatalogMetadata{}, err
		}
	}

	m := c.Metadata()
	var description string
	if c.Headers.EXTH != nil {
		// The catalog comparison handles markup and decodes entities once.
		description = c.Headers.EXTH.Description
	}
	return epub.CatalogMetadata{
		Title: m.Title, Authors: m.Authors, Description: description,
		Publisher: m.Publisher, Published: m.Published, Language: m.Language,
		Subjects: m.Subjects, ISBN: m.ISBN,
	}, nil
}

func DiffMetadata(input []byte, catalog epub.CatalogMetadata) ([]epub.MetadataFieldDiff, error) {
	embedded, err := InspectMetadata(input)
	if err != nil {
		return nil, err
	}
	// EXTH has no interoperable series name and index fields.
	catalog.SeriesName, catalog.SeriesIndex = "", nil
	return epub.DiffMetadata(catalog, embedded), nil
}

// SetMetadata rewrites the catalog fields in each MOBI header and preserves
// every other record, including the shared resources in a combo file.
func SetMetadata(input []byte, catalog epub.CatalogMetadata) ([]byte, error) {
	c, err := openMetadataContainer(input)
	if err != nil {
		return nil, err
	}

	title := strings.TrimSpace(catalog.Title)
	if title == "" {
		title = "Untitled"
	}
	name, err := encodeMetadataText(title, c.Record0.Mobi.Encoding)
	if err != nil {
		return nil, err
	}

	replacements := make(map[uint32][]byte, 2)
	for _, header := range c.metadataHeaders() {
		var exth []byte
		var count uint32
		record, err := c.metadataRecord(header, func(kind uint32, raw []byte) {
			switch kind {
			case exthAuthor, exthPublisher, exthDescription, exthISBN, exthSubject, exthPublished, exthTitle, exthLanguage:
				return
			}
			exth = append(exth, raw...)
			count++
		})
		if err != nil {
			return nil, err
		}
		exth, count, err = appendCatalogEXTH(exth, count, title, catalog, header.Encoding)
		if err != nil {
			return nil, err
		}
		fullName, err := encodeMetadataText(title, header.Encoding)
		if err != nil {
			return nil, err
		}
		replacements[header.index] = record.rewrite(fullName, exth, count, catalog.Language)
	}
	return c.rebuildPDB(name, replacements)
}

func openMetadataContainer(input []byte) (*Container, error) {
	c, err := Open(input)
	if err != nil {
		return nil, err
	}
	if c.IsEncrypted() {
		return nil, newError(ErrProtectedMobi, MetadataDRMError, nil)
	}
	if c.Record0.KF8 == nil && c.Record0.EXTH != nil &&
		c.Record0.EXTH.Boundary != noOffset && c.StartRecord == 0 {
		return nil, newError(ErrInvalidMobi, "the KF8 boundary does not point to a KF8 header", nil)
	}
	// PalmDB AppInfo and SortInfo may occur in the prefix before record 0.
	// Moving a record must not invalidate pointers from outside its table.
	first := c.records[0].Start
	tableEnd := uint32(pdbHeaderLen + len(c.records)*8)
	for _, offset := range []uint32{binary.BigEndian.Uint32(input[52:56]), binary.BigEndian.Uint32(input[56:60])} {
		if offset != 0 && (offset < tableEnd || offset >= first) {
			return nil, newError(ErrUnsupportedFormat, "the PalmDB auxiliary data is outside the header", nil)
		}
	}
	if binary.BigEndian.Uint32(input[72:76]) != 0 || binary.BigEndian.Uint16(input[32:34])&1 != 0 {
		return nil, newError(ErrUnsupportedFormat, "unsupported PalmDB record table", nil)
	}
	return c, nil
}

type indexedMetadataHeader struct {
	index uint32
	MobiHeader
}

func (c *Container) metadataHeaders() []indexedMetadataHeader {
	headers := []indexedMetadataHeader{{0, c.Record0.Mobi}}
	if c.StartRecord != 0 {
		headers = append(headers, indexedMetadataHeader{c.StartRecord, c.Headers.Mobi})
	}
	return headers
}

type metadataRecord struct {
	header  []byte
	padding int
}

func (c *Container) metadataRecord(header indexedMetadataHeader, keep func(uint32, []byte)) (metadataRecord, error) {
	raw, err := c.LoadRecord(header.index)
	if err != nil {
		return metadataRecord{}, err
	}
	headerEnd := 16 + int(header.Length)
	if headerEnd < 132 {
		return metadataRecord{}, newError(ErrUnsupportedFormat, "the MOBI header has no EXTH flags", nil)
	}
	if header.Encoding != encodingUTF8 && header.Encoding != encodingCP1252 {
		return metadataRecord{}, newError(ErrUnsupportedFormat, "the MOBI text encoding is unsupported", nil)
	}
	sectionEnd := c.RecordCount()
	if header.index == 0 && c.StartRecord != 0 {
		sectionEnd = int(c.StartRecord)
	}
	if int(header.index)+int(parsePalmDOCHeader(raw).NumTextRecords) >= sectionEnd {
		return metadataRecord{}, newError(ErrInvalidMobi, "MOBI text records are missing", nil)
	}

	exthEnd := headerEnd
	if header.EXTHFlag&exthFlagMask != 0 {
		invalidBoundary := false
		size, err := walkEXTH(raw[headerEnd:], func(kind uint32, record []byte) {
			if kind == exthBoundary {
				boundary, ok := decodeUint(record[8:])
				invalidBoundary = invalidBoundary || !ok ||
					(header.Version < 8 && boundary != noOffset && boundary != c.Record0.EXTH.Boundary)
			}
			if keep != nil {
				keep(kind, record)
			}
		})
		if err != nil {
			return metadataRecord{}, err
		}
		if invalidBoundary {
			return metadataRecord{}, newError(ErrInvalidMobi, "invalid KF8 boundary record", nil)
		}
		exthEnd += size
	}

	start, end := exthEnd, exthEnd
	if header.TitleLength != 0 || (header.TitleOffset != 0 && header.TitleOffset != noOffset) {
		start = int(header.TitleOffset)
		titleEnd := uint64(header.TitleOffset) + uint64(header.TitleLength)
		if start < exthEnd || titleEnd > uint64(len(raw)) {
			return metadataRecord{}, newError(ErrInvalidMobi, "the full title falls outside the MOBI metadata area", nil)
		}
		end = int(titleEnd)
	}
	if !isZeroPadding(raw[exthEnd:start]) || !isZeroPadding(raw[end:]) {
		return metadataRecord{}, newError(ErrUnsupportedFormat, "the MOBI metadata area contains unsupported data outside the title and EXTH block", nil)
	}
	return metadataRecord{header: raw[:headerEnd], padding: len(raw) - end}, nil
}

func (r metadataRecord) rewrite(title, exth []byte, count uint32, language string) []byte {
	out := append([]byte(nil), r.header...)
	binary.BigEndian.PutUint32(out[128:132], binary.BigEndian.Uint32(out[128:132])|exthFlagMask)
	out[94], out[95] = mobiLocale(language)
	out = append(out, "EXTH"...)
	out = binary.BigEndian.AppendUint32(out, uint32(12+len(exth)))
	out = binary.BigEndian.AppendUint32(out, count)
	out = append(out, exth...)
	// EXTH's declared length excludes the alignment bytes.
	out = append(out, make([]byte, (4-len(exth)%4)%4)...)
	binary.BigEndian.PutUint32(out[84:88], uint32(len(out)))
	binary.BigEndian.PutUint32(out[88:92], uint32(len(title)))
	out = append(out, title...)
	// Keep whole blocks of reserved padding and recalculate the title terminator
	// and alignment so that repeated rewrites converge to the same bytes.
	reserved := max(0, r.padding-1) &^ 3
	return append(out, make([]byte, reserved+4-len(out)%4)...)
}

func appendCatalogEXTH(out []byte, count uint32, title string, catalog epub.CatalogMetadata, encoding uint32) ([]byte, uint32, error) {
	fields := []struct {
		kind   uint32
		values []string
	}{
		{exthAuthor, catalog.Authors},
		{exthPublisher, []string{catalog.Publisher}},
		{exthDescription, []string{epub.NormalizeDescriptionText(catalog.Description)}},
		{exthISBN, []string{catalog.ISBN}},
		{exthSubject, catalog.Subjects},
		{exthPublished, []string{catalog.Published}},
		{exthTitle, []string{title}},
		{exthLanguage, []string{catalog.Language}},
	}
	for _, field := range fields {
		for _, value := range field.values {
			value = strings.TrimSpace(value)
			if value == "" {
				continue
			}
			// The MOBI reader decodes entities. Escape literal catalog text so
			// that an entity-like string in a title or author can round-trip.
			encoded, err := encodeMetadataText(html.EscapeString(value), encoding)
			if err != nil {
				return nil, 0, err
			}
			if len(encoded) > MaxFileSize-len(out)-8 {
				return nil, 0, newError(ErrFileTooLarge, "updating MOBI/AZW3 metadata would exceed the 100 MiB file limit", nil)
			}
			out = binary.BigEndian.AppendUint32(out, field.kind)
			out = binary.BigEndian.AppendUint32(out, uint32(8+len(encoded)))
			out = append(out, encoded...)
			count++
		}
	}
	return out, count, nil
}

func encodeMetadataText(value string, encoding uint32) ([]byte, error) {
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return nil, newError(ErrInvalidMobi, "the catalog metadata contains invalid text", nil)
	}
	switch encoding {
	case encodingUTF8:
		return []byte(value), nil
	case encodingCP1252:
		encoded, err := charmap.Windows1252.NewEncoder().String(value)
		if err != nil {
			return nil, newError(ErrUnsupportedFormat, "the catalog metadata contains characters that this Windows-1252 book cannot store", nil)
		}
		return []byte(encoded), nil
	default:
		return nil, newError(ErrUnsupportedFormat, "the MOBI text encoding is unsupported", nil)
	}
}

func mobiLocale(language string) (uint8, uint8) {
	language = strings.TrimSpace(language)
	primary, _, _ := strings.Cut(language, "-")
	var fallback uint8
	for code, variants := range mobiLang {
		for i, variant := range variants {
			if variant != "" && strings.EqualFold(variant, language) {
				return uint8(i << 2), code
			}
		}
		if strings.EqualFold(variants[0], primary) {
			fallback = code
		}
	}
	return 0, fallback
}
