package books

import (
	"context"
	"database/sql"
	"html"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
)

// kindleCard is one book in a Kindle view list.
type kindleCard struct {
	ID, Link, Title, Authors string
	Cover                    string // the cover thumbnail URL, or "" for Delb's title cover
	Progress                 *int   // the reader's latest progress in percent
	Rank                     string // the position in the To be read queue or the series
}

type kindlePager struct {
	Previous, Next string
	Number         int
}

type kindleChoice struct {
	Label, Link string
	Current     bool
}

type kindleHomePage struct {
	Total                   int
	Facts                   string
	Reading, UpNext, Recent []kindleCard
}

type kindleBooksPage struct {
	Search, Sort, ClearLink string
	Sorts                   []kindleChoice
	Books                   []kindleCard
	Pager                   kindlePager
}

type kindleQueuePage struct {
	Count string
	Books []kindleCard
	Pager kindlePager
}

type kindleShelf struct {
	Link, Name, Count string
	Books             []kindleCard
}

type kindleShelvesPage struct {
	Count   string
	Shelves []kindleShelf
}

type kindleShelfPage struct {
	Name, Count string
	Books       []kindleCard
	Pager       kindlePager
}

type kindleFact struct {
	Label, Value, Link string
}

type kindleFile struct {
	ID, Label, Download string
}

type kindleSendForm struct {
	Enabled            bool
	URL, Email, Sender string
	Files              []kindleFile
}

// kindleOption is one choice in a form, with the reader's current value marked.
type kindleOption struct {
	Value, Label string
	Current      bool
}

type kindleBookPage struct {
	Card         kindleCard
	StatusURL    string
	Statuses     []kindleOption
	RatingURL    string
	Ratings      []kindleOption
	Rating       string // the reader's rating as stars, or ""
	Progress     kindleProgress
	Review       kindleReview
	Notes        kindleNotes
	Series       *kindleChoice // the series, with the book's position
	AuthorLinks  []kindleChoice
	Description  []string
	Genres, Tags []kindleChoice
	Facts        []kindleFact
	Files        []kindleFile
	Send         *kindleSendForm // nil when no file can go to a Kindle
}

const kindlePageSize = 12

// kindleStatuses are the reading statuses in the full app's order.
var kindleStatuses = []struct{ value, label string }{
	{"", "No status"},
	{"to_be_read", "To be read"},
	{"reading", "Reading"},
	{"finished", "Finished"},
	{"dnf", "DNF"},
}

// kindleStars writes a rating in half stars (1 to 10) as stars.
func kindleStars(halfStars int) string {
	stars := strings.Repeat("★", halfStars/2)
	if halfStars%2 == 1 {
		stars += "½"
	}
	return stars
}

// kindleSorts are the Books page orders, a subset of the full app's sorts.
var kindleSorts = []struct {
	key, label, order string
}{
	{"added", "Date added", dashboardRecentOrder},
	{"title", "Title", `b.sort_title ASC, b.id ASC`},
}

func dashboardListOrder(key string) string {
	for _, list := range dashboardStatusLists {
		if list.key == key {
			return list.orderBy
		}
	}
	panic("unknown dashboard list " + key)
}

func kindleBookLink(id string) string {
	return "/kindle/books/" + url.PathEscape(id)
}

func kindleCards(books []dashboardBook) []kindleCard {
	cards := make([]kindleCard, len(books))
	for i, book := range books {
		cards[i] = kindleCard{
			ID: book.ID, Link: kindleBookLink(book.ID), Title: book.Title, Authors: strings.Join(book.Authors, ", "),
		}
		if book.CoverImagePath != nil {
			cards[i].Cover = "/api/books/" + url.PathEscape(book.ID) + "/cover?variant=thumb&v=" + url.QueryEscape(book.UpdatedAt)
		}
		if book.Progress != nil {
			percent := int(math.Round(*book.Progress))
			cards[i].Progress = &percent
		}
	}
	return cards
}

// kindleCardsFor lists the visible books that match filterSQL.
func (s *Service) kindleCardsFor(ctx context.Context, userID, filterSQL string, filterArgs []any, orderSQL string, limit, offset int) ([]kindleCard, error) {
	visClause, visArgs := dashboardVisibility(userID)
	books, err := s.queryDashboardBooks(ctx, userID, visClause, visArgs, filterSQL, filterArgs, orderSQL, limit, int64(offset))
	return kindleCards(books), err
}

