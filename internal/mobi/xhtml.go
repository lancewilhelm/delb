package mobi

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

const (
	nsXHTML = "http://www.w3.org/1999/xhtml"
	nsSVG   = "http://www.w3.org/2000/svg"
	nsMath  = "http://www.w3.org/1998/Math/MathML"
	nsXLink = "http://www.w3.org/1999/xlink"
	nsXML   = "http://www.w3.org/XML/1998/namespace"
	nsEPUB  = "http://www.idpf.org/2007/ops"
)

var (
	digitsOnlyRe = regexp.MustCompile(`^\d+$`)
	whitespaceRe = regexp.MustCompile(`\s+`)
)

var htmlVoidElements = map[string]bool{
	"area":   true,
	"base":   true,
	"br":     true,
	"col":    true,
	"embed":  true,
	"hr":     true,
	"img":    true,
	"input":  true,
	"link":   true,
	"meta":   true,
	"param":  true,
	"source": true,
	"track":  true,
	"wbr":    true,
}

var valueAllowedElements = map[string]bool{
	"li":       true,
	"option":   true,
	"input":    true,
	"button":   true,
	"meter":    true,
	"progress": true,
	"data":     true,
}

var kindleAttributes = map[string]bool{
	"filepos":       true,
	"recindex":      true,
	"aid":           true,
	"mediarecindex": true,
}

var fontSizes = []string{
	"xx-small",
	"x-small",
	"small",
	"medium",
	"large",
	"x-large",
	"xx-large",
}

func parseHTMLOrXHTML(input string, preferXML bool) (*html.Node, error) {
	if preferXML {
		if doc, ok := parseStrictXML(input, "html"); ok {
			return doc, nil
		}
	}
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return nil, newError(ErrInvalidMobi, "failed to parse HTML section", err)
	}
	return doc, nil
}

func parseSVGFragment(input string) (*html.Node, bool) {
	if doc, ok := parseStrictXML(input, "svg"); ok {
		svgEl := findElementNS(doc, "svg", "svg")
		if svgEl != nil {
			hasImage := findElementNS(svgEl, "svg", "image") != nil
			return svgEl, hasImage
		}
	}
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return nil, false
	}
	svgEl := findElementNS(doc, "svg", "svg")
	if svgEl == nil {
		return nil, false
	}
	hasImage := findElementNS(svgEl, "svg", "image") != nil
	return svgEl, hasImage
}

func parseStrictXML(input string, expectedRoot string) (*html.Node, bool) {
	dec := xml.NewDecoder(strings.NewReader(input))
	dec.Strict = true

	root := &html.Node{Type: html.DocumentNode}
	stack := []*html.Node{root}
	var docElem *html.Node

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		parent := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			ns := mapXMLNamespace(t.Name.Space)
			local := t.Name.Local
			if ns == "" {
				local = strings.ToLower(local)
			}
			node := &html.Node{
				Type:      html.ElementNode,
				Namespace: ns,
				Data:      local,
			}
			for _, a := range t.Attr {
				if a.Name.Space == "" && a.Name.Local == "xmlns" {
					continue
				}
				if a.Name.Space == "xmlns" {
					continue
				}
				attrNS := mapXMLAttrNamespace(a.Name.Space)
				if a.Name.Space != "" && attrNS == "" {
					continue
				}
				key := a.Name.Local
				if ns == "" && attrNS == "" {
					key = strings.ToLower(key)
				}
				node.Attr = append(node.Attr, html.Attribute{
					Namespace: attrNS,
					Key:       key,
					Val:       a.Value,
				})
			}
			parent.AppendChild(node)
			if parent == root {
				if docElem != nil {
					return nil, false
				}
				docElem = node
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) <= 1 {
				return nil, false
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			text := string(t)
			if parent == root && strings.TrimSpace(text) == "" {
				continue
			}
			parent.AppendChild(&html.Node{
				Type: html.TextNode,
				Data: text,
			})
		case xml.Comment:
			// Strip comments during XML parsing; not needed in output.
		case xml.ProcInst, xml.Directive:
			// Skip XML declarations, processing instructions, and doctypes.
		}
	}

	if len(stack) != 1 || docElem == nil {
		return nil, false
	}
	if expectedRoot != "" && !strings.EqualFold(docElem.Data, expectedRoot) {
		return nil, false
	}
	return root, true
}

