package epub

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"
	"github.com/google/uuid"
)

type CatalogMetadata struct {
	Title       string
	Authors     []string
	Description string
	Publisher   string
	Published   string
	Language    string
	Subjects    []string
	SeriesName  string
	SeriesIndex *float64
	ISBN        string
}

type MetadataFieldDiff struct {
	Field    string `json:"field"`
	Catalog  string `json:"catalog"`
	Embedded string `json:"embedded"`
}

type MetadataMutationOptions struct {
	Limits         *ArchiveLimits
	RepairMimetype bool
	Modified       time.Time
}

type MetadataMutationResult struct {
	Data             []byte
	MimetypeRepaired bool
}

var (
	blockHTMLTagRe = regexp.MustCompile(`(?i)</?(?:p|div|br|li|ul|ol|h[1-6]|blockquote|tr|td|th|hr|section|article|header|footer)\b[^>]*>`)
	anyHTMLTagRe   = regexp.MustCompile(`<[^>]+>`)
)

// NormalizeDescriptionText strips HTML markup, unescapes entities, and collapses
// whitespace so HTML catalog descriptions compare cleanly against plain-text
// EPUB dc:description values.
func NormalizeDescriptionText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := blockHTMLTagRe.ReplaceAllString(raw, " ")
	s = anyHTMLTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = whitespaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// InspectMetadata reads catalog-comparable metadata fields from an EPUB archive.
func InspectMetadata(input []byte, limits *ArchiveLimits) (CatalogMetadata, error) {
	doc, err := readEpub(input, limits, false)
	if err != nil {
		return CatalogMetadata{}, err
	}
	return inspectDocumentMetadata(doc), nil
}

func inspectDocumentMetadata(doc *epubDocument) CatalogMetadata {
	metaElem := doc.metadataElem
	var out CatalogMetadata
	if metaElem == nil {
		return out
	}

	out.Title = firstTextByLocalName(metaElem, "title")

	for _, el := range findAllByLocalName(metaElem, "creator") {
		if t := strings.TrimSpace(el.Text()); t != "" {
			out.Authors = append(out.Authors, t)
		}
	}

	out.Description = firstTextByLocalName(metaElem, "description")
	out.Publisher = firstTextByLocalName(metaElem, "publisher")
	out.Published = firstTextByLocalName(metaElem, "date")
	out.Language = firstTextByLocalName(metaElem, "language")

	seenSubj := make(map[string]struct{})
	for _, el := range findAllByLocalName(metaElem, "subject") {
		val := strings.TrimSpace(el.Text())
		if val == "" {
			continue
		}
		key := strings.ToLower(val)
		if _, ok := seenSubj[key]; ok {
			continue
		}
		seenSubj[key] = struct{}{}
		out.Subjects = append(out.Subjects, val)
	}

	out.SeriesName, out.SeriesIndex = inspectSeriesMetadata(metaElem)
	out.ISBN = inspectISBNMetadata(metaElem)
	return out
}

