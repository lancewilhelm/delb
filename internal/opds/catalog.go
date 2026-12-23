package opds

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/library"
)

const (
	pageSize       = 50
	titleOrder     = "b.title COLLATE NOCASE, b.id"
	ebookFormats   = "('epub', 'pdf', 'mobi', 'azw3', 'cbz')"
	hasAcquisition = `EXISTS (SELECT 1 FROM book_files f WHERE f.book_id = b.id AND lower(trim(f.format)) IN ` + ebookFormats + `)`
	opdsRel        = "http://opds-spec.org/"
)

type bookSelection struct {
	join  string
	where string
	order string
	args  []any
}

type bookFile struct {
	ID     string `json:"id"`
	Format string `json:"format"`
}

type catalogBook struct {
	id, title, description, language, publisher, issued, cover, seriesID, series string
	updated                                                                      int64
	seriesIndex                                                                  sql.NullFloat64
	authors                                                                      []atomAuthor
	categories                                                                   []atomCategory
	identifiers                                                                  []string
	files                                                                        []bookFile
}

const selectBooks = `
	SELECT b.id, b.title, b.updated_at, coalesce(b.description, ''), coalesce(b.language, ''),
	       coalesce(p.name, ''), coalesce(nullif(b.published, ''), date(b.published_at, 'unixepoch'), ''),
	       coalesce(b.cover_image_path, ''), coalesce(s.id, ''), coalesce(s.name, ''), b.series_index,
	       (SELECT json_group_array(json_object('Name', a.name) ORDER BY ba.position, a.id)
	        FROM book_authors ba JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = b.id),
	       (SELECT json_group_array(json_object('term', name, 'scheme', scheme) ORDER BY scheme, name COLLATE NOCASE, name)
	        FROM (
	         SELECT g.name, 'urn:delb:genre' AS scheme FROM book_genres bg JOIN genres g ON g.id = bg.genre_id WHERE bg.book_id = b.id
	         UNION ALL
	         SELECT t.name, 'urn:delb:tag' FROM book_tags bt JOIN tags t ON t.id = bt.tag_id WHERE bt.book_id = b.id
	        )),
	       (SELECT json_group_array('urn:isbn:' || i.value ORDER BY i.value)
	        FROM book_identifiers i WHERE i.book_id = b.id AND i.type = 'isbn' AND i.value <> ''),
	       (SELECT json_group_array(json_object('id', f.id, 'format', lower(trim(f.format))) ORDER BY f.created_at, f.id)
	        FROM book_files f WHERE f.book_id = b.id AND lower(trim(f.format)) IN ` + ebookFormats + `)
	FROM books b LEFT JOIN publishers p ON p.id = b.publisher_id LEFT JOIN series s ON s.id = b.series_id
`

func (s *Server) acquisition(title string, selection bookSelection) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.bookFeed(w, r, title, selection)
	}
}

