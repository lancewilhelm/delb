package mobi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	stdhtml "html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/epub"
	"golang.org/x/net/html"
)

type ConvertMetadata struct {
	Title    string
	Authors  []string
	Language string
	Cover    []byte
}

type ConvertOptions struct {
	Metadata ConvertMetadata
	Modified time.Time
}

type ConvertResult struct {
	EPUB        []byte
	Version     uint32
	Compression uint16
	IsKF8       bool
	Layout      string
	Sections    int
	TOCEntries  int
	AssetCount  int
	Warnings    []string
}

var (
	mbpPagebreakRe     = regexp.MustCompile(`(?i)<\s*(?:mbp:)?pagebreak[^>]*>`)
	fileposAttrRe      = regexp.MustCompile(`(?i)<[^<>]+filepos=['"]?(\d+)[^<>]*>`)
	kindleResourceRe   = regexp.MustCompile(`kindle:(flow|embed):(\w+)(?:\?mime=(\w+/[-+.\w]+))?`)
	kindlePosRe        = regexp.MustCompile(`(?i)^kindle:pos:fid:(\w+):off:(\w+)$`)
	fragAttrSelectorRe = regexp.MustCompile(`(?i)\s(id|name|aid)\s*=\s*['"]([^'"]*)['"]`)
	insertionTargetRe  = regexp.MustCompile(`\[@(id|name|aid)=['"]([^'"]+)['"]\]$`)
	mobi6DefaultCSS    = "blockquote {\n\tmargin-block-start: 0;\n\tmargin-block-end: 0;\n\tmargin-inline-start: 1em;\n\tmargin-inline-end: 0;\n}"
)

var mimeExtensions = map[string]string{
	"image/jpeg":                  "jpg",
	"image/png":                   "png",
	"image/gif":                   "gif",
	"image/webp":                  "webp",
	"image/svg+xml":               "svg",
	"text/css":                    "css",
	"font/otf":                    "otf",
	"font/ttf":                    "ttf",
	"font/woff":                   "woff",
	"font/woff2":                  "woff2",
	"application/vnd.ms-opentype": "otf",
	"audio/mpeg":                  "mp3",
	"audio/mp4":                   "m4a",
	"video/mp4":                   "mp4",
	"application/xhtml+xml":       "xhtml",
}

func ConvertToEPUB(input []byte, opts ConvertOptions) (*ConvertResult, error) {
	c, err := Open(input)
	if err != nil {
		return nil, err
	}
	return c.ConvertToEPUB(opts)
}

func (c *Container) ConvertToEPUB(opts ConvertOptions) (*ConvertResult, error) {
	if err := c.RequireUnencrypted(); err != nil {
		return nil, err
	}
	if c.PDB.Type+c.PDB.Creator != "BOOKMOBI" {
		return nil, newError(ErrUnsupportedFormat, "legacy PalmDOC files are not supported for conversion", nil)
	}

	meta, err := c.resolveConvertMetadata(opts.Metadata)
	if err != nil {
		return nil, err
	}

	modified := opts.Modified.UTC()
	if modified.IsZero() {
		modified = time.Now().UTC()
	}

	layout := "reflowable"
	if c.IsKF8 && c.Headers.EXTH != nil && strings.EqualFold(strings.TrimSpace(c.Headers.EXTH.FixedLayout), "true") {
		layout = "pre-paginated"
	}

	var converted *convertedBook
	if c.IsKF8 {
		converted, err = c.convertKF8()
	} else {
		converted, err = c.convertMOBI6()
	}
	if err != nil {
		return nil, err
	}
	if len(converted.docs) == 0 {
		return nil, newError(ErrInvalidMobi, "MOBI/AZW3 contains no readable sections", nil)
	}

	epubBytes, tocCount, err := buildEPUBPackage(c, converted, meta, layout, modified)
	if err != nil {
		return nil, err
	}

	return &ConvertResult{
		EPUB:        epubBytes,
		Version:     c.Headers.Mobi.Version,
		Compression: c.Headers.PalmDOC.Compression,
		IsKF8:       c.IsKF8,
		Layout:      layout,
		Sections:    len(converted.docs),
		TOCEntries:  tocCount,
		AssetCount:  len(converted.assets.assets),
		Warnings:    converted.warnings,
	}, nil
}

type resolvedMetadata struct {
	Title    string
	Authors  []string
	Language string
	Cover    []byte
}

func (c *Container) resolveConvertMetadata(override ConvertMetadata) (resolvedMetadata, error) {
	src := c.Metadata()

	title := strings.TrimSpace(override.Title)
	if title == "" {
		title = strings.TrimSpace(src.Title)
	}
	if title == "" {
		title = "Untitled"
	}

	var authors []string
	for _, a := range override.Authors {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			authors = append(authors, trimmed)
		}
	}
	if len(authors) == 0 {
		for _, a := range src.Authors {
			if trimmed := strings.TrimSpace(a); trimmed != "" {
				authors = append(authors, trimmed)
			}
		}
	}

	lang := strings.TrimSpace(override.Language)
	if lang == "" {
		lang = strings.TrimSpace(src.Language)
	}
	if lang == "" {
		lang = "en"
	}

	var cover []byte
	if len(override.Cover) > 0 {
		cover = append([]byte(nil), override.Cover...)
	} else if srcCover, err := c.Cover(); err == nil && srcCover != nil && len(srcCover.Data) > 0 {
		cover = srcCover.Data
	}

	return resolvedMetadata{
		Title:    title,
		Authors:  authors,
		Language: lang,
		Cover:    cover,
	}, nil
}