func inspectSeriesMetadata(metaElem *etree.Element) (string, *float64) {
	metas := findAllByLocalName(metaElem, "meta")

	// 1. EPUB 3 belongs-to-collection + group-position
	var fallbackCollection *etree.Element
	var seriesCollection *etree.Element
	for _, m := range metas {
		if strings.TrimSpace(m.SelectAttrValue("property", "")) != "belongs-to-collection" {
			continue
		}
		if strings.TrimSpace(m.Text()) == "" {
			continue
		}
		id := strings.TrimSpace(m.SelectAttrValue("id", ""))
		colType := ""
		if id != "" {
			colType = strings.ToLower(strings.TrimSpace(findRefiningMetaText(metas, id, "collection-type")))
		}
		if colType == "series" {
			seriesCollection = m
			break
		}
		if colType == "" && fallbackCollection == nil {
			fallbackCollection = m
		}
	}
	chosen := seriesCollection
	if chosen == nil {
		chosen = fallbackCollection
	}
	if chosen != nil {
		name := strings.TrimSpace(chosen.Text())
		var idx *float64
		if id := strings.TrimSpace(chosen.SelectAttrValue("id", "")); id != "" {
			if rawPos := strings.TrimSpace(findRefiningMetaText(metas, id, "group-position")); rawPos != "" {
				if f, err := strconv.ParseFloat(rawPos, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
					idx = &f
				}
			}
		}
		return name, idx
	}

	// 2. Calibre EPUB 2 <meta name="calibre:series" content="..."/>
	var calibreName string
	var calibreIdx *float64
	for _, m := range metas {
		nameAttr := strings.TrimSpace(m.SelectAttrValue("name", ""))
		propAttr := strings.TrimSpace(m.SelectAttrValue("property", ""))
		if nameAttr == "calibre:series" && calibreName == "" {
			calibreName = strings.TrimSpace(m.SelectAttrValue("content", ""))
		} else if propAttr == "calibre:series" && calibreName == "" {
			calibreName = strings.TrimSpace(m.Text())
		} else if nameAttr == "calibre:series_index" && calibreIdx == nil {
			if raw := strings.TrimSpace(m.SelectAttrValue("content", "")); raw != "" {
				if f, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
					calibreIdx = &f
				}
			}
		} else if propAttr == "calibre:series_index" && calibreIdx == nil {
			if raw := strings.TrimSpace(m.Text()); raw != "" {
				if f, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
					calibreIdx = &f
				}
			}
		}
	}
	if calibreName != "" {
		return calibreName, calibreIdx
	}
	return "", nil
}

func findRefiningMetaText(metas []*etree.Element, targetID, property string) string {
	ref := "#" + targetID
	for _, m := range metas {
		if strings.TrimSpace(m.SelectAttrValue("refines", "")) == ref &&
			strings.TrimSpace(m.SelectAttrValue("property", "")) == property {
			return m.Text()
		}
	}
	return ""
}

func isISBNIdentifier(el *etree.Element, metas []*etree.Element) bool {
	val := strings.TrimSpace(el.Text())
	if val == "" {
		return false
	}
	scheme := strings.ToLower(strings.TrimSpace(attrByLocalName(el, "scheme")))
	if scheme == "isbn" || strings.HasPrefix(strings.ToLower(val), "urn:isbn:") {
		return true
	}
	if id := strings.TrimSpace(el.SelectAttrValue("id", "")); id != "" {
		identType := strings.ToLower(strings.TrimSpace(findRefiningMetaText(metas, id, "identifier-type")))
		if identType == "isbn" || identType == "15" || identType == "02" {
			return true
		}
	}
	return false
}

func stripURNISBNPrefix(val string) string {
	trimmed := strings.TrimSpace(val)
	if len(trimmed) >= len("urn:isbn:") && strings.EqualFold(trimmed[:len("urn:isbn:")], "urn:isbn:") {
		return strings.TrimSpace(trimmed[len("urn:isbn:"):])
	}
	return trimmed
}

func normalizeISBNForCompare(val string) string {
	stripped := stripURNISBNPrefix(val)
	var b strings.Builder
	b.Grow(len(stripped))
	for _, r := range stripped {
		if r == '-' || r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			continue
		}
		b.WriteRune(r)
	}
	return strings.ToUpper(b.String())
}

func inspectISBNMetadata(metaElem *etree.Element) string {
	metas := findAllByLocalName(metaElem, "meta")
	for _, el := range findAllByLocalName(metaElem, "identifier") {
		if !isISBNIdentifier(el, metas) {
			continue
		}
		if cleaned := stripURNISBNPrefix(el.Text()); cleaned != "" {
			return cleaned
		}
	}
	return ""
}