func mapXMLNamespace(space string) string {
	switch space {
	case "", nsXHTML:
		return ""
	case nsSVG:
		return "svg"
	case nsMath:
		return "math"
	default:
		return ""
	}
}

func mapXMLAttrNamespace(space string) string {
	switch space {
	case "":
		return ""
	case nsXLink:
		return "xlink"
	case nsXML:
		return "xml"
	case nsEPUB:
		return "epub"
	default:
		return ""
	}
}

func ensureHTMLStructure(doc *html.Node) (htmlEl, headEl, bodyEl *html.Node) {
	for c := doc.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.DoctypeNode {
			doc.RemoveChild(c)
		}
		c = next
	}

	htmlEl = findDirectChildElement(doc, "", "html")
	if htmlEl == nil {
		htmlEl = &html.Node{Type: html.ElementNode, Data: "html"}
		for c := doc.FirstChild; c != nil; {
			next := c.NextSibling
			doc.RemoveChild(c)
			htmlEl.AppendChild(c)
			c = next
		}
		doc.AppendChild(htmlEl)
	}

	headEl = findDirectChildElement(htmlEl, "", "head")
	bodyEl = findDirectChildElement(htmlEl, "", "body")
	if headEl == nil {
		headEl = &html.Node{Type: html.ElementNode, Data: "head"}
		if htmlEl.FirstChild != nil {
			htmlEl.InsertBefore(headEl, htmlEl.FirstChild)
		} else {
			htmlEl.AppendChild(headEl)
		}
	}
	if bodyEl == nil {
		bodyEl = &html.Node{Type: html.ElementNode, Data: "body"}
		for c := htmlEl.FirstChild; c != nil; {
			next := c.NextSibling
			if c != headEl {
				htmlEl.RemoveChild(c)
				bodyEl.AppendChild(c)
			}
			c = next
		}
		htmlEl.AppendChild(bodyEl)
	}

	return htmlEl, headEl, bodyEl
}

