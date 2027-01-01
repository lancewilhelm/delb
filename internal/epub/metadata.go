package epub

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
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
	Data []byte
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
	out.Authors = normalizeAuthorsList(textsByLocalName(metaElem, "creator"))
	out.Description = firstTextByLocalName(metaElem, "description")
	out.Publisher = firstTextByLocalName(metaElem, "publisher")
	out.Published = firstTextByLocalName(metaElem, "date")
	out.Language = firstTextByLocalName(metaElem, "language")
	out.Subjects = normalizeSubjectsList(textsByLocalName(metaElem, "subject"))
	out.SeriesName, out.SeriesIndex = inspectSeriesMetadata(metaElem)
	out.ISBN = inspectISBNMetadata(metaElem)
	return out
}

func inspectSeriesMetadata(metaElem *etree.Element) (string, *float64) {
	metas := findAllByLocalName(metaElem, "meta")

	// 1. EPUB 3 belongs-to-collection + group-position
	chosen := currentSeriesCollection(metas)
	if chosen != nil {
		var idx *float64
		if id := strings.TrimSpace(chosen.SelectAttrValue("id", "")); id != "" {
			idx = ParseSeriesIndex(findRefiningMetaText(metas, id, "group-position"))
		}
		return strings.TrimSpace(chosen.Text()), idx
	}

	// 2. Calibre EPUB 2 <meta name="calibre:series" content="..."/>
	var calibreName string
	var calibreIdx *float64
	for _, m := range metas {
		if calibreName == "" {
			if v, ok := calibreMetaValue(m, "calibre:series"); ok {
				calibreName = v
				continue
			}
		}
		if calibreIdx == nil {
			if v, ok := calibreMetaValue(m, "calibre:series_index"); ok {
				calibreIdx = ParseSeriesIndex(v)
			}
		}
	}
	if calibreName != "" {
		return calibreName, calibreIdx
	}
	return "", nil
}

// currentSeriesCollection returns the EPUB 3 collection that Delb reads as the
// book's series, preferring a series collection over an untyped one.
func currentSeriesCollection(metas []*etree.Element) *etree.Element {
	var untyped *etree.Element
	for _, m := range metas {
		if strings.TrimSpace(m.SelectAttrValue("property", "")) != "belongs-to-collection" ||
			strings.TrimSpace(m.Text()) == "" {
			continue
		}
		switch collectionType(metas, m) {
		case "series":
			return m
		case "":
			if untyped == nil {
				untyped = m
			}
		}
	}
	return untyped
}

// calibreMetaValue reads a calibre meta from its EPUB 2 name and content or
// from its EPUB 3 property and text.
func calibreMetaValue(m *etree.Element, key string) (string, bool) {
	if strings.TrimSpace(m.SelectAttrValue("name", "")) == key {
		return strings.TrimSpace(m.SelectAttrValue("content", "")), true
	}
	if strings.TrimSpace(m.SelectAttrValue("property", "")) == key {
		return strings.TrimSpace(m.Text()), true
	}
	return "", false
}

func collectionType(metas []*etree.Element, collection *etree.Element) string {
	id := strings.TrimSpace(collection.SelectAttrValue("id", ""))
	if id == "" {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(findRefiningMetaText(metas, id, "collection-type")))
}

func ParseSeriesIndex(raw string) *float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

