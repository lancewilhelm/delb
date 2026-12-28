package books

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

// noneValue selects books without a value, such as books in no series.
const noneValue = "none"

// maxFilterValues limits the values of one filter in a request.
const maxFilterValues = 200

// lengthBuckets are the page counts that the length filter offers.
var lengthBuckets = []struct{ value, where string }{
	{"short", "b.pages > 0 AND b.pages < 250"},
	{"medium", "b.pages >= 250 AND b.pages < 400"},
	{"long", "b.pages >= 400"},
	{noneValue, "coalesce(b.pages, 0) <= 0"},
}

var fileFormats = []string{"epub", "pdf", "mobi", "azw3", "cbz"}

// entityFilterKinds are the catalog entities that books can be filtered by.
// Each kind is also the name of its query parameter.
var entityFilterKinds = []entityKind{entityGenres, entityTags, entityAuthors, entitySeries}

// bookFilters are the filters of GET /api/books. Values of one filter are
// alternatives, and a book must match every filter that is set.
type bookFilters struct {
	statuses, files, lengths   []string
	entities                   map[entityKind][]string
	physical, audiobook        *int
	title, search, shelfID     string
	addedStart, addedEnd       *int64
	finishedStart, finishedEnd *int64
}

func filterValues(q url.Values, key string) ([]string, error) {
	var out []string
	for _, value := range strings.Split(q.Get(key), ",") {
		if value = strings.TrimSpace(value); value != "" && !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	if len(out) > maxFilterValues {
		return nil, httpapi.NewError(http.StatusBadRequest, "Too many values in the "+key+" filter")
	}
	return out, nil
}

// fixedFilterValues reads a filter whose values are known in advance.
func fixedFilterValues(q url.Values, key string, allowed []string) ([]string, error) {
	values, err := filterValues(q, key)
	if err != nil {
		return nil, err
	}
	for _, value := range values {
		if !slices.Contains(allowed, value) {
			return nil, httpapi.NewError(http.StatusBadRequest, "Invalid "+key+" filter. Expected one of: "+strings.Join(allowed, ", "))
		}
	}
	return values, nil
}

func parseBookFilters(q url.Values) (bookFilters, error) {
	f := bookFilters{
		entities:      map[entityKind][]string{},
		title:         strings.TrimSpace(q.Get("title")),
		search:        strings.TrimSpace(q.Get("search")),
		shelfID:       q.Get("shelfId"),
		addedStart:    parseYMDLocalBounds(q.Get("addedStart"), false),
		addedEnd:      parseYMDLocalBounds(q.Get("addedEnd"), true),
		finishedStart: parseYMDLocalBounds(q.Get("finishedStart"), false),
		finishedEnd:   parseYMDLocalBounds(q.Get("finishedEnd"), true),
	}
	var err error
	if f.statuses, err = fixedFilterValues(q, "status", append(slices.Clone(userBookStatuses), noneValue)); err != nil {
		return f, err
	}
	if f.files, err = fixedFilterValues(q, "files", append([]string{"has", noneValue}, fileFormats...)); err != nil {
		return f, err
	}
	lengths := make([]string, len(lengthBuckets))
	for i, bucket := range lengthBuckets {
		lengths[i] = bucket.value
	}
	if f.lengths, err = fixedFilterValues(q, "lengths", lengths); err != nil {
		return f, err
	}
	for _, kind := range entityFilterKinds {
		if f.entities[kind], err = filterValues(q, string(kind)); err != nil {
			return f, err
		}
	}
	if f.physical, err = parseCopyFilterParam(q.Get("physical"), "physical"); err != nil {
		return f, err
	}
	f.audiobook, err = parseCopyFilterParam(q.Get("audiobook"), "audiobook")
	return f, err
}

// requestBookFilters reads the filters of a request and checks that the reader
// owns the Shelf in them.
func (s *Service) requestBookFilters(r *http.Request, userID string) (bookFilters, error) {
	f, err := parseBookFilters(r.URL.Query())
	if err != nil || f.shelfID == "" {
		return f, err
	}
	var existing string
	err = s.db.QueryRowContext(r.Context(), `
		SELECT id FROM personal_shelves WHERE id = ? AND owner_id = ? LIMIT 1
	`, f.shelfID, userID).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return f, httpapi.NewError(http.StatusNotFound, "Shelf not found")
	}
	return f, err
}