type tocItem struct {
	Label    string
	Href     string
	Subitems []*tocItem
}

type epubAsset struct {
	filename  string
	mediaType string
	data      []byte
}

type assetRegistry struct {
	byKey  map[string]*epubAsset
	assets []*epubAsset
}

func newAssetRegistry() *assetRegistry {
	return &assetRegistry{
		byKey: make(map[string]*epubAsset),
	}
}

func (r *assetRegistry) register(key string, data []byte, hint string) *epubAsset {
	if existing, ok := r.byKey[key]; ok {
		return existing
	}
	mt := sniffMediaType(data, hint)
	ext := mimeExtensions[mt]
	if ext == "" {
		ext = "bin"
	}
	asset := &epubAsset{
		filename:  fmt.Sprintf("asset-%04d.%s", len(r.assets), ext),
		mediaType: mt,
		data:      data,
	}
	r.byKey[key] = asset
	r.assets = append(r.assets, asset)
	return asset
}

type convertedBook struct {
	docs     []*html.Node
	toc      []*tocItem
	assets   *assetRegistry
	warnings []string
}

func sectionFilename(index int) string {
	return fmt.Sprintf("section-%04d.xhtml", index)
}

func sniffMediaType(data []byte, hint string) string {
	hint = strings.ToLower(strings.TrimSpace(hint))
	if idx := strings.IndexByte(hint, ';'); idx >= 0 {
		hint = strings.TrimSpace(hint[:idx])
	}
	switch {
	case len(data) >= 2 && data[0] == 0xff && data[1] == 0xd8:
		return "image/jpeg"
	case len(data) >= 4 && bytes.Equal(data[0:4], []byte{0x89, 'P', 'N', 'G'}):
		return "image/png"
	case len(data) >= 3 && bytes.Equal(data[0:3], []byte("GIF")):
		return "image/gif"
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp"
	case len(data) >= 4 && bytes.Equal(data[0:4], []byte("OTTO")):
		return "font/otf"
	case len(data) >= 4 && (bytes.Equal(data[0:4], []byte{0x00, 0x01, 0x00, 0x00}) || bytes.Equal(data[0:4], []byte("true"))):
		return "font/ttf"
	case len(data) >= 4 && bytes.Equal(data[0:4], []byte("wOFF")):
		return "font/woff"
	case len(data) >= 4 && bytes.Equal(data[0:4], []byte("wOF2")):
		return "font/woff2"
	case len(data) >= 8 && bytes.Equal(data[4:8], []byte("ftyp")):
		if hint == "audio/mp4" {
			return "audio/mp4"
		}
		return "video/mp4"
	case len(data) >= 3 && bytes.Equal(data[0:3], []byte("ID3")):
		return "audio/mpeg"
	case len(data) >= 2 && data[0] == 0xff && (data[1]&0xe0) == 0xe0 && (hint == "" || hint == "audio/mpeg"):
		return "audio/mpeg"
	}
	if hint != "" {
		return hint
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && (bytes.HasPrefix(trimmed, []byte("<svg")) || (bytes.HasPrefix(trimmed, []byte("<?xml")) && bytes.Contains(trimmed[:min(len(trimmed), 256)], []byte("<svg")))) {
		return "image/svg+xml"
	}
	return "application/octet-stream"
}

func isTextualMediaType(mt string) bool {
	switch mt {
	case "text/css", "image/svg+xml", "application/xhtml+xml", "text/html":
		return true
	default:
		return false
	}
}

// --- MOBI6 conversion ---

type mobi6Section struct {
	start int
	end   int
	raw   []byte
}

type fileposRef struct {
	raw    string
	number int
}

func (c *Container) convertMOBI6() (*convertedBook, error) {
	rawText, err := c.loadTextBytes(defaultMaxTextBytes)
	if err != nil {
		return nil, err
	}

	breaks := mbpPagebreakRe.FindAllIndex(rawText, -1)
	starts := make([]int, 0, len(breaks)+1)
	starts = append(starts, 0)
	for _, m := range breaks {
		if m[0] > 0 {
			starts = append(starts, m[0])
		}
	}

	sections := make([]mobi6Section, len(starts))
	for i, start := range starts {
		end := len(rawText)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		sections[i] = mobi6Section{
			start: start,
			end:   end,
			raw:   rawText[start:end],
		}
	}

	// Collect all unique filepos references in the raw book text.
	fpMatches := fileposAttrRe.FindAllSubmatch(rawText, -1)
	seenFP := make(map[string]bool, len(fpMatches))
	fileposList := make([]fileposRef, 0, len(fpMatches))
	for _, m := range fpMatches {
		fpStr := string(m[1])
		if seenFP[fpStr] {
			continue
		}
		seenFP[fpStr] = true
		n, convErr := strconv.Atoi(fpStr)
		if convErr != nil {
			continue
		}
		fileposList = append(fileposList, fileposRef{raw: fpStr, number: n})
	}
	sort.Slice(fileposList, func(i, j int) bool {
		if fileposList[i].number != fileposList[j].number {
			return fileposList[i].number < fileposList[j].number
		}
		return fileposList[i].raw < fileposList[j].raw
	})

	docs := make([]*html.Node, len(sections))
	for idx, sec := range sections {
		var secFPs []fileposRef
		for _, fp := range fileposList {
			if fp.number >= sec.start && fp.number < sec.end {
				secFPs = append(secFPs, fp)
			}
		}

		var buf bytes.Buffer
		if len(secFPs) == 0 {
			buf.Write(sec.raw)
		} else {
			prev := 0
			for _, fp := range secFPs {
				off := fp.number - sec.start
				if off > prev {
					buf.Write(sec.raw[prev:off])
				}
				buf.WriteString(`<a id="filepos`)
				buf.WriteString(fp.raw)
				buf.WriteString(`"></a>`)
				prev = off
			}
			buf.Write(sec.raw[prev:])
		}

		decoded := decodeBytes(buf.Bytes(), c.Headers.Mobi.Encoding)
		decoded = mbpPagebreakRe.ReplaceAllString(decoded, "")

		doc, err := parseHTMLOrXHTML(decoded, false)
		if err != nil {
			return nil, err
		}
		ensureHTMLStructure(doc)
		docs[idx] = doc
	}

	resolveSectionByFilepos := func(num int) int {
		for idx, sec := range sections {
			if sec.end > num {
				return idx
			}
		}
		return -1
	}

	// Extract MOBI6 TOC from <guide> <reference type="toc" filepos="..."> before removing <guide>.
	var toc []*tocItem
	if len(docs) > 0 {
		var tocFilepos string
		for _, ref := range collectElements(docs[0], func(n *html.Node) bool {
			return n.Namespace == "" && n.Data == "reference"
		}) {
			refType, _ := getAttr(ref, "type")
			isTOC := false
			for _, tok := range strings.Fields(refType) {
				if strings.EqualFold(tok, "toc") {
					isTOC = true
					break
				}
			}
			if isTOC {
				if fp, ok := getAttr(ref, "filepos"); ok && strings.TrimSpace(fp) != "" {
					tocFilepos = strings.TrimSpace(fp)
					break
				}
			}
		}
		if tocFilepos != "" {
			if num, err := strconv.Atoi(tocFilepos); err == nil {
				if tocSecIdx := resolveSectionByFilepos(num); tocSecIdx >= 0 && tocSecIdx < len(docs) {
					toc = buildMOBI6TOC(docs[tocSecIdx])
				}
			}
		}
	}

	assets := newAssetRegistry()
	var warnings []string

	loadRecindexAsset := func(recindexStr string) (string, error) {
		n, err := strconv.Atoi(strings.TrimSpace(recindexStr))
		if err != nil || n < 1 {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("invalid recindex %q", recindexStr), err)
		}
		resIdx := uint32(n - 1)
		key := fmt.Sprintf("res:%d", resIdx)
		if existing, ok := assets.byKey[key]; ok {
			return existing.filename, nil
		}
		data, err := c.LoadResourceDecoded(resIdx)
		if err != nil {
			return "", err
		}
		asset := assets.register(key, data, "")
		return asset.filename, nil
	}

	for _, doc := range docs {
		// Remove <guide> early so guide <reference filepos> elements aren't turned into broken links.
		for _, guide := range collectElements(doc, func(n *html.Node) bool {
			return n.Namespace == "" && n.Data == "guide"
		}) {
			removeNode(guide)
		}

		// Inject default MOBI6 blockquote stylesheet.
		_, headEl, _ := ensureHTMLStructure(doc)
		styleEl := &html.Node{Type: html.ElementNode, Data: "style"}
		styleEl.AppendChild(&html.Node{Type: html.TextNode, Data: mobi6DefaultCSS})
		headEl.AppendChild(styleEl)

		// Replace img[recindex], [mediarecindex], and [filepos].
		for _, img := range collectElements(doc, func(n *html.Node) bool {
			if n.Namespace != "" || n.Data != "img" {
				return false
			}
			_, ok := getAttr(n, "recindex")
			return ok
		}) {
			recindex, _ := getAttr(img, "recindex")
			filename, err := loadRecindexAsset(recindex)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("failed to load image recindex %s: %v", recindex, err))
				continue
			}
			setAttr(img, "src", filename)
		}

		for _, media := range collectElements(doc, func(n *html.Node) bool {
			_, ok := getAttr(n, "mediarecindex")
			return ok
		}) {
			mrec, _ := getAttr(media, "mediarecindex")
			filename, err := loadRecindexAsset(mrec)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("failed to load media mediarecindex %s: %v", mrec, err))
				continue
			}
			setAttr(media, "src", filename)
			if rec, ok := getAttr(media, "recindex"); ok && strings.TrimSpace(rec) != "" {
				if poster, pErr := loadRecindexAsset(rec); pErr == nil {
					setAttr(media, "poster", poster)
				} else {
					warnings = append(warnings, fmt.Sprintf("failed to load media poster recindex %s: %v", rec, pErr))
				}
			}
		}

		for _, el := range collectElements(doc, func(n *html.Node) bool {
			_, ok := getAttr(n, "filepos")
			return ok
		}) {
			fp, _ := getAttr(el, "filepos")
			setAttr(el, "href", "filepos:"+strings.TrimSpace(fp))
		}
	}

	resolveFileposHref := func(href string, currentIdx int) (string, error) {
		if !strings.HasPrefix(strings.ToLower(href), "filepos:") {
			return href, nil
		}
		fp := strings.TrimSpace(href[len("filepos:"):])
		num, err := strconv.Atoi(fp)
		if err != nil {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("invalid filepos link %q", href), err)
		}
		targetIdx := resolveSectionByFilepos(num)
		if targetIdx < 0 || targetIdx >= len(docs) {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("unresolved filepos link %q", href), nil)
		}
		anchorID := "filepos" + fp
		if findElementByAttr(docs[targetIdx], "id", anchorID) == nil {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("missing filepos anchor %q", href), nil)
		}
		if targetIdx == currentIdx {
			return "#" + anchorID, nil
		}
		return sectionFilename(targetIdx) + "#" + anchorID, nil
	}

	for idx, doc := range docs {
		for _, el := range collectElements(doc, func(n *html.Node) bool {
			_, ok := getAttr(n, "href")
			return ok
		}) {
			href, _ := getAttr(el, "href")
			resolved, err := resolveFileposHref(href, idx)
			if err != nil {
				return nil, err
			}
			setAttr(el, "href", resolved)
		}
	}

	if err := resolveTOCHrefs(toc, func(href string) (string, error) {
		return resolveFileposHref(href, -1)
	}); err != nil {
		return nil, err
	}

	return &convertedBook{
		docs:     docs,
		toc:      toc,
		assets:   assets,
		warnings: warnings,
	}, nil
}