// FormatSeriesIndex returns "" when the index is missing or not finite.
func FormatSeriesIndex(index *float64) string {
	if index == nil || math.IsNaN(*index) || math.IsInf(*index, 0) {
		return ""
	}
	return strconv.FormatFloat(*index, 'f', -1, 64)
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
	var out []string
	for _, a := range in {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func normalizeSubjectsList(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	var out []string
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
	if formatted := FormatSeriesIndex(index); formatted != "" {
		return trimmed + " #" + formatted
	}
	return trimmed
}

// DiffMetadata compares authoritative catalog metadata against metadata
// extracted from an EPUB file and returns one diff entry per differing field.
func DiffMetadata(catalog, embedded CatalogMetadata) []MetadataFieldDiff {
	diffs := make([]MetadataFieldDiff, 0)
	add := func(field, cat, emb string, equal bool) {
		if !equal {
			diffs = append(diffs, MetadataFieldDiff{Field: field, Catalog: cat, Embedded: emb})
		}
	}
	addText := func(field, cat, emb string) { add(field, cat, emb, cat == emb) }

	catTitle := strings.TrimSpace(catalog.Title)
	if catTitle == "" {
		catTitle = "Untitled"
	}
	addText("title", catTitle, strings.TrimSpace(embedded.Title))
	catAuthors, embAuthors := normalizeAuthorsList(catalog.Authors), normalizeAuthorsList(embedded.Authors)
	add("authors", strings.Join(catAuthors, ", "), strings.Join(embAuthors, ", "), slices.Equal(catAuthors, embAuthors))
	addText("description", NormalizeDescriptionText(catalog.Description), NormalizeDescriptionText(embedded.Description))
	addText("publisher", strings.TrimSpace(catalog.Publisher), strings.TrimSpace(embedded.Publisher))
	addText("published", strings.TrimSpace(catalog.Published), strings.TrimSpace(embedded.Published))
	catLang, embLang := strings.TrimSpace(catalog.Language), strings.TrimSpace(embedded.Language)
	add("language", catLang, embLang, catLang == "" || strings.EqualFold(catLang, embLang))
	catSubjects, embSubjects := normalizeSubjectsList(catalog.Subjects), normalizeSubjectsList(embedded.Subjects)
	add("subjects", strings.Join(catSubjects, ", "), strings.Join(embSubjects, ", "), equalSubjectSets(catSubjects, embSubjects))
	addText("series", formatSeriesForCompare(catalog.SeriesName, catalog.SeriesIndex), formatSeriesForCompare(embedded.SeriesName, embedded.SeriesIndex))
	addText("isbn", normalizeISBNForCompare(catalog.ISBN), normalizeISBNForCompare(embedded.ISBN))
	return diffs
}

// SetMetadata rewrites catalog metadata fields in an EPUB's OPF package while
// preserving spine content, manifest items, covers, unique-identifier, and
// unrelated metadata entries. Elements that still apply are updated in place, so
// their IDs and EPUB 3 refinements survive.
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

	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = "Untitled"
	}
	setMainTitle(doc.metadataElem, dcPrefix, title, removeAndTrack)
	setCreators(doc.metadataElem, dcPrefix, normalizeAuthorsList(meta.Authors), removeAndTrack)
	setSingleDC(doc.metadataElem, dcPrefix, "description", NormalizeDescriptionText(meta.Description), removeAndTrack)
	setSingleDC(doc.metadataElem, dcPrefix, "publisher", strings.TrimSpace(meta.Publisher), removeAndTrack)
	setSingleDC(doc.metadataElem, dcPrefix, "date", strings.TrimSpace(meta.Published), removeAndTrack)
	for _, el := range findAllByLocalName(doc.metadataElem, "date") {
		// The element now holds the publication date, so an EPUB 2 opf:event
		// such as "modification" no longer describes it.
		if !strings.EqualFold(strings.TrimSpace(attrByLocalName(el, "event")), "publication") {
			removeAttrByLocalName(el, "event")
		}
	}
	if lang := strings.TrimSpace(meta.Language); lang != "" {
		setSingleDC(doc.metadataElem, dcPrefix, "language", lang, removeAndTrack)
	} else if firstTextByLocalName(doc.metadataElem, "language") == "" {
		setSingleDC(doc.metadataElem, dcPrefix, "language", "en", removeAndTrack)
	}
	setDCList(doc.metadataElem, dcPrefix, "subject", normalizeSubjectsList(meta.Subjects), removeAndTrack)

	// ISBN (preserve package unique-identifier)
	updateISBNMetadata(doc, dcPrefix, meta.ISBN, removeAndTrack)

	removeSeriesMetadata(doc, strings.TrimSpace(meta.SeriesName) != "", removeAndTrack)

	// Remove any <meta refines="#id"> targeting removed elements (transitively).
	// This comes before the new series, which can reuse the ID of the old one.
	pruneDanglingRefines(doc.metadataElem, removedIDs)
	addSeriesMetadata(doc, meta.SeriesName, meta.SeriesIndex)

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
		Data: outData,
	}, nil
}

func createDC(metaElem *etree.Element, dcPrefix, tag, text string) *etree.Element {
	el := metaElem.CreateElement(tag)
	el.Space = dcPrefix
	el.SetText(text)
	return el
}

// updateText changes the text of el and keeps its attributes, so that
// refinements still point at it.
func updateText(el *etree.Element, text string) {
	if strings.TrimSpace(el.Text()) == text && len(el.ChildElements()) == 0 {
		return
	}
	for len(el.Child) > 0 {
		el.RemoveChildAt(0)
	}
	el.SetText(text)
}

