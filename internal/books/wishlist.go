package books

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

// The form in which a reader wants a book.
const (
	formAny   = "any"
	formPrint = "print"
	formEbook = "ebook"
)

const (
	maxWishes     = 10000
	maxWishNote   = 500
	maxWishTitle  = 1000
	maxWishAuthor = 50
)

// wish is a book on one reader's private wishlist. It describes the book itself,
// because the library usually does not have it. BookID is the library book that
// the reader already had in another form or edition when they made the wish.
type wish struct {
	ID          string          `json:"id"`
	Rank        int             `json:"rank"`
	Form        string          `json:"form"`
	ThisEdition bool            `json:"thisEdition"`
	Title       string          `json:"title"`
	Authors     []string        `json:"authors"`
	ISBN        *string         `json:"isbn"`
	Note        string          `json:"note"`
	Provider    *string         `json:"provider"`
	Item        *googleBookItem `json:"item"`
	BookID      *string         `json:"bookId"`
	// Owned says what the library has of this book now.
	Owned *ownership `json:"owned"`
}

func (w wish) work() work {
	out := work{Title: w.Title, Authors: w.Authors}
	if w.ISBN != nil {
		out.ISBN = *w.ISBN
	}
	if w.BookID != nil {
		out.BookID = *w.BookID
	}
	return out
}

// overlaps says whether two wishes want the same thing, so that one is enough.
// A print and an ebook wish for one book are separate. So are two wishes with
// different ISBNs when either of them accepts only its own edition.
func (w wish) overlaps(other wish) bool {
	if w.Form != other.Form && w.Form != formAny && other.Form != formAny {
		return false
	}
	if (w.ThisEdition || other.ThisEdition) && w.ISBN != nil && other.ISBN != nil && *w.ISBN != *other.ISBN {
		return false
	}
	return w.work().same(other.work())
}

// work identifies a book across editions. Any field can be empty.
type work struct {
	Title   string
	Authors []string
	ISBN    string
	BookID  string
}

func titleAuthorKey(title string, authors []string) string {
	title = strings.ToLower(normalizeSpaces(title))
	if title == "" || len(authors) == 0 {
		return ""
	}
	return title + "\x00" + strings.ToLower(normalizeSpaces(authors[0]))
}

func (a work) same(b work) bool {
	if (a.ISBN != "" && a.ISBN == b.ISBN) || (a.BookID != "" && a.BookID == b.BookID) {
		return true
	}
	key := titleAuthorKey(a.Title, a.Authors)
	return key != "" && key == titleAuthorKey(b.Title, b.Authors)
}

// ownership says which forms of one book the library has. The library can hold
// a book as several entries, such as two print editions.
type ownership struct {
	Book     DuplicateCandidateBook `json:"book"`
	HasPrint bool                   `json:"hasPrint"`
	HasEbook bool                   `json:"hasEbook"`
	// SameEdition means that an entry records the wanted ISBN, in any form.
	SameEdition bool `json:"sameEdition"`
	// HasThisPrint means that the entry with the wanted ISBN is a print copy.
	HasThisPrint bool `json:"hasThisPrint"`
	// HasThisEbook means that the entry with the wanted ISBN has an ebook.
	HasThisEbook bool `json:"hasThisEbook"`
	// OtherEdition means that every print copy is known to be another edition.
	OtherEdition bool `json:"otherEdition"`
}

// bookISBNs returns the book's valid ISBNs as ISBN-13s.
func bookISBNs(book DuplicateCandidateBook) []string {
	var out []string
	for _, id := range book.Identifiers {
		if strings.HasPrefix(normalizeProviderIdentifierType(id.Type), "isbn") {
			if isbn, ok := parseISBN(id.Value); ok {
				out = append(out, isbn)
			}
		}
	}
	return out
}

