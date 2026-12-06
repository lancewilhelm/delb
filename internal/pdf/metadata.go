// Package pdf inspects document metadata and appends metadata-only PDF revisions.
package pdf

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/lancewilhelm/delb/internal/epub"
)

var (
	ErrEncrypted = errors.New("Encrypted PDFs cannot have metadata updated.")
	ErrSigned    = errors.New("Signed PDFs cannot be modified without invalidating their signatures.")
)

type metadataDocument struct {
	*document
	root value
	info value
	xmp  xmpPacket
}

func readMetadata(data []byte) (metadataDocument, error) {
	d, err := open(data)
	if err != nil {
		return metadataDocument{}, err
	}
	rootRef := d.trailer["Root"]
	if rootRef.kind != 'r' {
		return metadataDocument{}, errSyntax
	}
	root, _, err := d.object(rootRef.ref)
	if err != nil || !root.dict["Type"].isName("Catalog") {
		return metadataDocument{}, errSyntax
	}
	pages, err := d.resolve(root.dict["Pages"])
	if err != nil || !pages.dict["Type"].isName("Pages") {
		return metadataDocument{}, errSyntax
	}
	if err := d.validateObjects(); err != nil {
		return metadataDocument{}, err
	}
	info, err := d.resolve(d.trailer["Info"])
	if err != nil || (info.present() && info.kind != 'd') {
		return metadataDocument{}, errSyntax
	}
	var packet []byte
	if meta := root.dict["Metadata"]; meta.present() {
		if meta.kind != 'r' {
			return metadataDocument{}, errSyntax
		}
		v, p, err := d.object(meta.ref)
		if err != nil || v.kind != 'd' || v.dict["F"].present() {
			return metadataDocument{}, errSyntax
		}
		v.dict["Length"], err = d.resolve(v.dict["Length"])
		if err != nil {
			return metadataDocument{}, err
		}
		packet, err = d.stream(p, v.dict)
		if err != nil || len(packet) == 0 {
			return metadataDocument{}, errSyntax
		}
	}
	xmp, err := readXMP(packet)
	return metadataDocument{d, root, info, xmp}, err
}

func (d *document) validateObjects() error {
	if d.entries[0].kind != 0 {
		return errSyntax
	}
	ids := make([]int, 0, len(d.entries))
	for id, e := range d.entries {
		if e.kind != 0 {
			ids = append(ids, id)
		}
	}
	// Walk each object stream together so large PDFs don't repeatedly inflate it.
	sort.Slice(ids, func(i, j int) bool {
		a, b := d.entries[ids[i]], d.entries[ids[j]]
		if a.kind != b.kind {
			return a.kind < b.kind
		}
		return a.offsetOrStream < b.offsetOrStream
	})
	for _, id := range ids {
		entry := d.entries[id]
		gen := 0
		if entry.kind == 1 {
			gen = entry.genOrIndex
		}
		v, p, err := d.object(reference{id, gen})
		if err != nil {
			return err
		}
		if hasSignature(v) {
			return ErrSigned
		}
		if entry.kind == 2 || p.take("endobj") {
			continue
		}
		if v.kind != 'd' {
			return errSyntax
		}
		length, err := d.resolve(v.dict["Length"])
		if err != nil {
			return err
		}
		if _, err := d.streamBytes(p, length); err != nil {
			return err
		}
	}
	return nil
}

func hasSignature(v value) bool {
	if v.dict["Type"].isName("Sig") || v.dict["Type"].isName("DocTimeStamp") ||
		v.dict["ByteRange"].present() || v.dict["DocMDP"].present() {
		return true
	}
	for _, child := range v.dict {
		if hasSignature(child) {
			return true
		}
	}
	for _, child := range v.array {
		if hasSignature(child) {
			return true
		}
	}
	return false
}

func (d metadataDocument) pdfText(v value) string {
	if v, err := d.resolve(v); err == nil && v.kind == 's' {
		return strings.TrimSpace(decodeText(v.text))
	}
	return ""
}

func (d metadataDocument) metadata() epub.CatalogMetadata {
	info := d.info.dict
	out := epub.CatalogMetadata{
		Title:       d.pdfText(info["Title"]),
		Authors:     splitList(d.pdfText(info["Author"]), ";"),
		Description: d.pdfText(info["Subject"]),
		Subjects:    splitList(d.pdfText(info["Keywords"]), ",;"),
		Language:    d.pdfText(d.root.dict["Lang"]),
		Publisher:   d.xmp.text(nsDC, "publisher"),
		Published:   d.xmp.text(nsDC, "date"),
	}
	if _, ok := d.xmp.property(nsDC, "title"); ok {
		out.Title = d.xmp.text(nsDC, "title")
	}
	if authors, ok := d.xmp.property(nsDC, "creator"); ok {
		out.Authors = authors
	}
	if _, ok := d.xmp.property(nsDC, "description"); ok {
		out.Description = d.xmp.text(nsDC, "description")
	}
	if subjects, ok := d.xmp.property(nsDC, "subject"); ok {
		out.Subjects = subjects
	} else if _, ok := d.xmp.property(nsPDF, "Keywords"); ok {
		out.Subjects = splitList(d.xmp.text(nsPDF, "Keywords"), ",;")
	}
	if _, ok := d.xmp.property(nsDC, "language"); ok {
		out.Language = d.xmp.text(nsDC, "language")
	}
	out.SeriesName, out.SeriesIndex = d.xmp.series()
	ids, _ := d.xmp.property(nsDC, "identifier")
	for _, id := range ids {
		if out.ISBN = isbnValue(id); out.ISBN != "" {
			break
		}
	}
	return out
}