func insertBefore(next, el *etree.Element) {
	next.Parent().InsertChildAt(next.Index(), el)
}

func insertAfter(prev, el *etree.Element) {
	prev.Parent().InsertChildAt(prev.Index()+1, el)
}

func hasText(el *etree.Element) bool { return strings.TrimSpace(el.Text()) != "" }

// setSingleDC updates the element that Delb reads for tag, which is the first
// one with text, and removes the others. An empty text removes them all.
func setSingleDC(metaElem *etree.Element, dcPrefix, tag, text string, removeAndTrack func(*etree.Element)) {
	elems := findAllByLocalName(metaElem, tag)
	var keep *etree.Element
	if text != "" && len(elems) > 0 {
		keep = elems[max(0, slices.IndexFunc(elems, hasText))]
		updateText(keep, text)
	}
	for _, el := range elems {
		if el != keep {
			removeAndTrack(el)
		}
	}
	if keep == nil && text != "" {
		createDC(metaElem, dcPrefix, tag, text)
	}
}

// setMainTitle updates the main title in place and keeps alternate titles,
// which are those with a title-type other than "main". Delb reads the first
// dc:title as the book's title, so the main title must precede the alternates.
func setMainTitle(metaElem *etree.Element, dcPrefix, title string, removeAndTrack func(*etree.Element)) {
	metas := findAllByLocalName(metaElem, "meta")
	var main, firstAlternate *etree.Element
	var mainTyped, alternateFirst bool
	var candidates []*etree.Element
	for _, el := range findAllByLocalName(metaElem, "title") {
		titleType := ""
		if id := strings.TrimSpace(el.SelectAttrValue("id", "")); id != "" {
			titleType = strings.ToLower(strings.TrimSpace(findRefiningMetaText(metas, id, "title-type")))
		}
		if titleType != "" && titleType != "main" {
			if firstAlternate == nil {
				firstAlternate = el
			}
			continue
		}
		candidates = append(candidates, el)
		typed := titleType == "main"
		if main == nil || (typed && !mainTyped) || (typed == mainTyped && !hasText(main) && hasText(el)) {
			main, mainTyped, alternateFirst = el, typed, firstAlternate != nil
		}
	}

	if main == nil {
		main = createDC(metaElem, dcPrefix, "title", title)
		alternateFirst = firstAlternate != nil
	} else {
		updateText(main, title)
	}
	if alternateFirst {
		insertBefore(firstAlternate, main)
	}
	for _, el := range candidates {
		if el != main {
			removeAndTrack(el)
		}
	}
}

// setCreators keeps the creators that are still authors in the catalog, along
// with their refinements.
//
// Delb reads every dc:creator as an author, whatever its role. A creator with
// only other roles, such as a translator, who is not an author in the catalog
// therefore becomes a dc:contributor. That keeps the person, ID, and
// refinements in the file without adding an author when Delb reads it back.
func setCreators(metaElem *etree.Element, dcPrefix string, authors []string, removeAndTrack func(*etree.Element)) {
	metas := findAllByLocalName(metaElem, "meta")
	creators := findAllByLocalName(metaElem, "creator")
	// Prefer an author entry over another entry for the same person, such as
	// one that credits them as the illustrator.
	kept, moved := syncDCList(metaElem, dcPrefix, "creator", authors, creators, func(el *etree.Element) bool {
		return !hasOnlyOtherRoles(el, metas)
	})
	for _, el := range creators {
		if slices.Contains(kept, el) {
			continue
		}
		if hasText(el) && hasOnlyOtherRoles(el, metas) {
			el.Tag = "contributor"
			continue
		}
		removeAndTrack(el)
	}
	if !moved {
		return
	}
	// The catalog changed the order, so an old display-seq would contradict it.
	for i, el := range kept {
		id := strings.TrimSpace(el.SelectAttrValue("id", ""))
		if id == "" {
			continue
		}
		for _, m := range metas {
			if strings.TrimSpace(m.SelectAttrValue("refines", "")) == "#"+id &&
				strings.TrimSpace(m.SelectAttrValue("property", "")) == "display-seq" {
				updateText(m, strconv.Itoa(i+1))
			}
		}
	}
}