// sql returns the joins and conditions that select the matching books b that
// the reader can see, with the arguments for both in order. It leaves out the
// filter named skip, so that a facet can count the alternatives to its own
// values. withFinished joins the reader's finish dates as fin.
func (f bookFilters) sql(userID, skip string, withFinished bool) (joins string, args []any, where []string) {
	joins = " INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ? "
	args = []any{userID}
	statuses := f.statuses
	if skip == "status" {
		statuses = nil
	}
	if len(statuses) > 0 {
		joins += " LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = ? "
		args = append(args, userID)
	}
	if withFinished || f.finishedStart != nil || f.finishedEnd != nil {
		joins += FinishedJoinSQL
		args = append(args, userID)
	}

	and := func(condition string, values ...any) {
		where = append(where, condition)
		args = append(args, values...)
	}
	// anyOf combines alternatives. in is the condition for values that are not
	// special, and special maps the others to their own condition.
	anyOf := func(values []string, in func(placeholders string) string, special map[string]string) {
		var alternatives []string
		var plain []any
		for _, value := range values {
			if condition, ok := special[value]; ok {
				alternatives = append(alternatives, condition)
			} else {
				plain = append(plain, value)
			}
		}
		if len(plain) > 0 {
			alternatives = append(alternatives, in(sqlutil.Placeholders(len(plain))))
		}
		if len(alternatives) > 0 {
			and("("+strings.Join(alternatives, " OR ")+")", plain...)
		}
	}

	anyOf(statuses, func(ph string) string { return "ubs.status IN (" + ph + ")" },
		map[string]string{noneValue: "ubs.status IS NULL"})
	if skip != "files" {
		anyOf(f.files, func(ph string) string {
			return "EXISTS (SELECT 1 FROM book_files bf WHERE bf.book_id = b.id AND lower(bf.format) IN (" + ph + "))"
		}, map[string]string{
			"has":     "EXISTS (SELECT 1 FROM book_files bf WHERE bf.book_id = b.id)",
			noneValue: "NOT EXISTS (SELECT 1 FROM book_files bf WHERE bf.book_id = b.id)",
		})
	}
	if skip != "lengths" {
		special := map[string]string{}
		for _, bucket := range lengthBuckets {
			special[bucket.value] = bucket.where
		}
		anyOf(f.lengths, nil, special)
	}
	for _, kind := range entityFilterKinds {
		if skip == string(kind) {
			continue
		}
		cfg := entityConfigs[kind]
		if cfg.link == "" {
			anyOf(f.entities[kind], func(ph string) string { return "b." + cfg.column + " IN (" + ph + ")" },
				map[string]string{noneValue: "b." + cfg.column + " IS NULL"})
			continue
		}
		links := "EXISTS (SELECT 1 FROM " + cfg.link + " l WHERE l.book_id = b.id"
		anyOf(f.entities[kind], func(ph string) string { return links + " AND l." + cfg.column + " IN (" + ph + "))" },
			map[string]string{noneValue: "NOT " + links + ")"})
	}
	if f.physical != nil {
		and("b.has_physical_copy = ?", *f.physical)
	}
	if f.audiobook != nil {
		and("b.has_audiobook_copy = ?", *f.audiobook)
	}
	if f.title != "" {
		and("b.title GLOB ?", TitleFilterGlob(f.title))
	}
	if f.shelfID != "" {
		and("EXISTS (SELECT 1 FROM personal_shelf_books psb WHERE psb.shelf_id = ? AND psb.book_id = b.id)", f.shelfID)
	}
	if f.search != "" {
		glob := TitleFilterGlob(f.search)
		condition := "b.title GLOB ? OR EXISTS (SELECT 1 FROM book_authors ba INNER JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = b.id AND a.name GLOB ?)"
		values := []any{glob, glob}
		if needle := strings.ToUpper(nonAlnumRe.ReplaceAllString(f.search, "")); needle != "" {
			condition += " OR EXISTS (SELECT 1 FROM book_identifiers bi WHERE bi.book_id = b.id AND UPPER(REPLACE(REPLACE(bi.value, '-', ''), ' ', '')) LIKE ?)"
			values = append(values, "%"+needle+"%")
		}
		and("("+condition+")", values...)
	}
	if f.addedStart != nil {
		and("CAST(b.created_at AS INTEGER) >= ?", *f.addedStart)
	}
	if f.addedEnd != nil {
		and("CAST(b.created_at AS INTEGER) <= ?", *f.addedEnd)
	}
	// A finish-date range matches only finished books with a date in range.
	if f.finishedStart != nil {
		and("fin.finished_at >= ?", *f.finishedStart)
	}
	if f.finishedEnd != nil {
		and("fin.finished_at <= ?", *f.finishedEnd)
	}
	return joins, args, where
}

// facetOption is one value of a filter with the number of books that it would
// match together with the other filters.
type facetOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
	Count int    `json:"count"`
}

// facetOptionLimit bounds the entity options in one response. The panel offers
// a search for the rest.
const facetOptionLimit = 50

func scanFacetOption(rows rowScanner) (facetOption, error) {
	var o facetOption
	err := rows.Scan(&o.Value, &o.Label, &o.Count)
	return o, err
}

