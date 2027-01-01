package pdf

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/beevik/etree"
	"github.com/lancewilhelm/delb/internal/epub"
)

const (
	nsRDF       = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	nsDC        = "http://purl.org/dc/elements/1.1/"
	nsPDF       = "http://ns.adobe.com/pdf/1.3/"
	nsCalibre   = "http://calibre-ebook.com/xmp-namespace"
	nsCalibreSI = "http://calibre-ebook.com/xmp-namespace-series-index"
	nsXMPMeta   = "adobe:ns:meta/"
)

type xmpPacket struct {
	doc *etree.Document
	rdf *etree.Element
}

func readXMP(data []byte) (xmpPacket, error) {
	doc := etree.NewDocument()
	if len(data) == 0 {
		root := doc.CreateElement("x:xmpmeta")
		root.CreateAttr("xmlns:x", nsXMPMeta)
		rdf := root.CreateElement("rdf:RDF")
		rdf.CreateAttr("xmlns:rdf", nsRDF)
		return xmpPacket{doc, rdf}, nil
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if bytes.HasPrefix(data, []byte("\xfe\xff")) || bytes.HasPrefix(data, []byte("\xff\xfe")) {
		if data[0] == 0xff {
			data = bytes.Clone(data)
			for i := 0; i+1 < len(data); i += 2 {
				data[i], data[i+1] = data[i+1], data[i]
			}
		}
		data = []byte(decodeText(string(data)))
		// The XML decoder now receives UTF-8, regardless of the original declaration.
		if bytes.HasPrefix(data, []byte("<?xml ")) {
			if end := bytes.Index(data, []byte("?>")); end >= 0 {
				data = data[end+2:]
			}
		}
	}
	if err := doc.ReadFromBytes(data); err != nil {
		return xmpPacket{}, fmt.Errorf("invalid XMP packet: %w", err)
	}
	root := doc.Root()
	if root == nil {
		return xmpPacket{}, errSyntax
	}
	if root.Tag == "RDF" && root.NamespaceURI() == nsRDF {
		wrapper := etree.NewElement("x:xmpmeta")
		wrapper.CreateAttr("xmlns:x", nsXMPMeta)
		doc.SetRoot(wrapper)
		wrapper.AddChild(root)
		return xmpPacket{doc, root}, nil
	}
	if rdf := child(root, nsRDF, "RDF"); rdf != nil {
		return xmpPacket{doc, rdf}, nil
	}
	return xmpPacket{}, errSyntax
}

func child(parent *etree.Element, ns, name string) *etree.Element {
	for _, el := range parent.ChildElements() {
		if el.Tag == name && el.NamespaceURI() == ns {
			return el
		}
	}
	return nil
}

func (x xmpPacket) descriptions() []*etree.Element {
	var out []*etree.Element
	for _, el := range x.rdf.ChildElements() {
		if el.Tag == "Description" && el.NamespaceURI() == nsRDF {
			out = append(out, el)
		}
	}
	return out
}

func (x xmpPacket) property(ns, tag string) ([]string, bool) {
	for _, d := range x.descriptions() {
		for _, a := range d.Attr {
			if a.Key == tag && a.NamespaceURI() == ns {
				return []string{strings.TrimSpace(a.Value)}, true
			}
		}
		if el := child(d, ns, tag); el != nil {
			return propertyValues(el), true
		}
	}
	return nil, false
}

func propertyValues(el *etree.Element) []string {
	for _, kind := range []string{"Alt", "Seq", "Bag"} {
		container := child(el, nsRDF, kind)
		if container == nil {
			continue
		}
		var out []string
		for _, item := range container.ChildElements() {
			if item.Tag != "li" || item.NamespaceURI() != nsRDF {
				continue
			}
			if val := strings.TrimSpace(item.Text()); val != "" {
				if kind == "Alt" && item.SelectAttrValue("xml:lang", "") == "x-default" {
					return []string{val}
				}
				out = append(out, val)
			}
		}
		return out
	}
	return []string{strings.TrimSpace(el.Text())}
}

func (x xmpPacket) text(ns, tag string) string {
	values, _ := x.property(ns, tag)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (x xmpPacket) series() (string, *float64) {
	for _, d := range x.descriptions() {
		el := child(d, nsCalibre, "series")
		if el == nil {
			continue
		}
		resource := el
		if nested := child(el, nsRDF, "Description"); nested != nil {
			resource = nested
		}
		if name := child(resource, nsRDF, "value"); name != nil {
			var index *float64
			if pos := child(resource, nsCalibreSI, "series_index"); pos != nil {
				index = epub.ParseSeriesIndex(pos.Text())
			}
			return strings.TrimSpace(name.Text()), index
		}
	}
	return x.text(nsCalibre, "series"), epub.ParseSeriesIndex(x.text(nsCalibre, "series_index"))
}

func isbnValue(identifier string) string {
	lower := strings.ToLower(identifier)
	for _, prefix := range []string{"urn:isbn:", "isbn:"} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(identifier[len(prefix):])
		}
	}
	stripped := strings.NewReplacer("-", "", " ", "").Replace(identifier)
	if len(stripped) == 10 || len(stripped) == 13 {
		for i, b := range stripped {
			if (b < '0' || b > '9') && !(len(stripped) == 10 && i == 9 && (b == 'x' || b == 'X')) {
				return ""
			}
		}
		return identifier
	}
	return ""
}

type localizedText struct{ lang, text string }

