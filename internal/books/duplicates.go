package books

import (
	"context"
	"database/sql"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
)

const FuzzyDuplicateThreshold = 0.82

// candidateLoadBatch keeps an IN list below SQLite's bound parameter limit.
const candidateLoadBatch = 500

var (
	nonISBNRe    = regexp.MustCompile(`[^0-9xX]`)
	apostropheRe = regexp.MustCompile(`['’]`)
	nonAlnumSpRe = regexp.MustCompile(`[^a-z0-9\s]`)
	dupStopWords = map[string]struct{}{"the": {}, "a": {}, "an": {}, "and": {}, "of": {}, "to": {}}
)

type IdentifierInput struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type DuplicateCandidateBook struct {
	ID             string            `json:"id"`
	Title          string            `json:"title"`
	CoverImagePath *string           `json:"coverImagePath"`
	UpdatedAt      *string           `json:"updatedAt"`
	AuthorNames    []string          `json:"authorNames"`
	Identifiers    []IdentifierInput `json:"identifiers"`
	// HasPhysicalCopy lets a review tell whether marking the book changes it.
	HasPhysicalCopy bool `json:"hasPhysicalCopy"`
	HasEbook        bool `json:"hasEbook"`
}

type DuplicateCandidate struct {
	MatchType string                 `json:"matchType"`
	Score     float64                `json:"score"`
	Book      DuplicateCandidateBook `json:"book"`
}

func normalizeDuplicateIdentifierValue(identType, value string) string {
	t := strings.ToLower(strings.TrimSpace(identType))
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	switch t {
	case "isbn", "isbn10", "isbn13", "isbn_10", "isbn_13":
		return strings.ToUpper(nonISBNRe.ReplaceAllString(v, ""))
	default:
		return strings.ToLower(v)
	}
}

func FuzzyTokens(input string) []string {
	s := strings.ToLower(normalizeSpaces(input))
	s = apostropheRe.ReplaceAllString(s, "")
	s = nonAlnumSpRe.ReplaceAllString(s, " ")
	parts := strings.Fields(s)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) < 2 {
			continue
		}
		if _, stop := dupStopWords[p]; stop {
			continue
		}
		out = append(out, p)
	}
	return out
}

// mainTitle returns the title without a subtitle that follows a colon.
func mainTitle(title string) string {
	main, _, found := strings.Cut(title, ":")
	if !found || len(FuzzyTokens(main)) == 0 {
		return title
	}
	return strings.TrimSpace(main)
}

func FuzzySeedToken(titleTokens []string) string {
	for _, t := range titleTokens {
		if len(t) >= 3 {
			return t
		}
	}
	if len(titleTokens) > 0 {
		return titleTokens[0]
	}
	return ""
}