func normalizeLegacyDocument(doc *html.Node, title, lang string) {
	htmlEl, headEl, _ := ensureHTMLStructure(doc)

	if lang != "" {
		setAttr(htmlEl, "lang", lang)
	}

	// Ensure <head><title>...</title></head> has non-empty text.
	titleEl := findElementNS(headEl, "", "title")
	if titleEl == nil {
		titleEl = &html.Node{Type: html.ElementNode, Data: "title"}
		headEl.AppendChild(titleEl)
	}
	if strings.TrimSpace(textContent(titleEl)) == "" {
		removeAllChildren(titleEl)
		fallbackTitle := title
		if strings.TrimSpace(fallbackTitle) == "" {
			fallbackTitle = "Untitled"
		}
		titleEl.AppendChild(&html.Node{Type: html.TextNode, Data: fallbackTitle})
	}

	// Remove <guide>, <script>, and superseded <link rel="coverpage|icon">.
	for _, el := range collectElements(doc, func(n *html.Node) bool {
		if n.Namespace != "" {
			return false
		}
		if n.Data == "guide" || n.Data == "script" {
			return true
		}
		if n.Data == "link" {
			if rel, ok := getAttr(n, "rel"); ok {
				for _, tok := range strings.Fields(strings.ToLower(rel)) {
					if tok == "coverpage" || tok == "icon" {
						return true
					}
				}
			}
		}
		return false
	}) {
		removeNode(el)
	}

	// Strip Kindle-only attributes from all elements.
	for _, el := range collectElements(doc, func(*html.Node) bool { return true }) {
		for attrName := range kindleAttributes {
			removeAttr(el, attrName)
		}
	}

	// Normalize <meta charset="..."> and <meta http-equiv="Content-Type">.
	for _, meta := range elementsByTag(doc, "meta") {
		if _, ok := getAttr(meta, "charset"); ok {
			setAttr(meta, "charset", "utf-8")
		}
		if he, ok := getAttr(meta, "http-equiv"); ok && strings.EqualFold(strings.TrimSpace(he), "content-type") {
			setAttr(meta, "content", "text/html; charset=utf-8")
		}
	}

	// Replace <tt> with <span style="font-family: monospace">.
	for _, tt := range elementsByTag(doc, "tt") {
		span := &html.Node{
			Type: html.ElementNode,
			Data: "span",
			Attr: append([]html.Attribute(nil), tt.Attr...),
		}
		setStyleProperty(span, "font-family", "monospace")
		moveChildren(tt, span)
		replaceNode(tt, span)
	}

	// Replace <font color face size> with <span style="...">.
	for _, font := range elementsByTag(doc, "font") {
		span := &html.Node{
			Type: html.ElementNode,
			Data: "span",
			Attr: append([]html.Attribute(nil), font.Attr...),
		}
		if color, ok := getAttr(font, "color"); ok {
			setStyleProperty(span, "color", color)
		}
		if face, ok := getAttr(font, "face"); ok {
			setStyleProperty(span, "font-family", face)
		}
		if sizeVal, ok := getAttr(font, "size"); ok {
			trimmed := strings.TrimSpace(sizeVal)
			if parsed, err := strconv.ParseFloat(trimmed, 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
				size := int(parsed)
				if strings.HasPrefix(trimmed, "+") || strings.HasPrefix(trimmed, "-") {
					size += 3
				}
				idx := size - 1
				if idx < 0 {
					idx = 0
				}
				if idx >= len(fontSizes) {
					idx = len(fontSizes) - 1
				}
				setStyleProperty(span, "font-size", fontSizes[idx])
			}
		}
		removeAttr(span, "color")
		removeAttr(span, "face")
		removeAttr(span, "size")
		moveChildren(font, span)
		replaceNode(font, span)
	}

	// Collect existing IDs first so deduplication preserves the first occurrence.
	seenIDs := make(map[string]bool)
	for _, el := range collectElements(doc, func(*html.Node) bool { return true }) {
		if id, ok := getAttr(el, "id"); ok {
			trimmed := strings.TrimSpace(id)
			if trimmed == "" || seenIDs[trimmed] {
				removeAttr(el, "id")
			} else {
				seenIDs[trimmed] = true
			}
		}
	}

	// Normalize legacy attributes across HTML elements.
	for _, el := range collectElements(doc, func(n *html.Node) bool {
		return n.Namespace == ""
	}) {
		if val, ok := getAttr(el, "align"); ok {
			if mapped := normalizeTextAlign(val); mapped != "" {
				setStyleProperty(el, "text-align", mapped)
			}
			removeAttr(el, "align")
		}
		if val, ok := getAttr(el, "valign"); ok {
			if trimmed := strings.TrimSpace(val); trimmed != "" {
				setStyleProperty(el, "vertical-align", trimmed)
			}
			removeAttr(el, "valign")
		}
		if val, ok := getAttr(el, "bgcolor"); ok {
			if trimmed := strings.TrimSpace(val); trimmed != "" {
				setStyleProperty(el, "background-color", trimmed)
			}
			removeAttr(el, "bgcolor")
		}
		for _, dim := range []string{"height", "width"} {
			if val, ok := getAttr(el, dim); ok {
				prop := dim
				if el.Data == "p" {
					if dim == "height" {
						prop = "margin-top"
					} else {
						prop = "text-indent"
					}
				}
				trimmed := strings.TrimSpace(val)
				if trimmed != "" {
					if digitsOnlyRe.MatchString(trimmed) {
						trimmed += "px"
					}
					setStyleProperty(el, prop, trimmed)
				}
				removeAttr(el, dim)
			}
		}
		if val, ok := getAttr(el, "border"); ok {
			n := 0.0
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
				n = parsed
			}
			setStyleProperty(el, "border", fmt.Sprintf("%gpx solid", n))
			removeAttr(el, "border")
		}
		if _, ok := getAttr(el, "value"); ok {
			if !valueAllowedElements[el.Data] {
				removeAttr(el, "value")
			} else if el.Data == "li" && (el.Parent == nil || el.Parent.Namespace != "" || el.Parent.Data != "ol") {
				removeAttr(el, "value")
			}
		}
		if el.Data == "img" {
			if _, ok := getAttr(el, "alt"); !ok {
				setAttr(el, "alt", "")
			}
		}
		if el.Data == "a" {
			if nameVal, ok := getAttr(el, "name"); ok {
				trimmed := strings.TrimSpace(nameVal)
				if existingID, hasID := getAttr(el, "id"); !hasID || existingID == "" {
					if trimmed != "" && !seenIDs[trimmed] {
						setAttr(el, "id", trimmed)
						seenIDs[trimmed] = true
					}
				}
				removeAttr(el, "name")
			}
		}
	}
}

