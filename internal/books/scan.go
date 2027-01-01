package books

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

// What a scan did. Only scanAdded and scanMarked change the library.
const (
	scanAdded    = "added"
	scanMarked   = "marked"
	scanAlready  = "already"
	scanReview   = "review"
	scanNotFound = "not_found"
)

type scanResult struct {
	Outcome string                  `json:"outcome"`
	ISBN    string                  `json:"isbn"`
	Book    *DuplicateCandidateBook `json:"book,omitempty"`
	// Provider, Item, and Candidates are set for a review. The client sends the
	// item back to /api/books/metadata-import/create with the reader's decision.
	Provider   string               `json:"provider,omitempty"`
	Item       *googleBookItem      `json:"item,omitempty"`
	Candidates []DuplicateCandidate `json:"candidates,omitempty"`
	// TakenWishes left the reader's wishlist because of this scan.
	TakenWishes []wish `json:"takenWishes,omitempty"`
}

// parseISBN returns the ISBN-13 for a scanned or typed ISBN, or false when the
// input is not a valid ISBN. A scanner can append the two or five digits of the
// price barcode beside the ISBN, which are dropped.
func parseISBN(input string) (string, bool) {
	v := normalizeSearchIdentCandidate(input)
	if (len(v) == 15 || len(v) == 18) && isBookland(v) {
		v = v[:13]
	}
	switch {
	case isbn13DigitsRe.MatchString(v) && isBookland(v):
		return v, isbn13CheckDigit(v[:12]) == v[12]
	case isbn10DigitsRe.MatchString(v) && !strings.Contains(v[:9], "X"):
		if isbn10CheckDigit(v[:9]) != v[9] {
			return "", false
		}
		core := "978" + v[:9]
		return core + string(isbn13CheckDigit(core)), true
	}
	return "", false
}

func isBookland(v string) bool {
	return strings.HasPrefix(v, "978") || strings.HasPrefix(v, "979")
}

func isbn13CheckDigit(first12 string) byte {
	sum := 0
	for i, c := range first12 {
		weight := 1 + 2*(i%2)
		sum += int(c-'0') * weight
	}
	return byte('0' + (10-sum%10)%10)
}

func isbn10CheckDigit(first9 string) byte {
	sum := 0
	for i, c := range first9 {
		sum += int(c-'0') * (10 - i)
	}
	if check := (11 - sum%11) % 11; check != 10 {
		return byte('0' + check)
	}
	return 'X'
}

// isbnForms returns an ISBN-13 and, when one exists, the matching ISBN-10.
func isbnForms(isbn13 string) []string {
	if !strings.HasPrefix(isbn13, "978") {
		return []string{isbn13}
	}
	core := isbn13[3:12]
	return []string{isbn13, core + string(isbn10CheckDigit(core))}
}

