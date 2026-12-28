package books

import (
	"cmp"
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"golang.org/x/text/unicode/norm"
)

// similarNameKinds are the kinds that the Similar names page lists, in page
// order.
var similarNameKinds = [...]entityKind{entityAuthors, entitySeries, entityPublishers}

var (
	personSuffixes     = wordSet("jr sr ii iii iv phd md")
	leadingArticles    = wordSet("the a an")
	publisherEndings   = wordSet("ltd limited inc incorporated llc plc co company corp corporation gmbh books press publishing publishers publisher publications")
	seriesEndings      = wordSet("series")
	apostropheReplacer = strings.NewReplacer("'", "", "’", "", "‘", "", "&", " and ", "+", " and ")
)

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for word := range strings.FieldsSeq(words) {
		set[word] = true
	}
	return set
}

// nameWords splits a name into lowercase words without punctuation. Accents on
// Latin letters are dropped, because they are often missing from metadata.
func nameWords(name string) []string {
	var b strings.Builder
	var base rune
	for _, r := range norm.NFKD.String(apostropheReplacer.Replace(name)) {
		switch {
		case unicode.IsMark(r):
			if !unicode.Is(unicode.Latin, base) {
				b.WriteRune(r)
			}
			continue
		case unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteByte(' ')
		}
		base = r
	}
	return strings.Fields(b.String())
}

// authorWords puts "Oldacre, Maren" in reading order and splits joined
// initials, so that "JT Vance" and "J. T. Vance" have the same words.
func authorWords(name string) []string {
	parts := strings.Split(name, ",")
	if len(parts) > 1 {
		second := nameWords(parts[1])
		if len(second) > 0 && !personSuffixes[second[0]] {
			parts[0], parts[1] = parts[1], parts[0]
		}
	}
	fields := strings.Fields(strings.Join(parts, " "))
	mixedCase := strings.ToUpper(name) != name
	var words []string
	for i, field := range fields {
		found := nameWords(field)
		if mixedCase && i < len(fields)-1 && len(found) == 1 && len(found[0]) <= 3 &&
			!personSuffixes[found[0]] && strings.ToUpper(field) == field {
			found = strings.Split(found[0], "")
		}
		words = append(words, found...)
	}
	return words
}

// titleWords drops a leading article and the last words that do not identify
// the name, but always keeps one word.
func titleWords(name string, endings map[string]bool) []string {
	words := nameWords(name)
	if len(words) > 1 && leadingArticles[words[0]] {
		words = words[1:]
	}
	for len(words) > 1 && endings[words[len(words)-1]] {
		words = words[:len(words)-1]
	}
	// "Finch & Co" leaves the "and" behind.
	if len(words) > 1 && words[len(words)-1] == "and" {
		words = words[:len(words)-1]
	}
	return words
}

func similarWords(kind entityKind, name string) []string {
	switch kind {
	case entityAuthors:
		return authorWords(name)
	case entityPublishers:
		return titleWords(name, publisherEndings)
	default:
		return titleWords(name, seriesEndings)
	}
}

// similarAuthors compares two names with the same last word. The given names
// must agree from the first one on: an initial agrees with a name that starts
// with it, and either name can leave out middle names.
func similarAuthors(a, b []string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if slices.Equal(a, b) {
		return true
	}
	if len(a) < 2 || a[len(a)-1] != b[len(b)-1] || !sameGivenName(a[0], b[0]) {
		return false
	}
	a, b = a[1:len(a)-1], b[1:len(b)-1]
	for _, word := range b {
		if len(a) > 0 && sameGivenName(a[0], word) {
			a = a[1:]
		}
	}
	return len(a) == 0
}

func sameGivenName(a, b string) bool {
	if a == b {
		return true
	}
	if utf8.RuneCountInString(a) > 1 {
		a, b = b, a
	}
	return utf8.RuneCountInString(a) == 1 && strings.HasPrefix(b, a)
}

// similarName is one name in a group, with the number of its books.
type similarName struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BookCount int    `json:"bookCount"`
	words     []string
}

