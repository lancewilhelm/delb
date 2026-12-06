package opds

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
)

const (
	atomNamespace = "http://www.w3.org/2005/Atom"
	dcNamespace   = "http://purl.org/dc/terms/"
	opdsNamespace = "http://opds-spec.org/2010/catalog"
	navigation    = "application/atom+xml;profile=opds-catalog;kind=navigation"
	acquisition   = "application/atom+xml;profile=opds-catalog;kind=acquisition"
	openSearch    = "application/opensearchdescription+xml"
	searchPath    = "/opds/opensearch.xml"
)

type atomFeed struct {
	XMLName   xml.Name    `xml:"feed"`
	Namespace string      `xml:"xmlns,attr"`
	DC        string      `xml:"xmlns:dc,attr"`
	OPDS      string      `xml:"xmlns:opds,attr"`
	ID        string      `xml:"id"`
	Title     string      `xml:"title"`
	Updated   string      `xml:"updated"`
	Author    atomAuthor  `xml:"author"`
	Links     []atomLink  `xml:"link"`
	Entries   []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID          string         `xml:"id"`
	Title       string         `xml:"title"`
	Updated     string         `xml:"updated"`
	Authors     []atomAuthor   `xml:"author"`
	Language    string         `xml:"dc:language,omitempty"`
	Publisher   string         `xml:"dc:publisher,omitempty"`
	Issued      string         `xml:"dc:issued,omitempty"`
	Identifiers []string       `xml:"dc:identifier"`
	Categories  []atomCategory `xml:"category"`
	Content     *atomContent   `xml:"content,omitempty"`
	Links       []atomLink     `xml:"link"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomCategory struct {
	Term   string `xml:"term,attr" json:"term"`
	Label  string `xml:"label,attr,omitempty"`
	Scheme string `xml:"scheme,attr" json:"scheme"`
}

type atomContent struct {
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
	Type string `xml:"type,attr,omitempty"`
}

type openSearchDescription struct {
	XMLName     xml.Name      `xml:"OpenSearchDescription"`
	Namespace   string        `xml:"xmlns,attr"`
	ShortName   string        `xml:"ShortName"`
	Description string        `xml:"Description"`
	URL         openSearchURL `xml:"Url"`
}

type openSearchURL struct {
	Type     string `xml:"type,attr"`
	Template string `xml:"template,attr"`
}

func newFeed(origin, self, title, mediaType string) atomFeed {
	return atomFeed{
		Namespace: atomNamespace, DC: dcNamespace, OPDS: opdsNamespace,
		ID: origin + self, Title: title, Updated: time.Now().UTC().Format(time.RFC3339),
		Author: atomAuthor{Name: "Delb"},
		Links: []atomLink{
			{Rel: "self", Href: self, Type: mediaType},
			{Rel: "start", Href: "/opds", Type: navigation},
			{Rel: "search", Href: searchPath, Type: openSearch},
		},
	}
}

func navigationEntry(origin, href, title, updated, mediaType string, count *int) atomEntry {
	entry := atomEntry{
		ID: origin + href, Title: title, Updated: updated,
		Links: []atomLink{{Rel: "subsection", Href: href, Type: mediaType}},
	}
	entry.Content = &atomContent{Type: "text"}
	if count != nil {
		unit := " books"
		if *count == 1 {
			unit = " book"
		}
		entry.Content.Text = strconv.Itoa(*count) + unit
	}
	return entry
}

func (s *Server) root(w http.ResponseWriter, r *http.Request) {
	origin := auth.RequestOrigin(r)
	feed := newFeed(origin, "/opds", "Delb", navigation)
	for _, section := range []struct{ title, route, mediaType string }{
		{"All Books", "/opds/books", acquisition},
		{"Recently Added", "/opds/recent", acquisition},
		{"Authors", "/opds/authors", navigation},
		{"Series", "/opds/series", navigation},
		{"Shelves", "/opds/shelves", navigation},
		{"To Be Read", "/opds/tbr", acquisition},
		{"Tags", "/opds/tags", navigation},
		{"Genres", "/opds/genres", navigation},
	} {
		feed.Entries = append(feed.Entries, navigationEntry(origin, section.route, section.title, feed.Updated, section.mediaType, nil))
	}
	s.writeXML(w, r, navigation, feed)
}

func (s *Server) openSearch(w http.ResponseWriter, r *http.Request) {
	s.writeXML(w, r, openSearch, openSearchDescription{
		Namespace: "http://a9.com/-/spec/opensearch/1.1/",
		ShortName: "Delb", Description: "Search the Delb catalog",
		URL: openSearchURL{Type: acquisition, Template: auth.RequestOrigin(r) + "/opds/search?q={searchTerms}"},
	})
}

func (s *Server) writeXML(w http.ResponseWriter, r *http.Request, mediaType string, value any) {
	body, err := xml.Marshal(value)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", mediaType+"; charset=utf-8")
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(xml.Header))
		_, _ = w.Write(body)
	}
}