// POST /api/books/scan
//
// Records that the library has a physical copy of the book with this ISBN. It
// checks the library before it asks a metadata provider, and it changes nothing
// when the book might be one that the library already has under another edition.
func (s *Service) handleScanBook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	var body struct {
		ISBN string `json:"isbn"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if err := library.RequireCatalogEditor(ctx, s.db, userID); err != nil {
		s.writeErr(w, "POST /api/books/scan auth failed", err)
		return
	}
	isbn, ok := parseISBN(body.ISBN)
	if !ok {
		httpapi.WriteError(w, http.StatusBadRequest, "This is not a valid ISBN")
		return
	}
	result, err := s.scanBook(ctx, userID, isbn)
	if err != nil {
		s.writeErr(w, "POST /api/books/scan failed", err)
		return
	}
	if result.Book != nil {
		// The change is saved, so a failed read only costs the cover.
		if loaded, err := loadBooksForCandidates(ctx, s.db, []string{result.Book.ID}); err == nil {
			if book, ok := loaded[result.Book.ID]; ok {
				result.Book = &book
			}
		}
		if result.Outcome != scanAlready {
			result.TakenWishes = s.takeWishes(ctx, userID, formPrint, isbn, result.Book.ID)
		}
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": result})
}

func (s *Service) scanBook(ctx context.Context, userID, isbn string) (scanResult, error) {
	owned, err := s.findBookByISBN(ctx, userID, isbn)
	if err != nil {
		return scanResult{}, err
	}
	if owned != nil {
		return s.markScannedBook(ctx, userID, isbn, *owned)
	}

	provider, item, err := s.lookupISBN(ctx, isbn)
	if err != nil {
		return scanResult{}, err
	}
	if item == nil {
		return scanResult{Outcome: scanNotFound, ISBN: isbn}, nil
	}

	entry := catalogEntryInput{
		Title:           strings.TrimSpace(item.VolumeInfo.Title),
		Authors:         uniqByLower(item.VolumeInfo.Authors),
		HasPhysicalCopy: true,
	}
	mergeProviderRecord(&entry, item)
	author := strings.Join(entry.Authors, ", ")
	candidates, err := FindPossibleDuplicates(ctx, s.db, userID, entry.Title, author, entry.Identifiers, 8)
	if err != nil {
		return scanResult{}, err
	}
	// Print and ebook editions rarely share an ISBN, so an identical title and
	// author is the usual sign that the library has this book.
	if len(candidates) == 1 && sameTitleAndAuthor(candidates[0].Book, entry.Title, entry.Authors) {
		return s.markScannedBook(ctx, userID, isbn, candidates[0].Book)
	}
	if len(candidates) > 0 {
		return scanResult{Outcome: scanReview, ISBN: isbn, Provider: provider, Item: item, Candidates: candidates}, nil
	}

	bookID, err := s.createCatalogEntry(ctx, userID, entry)
	if err != nil {
		return scanResult{}, err
	}
	return scanResult{Outcome: scanAdded, ISBN: isbn, Book: &DuplicateCandidateBook{ID: bookID, Title: entry.Title, HasPhysicalCopy: true}}, nil
}

// sameTitleAndAuthor compares whole titles, because the fuzzy tokens drop the
// single digits that tell volumes apart.
func sameTitleAndAuthor(book DuplicateCandidateBook, title string, authors []string) bool {
	if len(book.AuthorNames) == 0 || len(authors) == 0 {
		return false
	}
	fold := func(v string) string { return strings.ToLower(normalizeSpaces(v)) }
	return fold(book.Title) == fold(title) && fold(book.AuthorNames[0]) == fold(authors[0])
}

// findBookByISBN returns the visible book with this ISBN, or nil. When several
// books share it, one that already has a physical copy wins.
func (s *Service) findBookByISBN(ctx context.Context, userID, isbn string) (*DuplicateCandidateBook, error) {
	forms := isbnForms(isbn)
	var found *DuplicateCandidateBook
	err := queryEach(ctx, s.db, `
		SELECT b.id, b.title, b.has_physical_copy
		FROM book_identifiers bi
		INNER JOIN books b ON b.id = bi.book_id
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE LOWER(bi.type) IN ('isbn', 'isbn13', 'isbn10', 'isbn_13', 'isbn_10')
		  AND UPPER(REPLACE(REPLACE(bi.value, '-', ''), ' ', '')) IN (?, ?)
		ORDER BY b.has_physical_copy DESC, b.created_at, b.id
		LIMIT 1
	`, []any{userID, forms[0], forms[len(forms)-1]}, func(rows rowScanner) error {
		found = &DuplicateCandidateBook{}
		return rows.Scan(&found.ID, &found.Title, &found.HasPhysicalCopy)
	})
	return found, err
}

func (s *Service) markScannedBook(ctx context.Context, userID, isbn string, book DuplicateCandidateBook) (scanResult, error) {
	result := scanResult{Outcome: scanAlready, ISBN: isbn, Book: &book}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := library.AssertBookEditor(ctx, tx, userID, book.ID); err != nil {
		return result, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE books SET has_physical_copy = 1 WHERE id = ? AND has_physical_copy = 0`, book.ID)
	if err != nil {
		return result, err
	}
	if changed, _ := res.RowsAffected(); changed > 0 {
		result.Outcome = scanMarked
	}
	return result, tx.Commit()
}

// maxMatchItems covers both providers' result lists.
const maxMatchItems = 100