func jaccardScore(a, b []string) float64 {
	sa := make(map[string]struct{}, len(a))
	for _, x := range a {
		sa[x] = struct{}{}
	}
	sb := make(map[string]struct{}, len(b))
	for _, x := range b {
		sb[x] = struct{}{}
	}
	if len(sa) == 0 && len(sb) == 0 {
		return 1
	}
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	inter := 0
	for k := range sa {
		if _, ok := sb[k]; ok {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union <= 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func FuzzyTitleAuthorScore(titleA, authorA, titleB, authorB []string) float64 {
	ts := jaccardScore(titleA, titleB)
	as := jaccardScore(authorA, authorB)
	score := 0.75*ts + 0.25*as
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

func loadBooksForCandidates(ctx context.Context, db *sql.DB, bookIDs []string) (map[string]DuplicateCandidateBook, error) {
	ids := dedupeStrings(bookIDs)
	out := make(map[string]DuplicateCandidateBook, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	ph := sqlutil.Placeholders(len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	if err := queryEach(ctx, db, `
		SELECT id, title, cover_image_path, updated_at, has_physical_copy,
			EXISTS (SELECT 1 FROM book_files bf WHERE bf.book_id = books.id)
		FROM books
		WHERE id IN (`+ph+`)
	`, args, func(rows rowScanner) error {
		var (
			id, title string
			cover     sql.NullString
			updatedAt sql.NullInt64
			physical  bool
			ebook     bool
		)
		if err := rows.Scan(&id, &title, &cover, &updatedAt, &physical, &ebook); err != nil {
			return err
		}
		out[id] = DuplicateCandidateBook{
			ID:             id,
			Title:          title,
			CoverImagePath: sqlutil.NullStringPtr(cover),
			UpdatedAt:      formatNullUnixSecISO(updatedAt),
			AuthorNames:    make([]string, 0),
			Identifiers:    make([]IdentifierInput, 0),

			HasPhysicalCopy: physical,
			HasEbook:        ebook,
		}
		return nil
	}); err != nil {
		return nil, err
	}

	if err := queryEach(ctx, db, `
		SELECT ba.book_id, a.name
		FROM book_authors ba
		INNER JOIN authors a ON a.id = ba.author_id
		WHERE ba.book_id IN (`+ph+`)
		ORDER BY COALESCE(ba.position, 999) ASC, a.name ASC
	`, args, func(rows rowScanner) error {
		var bid, name string
		if err := rows.Scan(&bid, &name); err != nil {
			return err
		}
		if b, ok := out[bid]; ok {
			b.AuthorNames = append(b.AuthorNames, name)
			out[bid] = b
		}
		return nil
	}); err != nil {
		return nil, err
	}

	if err := queryEach(ctx, db, `
		SELECT book_id, type, value
		FROM book_identifiers
		WHERE book_id IN (`+ph+`)
		ORDER BY type ASC, value ASC
	`, args, func(rows rowScanner) error {
		var bid, typ, val string
		if err := rows.Scan(&bid, &typ, &val); err != nil {
			return err
		}
		if b, ok := out[bid]; ok {
			b.Identifiers = append(b.Identifiers, IdentifierInput{Type: typ, Value: val})
			out[bid] = b
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return out, nil
}

// FindPossibleDuplicates mirrors server/utils/books/duplicates.ts findPossibleDuplicates.
func FindPossibleDuplicates(ctx context.Context, db *sql.DB, userID, title, author string, identifiers []IdentifierInput, maxCandidates int) ([]DuplicateCandidate, error) {
	if userID == "" {
		return nil, nil
	}
	if maxCandidates < 1 {
		maxCandidates = 8
	}
	if maxCandidates > 25 {
		maxCandidates = 25
	}

	titleNorm := normalizeSpaces(title)
	authorNorm := normalizeSpaces(author)
	candidates := make([]DuplicateCandidate, 0)
	seen := make(map[string]struct{})

	// 1. Identifier matches
	for _, ident := range identifiers {
		if len(candidates) >= maxCandidates {
			break
		}
		t := strings.ToLower(normalizeSpaces(ident.Type))
		valNorm := normalizeDuplicateIdentifierValue(ident.Type, ident.Value)
		if t == "" || valNorm == "" {
			continue
		}
		var matchedIDs []string
		if err := queryEach(ctx, db, `
			SELECT bi.book_id, bi.value
			FROM book_identifiers bi
			INNER JOIN books b ON b.id = bi.book_id
			INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
			WHERE bi.type = ?
			ORDER BY bi.book_id
		`, []any{userID, t}, func(rows rowScanner) error {
			var bid, val string
			if err := rows.Scan(&bid, &val); err != nil {
				return err
			}
			if _, ok := seen[bid]; ok || len(candidates)+len(matchedIDs) >= maxCandidates {
				return nil
			}
			if normalizeDuplicateIdentifierValue(t, val) == valNorm {
				matchedIDs = append(matchedIDs, bid)
			}
			return nil
		}); err != nil {
			return nil, err
		}
		bookMap, err := loadBooksForCandidates(ctx, db, matchedIDs)
		if err != nil {
			return nil, err
		}
		for _, id := range matchedIDs {
			b, ok := bookMap[id]
			if !ok {
				continue
			}
			seen[id] = struct{}{}
			candidates = append(candidates, DuplicateCandidate{
				MatchType: "identifier",
				Score:     1,
				Book:      b,
			})
		}
	}

	if len(candidates) >= maxCandidates {
		return candidates, nil
	}

	// 2. Fuzzy title + author
	titleTokens := FuzzyTokens(titleNorm)
	authorTokens := FuzzyTokens(authorNorm)
	seed := FuzzySeedToken(titleTokens)
	if seed == "" {
		return candidates, nil
	}
	likeArg := "%" + strings.ToLower(seed) + "%"
	// One edition often has a subtitle that the other lacks. Two different
	// subtitles stay apart, because a series can share the main title.
	titleMain := mainTitle(titleNorm)
	titleMainTokens := FuzzyTokens(titleMain)
	score := func(bookTitle string, bookAuthor []string) float64 {
		bookTokens := FuzzyTokens(bookTitle)
		sc := FuzzyTitleAuthorScore(titleTokens, authorTokens, bookTokens, bookAuthor)
		if titleMain != titleNorm {
			sc = max(sc, FuzzyTitleAuthorScore(titleMainTokens, authorTokens, bookTokens, bookAuthor))
		}
		if main := mainTitle(bookTitle); main != bookTitle {
			sc = max(sc, FuzzyTitleAuthorScore(titleTokens, authorTokens, FuzzyTokens(main), bookAuthor))
		}
		return sc
	}

	// Check every visible title that has the seed word, but load only the books
	// that could reach the threshold if their authors matched.
	var candIDs []string
	if err := queryEach(ctx, db, `
		SELECT b.id, b.title
		FROM books b
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE LOWER(b.title) LIKE ?
		ORDER BY b.id
	`, []any{userID, likeArg}, func(rows rowScanner) error {
		var id, bookTitle string
		if err := rows.Scan(&id, &bookTitle); err != nil {
			return err
		}
		if _, ok := seen[id]; !ok && score(bookTitle, authorTokens) >= FuzzyDuplicateThreshold {
			candIDs = append(candIDs, id)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	bookMap := make(map[string]DuplicateCandidateBook, len(candIDs))
	for ids := range slices.Chunk(candIDs, candidateLoadBatch) {
		loaded, err := loadBooksForCandidates(ctx, db, ids)
		if err != nil {
			return nil, err
		}
		maps.Copy(bookMap, loaded)
	}
	var scored []DuplicateCandidate
	for _, id := range candIDs {
		b, ok := bookMap[id]
		if !ok {
			continue
		}
		sc := score(b.Title, FuzzyTokens(strings.Join(b.AuthorNames, " ")))
		if sc >= FuzzyDuplicateThreshold {
			scored = append(scored, DuplicateCandidate{
				MatchType: "fuzzy",
				Score:     sc,
				Book:      b,
			})
		}
	}
	// Equal scores put the same full title first, then keep the ID order.
	sameTitle := func(c DuplicateCandidate) bool {
		return strings.EqualFold(normalizeSpaces(c.Book.Title), titleNorm)
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		return sameTitle(scored[i]) && !sameTitle(scored[j])
	})
	for _, c := range scored {
		if len(candidates) >= maxCandidates {
			break
		}
		seen[c.Book.ID] = struct{}{}
		candidates = append(candidates, c)
	}
	return candidates, nil
}