// localizedAlternatives returns the entries of a language alternative other than
// x-default. An entry without a language is an unmarked default, so it is skipped.
func localizedAlternatives(el *etree.Element) []localizedText {
	alt := child(el, nsRDF, "Alt")
	if alt == nil {
		return nil
	}
	var out []localizedText
	for _, item := range alt.ChildElements() {
		if item.Tag != "li" || item.NamespaceURI() != nsRDF {
			continue
		}
		lang := strings.TrimSpace(item.SelectAttrValue("xml:lang", ""))
		if lang == "" || strings.EqualFold(lang, "x-default") || strings.TrimSpace(item.Text()) == "" {
			continue
		}
		out = append(out, localizedText{lang, item.Text()})
	}
	return out
}

func (x xmpPacket) update(c epub.CatalogMetadata, title string) ([]byte, error) {
	type property struct{ ns, tag string }
	managed := map[property]bool{
		{nsDC, "title"}: true, {nsDC, "creator"}: true, {nsDC, "description"}: true,
		{nsDC, "publisher"}: true, {nsDC, "date"}: true, {nsDC, "language"}: true,
		{nsDC, "subject"}: true, {nsDC, "identifier"}: true, {nsPDF, "Keywords"}: true,
		{nsCalibre, "series"}: true, {nsCalibre, "series_index"}: true,
	}
	localized := make(map[string][]localizedText)
	var identifiers []string
	keepIdentifier := func(s string) {
		if s != "" && isbnValue(s) == "" {
			identifiers = append(identifiers, s)
		}
	}
	for _, d := range x.descriptions() {
		for i := len(d.Attr) - 1; i >= 0; i-- {
			a := d.Attr[i]
			ns := a.NamespaceURI()
			if managed[property{ns, a.Key}] {
				if ns == nsDC && a.Key == "identifier" {
					keepIdentifier(strings.TrimSpace(a.Value))
				}
				d.RemoveAttr(a.FullKey())
			}
		}
		for _, el := range d.ChildElements() {
			ns := el.NamespaceURI()
			if managed[property{ns, el.Tag}] {
				if ns == nsDC && el.Tag == "identifier" {
					for _, id := range propertyValues(el) {
						keepIdentifier(id)
					}
				}
				if ns == nsDC && (el.Tag == "title" || el.Tag == "description") {
					localized[el.Tag] = append(localized[el.Tag], localizedAlternatives(el)...)
				}
				d.RemoveChild(el)
			}
		}
	}

	// Define these prefixes locally so existing producer-specific bindings survive.
	d := x.rdf.CreateElement("rdf:Description")
	d.CreateAttr("xmlns:rdf", nsRDF)
	d.CreateAttr("xmlns:dc", nsDC)
	d.CreateAttr("xmlns:pdf", nsPDF)
	d.CreateAttr("rdf:about", "")
	writeArray := func(tag, kind string, values []string) {
		var array *etree.Element
		for _, val := range values {
			if val = strings.TrimSpace(val); val == "" {
				continue
			}
			if array == nil {
				array = d.CreateElement(tag).CreateElement("rdf:" + kind)
			}
			array.CreateElement("rdf:li").SetText(val)
		}
	}
	// The catalog value becomes x-default, and translations stay as they are.
	// Clearing the value in the catalog clears the whole property: a translation
	// that stayed behind would be read back as the value.
	writeLocalized := func(tag, value string) {
		if value = strings.TrimSpace(value); value == "" {
			return
		}
		alt := d.CreateElement("dc:" + tag).CreateElement("rdf:Alt")
		seen := make(map[string]bool)
		for _, entry := range append([]localizedText{{"x-default", value}}, localized[tag]...) {
			if key := strings.ToLower(entry.lang); !seen[key] {
				seen[key] = true
				li := alt.CreateElement("rdf:li")
				li.CreateAttr("xml:lang", entry.lang)
				li.SetText(entry.text)
			}
		}
	}

	writeLocalized("title", title)
	writeArray("dc:creator", "Seq", c.Authors)
	writeLocalized("description", c.Description)
	writeArray("dc:publisher", "Bag", []string{c.Publisher})
	writeArray("dc:date", "Seq", []string{c.Published})
	writeArray("dc:language", "Bag", []string{c.Language})
	writeArray("dc:subject", "Bag", c.Subjects)
	if isbn := strings.TrimSpace(c.ISBN); isbn != "" {
		if isbnValue(isbn) != "" && strings.Contains(isbn, ":") {
			isbn = isbnValue(isbn)
		}
		identifiers = append([]string{"urn:isbn:" + isbn}, identifiers...)
	}
	if len(identifiers) == 1 {
		d.CreateElement("dc:identifier").SetText(identifiers[0])
	} else {
		writeArray("dc:identifier", "Bag", identifiers)
	}
	if keywords := joinList(c.Subjects); keywords != "" {
		d.CreateElement("pdf:Keywords").SetText(keywords)
	}
	if name := strings.TrimSpace(c.SeriesName); name != "" {
		d.CreateAttr("xmlns:calibre", nsCalibre)
		d.CreateAttr("xmlns:calibreSI", nsCalibreSI)
		series := d.CreateElement("calibre:series")
		series.CreateAttr("rdf:parseType", "Resource")
		series.CreateElement("rdf:value").SetText(name)
		if idx := epub.FormatSeriesIndex(c.SeriesIndex); idx != "" {
			series.CreateElement("calibreSI:series_index").SetText(idx)
		}
	}
	return x.doc.WriteToBytes()
}