func getMOBI6Indent(el *html.Node) float64 {
	var indent float64
	for cur := el.Parent; cur != nil; cur = cur.Parent {
		if cur.Type == html.ElementNode && cur.Namespace == "" {
			switch cur.Data {
			case "p":
				indent += 1.5
			case "blockquote":
				indent += 2
			}
		}
	}
	return indent
}

func buildMOBI6TOC(doc *html.Node) []*tocItem {
	links := collectElements(doc, func(n *html.Node) bool {
		if n.Namespace != "" || n.Data != "a" {
			return false
		}
		_, ok := getAttr(n, "filepos")
		return ok
	})

	var root []*tocItem
	var lastItem *tocItem
	lastLevel := 0
	lastIndent := 0.0
	lastLevelOfIndent := make(map[float64]int)
	lastParentOfLevel := make(map[int]*tocItem)

	for _, a := range links {
		fp, _ := getAttr(a, "filepos")
		indent := getMOBI6Indent(a)
		item := &tocItem{
			Label: normalizeWhitespace(textContent(a)),
			Href:  "filepos:" + strings.TrimSpace(fp),
		}

		var level int
		switch {
		case indent > lastIndent:
			level = lastLevel + 1
		case indent == lastIndent:
			level = lastLevel
		default:
			if prev, ok := lastLevelOfIndent[indent]; ok {
				level = prev
			} else if lastLevel > 0 {
				level = lastLevel - 1
			}
		}

		if level > lastLevel {
			if lastItem != nil {
				lastItem.Subitems = append(lastItem.Subitems, item)
				lastParentOfLevel[level] = lastItem
			} else {
				root = append(root, item)
			}
		} else {
			if parent := lastParentOfLevel[level]; parent != nil {
				parent.Subitems = append(parent.Subitems, item)
			} else {
				root = append(root, item)
			}
		}

		lastItem = item
		lastLevel = level
		lastIndent = indent
		lastLevelOfIndent[indent] = level
	}

	return root
}