func splitList(s, separators string) []string {
	var list []string
	for _, item := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(separators, r) }) {
		if item = strings.TrimSpace(item); item != "" {
			list = append(list, item)
		}
	}
	return list
}

func joinList(values []string) string {
	var cleaned []string
	for _, s := range values {
		if s = strings.TrimSpace(s); s != "" {
			cleaned = append(cleaned, s)
		}
	}
	return strings.Join(cleaned, ", ")
}

// InspectMetadata reads active Info and XMP metadata, preferring XMP when it
// supplies a field. Signed and encrypted PDFs are ineligible for metadata sync.
func InspectMetadata(data []byte) (epub.CatalogMetadata, error) {
	d, err := readMetadata(data)
	if err != nil {
		return epub.CatalogMetadata{}, err
	}
	return d.metadata(), nil
}

// DiffMetadata detects differences in XMP as well as stale values still exposed
// by legacy PDF readers that only display the Info dictionary.
func DiffMetadata(data []byte, catalog epub.CatalogMetadata) ([]epub.MetadataFieldDiff, error) {
	d, err := readMetadata(data)
	if err != nil {
		return nil, err
	}
	return d.diff(catalog), nil
}

func (d metadataDocument) diff(c epub.CatalogMetadata) []epub.MetadataFieldDiff {
	m := d.metadata()
	info := d.info.dict
	// A literal separator in an author's name or tag is unambiguous when the
	// legacy string exactly matches the catalog's combined value.
	if _, ok := d.xmp.property(nsDC, "creator"); !ok && d.pdfText(info["Author"]) == joinList(c.Authors) {
		m.Authors = c.Authors
	}
	if _, ok := d.xmp.property(nsDC, "subject"); !ok {
		keywords := d.pdfText(info["Keywords"])
		if _, ok := d.xmp.property(nsPDF, "Keywords"); ok {
			keywords = d.xmp.text(nsPDF, "Keywords")
		}
		if strings.EqualFold(keywords, joinList(c.Subjects)) {
			m.Subjects = c.Subjects
		}
	}
	diffs := epub.DiffMetadata(c, m)
	add := func(field, want, got string, equal bool) {
		if equal {
			return
		}
		for _, diff := range diffs {
			if diff.Field == field {
				return
			}
		}
		diffs = append(diffs, epub.MetadataFieldDiff{Field: field, Catalog: want, Embedded: got})
	}
	if info["Title"].present() {
		want, got := catalogTitle(c), d.pdfText(info["Title"])
		add("title", want, got, want == got)
	}
	if info["Author"].present() {
		want, got := joinList(c.Authors), d.pdfText(info["Author"])
		add("authors", want, got, want == got || want == joinList(splitList(got, ";")))
	}
	if info["Subject"].present() {
		want, got := epub.NormalizeDescriptionText(c.Description), d.pdfText(info["Subject"])
		add("description", want, got, want == got || want == epub.NormalizeDescriptionText(got))
	}
	xmpKeywords, hasXMPKeywords := d.xmp.property(nsPDF, "Keywords")
	checkKeywords := func(got string) {
		legacy := c
		legacy.Subjects = splitList(got, ",;")
		legacy.Title = catalogTitle(c)
		want := joinList(c.Subjects)
		add("subjects", want, got, strings.EqualFold(want, got) || len(epub.DiffMetadata(c, legacy)) == 0)
	}
	if info["Keywords"].present() {
		checkKeywords(d.pdfText(info["Keywords"]))
	}
	if hasXMPKeywords && len(xmpKeywords) > 0 {
		checkKeywords(xmpKeywords[0])
	}
	if lang := strings.TrimSpace(c.Language); lang != "" && d.root.dict["Lang"].present() {
		got := d.pdfText(d.root.dict["Lang"])
		add("language", lang, got, strings.EqualFold(lang, got))
	}
	return diffs
}

func catalogTitle(c epub.CatalogMetadata) string {
	if title := strings.TrimSpace(c.Title); title != "" {
		return title
	}
	return "Untitled"
}