func normalizeAuthorsList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, a := range in {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func normalizeSubjectsList(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func equalSubjectSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	setA := make(map[string]struct{}, len(a))
	for _, s := range a {
		setA[strings.ToLower(s)] = struct{}{}
	}
	for _, s := range b {
		if _, ok := setA[strings.ToLower(s)]; !ok {
			return false
		}
	}
	return true
}

func formatSeriesForCompare(name string, index *float64) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	if index != nil && !math.IsNaN(*index) && !math.IsInf(*index, 0) {
		return fmt.Sprintf("%s #%s", trimmed, strconv.FormatFloat(*index, 'f', -1, 64))
	}
	return trimmed
}

// DiffMetadata compares authoritative catalog metadata against metadata
// extracted from an EPUB file and returns one diff entry per differing field.
func DiffMetadata(catalog, embedded CatalogMetadata) []MetadataFieldDiff {
	diffs := make([]MetadataFieldDiff, 0)

	catTitle := strings.TrimSpace(catalog.Title)
	if catTitle == "" {
		catTitle = "Untitled"
	}
	embTitle := strings.TrimSpace(embedded.Title)
	if catTitle != embTitle {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "title",
			Catalog:  catTitle,
			Embedded: embTitle,
		})
	}

	catAuthors := normalizeAuthorsList(catalog.Authors)
	embAuthors := normalizeAuthorsList(embedded.Authors)
	authorsMatch := len(catAuthors) == len(embAuthors)
	if authorsMatch {
		for i := range catAuthors {
			if catAuthors[i] != embAuthors[i] {
				authorsMatch = false
				break
			}
		}
	}
	if !authorsMatch {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "authors",
			Catalog:  strings.Join(catAuthors, ", "),
			Embedded: strings.Join(embAuthors, ", "),
		})
	}

	catDesc := NormalizeDescriptionText(catalog.Description)
	embDesc := NormalizeDescriptionText(embedded.Description)
	if catDesc != embDesc {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "description",
			Catalog:  catDesc,
			Embedded: embDesc,
		})
	}

	catPub := strings.TrimSpace(catalog.Publisher)
	embPub := strings.TrimSpace(embedded.Publisher)
	if catPub != embPub {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "publisher",
			Catalog:  catPub,
			Embedded: embPub,
		})
	}

	catPublished := strings.TrimSpace(catalog.Published)
	embPublished := strings.TrimSpace(embedded.Published)
	if catPublished != embPublished {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "published",
			Catalog:  catPublished,
			Embedded: embPublished,
		})
	}

	catLang := strings.TrimSpace(catalog.Language)
	embLang := strings.TrimSpace(embedded.Language)
	if catLang != "" && !strings.EqualFold(catLang, embLang) {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "language",
			Catalog:  catLang,
			Embedded: embLang,
		})
	}

	catSubjects := normalizeSubjectsList(catalog.Subjects)
	embSubjects := normalizeSubjectsList(embedded.Subjects)
	if !equalSubjectSets(catSubjects, embSubjects) {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "subjects",
			Catalog:  strings.Join(catSubjects, ", "),
			Embedded: strings.Join(embSubjects, ", "),
		})
	}

	catSeries := formatSeriesForCompare(catalog.SeriesName, catalog.SeriesIndex)
	embSeries := formatSeriesForCompare(embedded.SeriesName, embedded.SeriesIndex)
	if catSeries != embSeries {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "series",
			Catalog:  catSeries,
			Embedded: embSeries,
		})
	}

	catISBN := normalizeISBNForCompare(catalog.ISBN)
	embISBN := normalizeISBNForCompare(embedded.ISBN)
	if catISBN != embISBN {
		diffs = append(diffs, MetadataFieldDiff{
			Field:    "isbn",
			Catalog:  catISBN,
			Embedded: embISBN,
		})
	}

	return diffs
}