// --- KF8 conversion ---

type kf8Skel struct {
	index   int
	name    string
	numFrag uint32
	offset  uint32
	length  uint32
}

type kf8Frag struct {
	insertOffset uint32
	selector     string
	index        uint32
	offset       uint32
	length       uint32
}

type kf8FragInfo struct {
	sectionIdx int
	frag       kf8Frag
	raw        []byte
}

func makePosURI(fid, off uint32) string {
	fidStr := strings.ToUpper(strconv.FormatUint(uint64(fid), 32))
	for len(fidStr) < 4 {
		fidStr = "0" + fidStr
	}
	offStr := strings.ToUpper(strconv.FormatUint(uint64(off), 32))
	for len(offStr) < 10 {
		offStr = "0" + offStr
	}
	return fmt.Sprintf("kindle:pos:fid:%s:off:%s", fidStr, offStr)
}

func (c *Container) convertKF8() (*convertedBook, error) {
	if c.Headers.KF8 == nil {
		return nil, newError(ErrInvalidMobi, "missing KF8 header", nil)
	}
	kf8 := c.Headers.KF8

	rawText, err := c.loadTextBytes(defaultMaxTextBytes)
	if err != nil {
		return nil, err
	}

	var fdstTable [][2]uint32
	if kf8.FDST != noOffset {
		if fdstBuf, err := c.loadRelativeRecord(kf8.FDST); err == nil && len(fdstBuf) >= 12 && string(fdstBuf[0:4]) == "FDST" {
			numEntries := binary.BigEndian.Uint32(fdstBuf[8:12])
			if 12+uint64(numEntries)*8 <= uint64(len(fdstBuf)) {
				fdstTable = make([][2]uint32, numEntries)
				for i := uint32(0); i < numEntries; i++ {
					off := 12 + int(i)*8
					fdstTable[i] = [2]uint32{
						binary.BigEndian.Uint32(fdstBuf[off : off+4]),
						binary.BigEndian.Uint32(fdstBuf[off+4 : off+8]),
					}
				}
			}
		}
	}

	skelData, err := parseIndexData(c, kf8.Skel)
	if err != nil {
		return nil, err
	}
	skelTable := make([]kf8Skel, len(skelData.Table))
	for i, e := range skelData.Table {
		if len(e.TagMap[1]) < 1 || len(e.TagMap[6]) < 2 {
			return nil, newError(ErrInvalidMobi, fmt.Sprintf("incomplete SKEL entry %d", i), nil)
		}
		skelTable[i] = kf8Skel{
			index:   i,
			name:    e.Name,
			numFrag: e.TagMap[1][0],
			offset:  e.TagMap[6][0],
			length:  e.TagMap[6][1],
		}
	}

	fragData, err := parseIndexData(c, kf8.Frag)
	if err != nil {
		return nil, err
	}
	fragTable := make([]kf8Frag, len(fragData.Table))
	for i, e := range fragData.Table {
		if len(e.TagMap[2]) < 1 || len(e.TagMap[4]) < 1 || len(e.TagMap[6]) < 2 {
			return nil, newError(ErrInvalidMobi, fmt.Sprintf("incomplete FRAG entry %d", i), nil)
		}
		insOff, err := strconv.ParseUint(strings.TrimSpace(e.Name), 10, 32)
		if err != nil {
			return nil, newError(ErrInvalidMobi, fmt.Sprintf("invalid FRAG insert offset %q", e.Name), err)
		}
		fragTable[i] = kf8Frag{
			insertOffset: uint32(insOff),
			selector:     fragData.CNCX[e.TagMap[2][0]],
			index:        e.TagMap[4][0],
			offset:       e.TagMap[6][0],
			length:       e.TagMap[6][1],
		}
	}

	assets := newAssetRegistry()
	inlineSVGs := make(map[string]*html.Node)
	resolvedURIs := make(map[string]string)
	inProgressURIs := make(map[string]bool)
	var warnings []string

	var replaceResources func(input string) (string, error)
	loadKindleResource := func(uri, resType, idStr, mimeHint string) (string, error) {
		if cached, ok := resolvedURIs[uri]; ok {
			return cached, nil
		}
		if inProgressURIs[uri] {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("cyclic kindle resource reference %q", uri), nil)
		}
		inProgressURIs[uri] = true
		defer delete(inProgressURIs, uri)

		id64, err := strconv.ParseUint(idStr, 32, 32)
		if err != nil {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("invalid kindle resource id %q in %q", idStr, uri), err)
		}
		id := uint32(id64)

		var raw []byte
		var key string
		if resType == "flow" {
			if int(id) >= len(fdstTable) {
				return "", newError(ErrInvalidMobi, fmt.Sprintf("FDST flow index %d out of bounds", id), nil)
			}
			span := fdstTable[id]
			if uint64(span[0]) > uint64(span[1]) || uint64(span[1]) > uint64(len(rawText)) {
				return "", newError(ErrInvalidMobi, fmt.Sprintf("FDST flow %d range [%d:%d] out of bounds", id, span[0], span[1]), nil)
			}
			raw = rawText[span[0]:span[1]]
			key = fmt.Sprintf("flow:%d", id)
		} else {
			if id < 1 {
				return "", newError(ErrInvalidMobi, fmt.Sprintf("invalid kindle:embed index %d", id), nil)
			}
			raw, err = c.LoadResourceDecoded(id - 1)
			if err != nil {
				return "", err
			}
			key = fmt.Sprintf("embed:%d", id-1)
		}

		mt := sniffMediaType(raw, mimeHint)
		data := raw
		if isTextualMediaType(mt) {
			decoded := decodeBytes(raw, c.Headers.Mobi.Encoding)
			rewritten, err := replaceResources(decoded)
			if err != nil {
				return "", err
			}
			if mt == "image/svg+xml" {
				if svgNode, hasImage := parseSVGFragment(rewritten); hasImage && svgNode != nil {
					inlineSVGs[uri] = svgNode
					resolvedURIs[uri] = uri
					return uri, nil
				}
			}
			data = []byte(rewritten)
		}

		asset := assets.register(key, data, mt)
		resolvedURIs[uri] = asset.filename
		return asset.filename, nil
	}

	replaceResources = func(input string) (string, error) {
		matches := kindleResourceRe.FindAllStringSubmatchIndex(input, -1)
		if len(matches) == 0 {
			return input, nil
		}
		var b strings.Builder
		b.Grow(len(input))
		prev := 0
		for _, m := range matches {
			b.WriteString(input[prev:m[0]])
			uri := input[m[0]:m[1]]
			resType := input[m[2]:m[3]]
			idStr := input[m[4]:m[5]]
			mimeHint := ""
			if m[6] >= 0 && m[7] >= 0 {
				mimeHint = input[m[6]:m[7]]
			}
			rep, err := loadKindleResource(uri, resType, idStr, mimeHint)
			if err != nil {
				return "", err
			}
			b.WriteString(rep)
			prev = m[1]
		}
		b.WriteString(input[prev:])
		return b.String(), nil
	}

	var docs []*html.Node
	fragByFID := make(map[uint32]*kf8FragInfo)

	fragCursor := 0
	for _, skel := range skelTable {
		fragEnd := fragCursor + int(skel.numFrag)
		if fragEnd > len(fragTable) {
			return nil, newError(ErrInvalidMobi, fmt.Sprintf("SKEL %d fragment range exceeds FRAG table", skel.index), nil)
		}
		frags := fragTable[fragCursor:fragEnd]
		fragCursor = fragEnd

		if len(frags) == 0 {
			continue
		}

		secLen := uint64(skel.length)
		for _, f := range frags {
			secLen += uint64(f.length)
		}
		if uint64(skel.offset)+secLen > uint64(len(rawText)) {
			return nil, newError(ErrInvalidMobi, fmt.Sprintf("SKEL %d text range extends past text stream", skel.index), nil)
		}
		secRaw := rawText[skel.offset : uint64(skel.offset)+secLen]

		skeleton := make([]byte, skel.length)
		copy(skeleton, secRaw[:skel.length])

		outSecIdx := len(docs)
		for _, frag := range frags {
			if frag.insertOffset < skel.offset {
				return nil, newError(ErrInvalidMobi, fmt.Sprintf("FRAG %d insert offset precedes SKEL offset", frag.index), nil)
			}
			insOff := int(frag.insertOffset - skel.offset)
			if insOff > len(skeleton) {
				return nil, newError(ErrInvalidMobi, fmt.Sprintf("FRAG %d insert offset %d exceeds skeleton length %d", frag.index, insOff, len(skeleton)), nil)
			}
			fStart := uint64(skel.length) + uint64(frag.offset)
			fEnd := fStart + uint64(frag.length)
			if fEnd > uint64(len(secRaw)) {
				return nil, newError(ErrInvalidMobi, fmt.Sprintf("FRAG %d range exceeds section text", frag.index), nil)
			}
			fragRaw := secRaw[fStart:fEnd]

			next := make([]byte, 0, len(skeleton)+len(fragRaw))
			next = append(next, skeleton[:insOff]...)
			next = append(next, fragRaw...)
			next = append(next, skeleton[insOff:]...)
			skeleton = next

			fragCopy := make([]byte, len(fragRaw))
			copy(fragCopy, fragRaw)
			fragByFID[frag.index] = &kf8FragInfo{
				sectionIdx: outSecIdx,
				frag:       frag,
				raw:        fragCopy,
			}
		}

		sectionText := decodeBytes(skeleton, c.Headers.Mobi.Encoding)
		replaced, err := replaceResources(sectionText)
		if err != nil {
			return nil, err
		}

		doc, err := parseHTMLOrXHTML(replaced, true)
		if err != nil {
			return nil, err
		}
		ensureHTMLStructure(doc)

		// Inline SVG wrappers that reference external <image> elements.
		if len(inlineSVGs) > 0 {
			for _, img := range collectElements(doc, func(n *html.Node) bool {
				return n.Namespace == "" && n.Data == "img"
			}) {
				if src, ok := getAttr(img, "src"); ok {
					if svgNode, isInline := inlineSVGs[src]; isInline {
						replaceNode(img, cloneNode(svgNode))
					}
				}
			}
		}

		docs = append(docs, doc)
	}

	// Parse NCX TOC if present.
	var toc []*tocItem
	if c.Headers.Mobi.INDX != noOffset {
		ncxItems, ncxErr := parseNCX(c, c.Headers.Mobi.INDX)
		if ncxErr != nil {
			warnings = append(warnings, fmt.Sprintf("failed to parse KF8 NCX: %v", ncxErr))
		} else {
			toc = convertNCXItems(ncxItems)
		}
	}

	// Resolve kindle:pos:fid:<fid>:off:<off> links in all section docs and TOC.
	anchorCounter := 0
	resolveKF8Href := func(href string, currentIdx int) (string, error) {
		m := kindlePosRe.FindStringSubmatch(strings.TrimSpace(href))
		if m == nil {
			return href, nil
		}
		fid64, err1 := strconv.ParseUint(m[1], 32, 32)
		off64, err2 := strconv.ParseUint(m[2], 32, 32)
		if err1 != nil || err2 != nil {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("invalid kindle:pos link %q", href), nil)
		}
		info, ok := fragByFID[uint32(fid64)]
		if !ok || info.sectionIdx < 0 || info.sectionIdx >= len(docs) {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("unresolved internal link: %s", href), nil)
		}
		targetDoc := docs[info.sectionIdx]
		attrName, attrVal, found := computeKF8FragmentTarget(info.raw, info.frag, int(off64), c.Headers.Mobi.Encoding)
		if !found {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("missing internal link anchor: %s", href), nil)
		}
		anchor := findElementByAttr(targetDoc, attrName, attrVal)
		if anchor == nil {
			return "", newError(ErrInvalidMobi, fmt.Sprintf("missing internal link anchor: %s", href), nil)
		}

		anchorID, _ := getAttr(anchor, "id")
		anchorID = strings.TrimSpace(anchorID)
		if anchorID == "" {
			if anchor.Namespace == "" && anchor.Data == "a" {
				if nameVal, ok := getAttr(anchor, "name"); ok {
					trimmed := strings.TrimSpace(nameVal)
					if trimmed != "" && findElementByAttr(targetDoc, "id", trimmed) == nil {
						anchorID = trimmed
					}
				}
			}
			for anchorID == "" {
				anchorCounter++
				candidate := fmt.Sprintf("conversion-anchor-%d", anchorCounter)
				if findElementByAttr(targetDoc, "id", candidate) == nil {
					anchorID = candidate
				}
			}
			setAttr(anchor, "id", anchorID)
		}

		if info.sectionIdx == currentIdx {
			return "#" + anchorID, nil
		}
		return sectionFilename(info.sectionIdx) + "#" + anchorID, nil
	}

	for idx, doc := range docs {
		for _, el := range collectElements(doc, func(n *html.Node) bool {
			_, ok := getAttr(n, "href")
			return ok
		}) {
			href, _ := getAttr(el, "href")
			resolved, err := resolveKF8Href(href, idx)
			if err != nil {
				return nil, err
			}
			setAttr(el, "href", resolved)
		}
	}

	if err := resolveTOCHrefs(toc, func(href string) (string, error) {
		return resolveKF8Href(href, -1)
	}); err != nil {
		return nil, err
	}

	return &convertedBook{
		docs:     docs,
		toc:      toc,
		assets:   assets,
		warnings: warnings,
	}, nil
}

