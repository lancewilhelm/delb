package books

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

// kindleVocabulary is one of the catalog views that the full app lists
// under More: an index of terms and a page of each term's books.
type kindleVocabulary struct {
	kind        entityKind
	title, noun string // "Authors" and "Author"
	icon        string
	booksSQL    string // the term's books, with one ? for the term id
	order       string
	numbered    bool // list the books with their series positions
}

const kindleSeriesOrder = `COALESCE(b.series_index, 999999), b.sort_title, b.id`

// kindleVocabularies are in the full app's order.
var kindleVocabularies = []kindleVocabulary{
	{entityAuthors, "Authors", "Author", "user", `b.id IN (SELECT book_id FROM book_authors WHERE author_id = ?)`, dashboardRecentOrder, false},
	{entitySeries, "Series", "Series", "layers", `b.series_id = ?`, kindleSeriesOrder, true},
	{entityPublishers, "Publishers", "Publisher", "building-2", `b.publisher_id = ?`, dashboardRecentOrder, false},
	{entityGenres, "Genres", "Genre", "shapes", `b.id IN (SELECT book_id FROM book_genres WHERE genre_id = ?)`, dashboardRecentOrder, false},
	{entityTags, "Tags", "Tag", "tag", `b.id IN (SELECT book_id FROM book_tags WHERE tag_id = ?)`, dashboardRecentOrder, false},
}

func (v kindleVocabulary) path() string {
	return "/kindle/" + string(v.kind)
}

func (v kindleVocabulary) termLink(id string) string {
	return v.path() + "/" + url.PathEscape(id)
}

func kindleVocabularyOf(kind entityKind) kindleVocabulary {
	for _, v := range kindleVocabularies {
		if v.kind == kind {
			return v
		}
	}
	panic("unknown Kindle vocabulary " + string(kind))
}

// kindleBrowsePages are an index and a term page for each vocabulary.
func kindleBrowsePages() []kindlePage {
	pages := []kindlePage{{"GET /kindle/more", "more", "more", loadKindleMore}}
	for _, v := range kindleVocabularies {
		pages = append(pages,
			kindlePage{"GET " + v.path(), "terms", "more", v.loadIndex},
			kindlePage{"GET " + v.path() + "/{id}", "term", "more", v.loadTerm},
		)
	}
	return pages
}

type kindleMoreLink struct {
	Label, Link, Icon string
}

func loadKindleMore(_ *Service, _ *http.Request, _ string) (string, any, error) {
	links := make([]kindleMoreLink, len(kindleVocabularies))
	for i, v := range kindleVocabularies {
		links[i] = kindleMoreLink{Label: v.title, Link: v.path(), Icon: v.icon}
	}
	return "More", links, nil
}

type kindleTermsPage struct {
	Title, Noun, Path, Search, ClearLink string
	Terms                                []kindleCard
	Pager                                kindlePager
}

// loadIndex lists the terms that have books the reader can see, through
// the same query as GET /api/{kind}, as cards like the full app's: the first
// cover, the name, and the count. A term without covers gets a title cover.
func (v kindleVocabulary) loadIndex(s *Service, r *http.Request, userID string) (string, any, error) {
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(search) > 512 {
		return "", nil, httpapi.NewError(http.StatusBadRequest, "Search terms are too long")
	}
	number, offset := kindlePageNumber(r)
	terms, hasMore, err := s.listEntities(r.Context(), userID, v.kind, entityListQuery{
		Search: search, Limit: kindlePageSize, Offset: offset, PreviewLimit: 1,
	})
	if err != nil {
		return "", nil, err
	}
	page := kindleTermsPage{
		Title: v.title, Noun: strings.ToLower(v.title), Path: v.path(), Search: search, ClearLink: v.path(),
		Terms: make([]kindleCard, len(terms)), Pager: kindlePagerFor(r, number, hasMore),
	}
	for i, term := range terms {
		card := kindleCard{Link: v.termLink(term.ID), Title: term.Name, Authors: kindleCount(term.BookCount, "book", "books")}
		if len(term.Books) > 0 {
			card.Cover = term.Books[0].CoverThumbnailURL
		}
		page.Terms[i] = card
	}
	return v.title, page, nil
}

type kindleTermPage struct {
	Back        kindleChoice
	Name, Count string
	Books       []kindleCard
	Numbered    bool
	Pager       kindlePager
}

// loadTerm shows the books of one term that the reader can see. A term with
// none of them is not found, as in GET /api/{kind}/{id}/books.
func (v kindleVocabulary) loadTerm(s *Service, r *http.Request, userID string) (string, any, error) {
	ctx := r.Context()
	id := r.PathValue("id")
	visClause, visArgs := dashboardVisibility(userID)
	page := kindleTermPage{Back: kindleChoice{Label: v.title, Link: v.path()}, Numbered: v.numbered}
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT e.name, (SELECT COUNT(*) FROM books b WHERE `+v.booksSQL+` AND `+visClause+`)
		FROM `+entityConfigs[v.kind].table+` e WHERE e.id = ?
	`, append(append([]any{id}, visArgs...), id)...).Scan(&page.Name, &count)
	if errors.Is(err, sql.ErrNoRows) || err == nil && count == 0 {
		return "", nil, httpapi.NewError(http.StatusNotFound, v.noun+" not found")
	}
	if err != nil {
		return "", nil, err
	}
	page.Count = kindleCount(count, "book", "books")
	number, offset := kindlePageNumber(r)
	cards, err := s.kindleCardsFor(ctx, userID, v.booksSQL, []any{id}, v.order, kindlePageSize+1, offset)
	if err != nil {
		return "", nil, err
	}
	page.Books, page.Pager = kindlePaginate(r, number, cards)
	if v.numbered {
		if err := s.numberKindleSeries(ctx, page.Books); err != nil {
			return "", nil, err
		}
	}
	return page.Name, page, nil
}

// numberKindleSeries sets each card's rank to the book's series position.
func (s *Service) numberKindleSeries(ctx context.Context, cards []kindleCard) error {
	for i := range cards {
		var position sql.NullFloat64
		if err := s.db.QueryRowContext(ctx, `SELECT series_index FROM books WHERE id = ?`, cards[i].ID).Scan(&position); err != nil {
			return err
		}
		if position.Valid {
			cards[i].Rank = strconv.FormatFloat(position.Float64, 'f', -1, 64)
		}
	}
	return nil
}

// kindleTermLinks lists a book's terms of one vocabulary as links. query
// selects the id and name of each term, with one ? for the book id.
func (s *Service) kindleTermLinks(ctx context.Context, kind entityKind, query, bookID string) ([]kindleChoice, error) {
	rows, err := s.db.QueryContext(ctx, query, bookID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	v := kindleVocabularyOf(kind)
	var links []kindleChoice
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		links = append(links, kindleChoice{Label: name, Link: v.termLink(id)})
	}
	return links, rows.Err()
}