func (s *Server) bookFeed(w http.ResponseWriter, r *http.Request, title string, selection bookSelection) {
	query := r.URL.Query()
	page := 1
	if rawPage := query.Get("page"); rawPage != "" {
		parsed, err := strconv.ParseInt(rawPage, 10, 32)
		if err != nil || parsed < 1 {
			http.Error(w, "Invalid page", http.StatusBadRequest)
			return
		}
		page = int(parsed)
	}

	where := ""
	if selection.where != "" {
		where = " AND (" + selection.where + ")"
	}
	order := selection.order
	if order == "" {
		order = titleOrder
	}
	args := append([]any{userID(r)}, selection.args...)
	args = append(args, pageSize+1, int64(page-1)*pageSize)
	rows, err := s.db.QueryContext(r.Context(), selectBooks+selection.join+
		" WHERE "+library.VisibleBookFilter("b")+" AND "+hasAcquisition+where+
		" ORDER BY "+order+" LIMIT ? OFFSET ?", args...)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer rows.Close()

	pageURL := func(target int) string {
		query.Set("page", strconv.Itoa(target))
		return r.URL.EscapedPath() + "?" + query.Encode()
	}
	feed := newFeed(auth.RequestOrigin(r), pageURL(page), title, acquisition)
	if page > 1 {
		feed.Links = append(feed.Links, atomLink{Rel: "previous", Href: pageURL(page - 1), Type: acquisition})
	}
	for rows.Next() {
		if len(feed.Entries) == pageSize {
			feed.Links = append(feed.Links, atomLink{Rel: "next", Href: pageURL(page + 1), Type: acquisition})
			break
		}
		entry, err := readBookEntry(rows)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		feed.Entries = append(feed.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.writeXML(w, r, acquisition, feed)
}

func readBookEntry(rows *sql.Rows) (atomEntry, error) {
	var book catalogBook
	var authors, categories, identifiers, files []byte
	if err := rows.Scan(&book.id, &book.title, &book.updated, &book.description, &book.language,
		&book.publisher, &book.issued, &book.cover, &book.seriesID, &book.series, &book.seriesIndex,
		&authors, &categories, &identifiers, &files); err != nil {
		return atomEntry{}, err
	}
	for _, field := range []struct {
		encoded []byte
		target  any
	}{
		{authors, &book.authors}, {categories, &book.categories}, {identifiers, &book.identifiers}, {files, &book.files},
	} {
		if err := json.Unmarshal(field.encoded, field.target); err != nil {
			return atomEntry{}, err
		}
	}
	entry := atomEntry{
		ID: "urn:delb:book:" + url.PathEscape(book.id), Title: book.title,
		Updated: time.Unix(book.updated, 0).UTC().Format(time.RFC3339), Authors: book.authors,
		Language: book.language, Publisher: book.publisher, Issued: book.issued,
		Identifiers: book.identifiers, Categories: book.categories,
		Content: &atomContent{Type: "text", Text: epub.NormalizeDescriptionText(book.description)},
	}
	base := "/opds/books/" + url.PathEscape(book.id)
	if strings.TrimSpace(book.cover) != "" {
		entry.Links = append(entry.Links,
			atomLink{Rel: opdsRel + "image", Href: base + "/cover"},
			atomLink{Rel: opdsRel + "image/thumbnail", Href: base + "/cover?variant=thumb"},
		)
	}
	if book.seriesID != "" {
		label := book.series
		if book.seriesIndex.Valid {
			label += " #" + strconv.FormatFloat(book.seriesIndex.Float64, 'f', -1, 64)
		}
		entry.Categories = append(entry.Categories, atomCategory{Term: book.series, Label: label, Scheme: "urn:delb:series"})
		entry.Links = append(entry.Links, atomLink{Rel: "related", Href: "/opds/series/" + url.PathEscape(book.seriesID), Type: acquisition})
	}
	for _, f := range book.files {
		entry.Links = append(entry.Links, atomLink{
			Rel: opdsRel + "acquisition", Href: base + "/download/" + url.PathEscape(f.ID),
			Type: books.DownloadMIMEType(f.Format),
		})
	}
	return entry, nil
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	// Numbered parameters let every metadata match use the same escaped term.
	needle := "%" + books.EscapeLike(term) + "%"
	s.bookFeed(w, r, "Search", bookSelection{
		where: `b.title LIKE ?2 ESCAPE '\'
			OR s.name LIKE ?2 ESCAPE '\' OR p.name LIKE ?2 ESCAPE '\'
			OR EXISTS (SELECT 1 FROM book_authors ba JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = b.id AND a.name LIKE ?2 ESCAPE '\')
			OR EXISTS (SELECT 1 FROM book_tags bt JOIN tags t ON t.id = bt.tag_id WHERE bt.book_id = b.id AND t.name LIKE ?2 ESCAPE '\')
			OR EXISTS (SELECT 1 FROM book_genres bg JOIN genres g ON g.id = bg.genre_id WHERE bg.book_id = b.id AND g.name LIKE ?2 ESCAPE '\')
			OR EXISTS (SELECT 1 FROM book_identifiers i WHERE i.book_id = b.id AND i.type = 'isbn'
				AND length(?3) > 2 AND replace(replace(i.value, '-', ''), ' ', '') LIKE ?3 ESCAPE '\')`,
		args: []any{needle, "%" + books.EscapeLike(strings.NewReplacer("-", "", " ", "").Replace(term)) + "%"},
	})
}

func (s *Server) tbr(w http.ResponseWriter, r *http.Request) {
	s.bookFeed(w, r, "To Be Read", bookSelection{
		join:  ` JOIN user_book_status ubs ON ubs.book_id = b.id`,
		where: `ubs.user_id = ? AND ubs.status = 'to_be_read' AND ubs.tbr_rank IS NOT NULL`,
		order: "ubs.tbr_rank, b.id",
		args:  []any{userID(r)},
	})
}

type catalogGroup struct {
	route, title, from, order string
}

var catalogGroups = []catalogGroup{
	{"/opds/authors", "Authors", "authors e JOIN book_authors m ON m.author_id = e.id JOIN books b ON b.id = m.book_id", titleOrder},
	{"/opds/series", "Series", "series e JOIN books b ON b.series_id = e.id", "b.series_index, " + titleOrder},
	{"/opds/shelves", "Shelves", "personal_shelves e LEFT JOIN personal_shelf_books m ON m.shelf_id = e.id", titleOrder},
	{"/opds/tags", "Tags", "tags e JOIN book_tags m ON m.tag_id = e.id JOIN books b ON b.id = m.book_id", titleOrder},
	{"/opds/genres", "Genres", "genres e JOIN book_genres m ON m.genre_id = e.id JOIN books b ON b.id = m.book_id", titleOrder},
}

func (group catalogGroup) query(columns string) string {
	selectFrom := "SELECT " + columns + " FROM " + group.from
	filter := library.VisibleBookFilter("b") + " AND " + hasAcquisition
	if group.route == "/opds/shelves" {
		return selectFrom + " LEFT JOIN books b ON b.id = m.book_id AND " + filter + " WHERE e.owner_id = ?"
	}
	return selectFrom + " WHERE " + filter
}

func (group catalogGroup) indexArgs(user string) []any {
	if group.route == "/opds/shelves" {
		return []any{user, user}
	}
	return []any{user}
}

func (s *Server) groupIndex(group catalogGroup) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := s.db.QueryContext(r.Context(), group.query("e.id, e.name, count(DISTINCT b.id)")+
			" GROUP BY e.id, e.name ORDER BY e.name COLLATE NOCASE, e.id", group.indexArgs(userID(r))...)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		defer rows.Close()

		origin := auth.RequestOrigin(r)
		feed := newFeed(origin, group.route, group.title, navigation)
		for rows.Next() {
			var id, name string
			var count int
			if err := rows.Scan(&id, &name, &count); err != nil {
				s.internalError(w, r, err)
				return
			}
			href := group.route + "/" + url.PathEscape(id)
			feed.Entries = append(feed.Entries, navigationEntry(origin, href, name, feed.Updated, acquisition, &count))
		}
		if err := rows.Err(); err != nil {
			s.internalError(w, r, err)
			return
		}
		s.writeXML(w, r, navigation, feed)
	}
}

func (s *Server) groupBooks(group catalogGroup) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, user := r.PathValue("id"), userID(r)
		var title string
		err := s.db.QueryRowContext(r.Context(), group.query("e.name")+" AND e.id = ? LIMIT 1",
			append(group.indexArgs(user), id)...).Scan(&title)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}

		selection := bookSelection{order: group.order, args: []any{id}}
		if group.route == "/opds/shelves" {
			selection.where = `b.id IN (SELECT m.book_id FROM personal_shelf_books m JOIN personal_shelves e ON e.id = m.shelf_id WHERE e.id = ? AND e.owner_id = ?)`
			selection.args = append(selection.args, user)
		} else {
			selection.where = "b.id IN (SELECT b.id FROM " + group.from + " WHERE e.id = ?)"
		}
		s.bookFeed(w, r, title, selection)
	}
}