func newOwnership(isbn string, books []DuplicateCandidateBook) *ownership {
	if len(books) == 0 {
		return nil
	}
	own := &ownership{}
	var exact, otherPrint *DuplicateCandidateBook
	unknownPrint := false
	for i := range books {
		book := &books[i]
		own.HasPrint = own.HasPrint || book.HasPhysicalCopy
		own.HasEbook = own.HasEbook || book.HasEbook
		isbns := bookISBNs(*book)
		switch {
		case isbn != "" && slices.Contains(isbns, isbn):
			own.HasThisPrint = own.HasThisPrint || book.HasPhysicalCopy
			own.HasThisEbook = own.HasThisEbook || book.HasEbook
			if exact == nil || (book.HasPhysicalCopy && !exact.HasPhysicalCopy) {
				exact = book
			}
		case !book.HasPhysicalCopy:
		case len(isbns) == 0 || book.HasEbook:
			// The ISBN of an entry that has both can belong to the ebook.
			unknownPrint = true
		case otherPrint == nil:
			otherPrint = book
		}
	}
	own.SameEdition = exact != nil
	own.OtherEdition = isbn != "" && otherPrint != nil && !unknownPrint && exact == nil
	switch {
	case own.OtherEdition:
		own.Book = *otherPrint
	case exact != nil:
		own.Book = *exact
	default:
		own.Book = books[0]
	}
	return own
}