// SetMetadata rewrites catalog metadata fields in an EPUB's OPF package while
// preserving spine content, manifest items, covers, unique-identifier, and
// unrelated metadata entries.
func SetMetadata(input []byte, meta CatalogMetadata, opts MetadataMutationOptions) (*MetadataMutationResult, error) {
	doc, err := readEpub(input, opts.Limits, opts.RepairMimetype)
	if err != nil {
		return nil, err
	}
	if _, signed := doc.files["META-INF/signatures.xml"]; signed {
		return nil, &Error{
			Code:    ErrSignedEpub,
			Message: "Signed EPUBs cannot be modified without invalidating their signatures",
		}
	}
	if isPathEncrypted(doc, doc.opfPath) {
		return nil, &Error{
			Code:    ErrInvalidEpub,
			Message: fmt.Sprintf("The OPF package document is encrypted: %s", doc.opfPath),
		}
	}

	dcPrefix := ensureNamespacePrefix(doc.metadataElem, dcNS, "dc")
	removedIDs := make(map[string]struct{})

	removeAndTrack := func(el *etree.Element) {
		if el == nil || el.Parent() == nil {
			return
		}
		if id := strings.TrimSpace(el.SelectAttrValue("id", "")); id != "" {
			removedIDs[id] = struct{}{}
		}
		el.Parent().RemoveChild(el)
	}

	removeAllByLocal := func(localName string) {
		for _, el := range findAllByLocalName(doc.metadataElem, localName) {
			removeAndTrack(el)
		}
	}

	createDC := func(tag, text string) *etree.Element {
		el := doc.metadataElem.CreateElement(tag)
		el.Space = dcPrefix
		el.SetText(text)
		return el
	}

	// Title
	removeAllByLocal("title")
	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = "Untitled"
	}
	createDC("title", title)

	// Authors
	removeAllByLocal("creator")
	for _, author := range normalizeAuthorsList(meta.Authors) {
		createDC("creator", author)
	}

	// Description
	removeAllByLocal("description")
	if desc := NormalizeDescriptionText(meta.Description); desc != "" {
		createDC("description", desc)
	}

	// Publisher
	removeAllByLocal("publisher")
	if pub := strings.TrimSpace(meta.Publisher); pub != "" {
		createDC("publisher", pub)
	}

	// Published date
	removeAllByLocal("date")
	if pubDate := strings.TrimSpace(meta.Published); pubDate != "" {
		createDC("date", pubDate)
	}

	// Language
	if lang := strings.TrimSpace(meta.Language); lang != "" {
		removeAllByLocal("language")
		createDC("language", lang)
	} else if firstTextByLocalName(doc.metadataElem, "language") == "" {
		removeAllByLocal("language")
		createDC("language", "en")
	}

	// Subjects
	removeAllByLocal("subject")
	for _, subj := range normalizeSubjectsList(meta.Subjects) {
		createDC("subject", subj)
	}

	// ISBN (preserve package unique-identifier)
	updateISBNMetadata(doc, dcPrefix, meta.ISBN, removeAndTrack)

	// Series metadata
	updateSeriesMetadata(doc, meta.SeriesName, meta.SeriesIndex, removeAndTrack)

	// Remove any <meta refines="#id"> targeting removed elements (transitively).
	pruneDanglingRefines(doc.metadataElem, removedIDs)

	// EPUB 3 dcterms:modified
	if doc.version == 3 {
		for _, m := range findAllByLocalName(doc.metadataElem, "meta") {
			if strings.TrimSpace(m.SelectAttrValue("property", "")) == "dcterms:modified" &&
				strings.TrimSpace(m.SelectAttrValue("refines", "")) == "" {
				if m.Parent() != nil {
					m.Parent().RemoveChild(m)
				}
			}
		}
		modTime := opts.Modified
		if modTime.IsZero() {
			modTime = time.Now().UTC()
		}
		mod := createOpfChild(doc.metadataElem, "meta")
		mod.CreateAttr("property", "dcterms:modified")
		mod.SetText(modTime.UTC().Format("2006-01-02T15:04:05Z"))
	}

	opfBytes, err := serializeXML(doc.opfDoc)
	if err != nil {
		return nil, err
	}
	doc.files[doc.opfPath] = opfBytes

	outData, err := WriteArchive(doc.files)
	if err != nil {
		return nil, err
	}
	return &MetadataMutationResult{
		Data:             outData,
		MimetypeRepaired: doc.mimetypeRepaired,
	}, nil
}