// kindlePageNumber reads the page number and returns it with the list offset.
// Lists ask for one book past the page so that kindlePaginate can tell
// whether a next page exists.
func kindlePageNumber(r *http.Request) (number, offset int) {
	number = clampIntQuery(r.URL.Query().Get("page"), 1, 100_000, 1)
	return number, (number - 1) * kindlePageSize
}

func kindlePaginate(r *http.Request, number int, cards []kindleCard) ([]kindleCard, kindlePager) {
	hasNext := len(cards) > kindlePageSize
	if hasNext {
		cards = cards[:kindlePageSize]
	}
	return cards, kindlePagerFor(r, number, hasNext)
}

func kindlePagerFor(r *http.Request, number int, hasNext bool) kindlePager {
	link := func(n int) string {
		query := r.URL.Query()
		query.Set("page", strconv.Itoa(n))
		return r.URL.Path + "?" + query.Encode()
	}
	pager := kindlePager{Number: number}
	if hasNext {
		pager.Next = link(number + 1)
	}
	if number > 1 {
		pager.Previous = link(number - 1)
	}
	return pager
}

func kindleCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (s *Service) loadKindleHome(r *http.Request, userID string) (string, any, error) {
	ctx := r.Context()
	visClause, visArgs := dashboardVisibility(userID)
	counts, err := s.dashboardCounts(ctx, userID, visClause, visArgs)
	if err != nil {
		return "", nil, err
	}
	facts, err := s.dashboardLibraryFacts(ctx, visClause, visArgs)
	if err != nil {
		return "", nil, err
	}
	page := kindleHomePage{
		Total: counts["total"],
		Facts: kindleCount(facts.Authors, "author", "authors") + " · " + kindleCount(facts.Series, "series", "series"),
	}
	// Like the dashboard, the lists leave out books that the reader hid from it.
	previewClause, previewArgs, err := s.dashboardPreviewVisibility(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	for _, list := range []struct {
		into          *[]kindleCard
		filter, order string
		limit         int
	}{
		{&page.Reading, `ubs.status = 'reading'`, dashboardListOrder("reading"), 6},
		{&page.UpNext, `ubs.status = 'to_be_read'`, dashboardListOrder("to_be_read"), 5},
		{&page.Recent, `1 = 1`, dashboardRecentOrder, 6},
	} {
		books, err := s.queryDashboardBooks(ctx, userID, previewClause, previewArgs, list.filter, nil, list.order, list.limit, 0)
		if err != nil {
			return "", nil, err
		}
		*list.into = kindleCards(books)
	}
	for i := range page.UpNext {
		page.UpNext[i].Rank = strconv.Itoa(i + 1)
	}
	return "Home", page, nil
}

const kindleSearchSQL = `(? = '' OR b.title GLOB ? OR EXISTS (
	SELECT 1 FROM book_authors ba JOIN authors a ON a.id = ba.author_id
	WHERE ba.book_id = b.id AND a.name GLOB ?
))`

func (s *Service) loadKindleBooks(r *http.Request, userID string) (string, any, error) {
	query := r.URL.Query()
	search := strings.TrimSpace(query.Get("q"))
	if len(search) > 512 {
		return "", nil, httpapi.NewError(http.StatusBadRequest, "Search terms are too long")
	}
	sort := kindleSorts[0]
	for _, option := range kindleSorts {
		if option.key == query.Get("sort") {
			sort = option
		}
	}
	page := kindleBooksPage{Search: search, Sort: sort.key}
	for _, option := range kindleSorts {
		params := url.Values{"sort": {option.key}}
		if search != "" {
			params.Set("q", search)
		}
		page.Sorts = append(page.Sorts, kindleChoice{
			Label: option.label, Link: "/kindle/books?" + params.Encode(), Current: option.key == sort.key,
		})
	}
	page.ClearLink = "/kindle/books?" + url.Values{"sort": {sort.key}}.Encode()

	number, offset := kindlePageNumber(r)
	pattern := TitleFilterGlob(search)
	cards, err := s.kindleCardsFor(r.Context(), userID, kindleSearchSQL, []any{search, pattern, pattern}, sort.order, kindlePageSize+1, offset)
	if err != nil {
		return "", nil, err
	}
	page.Books, page.Pager = kindlePaginate(r, number, cards)
	return "Books", page, nil
}

func (s *Service) loadKindleQueue(r *http.Request, userID string) (string, any, error) {
	visClause, visArgs := dashboardVisibility(userID)
	counts, err := s.dashboardCounts(r.Context(), userID, visClause, visArgs)
	if err != nil {
		return "", nil, err
	}
	number, offset := kindlePageNumber(r)
	cards, err := s.kindleCardsFor(r.Context(), userID, `ubs.status = 'to_be_read'`, nil, dashboardListOrder("to_be_read"), kindlePageSize+1, offset)
	if err != nil {
		return "", nil, err
	}
	page := kindleQueuePage{Count: kindleCount(counts["to_be_read"], "book", "books")}
	page.Books, page.Pager = kindlePaginate(r, number, cards)
	for i := range page.Books {
		page.Books[i].Rank = strconv.Itoa(offset + i + 1)
	}
	return "To be read", page, nil
}

const kindleShelfBooksSQL = `b.id IN (SELECT book_id FROM personal_shelf_books WHERE shelf_id = ?)`

func (s *Service) loadKindleShelves(r *http.Request, userID string) (string, any, error) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT ps.id, ps.name, (
			SELECT COUNT(*) FROM personal_shelf_books psb
			JOIN visible_books vb ON vb.book_id = psb.book_id AND vb.user_id = ps.owner_id
			WHERE psb.shelf_id = ps.id
		)
		FROM personal_shelves ps WHERE ps.owner_id = ?
		ORDER BY ps.created_at ASC, ps.id ASC
	`, userID)
	if err != nil {
		return "", nil, err
	}
	var shelves []kindleShelf
	var ids []string
	for rows.Next() {
		var id, name string
		var count int
		if err := rows.Scan(&id, &name, &count); err != nil {
			_ = rows.Close()
			return "", nil, err
		}
		ids = append(ids, id)
		shelves = append(shelves, kindleShelf{
			Link: "/kindle/shelves/" + url.PathEscape(id), Name: name, Count: kindleCount(count, "book", "books"),
		})
	}
	if err := rows.Close(); err != nil {
		return "", nil, err
	}
	for i, id := range ids {
		if shelves[i].Books, err = s.kindleCardsFor(r.Context(), userID, kindleShelfBooksSQL, []any{id}, dashboardRecentOrder, 4, 0); err != nil {
			return "", nil, err
		}
	}
	return "Shelves", kindleShelvesPage{Count: kindleCount(len(shelves), "shelf", "shelves"), Shelves: shelves}, nil
}

func (s *Service) loadKindleShelf(r *http.Request, userID string) (string, any, error) {
	id := r.PathValue("id")
	var page kindleShelfPage
	var count int
	err := s.db.QueryRowContext(r.Context(), `
		SELECT ps.name, (
			SELECT COUNT(*) FROM personal_shelf_books psb
			JOIN visible_books vb ON vb.book_id = psb.book_id AND vb.user_id = ps.owner_id
			WHERE psb.shelf_id = ps.id
		)
		FROM personal_shelves ps WHERE ps.id = ? AND ps.owner_id = ?
	`, id, userID).Scan(&page.Name, &count)
	if err == sql.ErrNoRows {
		return "", nil, httpapi.NewError(http.StatusNotFound, "Shelf not found")
	}
	if err != nil {
		return "", nil, err
	}
	page.Count = kindleCount(count, "book", "books")
	number, offset := kindlePageNumber(r)
	cards, err := s.kindleCardsFor(r.Context(), userID, kindleShelfBooksSQL, []any{id}, dashboardRecentOrder, kindlePageSize+1, offset)
	if err != nil {
		return "", nil, err
	}
	page.Books, page.Pager = kindlePaginate(r, number, cards)
	return page.Name, page, nil
}

func (s *Service) loadKindleBook(r *http.Request, userID string) (string, any, error) {
	ctx := r.Context()
	id := r.PathValue("id")
	cards, err := s.kindleCardsFor(ctx, userID, `b.id = ?`, []any{id}, `b.id`, 1, 0)
	if err != nil {
		return "", nil, err
	}
	if len(cards) == 0 {
		return "", nil, sql.ErrNoRows
	}
	page := kindleBookPage{Card: cards[0]}

	var (
		description, published, seriesID, series, publisherID, publisher, status sql.NullString
		pages, rating                                                            sql.NullInt64
		seriesIndex                                                              sql.NullFloat64
	)
	err = s.db.QueryRowContext(ctx, `
		SELECT b.description, b.published, b.pages, s.id, s.name, b.series_index, p.id, p.name,
			ubs.status, br.rating
		FROM books b
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		LEFT JOIN series s ON s.id = b.series_id
		LEFT JOIN publishers p ON p.id = b.publisher_id
		LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = vb.user_id
		LEFT JOIN book_ratings br ON br.book_id = b.id AND br.user_id = vb.user_id
		WHERE b.id = ?
	`, userID, id).Scan(&description, &published, &pages, &seriesID, &series, &seriesIndex, &publisherID, &publisher, &status, &rating)
	if err != nil {
		return "", nil, err
	}
	if series.Valid {
		page.Series = &kindleChoice{Label: series.String, Link: kindleVocabularyOf(entitySeries).termLink(seriesID.String)}
		if seriesIndex.Valid {
			page.Series.Label += ", book " + strconv.FormatFloat(seriesIndex.Float64, 'f', -1, 64)
		}
	}
	// The book is visible, so each of its terms has a visible book and a page.
	for _, terms := range []struct {
		into  *[]kindleChoice
		kind  entityKind
		query string
	}{
		{&page.AuthorLinks, entityAuthors, `SELECT a.id, a.name FROM book_authors ba JOIN authors a ON a.id = ba.author_id
			WHERE ba.book_id = ? ORDER BY ba.position IS NULL, ba.position, a.sort_name`},
		{&page.Genres, entityGenres, `SELECT g.id, g.name FROM book_genres bg JOIN genres g ON g.id = bg.genre_id
			WHERE bg.book_id = ? ORDER BY g.name`},
		{&page.Tags, entityTags, `SELECT t.id, t.name FROM book_tags bt JOIN tags t ON t.id = bt.tag_id
			WHERE bt.book_id = ? ORDER BY t.name`},
	} {
		if *terms.into, err = s.kindleTermLinks(ctx, terms.kind, terms.query, id); err != nil {
			return "", nil, err
		}
	}
	page.StatusURL, page.RatingURL = page.Card.Link+"/status", page.Card.Link+"/rating"
	for _, option := range kindleStatuses {
		page.Statuses = append(page.Statuses, kindleOption{
			Value: option.value, Label: option.label, Current: option.value == status.String,
		})
	}
	page.Ratings = []kindleOption{{Value: "0", Label: "No rating", Current: rating.Int64 == 0}}
	for half := 1; half <= 10; half++ {
		page.Ratings = append(page.Ratings, kindleOption{
			Value: strconv.Itoa(half), Label: kindleStars(half), Current: int64(half) == rating.Int64,
		})
	}
	if rating.Valid {
		page.Rating = kindleStars(int(rating.Int64))
	}
	var latestPage *int64
	if page.Progress, latestPage, err = s.loadKindleProgress(ctx, userID, id, page.Card.Link); err != nil {
		return "", nil, err
	}
	if page.Review, err = s.loadKindleReview(ctx, userID, id, page.Card.Link); err != nil {
		return "", nil, err
	}
	if page.Notes, err = s.loadKindleNotes(ctx, userID, id, page.Card.Link, latestPage); err != nil {
		return "", nil, err
	}
	page.Description = plainParagraphs(description.String)
	publisherLink := ""
	if publisherID.Valid {
		publisherLink = kindleVocabularyOf(entityPublishers).termLink(publisherID.String)
	}
	for _, fact := range []kindleFact{
		{"Publisher", publisher.String, publisherLink},
		{"Pages", strconv.FormatInt(pages.Int64, 10), ""},
		{"Published", published.String, ""},
	} {
		if fact.Value != "" && fact.Value != "0" {
			page.Facts = append(page.Facts, fact)
		}
	}

	files, err := listBookFilesDTO(ctx, s.db, id)
	if err != nil {
		return "", nil, err
	}
	send := kindleSendForm{URL: page.Card.Link + "/send"}
	for _, file := range files {
		format := strings.ToLower(strings.TrimSpace(file.Format))
		if !IsSupportedBookFormat(format) {
			continue
		}
		item := kindleFile{
			ID: file.ID, Label: strings.ToUpper(format),
			Download: "/api/books/" + url.PathEscape(id) + "/download?fileId=" + url.QueryEscape(file.ID),
		}
		page.Files = append(page.Files, item)
		if kindle.SupportedFormat(format) {
			send.Files = append(send.Files, item)
		}
	}
	if len(send.Files) > 0 {
		sender, _, err := s.kindleSender(ctx)
		if err != nil {
			return "", nil, err
		}
		if send.Enabled = sender != nil; send.Enabled {
			send.Sender = sender.From()
			if send.Email, err = s.savedKindleEmail(ctx, userID); err != nil {
				return "", nil, err
			}
		}
		page.Send = &send
	}
	return page.Card.Title, page, nil
}

// kindleSaveStatus changes the reader's status through the same transition
// as POST /api/books/{id}/status, which also keeps the reading dates and the
// To be read queue in order.
func (s *Service) kindleSaveStatus(r *http.Request, userID string) (kindleNotice, error) {
	var change StatusChange
	change.StatusSet = true
	if value := r.PostForm.Get("status"); value != "" {
		if !isValidBookStatus(value) {
			return "", httpapi.NewError(http.StatusBadRequest, "Choose a reading status")
		}
		change.Status = &value
	}
	result, err := TransitionBookStatuses(r.Context(), s.db, userID, []string{r.PathValue("id")}, change, time.Now(), nil)
	if err == nil && len(result.Rows) == 0 {
		err = httpapi.NewError(http.StatusNotFound, "Book not found")
	}
	return kindleStatusSaved, err
}

func (s *Service) kindleSaveRating(r *http.Request, userID string) (kindleNotice, error) {
	halfStars, err := strconv.Atoi(r.PostForm.Get("rating"))
	if err != nil || halfStars < 0 || halfStars > 10 {
		return "", httpapi.NewError(http.StatusBadRequest, "Choose a rating")
	}
	var rating *int
	if halfStars > 0 {
		rating = &halfStars
	}
	return kindleRatingSaved, s.setBookRating(r.Context(), userID, r.PathValue("id"), rating)
}

func (s *Service) kindleSend(r *http.Request, userID string) (kindleNotice, error) {
	input := kindleDelivery{FileID: r.PostForm.Get("fileId"), Email: r.PostForm.Get("email")}
	return kindleSent, s.sendToKindle(r.Context(), userID, r.PathValue("id"), input)
}

var (
	descriptionHidden = regexp.MustCompile(`(?is)<(script|style|template)\b.*?</(script|style|template)\s*>`)
	descriptionBreak  = regexp.MustCompile(`(?i)<br\s*/?>`)
	descriptionBlock  = regexp.MustCompile(`(?i)</?(p|div|li|ul|ol|blockquote|h[1-6]|hr)\b[^>]*>`)
	descriptionTag    = regexp.MustCompile(`<[^>]*>`)
	descriptionGap    = regexp.MustCompile(`\n\s*\n`)
)

// plainParagraphs turns a stored description, which may hold HTML, into
// plain-text paragraphs. The template escapes them, so no markup survives.
func plainParagraphs(description string) []string {
	text := descriptionHidden.ReplaceAllString(description, "")
	text = descriptionBreak.ReplaceAllString(text, "\n")
	text = descriptionBlock.ReplaceAllString(text, "\n\n")
	text = html.UnescapeString(descriptionTag.ReplaceAllString(text, ""))
	var paragraphs []string
	for _, paragraph := range descriptionGap.Split(text, -1) {
		if paragraph = strings.Join(strings.Fields(paragraph), " "); paragraph != "" {
			paragraphs = append(paragraphs, paragraph)
		}
	}
	return paragraphs
}