type similarNameGroup struct {
	Kind  entityKind    `json:"kind"`
	Names []similarName `json:"names"`
}

type namePair [2]string

func newNamePair(a, b string) namePair {
	return namePair{min(a, b), max(a, b)}
}

// groupSimilarNames puts names in one group only when every two of them are
// alike and nobody dismissed that pair. "M. Oldacre" therefore never joins
// "Maren Oldacre" and "Mark Oldacre" into one group. The first name in each
// group is the suggestion to keep.
func groupSimilarNames(kind entityKind, names []similarName, dismissed map[namePair]bool) []similarNameGroup {
	alike := func(a, b similarName) bool {
		return !dismissed[newNamePair(a.ID, b.ID)] &&
			(kind != entityAuthors || similarAuthors(a.words, b.words))
	}
	// Only names in the same bucket can be alike.
	buckets := map[string][]similarName{}
	for _, name := range names {
		name.words = similarWords(kind, name.Name)
		if len(name.words) == 0 {
			continue
		}
		key := strings.Join(name.words, " ")
		if kind == entityAuthors {
			key = name.words[len(name.words)-1]
		}
		buckets[key] = append(buckets[key], name)
	}

	groups := []similarNameGroup{}
	for _, bucket := range buckets {
		// Full names come first, so that initials join the best match.
		slices.SortFunc(bucket, func(a, b similarName) int {
			return cmp.Or(
				cmp.Compare(len(strings.Join(b.words, "")), len(strings.Join(a.words, ""))),
				cmp.Compare(b.BookCount, a.BookCount),
				cmp.Compare(a.ID, b.ID),
			)
		})
		var found [][]similarName
		for _, name := range bucket {
			i := slices.IndexFunc(found, func(group []similarName) bool {
				return !slices.ContainsFunc(group, func(other similarName) bool { return !alike(name, other) })
			})
			if i < 0 {
				found = append(found, []similarName{name})
			} else {
				found[i] = append(found[i], name)
			}
		}
		for _, group := range found {
			if len(group) < 2 {
				continue
			}
			slices.SortFunc(group, func(a, b similarName) int {
				return cmp.Or(
					cmp.Compare(b.BookCount, a.BookCount),
					cmp.Compare(strings.Count(a.Name, ","), strings.Count(b.Name, ",")),
					cmp.Compare(len(b.Name), len(a.Name)),
					cmp.Compare(a.Name, b.Name),
				)
			})
			groups = append(groups, similarNameGroup{Kind: kind, Names: group})
		}
	}
	slices.SortFunc(groups, func(a, b similarNameGroup) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Names[0].Name), strings.ToLower(b.Names[0].Name)),
			cmp.Compare(a.Names[0].ID, b.Names[0].ID),
		)
	})
	return groups
}

// GET /api/settings/admin/similar-names
func (s *Service) handleListSimilarNames(w http.ResponseWriter, r *http.Request) {
	user := httpapi.SessionFromContext(r.Context()).User
	if !library.IsAdminRole(user.Role) {
		httpapi.WriteError(w, http.StatusForbidden, "Forbidden")
		return
	}
	groups, err := s.listSimilarNames(r.Context(), user.ID)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/settings/admin/similar-names failed", "Failed to load similar names", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"groups": groups},
	})
}