func computeKF8FragmentTarget(fragRaw []byte, frag kf8Frag, off int, encoding uint32) (attrName, attrVal string, ok bool) {
	if off >= 0 && off <= len(fragRaw) {
		sliceText := decodeBytes(fragRaw[off:], encoding)
		if m := fragAttrSelectorRe.FindStringSubmatch(sliceText); m != nil {
			return strings.ToLower(m[1]), m[2], true
		}
	}
	if off == 0 {
		if m := insertionTargetRe.FindStringSubmatch(frag.selector); m != nil {
			return strings.ToLower(m[1]), m[2], true
		}
	}
	return "", "", false
}

func convertNCXItems(items []ncxItem) []*tocItem {
	out := make([]*tocItem, 0, len(items))
	for _, it := range items {
		if len(it.Pos) < 2 {
			continue
		}
		label := normalizeWhitespace(stdhtml.UnescapeString(it.Label))
		node := &tocItem{
			Label:    label,
			Href:     makePosURI(it.Pos[0], it.Pos[1]),
			Subitems: convertNCXItems(it.Children),
		}
		out = append(out, node)
	}
	return out
}

func resolveTOCHrefs(items []*tocItem, resolver func(href string) (string, error)) error {
	for _, item := range items {
		if item.Href != "" {
			resolved, err := resolver(item.Href)
			if err != nil {
				return err
			}
			item.Href = resolved
		}
		if err := resolveTOCHrefs(item.Subitems, resolver); err != nil {
			return err
		}
	}
	return nil
}