// GET /api/books/facets takes the filters of GET /api/books and returns how
// many books match and the names of the selected authors, series, genres, and
// tags. With facet, it also returns that filter's options; q searches them.
func (s *Service) handleBookFacets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	f, err := s.requestBookFilters(r, userID)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/books/facets filters failed", "Failed to load filters", err)
		return
	}
	data := map[string]any{}
	joins, args, where := f.sql(userID, "", false)
	var total int
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM books b `+joins+whereSQL(where), args...).Scan(&total)
	if err == nil {
		data["total"] = total
		data["labels"], err = s.filterLabels(ctx, userID, f)
	}
	if facet := r.URL.Query().Get("facet"); err == nil && facet != "" {
		data["options"], err = s.facetOptions(ctx, userID, f, facet, strings.TrimSpace(r.URL.Query().Get("q")))
	}
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/books/facets failed", "Failed to load filters", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
}

func whereSQL(where []string) string {
	if len(where) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(where, " AND ")
}

// filterLabels names the selected entities that the reader can see, by ID.
func (s *Service) filterLabels(ctx context.Context, userID string, f bookFilters) (map[string]string, error) {
	labels := map[string]string{}
	for _, kind := range entityFilterKinds {
		ids := f.entities[kind]
		if len(ids) == 0 {
			continue
		}
		args := make([]any, 0, len(ids)+1)
		for _, id := range ids {
			args = append(args, id)
		}
		err := queryEach(ctx, s.db, `SELECT id, name FROM `+entityConfigs[kind].table+`
			WHERE id IN (`+sqlutil.Placeholders(len(ids))+`) AND `+visibleEntitySQL(kind),
			append(args, userID), func(rows rowScanner) error {
				var id, name string
				if err := rows.Scan(&id, &name); err != nil {
					return err
				}
				labels[id] = name
				return nil
			})
		if err != nil {
			return nil, err
		}
	}
	return labels, nil
}

func (s *Service) facetOptions(ctx context.Context, userID string, f bookFilters, facet, search string) ([]facetOption, error) {
	joins, args, where := f.sql(userID, facet, false)
	from := ` FROM books b ` + joins
	count := func(value, condition string) (facetOption, error) {
		o := facetOption{Value: value}
		err := s.db.QueryRowContext(ctx, `SELECT count(*)`+from+whereSQL(append(slices.Clone(where), condition)), args...).Scan(&o.Count)
		return o, err
	}
	switch facet {
	case "status":
		status := "coalesce((SELECT st.status FROM user_book_status st WHERE st.book_id = b.id AND st.user_id = vb.user_id), 'none')"
		return queryList(ctx, s.db, `SELECT `+status+` AS value, '', count(*)`+from+whereSQL(where)+` GROUP BY value`, args, scanFacetOption)
	case "lengths":
		options := make([]facetOption, 0, len(lengthBuckets))
		for _, bucket := range lengthBuckets {
			o, err := count(bucket.value, "("+bucket.where+")")
			if err != nil {
				return nil, err
			}
			options = append(options, o)
		}
		return options, nil
	case "files":
		options, err := queryList(ctx, s.db, `SELECT lower(bf.format) AS value, '', count(DISTINCT b.id)`+from+
			` INNER JOIN book_files bf ON bf.book_id = b.id`+whereSQL(where)+` GROUP BY value`, args, scanFacetOption)
		if err != nil {
			return nil, err
		}
		has, err := count("has", "EXISTS (SELECT 1 FROM book_files x WHERE x.book_id = b.id)")
		if err != nil {
			return nil, err
		}
		none, err := count(noneValue, "NOT EXISTS (SELECT 1 FROM book_files x WHERE x.book_id = b.id)")
		return append(options, has, none), err
	}

	kind := entityKind(facet)
	if !slices.Contains(entityFilterKinds, kind) {
		return nil, httpapi.NewError(http.StatusBadRequest, "Unknown filter")
	}
	cfg := entityConfigs[kind]
	alias, join, ref := cfg.bookJoin()
	named := slices.Clone(where)
	namedArgs := slices.Clone(args)
	if search != "" {
		named = append(named, "e.name GLOB ?")
		namedArgs = append(namedArgs, TitleFilterGlob(search))
	}
	options, err := queryList(ctx, s.db, `SELECT e.id, e.name, count(*) AS n`+from+join+
		` INNER JOIN `+cfg.table+` e ON e.id = `+ref+whereSQL(named)+
		` GROUP BY e.id ORDER BY n DESC, e.name, e.id LIMIT ?`, append(namedArgs, facetOptionLimit), scanFacetOption)
	if err != nil || search != "" {
		return options, err
	}
	missing := ref + " IS NULL"
	if alias != "" {
		missing = "NOT EXISTS (SELECT 1 FROM " + cfg.link + " x WHERE x.book_id = b.id)"
	}
	none, err := count(noneValue, missing)
	return append(options, none), err
}