// POST /api/books/metadata/matches
//
// Reports which provider records describe a book that the library already has.
// The response lists a book or null for each item, in order. Similar titles are
// left out, because adding one of those opens a review.
func (s *Service) handleMetadataMatches(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	var body struct {
		Items []googleVolumeInfo `json:"items"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if len(body.Items) > maxMatchItems {
		httpapi.WriteError(w, http.StatusBadRequest, "Too many items")
		return
	}
	if err := library.RequireCatalogEditor(ctx, s.db, userID); err != nil {
		s.writeErr(w, "POST /api/books/metadata/matches auth failed", err)
		return
	}
	matches := make([]*DuplicateCandidateBook, len(body.Items))
	for i, vi := range body.Items {
		var identifiers []IdentifierInput
		for _, id := range vi.IndustryIdentifiers {
			identifiers = append(identifiers, IdentifierInput{Type: normalizeProviderIdentifierType(id.Type), Value: id.Identifier})
		}
		candidates, err := FindPossibleDuplicates(ctx, s.db, userID, vi.Title, strings.Join(vi.Authors, ", "), identifiers, 8)
		if err != nil {
			s.writeErr(w, "POST /api/books/metadata/matches failed", err)
			return
		}
		for _, c := range candidates {
			if c.MatchType == "identifier" || sameTitleAndAuthor(c.Book, vi.Title, vi.Authors) {
				matches[i] = &c.Book
				break
			}
		}
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"matches": matches}})
}

// lookupISBN asks the default provider for the edition with this ISBN, and then
// the other provider when the default one has no record of it. It returns the
// provider that the item came from, or a nil item when neither has a record.
func (s *Service) lookupISBN(ctx context.Context, isbn string) (string, *googleBookItem, error) {
	provider := s.getDefaultMetadataProvider(ctx)
	item, err := s.lookupISBNWith(ctx, provider, isbn)
	if err != nil || item != nil {
		return provider, item, err
	}

	other := "hardcover"
	if provider == "hardcover" {
		other = "googleBooks" // It works without an API key.
	} else if token, err := s.getHardcoverToken(ctx); err != nil || token == "" {
		return provider, nil, err
	}
	item, err = s.lookupISBNWith(ctx, other, isbn)
	if err != nil {
		// The default provider did answer, so the result is still "not found".
		// An anonymous Google Books quota that ran out must not break scanning.
		s.logger.WarnContext(ctx, "Fallback ISBN lookup failed", "provider", other, "error", err)
		return provider, nil, nil
	}
	if item == nil {
		return provider, nil, nil
	}
	return other, item, nil
}

// lookupISBNWith asks one provider for the edition with this ISBN. It returns
// nil when the provider has no record of it. Providers can match the number
// elsewhere in a record, so a record that lists only other ISBNs is not
// accepted. The returned item always carries the scanned ISBN.
func (s *Service) lookupISBNWith(ctx context.Context, provider, isbn string) (*googleBookItem, error) {
	forms := isbnForms(isbn)
	matches := func(listed []string) bool {
		return len(listed) == 0 || slices.ContainsFunc(listed, func(v string) bool {
			return slices.Contains(forms, strings.ToUpper(nonISBNRe.ReplaceAllString(v, "")))
		})
	}

	var item *googleBookItem
	if provider == "hardcover" {
		docs, err := s.searchHardcoverDocuments(ctx, isbn)
		if err != nil {
			return nil, err
		}
		for _, doc := range docs {
			// This is a text search, so a hit without ISBNs proves nothing.
			if listed := toStringSlice(doc["isbns"]); len(listed) > 0 && matches(listed) {
				item = hardcoverItem(doc)
				break
			}
		}
	} else {
		raw, err := s.fetchGoogleBooksVolumes(ctx, "isbn:"+isbn, 5)
		if err != nil {
			return nil, err
		}
		var response struct {
			Items []googleBookItem `json:"items"`
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			return nil, httpapi.NewError(http.StatusBadGateway, "Failed to fetch metadata from Google Books.")
		}
		for i := range response.Items {
			if matches(itemISBNs(&response.Items[i])) {
				item = &response.Items[i]
				break
			}
		}
	}
	if item == nil || strings.TrimSpace(item.VolumeInfo.Title) == "" {
		return nil, nil
	}
	item.setISBN(isbn)
	return item, nil
}

// setISBN records the scanned ISBN, which a provider record can lack.
func (item *googleBookItem) setISBN(isbn13 string) {
	ids := slices.DeleteFunc(slices.Clone(item.VolumeInfo.IndustryIdentifiers), func(id googleIdentifier) bool {
		return normalizeProviderIdentifierType(id.Type) == "isbn13"
	})
	item.VolumeInfo.IndustryIdentifiers = append([]googleIdentifier{{Type: "ISBN_13", Identifier: isbn13}}, ids...)
}

func itemISBNs(item *googleBookItem) []string {
	var out []string
	for _, id := range item.VolumeInfo.IndustryIdentifiers {
		if strings.HasPrefix(normalizeProviderIdentifierType(id.Type), "isbn") {
			out = append(out, id.Identifier)
		}
	}
	return out
}

// searchHardcoverDocuments returns one document for each hit, or nil for a hit
// that has none.
func (s *Service) searchHardcoverDocuments(ctx context.Context, query string) ([]map[string]any, error) {
	token, err := s.getHardcoverToken(ctx)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, httpapi.NewError(http.StatusPreconditionFailed, "Hardcover token is not configured. Set it in Admin Settings → Metadata.")
	}
	parsed, err := s.queryHardcoverRaw(ctx, token, query, "delb/HardcoverMetadataProxy")
	if err != nil {
		var httpErr *httpapi.HTTPError
		if errors.As(err, &httpErr) {
			return nil, httpErr
		}
		return nil, httpapi.NewError(http.StatusBadGateway, "Failed to fetch metadata from Hardcover.")
	}
	var docs []map[string]any
	for _, hit := range hardcoverHits(parsed) {
		docs = append(docs, hardcoverHitDocument(hit))
	}
	return docs, nil
}