// findOwned returns what the library has of each work, or nil, in order. Only
// books that the reader can see count.
func (s *Service) findOwned(ctx context.Context, userID string, works []work) ([]*ownership, error) {
	out := make([]*ownership, len(works))
	if len(works) == 0 {
		return out, nil
	}
	wantTitles := make(map[string]struct{})
	wantISBNs := make(map[string]struct{})
	wantIDs := make(map[string]struct{})
	for _, w := range works {
		if key := titleAuthorKey(w.Title, w.Authors); key != "" {
			wantTitles[key] = struct{}{}
		}
		if w.ISBN != "" {
			wantISBNs[w.ISBN] = struct{}{}
		}
		if w.BookID != "" {
			wantIDs[w.BookID] = struct{}{}
		}
	}

	byTitle := make(map[string][]string)
	byISBN := make(map[string][]string)
	visible := make(map[string]struct{})
	var ids []string
	if err := queryEach(ctx, s.db, `
		SELECT b.id, b.title, COALESCE((
			SELECT a.name FROM book_authors ba INNER JOIN authors a ON a.id = ba.author_id
			WHERE ba.book_id = b.id ORDER BY COALESCE(ba.position, 999), a.name LIMIT 1
		), '')
		FROM books b
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		ORDER BY b.created_at, b.id
	`, []any{userID}, func(rows rowScanner) error {
		var id, title, author string
		if err := rows.Scan(&id, &title, &author); err != nil {
			return err
		}
		visible[id] = struct{}{}
		key := titleAuthorKey(title, []string{author})
		if _, ok := wantTitles[key]; ok {
			byTitle[key] = append(byTitle[key], id)
			ids = append(ids, id)
		} else if _, ok := wantIDs[id]; ok {
			ids = append(ids, id)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if len(wantISBNs) > 0 {
		if err := queryEach(ctx, s.db, `
			SELECT book_id, value FROM book_identifiers
			WHERE LOWER(type) IN ('isbn', 'isbn13', 'isbn10', 'isbn_13', 'isbn_10')
		`, nil, func(rows rowScanner) error {
			var id, value string
			if err := rows.Scan(&id, &value); err != nil {
				return err
			}
			isbn, ok := parseISBN(value)
			if !ok {
				return nil
			}
			_, wanted := wantISBNs[isbn]
			_, seen := visible[id]
			if wanted && seen {
				byISBN[isbn] = append(byISBN[isbn], id)
				ids = append(ids, id)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	books, err := loadBooksForCandidates(ctx, s.db, ids)
	if err != nil {
		return nil, err
	}

	for i, w := range works {
		matched := slices.Clone(byISBN[w.ISBN])
		// Another entry can hold the other form of the book with this ISBN.
		for _, id := range byISBN[w.ISBN] {
			if key := titleAuthorKey(books[id].Title, books[id].AuthorNames); key != "" {
				matched = append(matched, byTitle[key]...)
			}
		}
		if w.BookID != "" {
			matched = append(matched, w.BookID)
		}
		matched = append(matched, byTitle[titleAuthorKey(w.Title, w.Authors)]...)
		var found []DuplicateCandidateBook
		for _, id := range dedupeStrings(matched) {
			if book, ok := books[id]; ok {
				found = append(found, book)
			}
		}
		out[i] = newOwnership(w.ISBN, found)
	}
	return out, nil
}

// loadWishes returns the reader's wishes in order, without Owned.
func loadWishes(ctx context.Context, q library.Queryable, userID string) ([]wish, error) {
	rank := 0
	return queryList(ctx, q, `
		SELECT w.id, w.form, w.this_edition, w.title, w.authors, w.isbn, w.note, w.provider, w.item, vb.book_id
		FROM wishlist_items w
		LEFT JOIN visible_books vb ON vb.book_id = w.book_id AND vb.user_id = w.user_id
		WHERE w.user_id = ?
		ORDER BY w.position, w.created_at, w.id
	`, []any{userID}, func(rows rowScanner) (wish, error) {
		rank++
		w := wish{Rank: rank}
		var authors string
		var isbn, provider, item, bookID sql.NullString
		if err := rows.Scan(&w.ID, &w.Form, &w.ThisEdition, &w.Title, &authors, &isbn, &w.Note, &provider, &item, &bookID); err != nil {
			return w, err
		}
		w.ISBN, w.Provider, w.BookID = sqlutil.NullStringPtr(isbn), sqlutil.NullStringPtr(provider), sqlutil.NullStringPtr(bookID)
		if err := json.Unmarshal([]byte(authors), &w.Authors); err != nil {
			return w, err
		}
		if item.Valid {
			if err := json.Unmarshal([]byte(item.String), &w.Item); err != nil {
				return w, err
			}
		}
		return w, nil
	})
}

func (s *Service) wishesWithOwned(ctx context.Context, userID string) ([]wish, error) {
	wishes, err := loadWishes(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	works := make([]work, len(wishes))
	for i, w := range wishes {
		works[i] = w.work()
	}
	owned, err := s.findOwned(ctx, userID, works)
	if err != nil {
		return nil, err
	}
	for i := range wishes {
		wishes[i].Owned = owned[i]
	}
	return wishes, nil
}

// wishByID returns one of the reader's wishes, or a 404 error.
func (s *Service) wishByID(ctx context.Context, userID, id string) (wish, error) {
	wishes, err := s.wishesWithOwned(ctx, userID)
	if err != nil {
		return wish{}, err
	}
	i := slices.IndexFunc(wishes, func(w wish) bool { return w.ID == id })
	if i < 0 {
		return wish{}, httpapi.NewError(http.StatusNotFound, "This book is not on your wishlist")
	}
	return wishes[i], nil
}

func writeWish(w http.ResponseWriter, item wish, created bool) {
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true, "data": map[string]any{"wish": item, "created": created},
	})
}

// GET /api/wishlist
func (s *Service) handleListWishes(w http.ResponseWriter, r *http.Request) {
	wishes, err := s.wishesWithOwned(r.Context(), httpapi.SessionFromContext(r.Context()).User.ID)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/wishlist failed", "Failed to load your wishlist", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"wishes": wishes}})
}

// wishInput is the body of POST /api/wishlist. A provider record or a library
// book can stand in for the title and authors. Rank and Note are set when Undo
// puts a wish back where it was.
type wishInput struct {
	Form        string          `json:"form"`
	ThisEdition bool            `json:"thisEdition"`
	Title       string          `json:"title"`
	Authors     []string        `json:"authors"`
	ISBN        string          `json:"isbn"`
	Note        string          `json:"note"`
	Provider    string          `json:"provider"`
	Item        *googleBookItem `json:"item"`
	BookID      string          `json:"bookId"`
	Rank        int             `json:"rank"`
}

func validateWishForm(form string, thisEdition, hasISBN bool) error {
	if form != formAny && form != formPrint && form != formEbook {
		return httpapi.NewError(http.StatusBadRequest, "Choose either, print, or ebook")
	}
	if thisEdition && !hasISBN {
		return httpapi.NewError(http.StatusBadRequest, "Only a book with an ISBN can be limited to one edition")
	}
	return nil
}

func validateWishNote(note string) error {
	if utf8.RuneCountInString(note) > maxWishNote {
		return httpapi.NewError(http.StatusBadRequest, "Use up to 500 characters for the note")
	}
	return nil
}

// POST /api/wishlist adds a book to the reader's own wishlist. A wish that
// already covers the wanted form and edition stays as it was.
func (s *Service) handleAddWish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	var in wishInput
	if err := httpapi.DecodeJSON(r, &in, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	id, created, err := s.addWish(ctx, userID, in)
	if err != nil {
		s.writeErrWithFallback(w, "POST /api/wishlist failed", "Failed to save to your wishlist", err)
		return
	}
	item, err := s.wishByID(ctx, userID, id)
	if err != nil {
		s.writeErr(w, "POST /api/wishlist read failed", err)
		return
	}
	writeWish(w, item, created)
}

func (s *Service) addWish(ctx context.Context, userID string, in wishInput) (string, bool, error) {
	isbn := ""
	if strings.TrimSpace(in.ISBN) != "" {
		var ok bool
		if isbn, ok = parseISBN(in.ISBN); !ok {
			return "", false, httpapi.NewError(http.StatusBadRequest, "This is not a valid ISBN")
		}
	}
	if in.Item != nil {
		if in.Provider != "googleBooks" && in.Provider != "hardcover" {
			return "", false, httpapi.NewError(http.StatusBadRequest, "Unknown metadata provider")
		}
		in.Title, in.Authors = in.Item.VolumeInfo.Title, in.Item.VolumeInfo.Authors
		if isbn == "" {
			for _, value := range itemISBNs(in.Item) {
				if parsed, ok := parseISBN(value); ok {
					isbn = parsed
					break
				}
			}
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()

	if in.BookID != "" {
		if err := library.AssertBookVisible(ctx, tx, userID, in.BookID); err != nil {
			return "", false, err
		}
		if in.Item == nil {
			if err := tx.QueryRowContext(ctx, `SELECT title FROM books WHERE id = ?`, in.BookID).Scan(&in.Title); err != nil {
				return "", false, err
			}
			if in.Authors, err = queryList(ctx, tx, `
				SELECT a.name FROM book_authors ba INNER JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id = ? ORDER BY COALESCE(ba.position, 999), a.name
			`, []any{in.BookID}, scanString); err != nil {
				return "", false, err
			}
		}
	}
	in.Title, in.Authors, in.Note = strings.TrimSpace(in.Title), uniqByLower(in.Authors), strings.TrimSpace(in.Note)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > maxWishTitle || len(in.Authors) > maxWishAuthor {
		return "", false, httpapi.NewError(http.StatusBadRequest, "Enter a title")
	}
	if err := validateWishForm(in.Form, in.ThisEdition, isbn != ""); err != nil {
		return "", false, err
	}
	if err := validateWishNote(in.Note); err != nil {
		return "", false, err
	}

	wishes, err := loadWishes(ctx, tx, userID)
	if err != nil {
		return "", false, err
	}
	wanted := wish{
		Form: in.Form, ThisEdition: in.ThisEdition, Title: in.Title, Authors: in.Authors,
		ISBN: optionalString(isbn), BookID: optionalString(in.BookID),
	}
	for _, other := range wishes {
		if other.overlaps(wanted) {
			return other.ID, false, nil
		}
	}
	if len(wishes) >= maxWishes {
		return "", false, httpapi.NewError(http.StatusConflict, "Your wishlist is full. Remove a book first.")
	}

	authors, err := json.Marshal(append([]string{}, in.Authors...))
	if err != nil {
		return "", false, err
	}
	var provider, item *string
	if in.Item != nil {
		raw, err := json.Marshal(in.Item)
		if err != nil {
			return "", false, err
		}
		text := string(raw)
		provider, item = &in.Provider, &text
	}
	id := uuid.NewString()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO wishlist_items
			(id, user_id, position, form, this_edition, title, authors, isbn, note, provider, item, book_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, userID, len(wishes)+1, in.Form, in.ThisEdition, in.Title, string(authors), optionalString(isbn), in.Note,
		provider, item, optionalString(in.BookID), time.Now().Unix()); err != nil {
		return "", false, err
	}
	rank := in.Rank
	if rank < 1 {
		rank = len(wishes) + 1
	}
	if err := placeWish(ctx, tx, wishes, id, rank); err != nil {
		return "", false, err
	}
	return id, true, tx.Commit()
}

// placeWish puts a wish at a rank and numbers the whole list again.
func placeWish(ctx context.Context, tx *sql.Tx, wishes []wish, id string, rank int) error {
	ids := make([]string, 0, len(wishes)+1)
	for _, w := range wishes {
		if w.ID != id {
			ids = append(ids, w.ID)
		}
	}
	ids = slices.Insert(ids, min(max(rank, 1), len(ids)+1)-1, id)
	order, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	// One statement, because a list can hold thousands of wishes.
	_, err = tx.ExecContext(ctx, `
		UPDATE wishlist_items SET position = ranked.key + 1
		FROM json_each(?) AS ranked
		WHERE wishlist_items.id = ranked.value AND wishlist_items.position <> ranked.key + 1
	`, string(order))
	return err
}

// PUT /api/wishlist/{id} changes the fields that the body has.
func (s *Service) handleUpdateWish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	id := r.PathValue("id")
	var in struct {
		Form        *string `json:"form"`
		ThisEdition *bool   `json:"thisEdition"`
		Note        *string `json:"note"`
		Rank        *int    `json:"rank"`
	}
	if err := httpapi.DecodeJSON(r, &in, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	err := func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		wishes, err := loadWishes(ctx, tx, userID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(wishes, func(w wish) bool { return w.ID == id })
		if i < 0 {
			return httpapi.NewError(http.StatusNotFound, "This book is not on your wishlist")
		}
		item := wishes[i]
		if in.Form != nil {
			item.Form = *in.Form
		}
		if in.ThisEdition != nil {
			item.ThisEdition = *in.ThisEdition
		}
		if in.Note != nil {
			item.Note = strings.TrimSpace(*in.Note)
		}
		if err := validateWishForm(item.Form, item.ThisEdition, item.ISBN != nil); err != nil {
			return err
		}
		if err := validateWishNote(item.Note); err != nil {
			return err
		}
		// Wishes that overlapped before, such as after a catalog merge, can
		// still be edited.
		if slices.ContainsFunc(wishes, func(other wish) bool {
			return other.ID != id && item.overlaps(other) && !wishes[i].overlaps(other)
		}) {
			return httpapi.NewError(http.StatusConflict, "Another wish on your list already covers this form and edition")
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE wishlist_items SET form = ?, this_edition = ?, note = ? WHERE id = ? AND user_id = ?
		`, item.Form, item.ThisEdition, item.Note, id, userID); err != nil {
			return err
		}
		if in.Rank != nil {
			if err := placeWish(ctx, tx, wishes, id, *in.Rank); err != nil {
				return err
			}
		}
		return tx.Commit()
	}()
	if err != nil {
		s.writeErrWithFallback(w, "PUT /api/wishlist/{id} failed", "Failed to save the change", err)
		return
	}
	item, err := s.wishByID(ctx, userID, id)
	if err != nil {
		s.writeErr(w, "PUT /api/wishlist/{id} read failed", err)
		return
	}
	writeWish(w, item, false)
}

// DELETE /api/wishlist/{id}
func (s *Service) handleDeleteWish(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	result, err := s.db.ExecContext(r.Context(), `
		DELETE FROM wishlist_items WHERE id = ? AND user_id = ?
	`, r.PathValue("id"), userID)
	if err != nil {
		s.writeErrWithFallback(w, "DELETE /api/wishlist/{id} failed", "Failed to remove the book", err)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		httpapi.WriteError(w, http.StatusNotFound, "This book is not on your wishlist")
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

// takeWishes removes the wishes that books this reader just added fulfil, and
// returns them so that Undo can put them back. The books are saved by now, so a
// failure is only logged: the wishlist then says that the library has the book.
// isbn is the edition in the reader's hand, which the entry might not record.
func (s *Service) takeWishes(ctx context.Context, userID, form, isbn string, bookIDs ...string) []wish {
	taken := []wish{}
	err := func() error {
		wishes, err := loadWishes(ctx, s.db, userID)
		if err != nil || len(wishes) == 0 {
			return err
		}
		books, err := loadBooksForCandidates(ctx, s.db, bookIDs)
		if err != nil {
			return err
		}
		for _, w := range wishes {
			if w.Form != formAny && w.Form != form {
				continue
			}
			for _, book := range books {
				isbns := bookISBNs(book)
				if isbn != "" {
					isbns = append(isbns, isbn)
				}
				sameEdition := w.ISBN != nil && slices.Contains(isbns, *w.ISBN)
				if !sameEdition && (w.ThisEdition || !w.work().same(work{Title: book.Title, Authors: book.AuthorNames, BookID: book.ID})) {
					continue
				}
				// A bulk change can name books that the reader cannot see.
				if visible, err := library.IsBookVisible(ctx, s.db, userID, book.ID); err != nil {
					return err
				} else if !visible {
					continue
				}
				if _, err := s.db.ExecContext(ctx, `DELETE FROM wishlist_items WHERE id = ? AND user_id = ?`, w.ID, userID); err != nil {
					return err
				}
				taken = append(taken, w)
				break
			}
		}
		return nil
	}()
	if err != nil {
		s.logger.ErrorContext(ctx, "taking books off the wishlist failed", "error", err)
	}
	return taken
}

// What a check found. A check changes nothing.
const (
	checkNew      = "new"
	checkOwned    = "owned"
	checkMaybe    = "maybe"
	checkNotFound = "not_found"
)

type checkSeries struct {
	Name   string   `json:"name"`
	Number *float64 `json:"number"`
	// Owned lists the numbers in this series that the library has.
	Owned []float64 `json:"owned"`
}

type checkResult struct {
	Outcome    string               `json:"outcome"`
	ISBN       string               `json:"isbn"`
	Provider   string               `json:"provider,omitempty"`
	Item       *googleBookItem      `json:"item,omitempty"`
	Owned      *ownership           `json:"owned,omitempty"`
	Candidates []DuplicateCandidate `json:"candidates,omitempty"`
	Series     *checkSeries         `json:"series,omitempty"`
	Wish       *wish                `json:"wish,omitempty"`
	// OtherWishForms lists the forms of the reader's other wishes for this book.
	OtherWishForms []string `json:"otherWishForms,omitempty"`
}

// GET /api/wishlist/check?isbn=
//
// Tells a reader whether the library or their wishlist has the book with this
// ISBN. It is open to every role, because it saves nothing.
func (s *Service) handleCheckISBN(w http.ResponseWriter, r *http.Request) {
	isbn, ok := parseISBN(r.URL.Query().Get("isbn"))
	if !ok {
		httpapi.WriteError(w, http.StatusBadRequest, "This is not a valid ISBN")
		return
	}
	result, err := s.checkISBN(r.Context(), httpapi.SessionFromContext(r.Context()).User.ID, isbn)
	if err != nil {
		s.writeErr(w, "GET /api/wishlist/check failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": result})
}

func (s *Service) checkISBN(ctx context.Context, userID, isbn string) (checkResult, error) {
	result := checkResult{Outcome: checkOwned, ISBN: isbn}
	wishes, err := s.wishesWithOwned(ctx, userID)
	if err != nil {
		return result, err
	}
	book := work{ISBN: isbn}
	owned, err := s.findOwned(ctx, userID, []work{book})
	if err != nil {
		return result, err
	}
	if owned[0] != nil {
		result.Owned = owned[0]
		book.BookID, book.Title, book.Authors = owned[0].Book.ID, owned[0].Book.Title, owned[0].Book.AuthorNames
	} else {
		// A saved wish has the record already, which spares the provider.
		i := slices.IndexFunc(wishes, func(w wish) bool { return w.Item != nil && w.ISBN != nil && *w.ISBN == isbn })
		if i >= 0 {
			result.Provider, result.Item = *wishes[i].Provider, wishes[i].Item
		} else if result.Provider, result.Item, err = s.lookupISBN(ctx, isbn); err != nil {
			return result, err
		}
		if result.Item == nil {
			result.Outcome = checkNotFound
			return result, nil
		}
		info := result.Item.VolumeInfo
		book.Title, book.Authors = info.Title, info.Authors
		if owned, err = s.findOwned(ctx, userID, []work{book}); err != nil {
			return result, err
		}
		if result.Owned = owned[0]; result.Owned != nil {
			book.BookID = result.Owned.Book.ID
		} else {
			result.Outcome = checkNew
			var identifiers []IdentifierInput
			for _, value := range itemISBNs(result.Item) {
				if parsed, ok := parseISBN(value); ok {
					identifiers = append(identifiers, IdentifierInput{Type: "isbn13", Value: parsed})
				}
			}
			if result.Candidates, err = FindPossibleDuplicates(ctx, s.db, userID, info.Title, strings.Join(info.Authors, ", "), identifiers, 8); err != nil {
				return result, err
			}
			if len(result.Candidates) > 0 {
				result.Outcome = checkMaybe
			}
		}
		if result.Series, err = s.checkSeries(ctx, userID, info); err != nil {
			return result, err
		}
	}
	result.Wish, result.OtherWishForms = scannedWish(wishes, book)
	return result, nil
}

// scannedWish picks the wish that a scanned book answers best, and lists the
// forms of the others. A barcode is usually on a print copy, so an ebook wish
// comes last. A wish for only another edition does not count.
func scannedWish(wishes []wish, book work) (*wish, []string) {
	var found []*wish
	for i := range wishes {
		w := &wishes[i]
		if w.work().same(book) && (!w.ThisEdition || *w.ISBN == book.ISBN) {
			found = append(found, w)
		}
	}
	if len(found) == 0 {
		return nil, nil
	}
	score := func(w *wish) int {
		n := 0
		if w.Form == formEbook {
			n += 2
		}
		if w.ISBN == nil || *w.ISBN != book.ISBN {
			n++
		}
		return n
	}
	slices.SortStableFunc(found, func(a, b *wish) int { return score(a) - score(b) })
	var others []string
	for _, w := range found[1:] {
		others = append(others, w.Form)
	}
	return found[0], others
}

func (s *Service) checkSeries(ctx context.Context, userID string, info googleVolumeInfo) (*checkSeries, error) {
	name := strings.TrimSpace(info.Series)
	if name == "" {
		return nil, nil
	}
	owned, err := queryList(ctx, s.db, `
		SELECT DISTINCT b.series_index
		FROM books b
		INNER JOIN series se ON se.id = b.series_id
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE LOWER(se.name) = LOWER(?) AND b.series_index IS NOT NULL
		ORDER BY b.series_index
	`, []any{userID, name}, func(rows rowScanner) (float64, error) {
		var n float64
		err := rows.Scan(&n)
		return n, err
	})
	if err != nil {
		return nil, err
	}
	return &checkSeries{Name: name, Number: info.SeriesIndex, Owned: owned}, nil
}