func updateISBNMetadata(doc *epubDocument, dcPrefix, rawISBN string, removeAndTrack func(*etree.Element)) {
	cleanISBN := normalizeISBNForCompare(rawISBN)
	uniqueID := strings.TrimSpace(doc.packageElem.SelectAttrValue("unique-identifier", ""))
	metas := findAllByLocalName(doc.metadataElem, "meta")

	var uniqueISBNEl *etree.Element
	for _, el := range findAllByLocalName(doc.metadataElem, "identifier") {
		if !isISBNIdentifier(el, metas) {
			continue
		}
		elID := strings.TrimSpace(el.SelectAttrValue("id", ""))
		if uniqueID != "" && elID == uniqueID {
			uniqueISBNEl = el
			continue
		}
		removeAndTrack(el)
	}

	if uniqueISBNEl != nil {
		// Remove any existing identifier-type refines on the unique element so stale ONIX types don't linger.
		uidRef := "#" + uniqueID
		for _, m := range findAllByLocalName(doc.metadataElem, "meta") {
			if strings.TrimSpace(m.SelectAttrValue("refines", "")) == uidRef &&
				strings.TrimSpace(m.SelectAttrValue("property", "")) == "identifier-type" {
				removeAndTrack(m)
			}
		}
		if cleanISBN != "" {
			uniqueISBNEl.SetText("urn:isbn:" + cleanISBN)
			if doc.version == 2 {
				opfPrefix := ensureNamespacePrefix(doc.metadataElem, opfNS, "opf")
				setPrefixedAttr(uniqueISBNEl, opfPrefix, "scheme", "ISBN")
			} else {
				removeAttrByLocalName(uniqueISBNEl, "scheme")
			}
		} else {
			// Cannot drop the package's unique-identifier element; replace with a UUID URN.
			removeAttrByLocalName(uniqueISBNEl, "scheme")
			uniqueISBNEl.SetText("urn:uuid:" + uuid.NewString())
		}
		return
	}

	if cleanISBN == "" {
		return
	}
	el := doc.metadataElem.CreateElement("identifier")
	el.Space = dcPrefix
	if doc.version == 2 {
		opfPrefix := ensureNamespacePrefix(doc.metadataElem, opfNS, "opf")
		setPrefixedAttr(el, opfPrefix, "scheme", "ISBN")
	}
	el.SetText("urn:isbn:" + cleanISBN)
}