func normalizeTextAlign(val string) string {
	v := strings.ToLower(strings.TrimSpace(val))
	switch v {
	case "left", "right", "center", "justify", "start", "end":
		return v
	case "middle":
		return "center"
	default:
		return ""
	}
}

type cssDecl struct {
	prop string
	val  string
}

func parseStyleAttribute(raw string) []cssDecl {
	var decls []cssDecl
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		colon := strings.IndexByte(part, ':')
		if colon <= 0 {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(part[:colon]))
		val := strings.TrimSpace(part[colon+1:])
		if prop == "" || val == "" {
			continue
		}
		decls = append(decls, cssDecl{prop: prop, val: val})
	}
	return decls
}

func setStyleProperty(n *html.Node, prop, val string) {
	prop = strings.ToLower(strings.TrimSpace(prop))
	val = strings.TrimSpace(val)
	if prop == "" || val == "" {
		return
	}
	existing, _ := getAttr(n, "style")
	decls := parseStyleAttribute(existing)
	updated := false
	for i := range decls {
		if decls[i].prop == prop {
			decls[i].val = val
			updated = true
		}
	}
	if !updated {
		decls = append(decls, cssDecl{prop: prop, val: val})
	}
	parts := make([]string, len(decls))
	for i, d := range decls {
		parts[i] = d.prop + ": " + d.val
	}
	setAttr(n, "style", strings.Join(parts, "; "))
}

func serializeXHTML(doc *html.Node) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)

	needsEPUBNS := subtreeUsesAttrNS(doc, "epub")
	needsRootXLink := false
	if htmlEl := findDirectChildElement(doc, "", "html"); htmlEl != nil {
		needsRootXLink = subtreeUsesAttrNSOutsideSVG(htmlEl, "xlink")
	}

	var render func(n *html.Node, parentNS string, hasXLinkNS bool)
	render = func(n *html.Node, parentNS string, hasXLinkNS bool) {
		switch n.Type {
		case html.DocumentNode:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				render(c, parentNS, hasXLinkNS)
			}
		case html.DoctypeNode:
			// Omitted in EPUB 3 XHTML output.
		case html.CommentNode:
			// Omitted to avoid XML "--" validation issues.
		case html.TextNode:
			writeXMLText(&b, n.Data)
		case html.ElementNode:
			tag := n.Data
			if !isValidXMLName(tag) {
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					render(c, parentNS, hasXLinkNS)
				}
				return
			}
			b.WriteByte('<')
			b.WriteString(tag)

			emittedAttrs := make(map[string]bool, len(n.Attr)+3)
			writeAttr := func(name, val string) {
				if emittedAttrs[name] || !isValidXMLName(name) {
					return
				}
				emittedAttrs[name] = true
				b.WriteByte(' ')
				b.WriteString(name)
				b.WriteString(`="`)
				writeXMLAttrValue(&b, val)
				b.WriteByte('"')
			}

			localHasXLink := hasXLinkNS
			if n.Namespace == "" && tag == "html" && n.Parent != nil && n.Parent.Type == html.DocumentNode {
				writeAttr("xmlns", nsXHTML)
				if needsEPUBNS {
					writeAttr("xmlns:epub", nsEPUB)
				}
				if needsRootXLink {
					writeAttr("xmlns:xlink", nsXLink)
					localHasXLink = true
				}
			} else if n.Namespace == "svg" && parentNS != "svg" {
				writeAttr("xmlns", nsSVG)
				if !localHasXLink && subtreeUsesAttrNS(n, "xlink") {
					writeAttr("xmlns:xlink", nsXLink)
					localHasXLink = true
				}
			} else if n.Namespace == "math" && parentNS != "math" {
				writeAttr("xmlns", nsMath)
			}

			for _, a := range n.Attr {
				qname := qualifiedAttrName(a)
				if qname == "" {
					continue
				}
				if qname == "xmlns" || qname == "xmlns:xlink" || qname == "xmlns:epub" {
					continue
				}
				if a.Namespace == "xlink" && !localHasXLink {
					writeAttr("xmlns:xlink", nsXLink)
					localHasXLink = true
				}
				writeAttr(qname, a.Val)
			}

			if n.Namespace == "" && htmlVoidElements[tag] {
				b.WriteString("/>")
				return
			}
			if n.FirstChild == nil && n.Namespace != "" {
				b.WriteString("/>")
				return
			}

			b.WriteByte('>')
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				render(c, n.Namespace, localHasXLink)
			}
			b.WriteString("</")
			b.WriteString(tag)
			b.WriteByte('>')
		}
	}

	render(doc, "", false)
	return b.String()
}