// SetMetadata appends a revision without changing any original PDF bytes.
func SetMetadata(data []byte, c epub.CatalogMetadata, modified time.Time) ([]byte, error) {
	d, err := readMetadata(data)
	if err != nil {
		return nil, err
	}
	if d.root.dict["Metadata"].present() && d.info.present() && len(d.diff(c)) == 0 {
		return data, nil
	}
	if modified.IsZero() {
		modified = time.Now()
	}
	packet, err := d.xmp.update(c, catalogTitle(c))
	if err != nil {
		return nil, err
	}
	if len(packet) > maxDecodedStream {
		return nil, errSyntax
	}
	if _, err := readXMP(packet); err != nil {
		return nil, err
	}

	rootRef := d.trailer["Root"].ref
	infoID := d.trailer["Size"].num
	metaID := infoID + 1
	info := d.info.dict
	if info == nil {
		info = make(map[string]value)
	}
	info["Title"] = pdfString(catalogTitle(c))
	info["Author"] = pdfString(joinList(c.Authors))
	info["Subject"] = pdfString(epub.NormalizeDescriptionText(c.Description))
	info["Keywords"] = pdfString(joinList(c.Subjects))
	info["ModDate"] = value{raw: []byte(modified.UTC().Format("(D:20060102150405Z)"))}
	d.root.dict["Metadata"] = value{raw: fmt.Appendf(nil, "%d 0 R", metaID)}
	if lang := strings.TrimSpace(c.Language); lang != "" {
		d.root.dict["Lang"] = pdfString(lang)
	}

	var out bytes.Buffer
	out.Grow(len(data) + len(packet) + 1024)
	out.Write(data)
	out.WriteByte('\n')
	newEntries := make(map[int]xrefEntry)
	writeObject := func(ref reference, body []byte) {
		newEntries[ref.id] = xrefEntry{1, out.Len(), ref.generation}
		fmt.Fprintf(&out, "%d %d obj\n", ref.id, ref.generation)
		out.Write(body)
		out.WriteString("\nendobj\n")
	}
	writeObject(rootRef, dictionary(d.root.dict))
	writeObject(reference{infoID, 0}, dictionary(info))
	stream := fmt.Appendf(nil, "<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n", len(packet))
	stream = append(stream, packet...)
	stream = append(stream, "\nendstream"...)
	writeObject(reference{metaID, 0}, stream)

	startxref := out.Len()
	trailer := map[string]value{
		"Size": {raw: fmt.Appendf(nil, "%d", metaID+1)},
		"Root": {raw: d.trailer["Root"].raw},
		"Info": {raw: fmt.Appendf(nil, "%d 0 R", infoID)},
		"Prev": {raw: fmt.Appendf(nil, "%d", d.xrefOffset)},
	}
	if id := d.trailer["ID"]; id.present() {
		trailer["ID"] = id
	}
	if d.xrefStream {
		xrefID := metaID + 1
		newEntries[xrefID] = xrefEntry{1, startxref, 0}
		var index, entries []byte
		index = append(index, '[')
		for _, id := range []int{rootRef.id, infoID, metaID, xrefID} {
			index = fmt.Appendf(index, "%d 1 ", id)
			entry := newEntries[id]
			entries = append(entries, entry.kind)
			entries = binary.BigEndian.AppendUint64(entries, uint64(entry.offsetOrStream))
			entries = binary.BigEndian.AppendUint16(entries, uint16(entry.genOrIndex))
		}
		trailer["Index"] = value{raw: append(index, ']')}
		trailer["W"] = value{raw: []byte("[1 8 2]")}
		trailer["Type"] = value{raw: []byte("/XRef")}
		trailer["Length"] = value{raw: fmt.Appendf(nil, "%d", len(entries))}
		trailer["Size"] = value{raw: fmt.Appendf(nil, "%d", xrefID+1)}
		body := append(dictionary(trailer), "\nstream\n"...)
		body = append(body, entries...)
		writeObject(reference{xrefID, 0}, append(body, "\nendstream"...))
	} else {
		fmt.Fprintf(&out, "xref\n%d 1\n%010d %05d n \n%d 2\n", rootRef.id,
			newEntries[rootRef.id].offsetOrStream, rootRef.generation, infoID)
		for _, id := range []int{infoID, metaID} {
			fmt.Fprintf(&out, "%010d 00000 n \n", newEntries[id].offsetOrStream)
		}
		out.WriteString("trailer\n")
		out.Write(dictionary(trailer))
	}
	fmt.Fprintf(&out, "\nstartxref\n%d\n%%%%EOF\n", startxref)
	return out.Bytes(), nil
}

func pdfString(s string) value {
	data := []byte{0xfe, 0xff}
	for _, r := range utf16.Encode([]rune(s)) {
		data = binary.BigEndian.AppendUint16(data, r)
	}
	return value{raw: append(hex.AppendEncode([]byte{'<'}, data), '>')}
}

func dictionary(entries map[string]value) []byte {
	keys := make([]string, 0, len(entries))
	for name := range entries {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	out := []byte("<<")
	for _, name := range keys {
		out = append(out, ' ', '/')
		for i := range len(name) {
			b := name[i]
			if delimiter(b) || b == '#' || b < 33 || b > 126 {
				out = fmt.Appendf(out, "#%02X", b)
			} else {
				out = append(out, b)
			}
		}
		out = append(out, ' ')
		out = append(out, entries[name].raw...)
	}
	return append(out, " >>"...)
}
