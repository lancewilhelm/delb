package epub

import (
	"archive/zip"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/beevik/etree"
)

// Publication describes an EPUB for the browser reader. The reader loads each
// section document and its resources from the server, one entry at a time,
// instead of downloading and unpacking the whole book in the browser.
type Publication struct {
	Title     string           `json:"title"`
	Language  string           `json:"language"`
	Direction string           `json:"direction"`
	Layout    string           `json:"layout"`
	Sections  []Section        `json:"sections"`
	TOC       []TOCEntry       `json:"toc"`
	Encrypted bool             `json:"encrypted"`
	SpineStep int              `json:"spineStep"`
	entries   map[string]entry `json:"-"`
	// fontKeys holds the deobfuscation key for each obfuscated font path.
	fontKeys map[string][]byte
}

// Section is one spine item.
type Section struct {
	Path   string `json:"path"`
	IDRef  string `json:"idref"`
	Linear bool   `json:"linear"`
	Size   int64  `json:"size"`
	Layout string `json:"layout,omitempty"`
	Spread string `json:"spread,omitempty"`
	// Reference marks notes, an index, a copyright page, and other sections
	// that the book itself marks as something to look up, not to read through.
	Reference bool `json:"reference,omitempty"`
}

// TOCEntry is one item of the navigation document or NCX.
type TOCEntry struct {
	Label    string     `json:"label"`
	Path     string     `json:"path"`
	Fragment string     `json:"fragment,omitempty"`
	Section  int        `json:"section"`
	Children []TOCEntry `json:"children,omitempty"`
}

type entry struct {
	mediaType string
	size      int64
}

// ResourceLimit bounds the uncompressed size of one served entry.
const ResourceLimit = 64 * 1024 * 1024

const (
	idpfFontAlgorithm  = "http://www.idpf.org/2008/embedding"
	adobeFontAlgorithm = "http://ns.adobe.com/pdf/enc#RC"
)

type publicationKey struct {
	path    string
	size    int64
	modTime time.Time
}

// publicationCache keeps recently parsed packages so that each resource
// request does not parse the OPF again.
var publicationCache = struct {
	sync.Mutex
	order []publicationKey
	items map[publicationKey]*Publication
}{items: map[publicationKey]*Publication{}}

const publicationCacheSize = 16

// OpenPublication parses the EPUB at file. It returns a cached result while
// the file's size and modification time are unchanged.
func OpenPublication(file string) (*Publication, error) {
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	key := publicationKey{path: file, size: info.Size(), modTime: info.ModTime()}
	publicationCache.Lock()
	if pub, ok := publicationCache.items[key]; ok {
		publicationCache.Unlock()
		return pub, nil
	}
	publicationCache.Unlock()

	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		return nil, invalidEpub("Could not read the EPUB archive", err)
	}
	pub, err := parsePublication(zr)
	if err != nil {
		return nil, err
	}

	publicationCache.Lock()
	defer publicationCache.Unlock()
	if _, ok := publicationCache.items[key]; !ok {
		publicationCache.items[key] = pub
		publicationCache.order = append(publicationCache.order, key)
		for len(publicationCache.order) > publicationCacheSize {
			delete(publicationCache.items, publicationCache.order[0])
			publicationCache.order = publicationCache.order[1:]
		}
	}
	return pub, nil
}