// hasOnlyOtherRoles reports whether a creator has MARC roles in EPUB 3
// refinements or an EPUB 2 opf:role attribute, and none of them is author.
func hasOnlyOtherRoles(el *etree.Element, metas []*etree.Element) bool {
	roles := []string{attrByLocalName(el, "role")}
	if id := strings.TrimSpace(el.SelectAttrValue("id", "")); id != "" {
		for _, m := range metas {
			if strings.TrimSpace(m.SelectAttrValue("refines", "")) == "#"+id &&
				strings.TrimSpace(m.SelectAttrValue("property", "")) == "role" {
				roles = append(roles, m.Text())
			}
		}
	}
	other := false
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if strings.EqualFold(role, "aut") {
			return false
		}
		other = other || role != ""
	}
	return other
}

// setDCList keeps the elements that match a value and removes the others.
func setDCList(metaElem *etree.Element, dcPrefix, tag string, values []string, removeAndTrack func(*etree.Element)) {
	elems := findAllByLocalName(metaElem, tag)
	kept, _ := syncDCList(metaElem, dcPrefix, tag, values, elems, nil)
	for _, el := range elems {
		if !slices.Contains(kept, el) {
			removeAndTrack(el)
		}
	}
}

// syncDCList returns one element per value, in order. It reuses the element
// with the same text, ignoring case, and creates the missing ones. When several
// elements match, it takes the first preferred one. Elements move only when the
// order requires it, and moved reports whether one did. The caller disposes of
// the elements that were not returned.
func syncDCList(metaElem *etree.Element, dcPrefix, tag string, values []string, elems []*etree.Element, preferred func(*etree.Element) bool) (kept []*etree.Element, moved bool) {
	used := make([]bool, len(elems))
	var prev *etree.Element
	lastIndex := -1 // position in elems of the last one that stayed in place
	for _, value := range values {
		match := -1
		for i, el := range elems {
			if used[i] || !strings.EqualFold(strings.TrimSpace(el.Text()), value) {
				continue
			}
			if match < 0 {
				match = i
			}
			if preferred == nil || preferred(el) {
				match = i
				break
			}
		}

		var el *etree.Element
		switch {
		case match >= 0:
			el = elems[match]
			used[match] = true
			updateText(el, value)
			if match > lastIndex {
				lastIndex = match
			} else {
				insertAfter(prev, el)
				moved = true
			}
		default:
			el = createDC(metaElem, dcPrefix, tag, value)
			if prev != nil {
				insertAfter(prev, el)
			} else if len(elems) > 0 {
				insertBefore(elems[0], el)
			}
		}
		kept = append(kept, el)
		prev = el
	}
	return kept, moved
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

// removeSeriesMetadata removes the entries that inspectSeriesMetadata can read
// as the book's series. Collections with another type, such as "set", always
// stay.
//
// An untyped collection is read as the series only when no typed one exists.
// When an EPUB 3 package is about to get a new typed series, an untyped
// collection therefore stays, unless it is the current series or has a
// group-position. In every other case all untyped collections must go, because
// one that stays would be read back as the series.
func removeSeriesMetadata(doc *epubDocument, replacing bool, removeAndTrack func(*etree.Element)) {
	metas := findAllByLocalName(doc.metadataElem, "meta")
	current := currentSeriesCollection(metas)
	keepUntyped := replacing && doc.version == 3
	for _, m := range metas {
		nameAttr := strings.TrimSpace(m.SelectAttrValue("name", ""))
		propAttr := strings.TrimSpace(m.SelectAttrValue("property", ""))
		if nameAttr == "calibre:series" || nameAttr == "calibre:series_index" ||
			propAttr == "calibre:series" || propAttr == "calibre:series_index" {
			removeAndTrack(m)
			continue
		}
		if propAttr != "belongs-to-collection" {
			continue
		}
		switch collectionType(metas, m) {
		case "series":
			removeAndTrack(m)
		case "":
			id := strings.TrimSpace(m.SelectAttrValue("id", ""))
			hasPosition := id != "" && findRefiningMetaText(metas, id, "group-position") != ""
			if !keepUntyped || m == current || hasPosition {
				removeAndTrack(m)
			}
		}
	}
}

func addSeriesMetadata(doc *epubDocument, seriesName string, seriesIndex *float64) {
	name := strings.TrimSpace(seriesName)
	if name == "" {
		return
	}

	formattedIdx := FormatSeriesIndex(seriesIndex)
	hasIndex := formattedIdx != ""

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