func countTOCItems(items []*tocItem) int {
	total := 0
	for _, item := range items {
		total += 1 + countTOCItems(item.Subitems)
	}
	return total
}

func renderNavList(items []*tocItem) string {
	var b strings.Builder
	b.WriteString("<ol>")
	for idx, item := range items {
		label := strings.TrimSpace(item.Label)
		if label == "" {
			label = fmt.Sprintf("Section %d", idx+1)
		}
		b.WriteString("<li>")
		if item.Href != "" {
			b.WriteString(`<a href="`)
			b.WriteString(escapeXML(item.Href))
			b.WriteString(`">`)
			b.WriteString(escapeXML(label))
			b.WriteString("</a>")
		} else {
			b.WriteString("<span>")
			b.WriteString(escapeXML(label))
			b.WriteString("</span>")
		}
		if len(item.Subitems) > 0 {
			b.WriteString(renderNavList(item.Subitems))
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ol>")
	return b.String()
}

func generateFallbackTOC(docs []*html.Node) []*tocItem {
	items := make([]*tocItem, len(docs))
	for idx, doc := range docs {
		var label string
		for _, heading := range collectElements(doc, func(n *html.Node) bool {
			return n.Namespace == "" && (n.Data == "h1" || n.Data == "h2" || n.Data == "h3")
		}) {
			if text := normalizeWhitespace(textContent(heading)); text != "" {
				label = text
				break
			}
		}
		if label == "" {
			label = fmt.Sprintf("Section %d", idx+1)
		}
		items[idx] = &tocItem{
			Label: label,
			Href:  sectionFilename(idx),
		}
	}
	return items
}

func buildEPUBPackage(c *Container, book *convertedBook, meta resolvedMetadata, layout string, modified time.Time) ([]byte, int, error) {
	files := make(map[string][]byte, len(book.docs)+len(book.assets.assets)+5)
	files["mimetype"] = []byte("application/epub+zip")
	files["META-INF/container.xml"] = []byte(`<?xml version="1.0" encoding="utf-8"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="OEBPS/package.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`)

	var manifest strings.Builder
	var spine strings.Builder

	for idx, doc := range book.docs {
		normalizeLegacyDocument(doc, meta.Title, meta.Language)
		filename := sectionFilename(idx)
		serialized := serializeXHTML(doc)
		files["OEBPS/"+filename] = []byte(serialized)

		props := ""
		if findElementNS(doc, "svg", "svg") != nil {
			props = ` properties="svg"`
		}
		fmt.Fprintf(&manifest, `<item id="s%d" href="%s" media-type="application/xhtml+xml"%s/>`, idx, escapeXML(filename), props)
		fmt.Fprintf(&spine, `<itemref idref="s%d"/>`, idx)
	}

	for idx, asset := range book.assets.assets {
		files["OEBPS/"+asset.filename] = asset.data
		fmt.Fprintf(&manifest, `<item id="a%d" href="%s" media-type="%s"/>`, idx, escapeXML(asset.filename), escapeXML(asset.mediaType))
	}

	if len(meta.Cover) > 0 {
		coverMT := sniffMediaType(meta.Cover, "")
		if ext, ok := mimeExtensions[coverMT]; ok && strings.HasPrefix(coverMT, "image/") {
			coverFile := "cover." + ext
			files["OEBPS/"+coverFile] = meta.Cover
			fmt.Fprintf(&manifest, `<item id="cover" href="%s" media-type="%s" properties="cover-image"/>`, escapeXML(coverFile), escapeXML(coverMT))
		}
	}

	toc := book.toc
	if len(toc) == 0 {
		toc = generateFallbackTOC(book.docs)
	}
	navList := renderNavList(toc)
	navHTML := fmt.Sprintf(
		`<?xml version="1.0" encoding="utf-8"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="%s"><head><title>Contents</title></head><body><nav epub:type="toc"><h1>Contents</h1>%s</nav></body></html>`,
		escapeXML(meta.Language),
		navList,
	)
	files["OEBPS/nav.xhtml"] = []byte(navHTML)
	manifest.WriteString(`<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>`)

	sum := sha256.Sum256(c.data)
	bookID := "urn:sha256:" + hex.EncodeToString(sum[:])

	var creators strings.Builder
	for _, author := range meta.Authors {
		fmt.Fprintf(&creators, `<dc:creator>%s</dc:creator>`, escapeXML(author))
	}

	var renditionMeta strings.Builder
	if layout == "pre-paginated" {
		renditionMeta.WriteString(`<meta property="rendition:layout">pre-paginated</meta>`)
	}

	spineAttrs := ""
	if c.Headers.EXTH != nil {
		ppd := strings.ToLower(strings.TrimSpace(c.Headers.EXTH.PageProgressionDirection))
		if ppd == "ltr" || ppd == "rtl" {
			spineAttrs = fmt.Sprintf(` page-progression-direction="%s"`, ppd)
		}
	}

	opf := fmt.Sprintf(
		`<?xml version="1.0" encoding="utf-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="book-id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="book-id">%s</dc:identifier><dc:title>%s</dc:title>%s<dc:language>%s</dc:language><meta property="dcterms:modified">%s</meta>%s</metadata><manifest>%s</manifest><spine%s>%s</spine></package>`,
		escapeXML(bookID),
		escapeXML(meta.Title),
		creators.String(),
		escapeXML(meta.Language),
		modified.UTC().Format("2006-01-02T15:04:05Z"),
		renditionMeta.String(),
		manifest.String(),
		spineAttrs,
		spine.String(),
	)
	files["OEBPS/package.opf"] = []byte(opf)

	archiveBytes, err := epub.WriteArchive(files)
	if err != nil {
		return nil, 0, newError(ErrInvalidMobi, "failed to package EPUB archive", err)
	}

	return archiveBytes, countTOCItems(toc), nil
}