// MediaType returns the media type that the manifest declares for an entry,
// or a type guessed from its extension.
func (p *Publication) MediaType(entryPath string) string {
	if e, ok := p.entries[entryPath]; ok && e.mediaType != "" {
		return e.mediaType
	}
	if t := mime.TypeByExtension(path.Ext(entryPath)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// ErrResourceNotFound reports a path that the archive does not contain.
var ErrResourceNotFound = errors.New("epub resource not found")

// ErrResourceTooLarge reports an entry above ResourceLimit.
var ErrResourceTooLarge = errors.New("epub resource too large")

// ReadResource returns the bytes of one archive entry. Obfuscated fonts are
// returned deobfuscated so that the browser can use them.
func (p *Publication) ReadResource(file, entryPath string) ([]byte, error) {
	clean, err := NormalizeArchivePath(entryPath)
	if err != nil || clean != entryPath {
		return nil, ErrResourceNotFound
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		return nil, invalidEpub("Could not read the EPUB archive", err)
	}
	for _, zf := range zr.File {
		name, err := NormalizeArchivePath(zf.Name)
		if err != nil || name != clean || zf.FileInfo().IsDir() {
			continue
		}
		if zf.UncompressedSize64 > ResourceLimit {
			return nil, ErrResourceTooLarge
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		data, err := io.ReadAll(io.LimitReader(rc, ResourceLimit+1))
		if err != nil {
			return nil, err
		}
		if len(data) > ResourceLimit {
			return nil, ErrResourceTooLarge
		}
		if key := p.fontKeys[clean]; key != nil {
			deobfuscateFont(data, key)
		}
		return data, nil
	}
	return nil, ErrResourceNotFound
}

func parsePublication(zr *zip.Reader) (*Publication, error) {
	files := make(map[string]*zip.File, len(zr.File))
	entries := make(map[string]entry, len(zr.File))
	for _, zf := range zr.File {
		name, err := NormalizeArchivePath(zf.Name)
		if err != nil || zf.FileInfo().IsDir() {
			continue
		}
		files[name] = zf
		entries[name] = entry{size: int64(zf.UncompressedSize64)}
	}
	read := func(name string, limit int64) ([]byte, error) {
		zf, ok := files[name]
		if !ok {
			return nil, fs.ErrNotExist
		}
		if int64(zf.UncompressedSize64) > limit {
			return nil, invalidEpub(name+" is too large", nil)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		return io.ReadAll(io.LimitReader(rc, limit))
	}
	const xmlLimit = 16 * 1024 * 1024

	containerBytes, err := read("META-INF/container.xml", xmlLimit)
	if err != nil {
		return nil, invalidEpub("META-INF/container.xml is missing", err)
	}
	opfFiles := map[string][]byte{"META-INF/container.xml": containerBytes}
	containerDoc, err := parseXML(containerBytes, "META-INF/container.xml")
	if err != nil {
		return nil, err
	}
	for _, rf := range findAllByLocalName(containerDoc.Root(), "rootfile") {
		if p, err := resolveHref("root", rf.SelectAttrValue("full-path", "")); err == nil {
			if data, err := read(p, xmlLimit); err == nil {
				opfFiles[p] = data
			}
		}
	}
	opf, err := loadOPFFromFiles(opfFiles)
	if err != nil {
		return nil, err
	}
	pkg := opf.doc.Root()
	metaElem := findChildByLocalName(pkg, "metadata")
	manifestElem := findChildByLocalName(pkg, "manifest")
	spineElem := findChildByLocalName(pkg, "spine")
	if pkg == nil || manifestElem == nil || spineElem == nil {
		return nil, invalidEpub("OPF document must contain a manifest and a spine", nil)
	}

	pub := &Publication{
		Direction: spineElem.SelectAttrValue("page-progression-direction", ""),
		Layout:    "reflowable",
		SpineStep: 6,
		entries:   entries,
	}
	for i, ch := range pkg.ChildElements() {
		if ch == spineElem {
			pub.SpineStep = (i + 1) * 2
		}
	}
	if metaElem != nil {
		pub.Title = firstTextByLocalName(metaElem, "title")
		pub.Language = firstTextByLocalName(metaElem, "language")
		for _, m := range findAllByLocalName(metaElem, "meta") {
			if m.SelectAttrValue("property", "") == "rendition:layout" && strings.TrimSpace(m.Text()) == "pre-paginated" {
				pub.Layout = "pre-paginated"
			}
		}
	}

	items := parseManifestItems(manifestElem, opf.path)
	byID := make(map[string]manifestItem, len(items))
	var navItem, ncxItem *manifestItem
	for i := range items {
		it := items[i]
		byID[it.id] = it
		e := entries[it.path]
		e.mediaType = it.mediaType
		entries[it.path] = e
		for _, prop := range it.properties {
			if prop == "nav" && navItem == nil {
				navItem = &items[i]
			}
		}
		if it.mediaType == "application/x-dtbncx+xml" && ncxItem == nil {
			ncxItem = &items[i]
		}
	}
	if tocID := spineElem.SelectAttrValue("toc", ""); tocID != "" {
		if it, ok := byID[tocID]; ok {
			ncxItem = &it
		}
	}

	sectionByPath := map[string]int{}
	for _, ref := range findAllByLocalName(spineElem, "itemref") {
		idref := ref.SelectAttrValue("idref", "")
		it, ok := byID[idref]
		if !ok {
			continue
		}
		sec := Section{
			Path:   it.path,
			IDRef:  idref,
			Linear: ref.SelectAttrValue("linear", "yes") != "no",
			Size:   entries[it.path].size,
		}
		for _, prop := range strings.Fields(ref.SelectAttrValue("properties", "")) {
			switch prop {
			case "rendition:layout-pre-paginated":
				sec.Layout = "pre-paginated"
			case "rendition:layout-reflowable":
				sec.Layout = "reflowable"
			case "page-spread-left", "rendition:page-spread-left":
				sec.Spread = "left"
			case "page-spread-right", "rendition:page-spread-right":
				sec.Spread = "right"
			case "rendition:page-spread-center":
				sec.Spread = "center"
			}
		}
		if zf := files[it.path]; zf != nil {
			sec.Reference = isReferenceSection(readHead(zf))
		}
		if _, seen := sectionByPath[it.path]; !seen {
			sectionByPath[it.path] = len(pub.Sections)
		}
		pub.Sections = append(pub.Sections, sec)
	}
	if len(pub.Sections) == 0 {
		return nil, invalidEpub("EPUB spine has no readable sections", nil)
	}

	if navItem != nil {
		if data, err := read(navItem.path, xmlLimit); err == nil {
			pub.TOC = parseNavTOC(data, navItem.path, sectionByPath)
		}
	}
	if len(pub.TOC) == 0 && ncxItem != nil {
		if data, err := read(ncxItem.path, xmlLimit); err == nil {
			pub.TOC = parseNCXTOC(data, ncxItem.path, sectionByPath)
		}
	}

	if data, err := read("META-INF/encryption.xml", xmlLimit); err == nil {
		uid := uniqueIdentifier(pkg, metaElem)
		pub.fontKeys, pub.Encrypted = parseEncryption(data, uid)
	}
	return pub, nil
}

// sectionHeadBytes is enough to reach the first structural element of a
// section document without unpacking the whole chapter.
const sectionHeadBytes = 8 * 1024

func readHead(zf *zip.File) []byte {
	rc, err := zf.Open()
	if err != nil {
		return nil
	}
	defer func() { _ = rc.Close() }()
	// A damaged chapter must not stop the book from opening.
	head, _ := io.ReadAll(io.LimitReader(rc, sectionHeadBytes))
	return head
}

var structuralType = regexp.MustCompile(`<(?:body|section|div|nav)\b[^>]*?\sepub:type\s*=\s*["']([^"']*)["']`)

var referenceTypes = map[string]bool{
	"bibliography": true, "colophon": true, "copyright-page": true, "endnotes": true,
	"footnotes": true, "glossary": true, "imprint": true, "index": true,
	"landmarks": true, "loi": true, "lot": true, "other-credits": true,
	"rearnotes": true, "toc": true,
}

// isReferenceSection looks at the first two structural elements, because the
// type is on the body in some books and on a section inside it in others.
func isReferenceSection(head []byte) bool {
	for _, match := range structuralType.FindAllSubmatch(head, 2) {
		for _, kind := range strings.Fields(string(match[1])) {
			if referenceTypes[kind] {
				return true
			}
		}
	}
	return false
}

func uniqueIdentifier(pkg, metaElem *etree.Element) string {
	if metaElem == nil {
		return ""
	}
	want := pkg.SelectAttrValue("unique-identifier", "")
	for _, id := range findAllByLocalName(metaElem, "identifier") {
		if want == "" || id.SelectAttrValue("id", "") == want {
			return strings.TrimSpace(id.Text())
		}
	}
	return ""
}

// parseEncryption returns the keys for obfuscated fonts, and whether any other
// resource is encrypted (which usually means DRM).
func parseEncryption(data []byte, uid string) (map[string][]byte, bool) {
	doc, err := parseXML(data, "META-INF/encryption.xml")
	if err != nil {
		return nil, false
	}
	keys := map[string][]byte{}
	encrypted := false
	for _, ed := range findAllByLocalName(doc.Root(), "EncryptedData") {
		method := findChildByLocalName(ed, "EncryptionMethod")
		var algorithm string
		if method != nil {
			algorithm = method.SelectAttrValue("Algorithm", "")
		}
		for _, ref := range findAllByLocalName(ed, "CipherReference") {
			p, err := resolveHref("root", ref.SelectAttrValue("URI", ""))
			if err != nil {
				continue
			}
			switch algorithm {
			case idpfFontAlgorithm:
				compact := strings.Map(func(r rune) rune {
					if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
						return -1
					}
					return r
				}, uid)
				sum := sha1.Sum([]byte(compact))
				keys[p] = sum[:]
			case adobeFontAlgorithm:
				raw := strings.TrimPrefix(strings.ToLower(uid), "urn:uuid:")
				raw = strings.ReplaceAll(raw, "-", "")
				if key, err := hex.DecodeString(raw); err == nil && len(key) == 16 {
					keys[p] = key
				}
			default:
				encrypted = true
			}
		}
	}
	return keys, encrypted
}

// deobfuscateFont reverses IDPF (1040 bytes, SHA-1 key) and Adobe (1024 bytes,
// UUID key) font obfuscation in place.
func deobfuscateFont(data, key []byte) {
	limit := 1040
	if len(key) == 16 {
		limit = 1024
	}
	for i := 0; i < limit && i < len(data); i++ {
		data[i] ^= key[i%len(key)]
	}
}

func tocTarget(baseFile, href string, sections map[string]int) (string, string, int) {
	if strings.TrimSpace(href) == "" {
		return "", "", -1
	}
	fragment := ""
	if idx := strings.IndexByte(href, '#'); idx >= 0 {
		fragment = href[idx+1:]
	}
	p, err := resolveHref(baseFile, href)
	if err != nil {
		return "", "", -1
	}
	if i, ok := sections[p]; ok {
		return p, fragment, i
	}
	return p, fragment, -1
}

func cleanLabel(s string) string {
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(s, " "))
}

func elementText(el *etree.Element) string {
	var b strings.Builder
	var visit func(e *etree.Element)
	visit = func(e *etree.Element) {
		for _, tok := range e.Child {
			switch t := tok.(type) {
			case *etree.CharData:
				b.WriteString(t.Data)
			case *etree.Element:
				visit(t)
			}
		}
	}
	visit(el)
	return cleanLabel(b.String())
}

func parseNavTOC(data []byte, navPath string, sections map[string]int) []TOCEntry {
	doc, err := parseXML(data, navPath)
	if err != nil {
		return nil
	}
	navs := findAllByLocalName(doc.Root(), "nav")
	var toc *etree.Element
	for _, nav := range navs {
		for _, attr := range nav.Attr {
			if attr.Key == "type" && strings.Contains(" "+attr.Value+" ", " toc ") {
				toc = nav
			}
		}
		if toc != nil {
			break
		}
	}
	if toc == nil && len(navs) > 0 {
		toc = navs[0]
	}
	if toc == nil {
		return nil
	}
	list := findChildByLocalName(toc, "ol")
	if list == nil {
		return nil
	}
	var walk func(ol *etree.Element) []TOCEntry
	walk = func(ol *etree.Element) []TOCEntry {
		var out []TOCEntry
		for _, li := range ol.ChildElements() {
			if li.Tag != "li" {
				continue
			}
			var e TOCEntry
			e.Section = -1
			for _, ch := range li.ChildElements() {
				switch ch.Tag {
				case "a":
					e.Label = elementText(ch)
					e.Path, e.Fragment, e.Section = tocTarget(navPath, ch.SelectAttrValue("href", ""), sections)
				case "span":
					e.Label = elementText(ch)
				case "ol":
					e.Children = walk(ch)
				}
			}
			if e.Label == "" && e.Path == "" && len(e.Children) == 0 {
				continue
			}
			out = append(out, e)
		}
		return out
	}
	return walk(list)
}

func parseNCXTOC(data []byte, ncxPath string, sections map[string]int) []TOCEntry {
	doc, err := parseXML(data, ncxPath)
	if err != nil {
		return nil
	}
	navMap := findChildByLocalName(doc.Root(), "navMap")
	if navMap == nil {
		return nil
	}
	var walk func(parent *etree.Element) []TOCEntry
	walk = func(parent *etree.Element) []TOCEntry {
		var out []TOCEntry
		for _, np := range parent.ChildElements() {
			if np.Tag != "navPoint" {
				continue
			}
			e := TOCEntry{Section: -1}
			if label := findChildByLocalName(np, "navLabel"); label != nil {
				e.Label = elementText(label)
			}
			if content := findChildByLocalName(np, "content"); content != nil {
				e.Path, e.Fragment, e.Section = tocTarget(ncxPath, content.SelectAttrValue("src", ""), sections)
			}
			e.Children = walk(np)
			out = append(out, e)
		}
		return out
	}
	return walk(navMap)
}

// PublicationVersion identifies one version of a book file, so that resource
// URLs can be cached until the file changes.
func PublicationVersion(file string) (string, error) {
	info, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	sum := sha1.Sum(fmt.Appendf(nil, "%s\x00%d\x00%d", file, info.Size(), info.ModTime().UnixNano()))
	return hex.EncodeToString(sum[:8]), nil
}