func (s *Service) listSimilarNames(ctx context.Context, userID string) ([]similarNameGroup, error) {
	groups := []similarNameGroup{}
	for _, kind := range similarNameKinds {
		dismissed := map[namePair]bool{}
		if err := queryEach(ctx, s.db, `SELECT first_id, second_id FROM dismissed_similar_names WHERE kind = ?`, []any{string(kind)}, func(rows rowScanner) error {
			var pair namePair
			err := rows.Scan(&pair[0], &pair[1])
			dismissed[pair] = true
			return err
		}); err != nil {
			return nil, err
		}
		cfg := entityConfigs[kind]
		_, join, ref := cfg.bookJoin()
		names, err := queryList(ctx, s.db, `
			SELECT e.id, e.name, count(DISTINCT b.id)
			FROM books b `+join+` JOIN `+cfg.table+` e ON e.id = `+ref+`
			JOIN visible_books vb ON vb.book_id = b.id
			WHERE vb.user_id = ?
			GROUP BY e.id, e.name
		`, []any{userID}, func(rows rowScanner) (similarName, error) {
			var name similarName
			err := rows.Scan(&name.ID, &name.Name, &name.BookCount)
			return name, err
		})
		if err != nil {
			return nil, err
		}
		groups = append(groups, groupSimilarNames(kind, names, dismissed)...)
	}
	return groups, nil
}

// maxDismissedNames bounds one request. It writes a row for every pair.
const maxDismissedNames = 100

// POST /api/settings/admin/similar-names/dismiss records that names are not
// the same. With id, only the pairs that include that name are recorded.
func (s *Service) handleDismissSimilarNames(w http.ResponseWriter, r *http.Request) {
	user := httpapi.SessionFromContext(r.Context()).User
	if !library.IsAdminRole(user.Role) {
		httpapi.WriteError(w, http.StatusForbidden, "Forbidden")
		return
	}
	var body struct {
		Kind entityKind `json:"kind"`
		IDs  []string   `json:"ids"`
		ID   string     `json:"id"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	slices.Sort(body.IDs)
	body.IDs = slices.Compact(body.IDs)
	if !slices.Contains(similarNameKinds[:], body.Kind) || len(body.IDs) < 2 || len(body.IDs) > maxDismissedNames ||
		(body.ID != "" && !slices.Contains(body.IDs, body.ID)) {
		httpapi.WriteError(w, http.StatusBadRequest, "Choose two or more names of the same kind")
		return
	}
	if err := dismissSimilarNames(r.Context(), s.db, body.Kind, body.IDs, body.ID); err != nil {
		s.writeErr(w, "POST /api/settings/admin/similar-names/dismiss failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

func dismissSimilarNames(ctx context.Context, db *sql.DB, kind entityKind, ids []string, only string) error {
	table := entityConfigs[kind].table
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Names also go away when their last book does, which leaves pairs behind.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM dismissed_similar_names WHERE kind = ?
			AND (first_id NOT IN (SELECT id FROM `+table+`) OR second_id NOT IN (SELECT id FROM `+table+`))
	`, string(kind)); err != nil {
		return err
	}
	in := sqlutil.Placeholders(len(ids))
	args := []any{string(kind), time.Now().UTC().Unix()}
	for range 2 {
		for _, id := range ids {
			args = append(args, id)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO dismissed_similar_names (kind, first_id, second_id, created_at)
		SELECT ?, a.id, b.id, ? FROM `+table+` a JOIN `+table+` b ON a.id < b.id
		WHERE a.id IN (`+in+`) AND b.id IN (`+in+`) AND (? = '' OR ? IN (a.id, b.id))
		ON CONFLICT DO NOTHING
	`, append(args, only, only)...); err != nil {
		return err
	}
	return tx.Commit()
}

// moveDismissedNames keeps the answers about a merged name: whatever it was
// not the same as, the destination is not the same as either.
func moveDismissedNames(ctx context.Context, tx *sql.Tx, kind entityKind, sourceID, targetID string) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO dismissed_similar_names (kind, first_id, second_id, created_at)
		SELECT kind, min(other, ?), max(other, ?), created_at FROM (
			SELECT kind, created_at, CASE WHEN first_id = ? THEN second_id ELSE first_id END AS other
			FROM dismissed_similar_names WHERE kind = ? AND ? IN (first_id, second_id)
		) WHERE other <> ?
		ON CONFLICT DO NOTHING
	`, targetID, targetID, sourceID, string(kind), sourceID, targetID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM dismissed_similar_names WHERE kind = ? AND ? IN (first_id, second_id)`, string(kind), sourceID)
	return err
}