func updateSeriesMetadata(doc *epubDocument, seriesName string, seriesIndex *float64, removeAndTrack func(*etree.Element)) {
	metas := findAllByLocalName(doc.metadataElem, "meta")
	for _, m := range metas {
		nameAttr := strings.TrimSpace(m.SelectAttrValue("name", ""))
		propAttr := strings.TrimSpace(m.SelectAttrValue("property", ""))
		if nameAttr == "calibre:series" || nameAttr == "calibre:series_index" ||
			propAttr == "calibre:series" || propAttr == "calibre:series_index" {
			removeAndTrack(m)
			continue
		}
		if propAttr == "belongs-to-collection" {
			id := strings.TrimSpace(m.SelectAttrValue("id", ""))
			colType := ""
			if id != "" {
				colType = strings.ToLower(strings.TrimSpace(findRefiningMetaText(metas, id, "collection-type")))
			}
			if colType == "" || colType == "series" {
				removeAndTrack(m)
			}
		}
	}

	name := strings.TrimSpace(seriesName)
	if name == "" {
		return
	}

	hasIndex := seriesIndex != nil && !math.IsNaN(*seriesIndex) && !math.IsInf(*seriesIndex, 0)
	formattedIdx := ""
	if hasIndex {
		formattedIdx = strconv.FormatFloat(*seriesIndex, 'f', -1, 64)
	}

	if doc.version == 3 {
		colID := uniqueOPFID(doc.packageElem, "delb-series")
		col := createOpfChild(doc.metadataElem, "meta")
		col.CreateAttr("property", "belongs-to-collection")
		col.CreateAttr("id", colID)
		col.SetText(name)

		colType := createOpfChild(doc.metadataElem, "meta")
		colType.CreateAttr("refines", "#"+colID)
		colType.CreateAttr("property", "collection-type")
		colType.SetText("series")

		if hasIndex {
			pos := createOpfChild(doc.metadataElem, "meta")
			pos.CreateAttr("refines", "#"+colID)
			pos.CreateAttr("property", "group-position")
			pos.SetText(formattedIdx)
		}
		return
	}

	ser := createOpfChild(doc.metadataElem, "meta")
	ser.CreateAttr("name", "calibre:series")
	ser.CreateAttr("content", name)
	if hasIndex {
		idx := createOpfChild(doc.metadataElem, "meta")
		idx.CreateAttr("name", "calibre:series_index")
		idx.CreateAttr("content", formattedIdx)
	}
}

func pruneDanglingRefines(metaElem *etree.Element, removedIDs map[string]struct{}) {
	if len(removedIDs) == 0 {
		return
	}
	for {
		changed := false
		for _, m := range findAllByLocalName(metaElem, "meta") {
			ref := strings.TrimSpace(m.SelectAttrValue("refines", ""))
			if !strings.HasPrefix(ref, "#") {
				continue
			}
			target := strings.TrimPrefix(ref, "#")
			if _, dead := removedIDs[target]; !dead {
				continue
			}
			if id := strings.TrimSpace(m.SelectAttrValue("id", "")); id != "" {
				removedIDs[id] = struct{}{}
			}
			if m.Parent() != nil {
				m.Parent().RemoveChild(m)
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}

func ensureNamespacePrefix(el *etree.Element, uri, preferred string) string {
	for cur := el; cur != nil; cur = cur.Parent() {
		for _, a := range cur.Attr {
			if a.Space == "xmlns" && a.Value == uri && a.Key != "" {
				return a.Key
			}
		}
	}
	prefix := preferred
	for cur := el; cur != nil; cur = cur.Parent() {
		if a := cur.SelectAttr("xmlns:" + prefix); a != nil && a.Value != uri {
			prefix = preferred + "ns"
		}
	}
	el.CreateAttr("xmlns:"+prefix, uri)
	return prefix
}

func setPrefixedAttr(el *etree.Element, prefix, local, value string) {
	removeAttrByLocalName(el, local)
	if prefix != "" {
		el.CreateAttr(prefix+":"+local, value)
	} else {
		el.CreateAttr(local, value)
	}
}

func removeAttrByLocalName(el *etree.Element, local string) {
	kept := el.Attr[:0]
	for _, a := range el.Attr {
		if a.Key == local {
			continue
		}
		kept = append(kept, a)
	}
	el.Attr = kept
}

func uniqueOPFID(root *etree.Element, base string) string {
	used := make(map[string]struct{})
	var visit func(el *etree.Element)
	visit = func(el *etree.Element) {
		if el == nil {
			return
		}
		if id := strings.TrimSpace(el.SelectAttrValue("id", "")); id != "" {
			used[id] = struct{}{}
		}
		for _, ch := range el.ChildElements() {
			visit(ch)
		}
	}
	visit(root)
	if _, exists := used[base]; !exists {
		return base
	}
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if _, exists := used[cand]; !exists {
			return cand
		}
	}
}