func qualifiedAttrName(a html.Attribute) string {
	switch a.Namespace {
	case "":
		return a.Key
	case "xlink":
		return "xlink:" + a.Key
	case "xml":
		return "xml:" + a.Key
	case "epub":
		return "epub:" + a.Key
	case "xmlns":
		if a.Key == "xmlns" {
			return "xmlns"
		}
		return "xmlns:" + a.Key
	default:
		return ""
	}
}

func isValidXMLName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !(r == '_' || r == ':' || unicode.IsLetter(r)) {
				return false
			}
		} else {
			if !(r == '_' || r == ':' || r == '-' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
				return false
			}
		}
	}
	return true
}

func isValidXMLRune(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		(r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

func writeXMLText(b *strings.Builder, s string) {
	for _, r := range s {
		if !isValidXMLRune(r) {
			continue
		}
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteRune(r)
		}
	}
}

func writeXMLAttrValue(b *strings.Builder, s string) {
	for _, r := range s {
		if !isValidXMLRune(r) {
			continue
		}
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}
}

func escapeXML(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	writeXMLAttrValue(&b, s)
	return b.String()
}

func subtreeUsesAttrNS(root *html.Node, ns string) bool {
	found := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found {
			return
		}
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Namespace == ns {
					found = true
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func subtreeUsesAttrNSOutsideSVG(root *html.Node, ns string) bool {
	found := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found || (n.Type == html.ElementNode && n.Namespace == "svg") {
			return
		}
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Namespace == ns {
					found = true
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func elementsByTag(root *html.Node, tag string) []*html.Node {
	return collectElements(root, func(n *html.Node) bool { return n.Namespace == "" && n.Data == tag })
}

func elementsWithAttr(root *html.Node, key string) []*html.Node {
	return collectElements(root, func(n *html.Node) bool {
		_, ok := getAttr(n, key)
		return ok
	})
}

func collectElements(root *html.Node, pred func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && pred(n) {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func findDirectChildElement(parent *html.Node, ns, tag string) *html.Node {
	for c := parent.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Namespace == ns && c.Data == tag {
			return c
		}
	}
	return nil
}

func findElementNS(root *html.Node, ns, tag string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Namespace == ns && n.Data == tag {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func findElementByAttr(root *html.Node, attrKey, wantVal string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode {
			if v, ok := getAttr(n, attrKey); ok && v == wantVal {
				found = n
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func getAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Namespace == "" && strings.EqualFold(a.Key, key) {
			return a.Val, true
		}
	}
	return "", false
}

func setAttr(n *html.Node, key, val string) {
	for i := range n.Attr {
		if n.Attr[i].Namespace == "" && strings.EqualFold(n.Attr[i].Key, key) {
			n.Attr[i].Key = key
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: val})
}

func removeAttr(n *html.Node, key string) {
	out := n.Attr[:0]
	for _, a := range n.Attr {
		if a.Namespace == "" && strings.EqualFold(a.Key, key) {
			continue
		}
		out = append(out, a)
	}
	n.Attr = out
}

func removeNode(n *html.Node) {
	if n != nil && n.Parent != nil {
		n.Parent.RemoveChild(n)
	}
}

func removeAllChildren(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		c = next
	}
}

func moveChildren(src, dst *html.Node) {
	for c := src.FirstChild; c != nil; {
		next := c.NextSibling
		src.RemoveChild(c)
		dst.AppendChild(c)
		c = next
	}
}

func replaceNode(oldNode, newNode *html.Node) {
	if oldNode == nil || oldNode.Parent == nil {
		return
	}
	parent := oldNode.Parent
	parent.InsertBefore(newNode, oldNode)
	parent.RemoveChild(oldNode)
}

func cloneNode(n *html.Node) *html.Node {
	cp := &html.Node{
		Type:      n.Type,
		DataAtom:  n.DataAtom,
		Data:      n.Data,
		Namespace: n.Namespace,
		Attr:      append([]html.Attribute(nil), n.Attr...),
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		cp.AppendChild(cloneNode(c))
	}
	return cp
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func normalizeWhitespace(s string) string {
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(s, " "))
}
