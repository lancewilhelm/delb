package books

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/pdftext"
)

const iso8601Millis = "2006-01-02T15:04:05.000Z"

var userBookStatuses = []string{"to_be_read", "reading", "finished", "dnf"}

func isValidBookStatus(s string) bool {
	return slices.Contains(userBookStatuses, s)
}

// ServiceOptions configures the Books/Catalog/ReadingState/TBR/Dashboard/Search service.
type ServiceOptions struct {
	DB                  *sql.DB
	AuthService         *auth.Service
	LibraryDir          string
	Logger              *slog.Logger
	HTTPClient          *http.Client
	GoogleBooksEndpoint string
	KindleSMTP          *kindle.SMTP
	KindleSMTPSettings  *kindle.SMTPSettings
	KindleGmail         *kindle.Gmail
}

// Service implements all Phase 2B HTTP endpoints.
type Service struct {
	db                  *sql.DB
	auth                *auth.Service
	libraryDir          string
	logger              *slog.Logger
	httpClient          *http.Client
	googleBooksEndpoint string
	kindleSMTP          *kindle.SMTP
	kindleSMTPSettings  *kindle.SMTPSettings
	kindleGmail         *kindle.Gmail
	pdfs                pdftext.Reader

	wake              chan struct{}
	wg                sync.WaitGroup
	startOnce         sync.Once
	fileTaskRunMu     sync.Mutex
	fileTaskEnqueueMu sync.Mutex

	tabletColors tabletColorCache
}

func NewService(opts ServiceOptions) *Service {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	libraryDir := opts.LibraryDir
	if libraryDir == "" {
		libraryDir = "library"
	}
	absLib, err := filepath.Abs(libraryDir)
	if err == nil {
		libraryDir = absLib
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	gbEndpoint := strings.TrimSpace(opts.GoogleBooksEndpoint)
	if gbEndpoint == "" {
		gbEndpoint = googleBooksEndpoint
	}
	return &Service{
		db:                  opts.DB,
		auth:                opts.AuthService,
		libraryDir:          libraryDir,
		logger:              logger,
		httpClient:          httpClient,
		googleBooksEndpoint: gbEndpoint,
		kindleSMTP:          opts.KindleSMTP,
		kindleSMTPSettings:  opts.KindleSMTPSettings,
		kindleGmail:         opts.KindleGmail,
		wake:                make(chan struct{}, 1),
	}
}

// RegisterRoutes mounts all Phase 2B routes onto mux.
// IMPORTANT: /api/books/{id}/spine, /api/books/{id}/spine-generate*, and
// /api/books/{id}/shelves are intentionally NOT registered here so they fall
// through cleanly to Nitro until Phase 2C.
func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	reqSess := func(h http.HandlerFunc) http.HandlerFunc {
		return httpapi.RequireSessionFunc(s.auth, s.logger, h)
	}

	// Books core CRUD
	mux.HandleFunc("GET /api/books", reqSess(s.handleListBooks))
	mux.HandleFunc("GET /api/books/facets", reqSess(s.handleBookFacets))
	mux.HandleFunc("GET /api/saved-filters", reqSess(s.handleListSavedFilters))
	mux.HandleFunc("POST /api/saved-filters", reqSess(s.handleSaveFilter))
	mux.HandleFunc("DELETE /api/saved-filters/{id}", reqSess(s.handleDeleteSavedFilter))
	mux.HandleFunc("POST /api/books", reqSess(s.handleCreateBook))
	mux.HandleFunc("POST /api/books/merge", reqSess(s.handleMergeBooks))
	mux.HandleFunc("GET /api/books/{id}", reqSess(s.handleGetBook))
	mux.HandleFunc("PUT /api/books/{id}", reqSess(s.handleUpdateBook))
	mux.HandleFunc("DELETE /api/books/{id}", reqSess(s.handleDeleteBook))

	s.registerKindleRoutes(mux)

	mux.HandleFunc("GET /api/kindle", reqSess(s.handleKindleAvailability))
	s.registerKindleMailRoutes(mux)
	mux.HandleFunc("POST /api/books/{id}/send-to-kindle", reqSess(s.handleSendToKindle))

	// Books uploads, covers, downloads, files
	mux.HandleFunc("POST /api/books/upload", reqSess(s.handleUploadBooks))
	mux.HandleFunc("GET /api/books/{id}/cover", reqSess(s.handleGetBookCover))
	mux.HandleFunc("POST /api/books/{id}/cover", reqSess(s.handleUploadBookCover))
	mux.HandleFunc("GET /api/books/{id}/download", reqSess(s.handleDownloadBook))
	mux.HandleFunc("POST /api/books/{id}/files", reqSess(s.handleBookFileUpload))
	mux.HandleFunc("PUT /api/books/{id}/files/{fileId}", reqSess(s.handleBookFileUpload))
	mux.HandleFunc("GET /api/books/{id}/files", reqSess(s.handleListBookFiles))
	mux.HandleFunc("GET /api/books/{id}/file-tasks", reqSess(s.handleListBookFileTasks))
	mux.HandleFunc("POST /api/books/{id}/conversions", reqSess(s.handleCreateConversion))
	mux.HandleFunc("GET /api/books/{id}/metadata-sync", reqSess(s.handleGetBookMetadataSync))
	mux.HandleFunc("POST /api/books/{id}/metadata-sync", reqSess(s.handlePostBookMetadataSync))
	s.registerShareLinkRoutes(mux, reqSess)

	// Bulk operations
	mux.HandleFunc("POST /api/books/export", reqSess(s.handleExportBooks))
	mux.HandleFunc("POST /api/books/convert-epub", reqSess(s.handleBulkConvertEPUB))
	mux.HandleFunc("POST /api/books/bulk/copies", reqSess(s.handleBulkCopies))
	mux.HandleFunc("POST /api/books/bulk/status", reqSess(s.handleBulkStatus))
	mux.HandleFunc("POST /api/books/bulk/metadata", reqSess(s.handleBulkMetadata))
	mux.HandleFunc("POST /api/books/bulk/delete", reqSess(s.handleBulkDelete))

	// Metadata search & import (note: GET /api/books/metadata/search matches Nitro without auth check)
	mux.HandleFunc("GET /api/books/metadata/search", s.handleMetadataSearch)
	mux.HandleFunc("GET /api/books/metadata/hardcover/search", reqSess(s.handleHardcoverSearch))
	mux.HandleFunc("POST /api/books/metadata/matches", reqSess(s.handleMetadataMatches))
	mux.HandleFunc("GET /api/books/metadata/cover", reqSess(s.handleMetadataCover))
	mux.HandleFunc("POST /api/books/metadata-import/create", reqSess(s.handleMetadataImportCreate))
	mux.HandleFunc("POST /api/books/scan", reqSess(s.handleScanBook))

	// Reading state, progress, TBR & Dashboard
	mux.HandleFunc("POST /api/books/{id}/rating", reqSess(s.handlePostRating))
	mux.HandleFunc("GET /api/books/{id}/status", reqSess(s.handleGetStatus))
	mux.HandleFunc("POST /api/books/{id}/status", reqSess(s.handlePostStatus))
	mux.HandleFunc("GET /api/books/{id}/rationale", reqSess(s.handleGetRationale))
	mux.HandleFunc("PUT /api/books/{id}/rationale", reqSess(s.handlePutRationale))
	mux.HandleFunc("GET /api/books/{id}/review", reqSess(s.handleGetReview))
	mux.HandleFunc("PUT /api/books/{id}/review", reqSess(s.handlePutReview))
	mux.HandleFunc("GET /api/books/{id}/reads", reqSess(s.handleListPastReads))
	mux.HandleFunc("POST /api/books/{id}/reads", reqSess(s.handleSavePastRead))
	mux.HandleFunc("PUT /api/books/{id}/reads/{readId}", reqSess(s.handleSavePastRead))
	mux.HandleFunc("DELETE /api/books/{id}/reads/{readId}", reqSess(s.handleDeletePastRead))
	mux.HandleFunc("GET /api/books/{id}/notes", reqSess(s.handleListNotes))
	mux.HandleFunc("POST /api/books/{id}/notes", reqSess(s.handleCreateNote))
	mux.HandleFunc("PUT /api/books/{id}/notes/{noteId}", reqSess(s.handleUpdateNote))
	mux.HandleFunc("DELETE /api/books/{id}/notes/{noteId}", reqSess(s.handleDeleteNote))
	mux.HandleFunc("GET /api/quotes", reqSess(s.handleListQuotedBooks))
	mux.HandleFunc("GET /api/books/{id}/quotes", reqSess(s.handleListQuotes))
	mux.HandleFunc("POST /api/books/{id}/quotes", reqSess(s.handleCreateQuote))
	mux.HandleFunc("PUT /api/books/{id}/quotes/{quoteId}", reqSess(s.handleUpdateQuote))
	mux.HandleFunc("DELETE /api/books/{id}/quotes/{quoteId}", reqSess(s.handleDeleteQuote))
	mux.HandleFunc("GET /api/books/{id}/bookmarks", reqSess(s.handleListBookmarks))
	mux.HandleFunc("POST /api/books/{id}/bookmarks", reqSess(s.handleCreateBookmark))
	mux.HandleFunc("DELETE /api/books/{id}/bookmarks/{bookmarkId}", reqSess(s.handleDeleteBookmark))
	mux.HandleFunc("GET /api/books/{id}/reading-position", reqSess(s.handleGetReadingPosition))
	mux.HandleFunc("PUT /api/books/{id}/reading-position", reqSess(s.handlePutReadingPosition))
	mux.HandleFunc("GET /api/books/{id}/progress", reqSess(s.handleGetProgress))
	mux.HandleFunc("DELETE /api/books/{id}/progress", reqSess(s.handleDeleteProgress))
	mux.HandleFunc("GET /api/books/{id}/progress-logs", reqSess(s.handleGetProgressLogs))
	mux.HandleFunc("POST /api/books/{id}/progress-logs", reqSess(s.handleSaveProgressLog))
	mux.HandleFunc("PUT /api/books/{id}/progress-logs/{logId}", reqSess(s.handleSaveProgressLog))
	mux.HandleFunc("DELETE /api/books/{id}/progress-logs/{logId}", reqSess(s.handleDeleteProgressLog))
	mux.HandleFunc("PUT /api/books/{id}/progress-sync", reqSess(s.handlePutProgressSync))
	mux.HandleFunc("GET /api/books/{id}/finish-summary", reqSess(s.handleGetFinishSummary))
	mux.HandleFunc("GET /api/tbr", reqSess(s.handleGetTbr))
	mux.HandleFunc("GET /api/wishlist", reqSess(s.handleListWishes))
	mux.HandleFunc("POST /api/wishlist", reqSess(s.handleAddWish))
	mux.HandleFunc("GET /api/wishlist/check", reqSess(s.handleCheckISBN))
	mux.HandleFunc("PUT /api/wishlist/{id}", reqSess(s.handleUpdateWish))
	mux.HandleFunc("DELETE /api/wishlist/{id}", reqSess(s.handleDeleteWish))
	mux.HandleFunc("GET /api/dashboard", s.handleGetDashboard)
	mux.HandleFunc("GET /api/dashboard/overview", s.handleGetDashboardOverview)
	mux.HandleFunc("GET /api/dashboard/year", reqSess(s.handleGetDashboardYear))
	mux.HandleFunc("GET /api/dashboard/recent", s.handleGetDashboardRecent)

	// Tablet Display
	mux.HandleFunc("GET /api/tablet/state", reqSess(s.handleGetTabletState))
	mux.HandleFunc("GET /api/tablet/covers", reqSess(s.handleListTabletCovers))
	mux.HandleFunc("GET /api/tablet/books", reqSess(s.handleListTabletBooks))
	mux.HandleFunc("PUT /api/tablet/readers/{userId}/books/{bookId}", reqSess(s.handleUpdateTabletBook))

	// Catalog entities & global search
	mux.HandleFunc("GET /api/authors", reqSess(withKind(entityAuthors, s.handleListEntities)))
	mux.HandleFunc("GET /api/authors/search", withKind(entityAuthors, s.handleAdminEntitySearch))
	mux.HandleFunc("PATCH /api/authors/{id}", reqSess(withKind(entityAuthors, s.handleRenameEntity)))
	mux.HandleFunc("POST /api/authors/{id}/merge", reqSess(withKind(entityAuthors, s.handleMergeCatalogTerm)))
	mux.HandleFunc("GET /api/authors/{id}/books", reqSess(withKind(entityAuthors, s.handleListEntityBooks)))

	mux.HandleFunc("GET /api/publishers", reqSess(withKind(entityPublishers, s.handleListEntities)))
	mux.HandleFunc("GET /api/publishers/search", withKind(entityPublishers, s.handleAdminEntitySearch))
	mux.HandleFunc("PATCH /api/publishers/{id}", reqSess(withKind(entityPublishers, s.handleRenameEntity)))
	mux.HandleFunc("POST /api/publishers/{id}/merge", reqSess(withKind(entityPublishers, s.handleMergeCatalogTerm)))
	mux.HandleFunc("GET /api/publishers/{id}/books", reqSess(withKind(entityPublishers, s.handleListEntityBooks)))

	mux.HandleFunc("GET /api/series", reqSess(withKind(entitySeries, s.handleListEntities)))
	mux.HandleFunc("GET /api/series/search", withKind(entitySeries, s.handleAdminEntitySearch))
	mux.HandleFunc("PATCH /api/series/{id}", reqSess(withKind(entitySeries, s.handleRenameEntity)))
	mux.HandleFunc("POST /api/series/{id}/merge", reqSess(withKind(entitySeries, s.handleMergeCatalogTerm)))
	mux.HandleFunc("GET /api/series/{id}/books", reqSess(s.handleListSeriesBooks))

	mux.HandleFunc("GET /api/tags", reqSess(withKind(entityTags, s.handleListEntities)))
	mux.HandleFunc("GET /api/tags/search", withKind(entityTags, s.handleAdminEntitySearch))
	mux.HandleFunc("PATCH /api/tags/{id}", reqSess(withKind(entityTags, s.handleRenameEntity)))
	mux.HandleFunc("GET /api/tags/{id}/books", reqSess(withKind(entityTags, s.handleListEntityBooks)))
	mux.HandleFunc("DELETE /api/tags/{id}", reqSess(withKind(entityTags, s.handleDeleteCatalogTerm)))
	mux.HandleFunc("POST /api/tags/{id}/merge", reqSess(withKind(entityTags, s.handleMergeCatalogTerm)))

	mux.HandleFunc("GET /api/settings/admin/similar-names", reqSess(s.handleListSimilarNames))
	mux.HandleFunc("POST /api/settings/admin/similar-names/dismiss", reqSess(s.handleDismissSimilarNames))

	mux.HandleFunc("GET /api/genres", reqSess(withKind(entityGenres, s.handleListEntities)))
	mux.HandleFunc("GET /api/genres/search", withKind(entityGenres, s.handleAdminEntitySearch))
	mux.HandleFunc("PATCH /api/genres/{id}", reqSess(withKind(entityGenres, s.handleRenameEntity)))
	mux.HandleFunc("GET /api/genres/{id}/books", reqSess(withKind(entityGenres, s.handleListEntityBooks)))
	mux.HandleFunc("DELETE /api/genres/{id}", reqSess(withKind(entityGenres, s.handleDeleteCatalogTerm)))
	mux.HandleFunc("POST /api/genres/{id}/merge", reqSess(withKind(entityGenres, s.handleMergeCatalogTerm)))

	mux.HandleFunc("GET /api/search", reqSess(s.handleGlobalSearch))

	s.registerReaderRoutes(mux, reqSess)
}

func (s *Service) writeErr(w http.ResponseWriter, logMsg string, err error) {
	httpapi.WriteHandlerError(w, s.logger, logMsg, err)
}

func (s *Service) writeErrWithFallback(w http.ResponseWriter, logMsg string, fallback string, err error) {
	httpapi.WriteHandlerErrorWithFallback(w, s.logger, logMsg, fallback, err)
}

func formatUnixSecISO(sec int64) string {
	return time.Unix(sec, 0).UTC().Format(iso8601Millis)
}

func formatNullUnixSecISO(v sql.NullInt64) *string {
	if !v.Valid {
		return nil
	}
	s := formatUnixSecISO(v.Int64)
	return &s
}

// nullInt64Or returns v, or fallback when v is NULL.
func nullInt64Or(v sql.NullInt64, fallback int64) int64 {
	if v.Valid {
		return v.Int64
	}
	return fallback
}

func clampIntQuery(raw string, minVal, maxVal, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if n < minVal {
		return minVal
	}
	if n > maxVal {
		return maxVal
	}
	return n
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func uniqByLower(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		cleaned := strings.TrimSpace(v)
		if cleaned == "" {
			continue
		}
		k := strings.ToLower(cleaned)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, cleaned)
	}
	return out
}

func findOrCreateEntityByName(ctx context.Context, q library.Queryable, kind entityKind, name string) (string, error) {
	table := entityConfigs[kind].table
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM `+table+` WHERE name = ? LIMIT 1`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	id = uuid.NewString()
	now := time.Now().UTC().Unix()
	insert := `INSERT INTO ` + table + ` (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`
	args := []any{id, name, now, now}
	if kind == entityAuthors {
		insert = `INSERT INTO authors (id, name, sort_name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`
		args = []any{id, name, MakeAuthorSortKey(name), now, now}
	}
	if _, err := q.ExecContext(ctx, insert, args...); err != nil {
		return "", err
	}
	return id, nil
}

// FindOrCreateAuthor returns the id of the author with this exact name,
// creating the author when none exists.
func FindOrCreateAuthor(ctx context.Context, q library.Queryable, name string) (string, error) {
	return findOrCreateEntityByName(ctx, q, entityAuthors, name)
}

// FindOrCreateGenre returns the id of the genre with this exact name,
// creating the genre when none exists.
func FindOrCreateGenre(ctx context.Context, q library.Queryable, name string) (string, error) {
	return findOrCreateEntityByName(ctx, q, entityGenres, name)
}

// SetImportedSeries links a new book to the series that its file names.
func SetImportedSeries(ctx context.Context, q library.Queryable, bookID string, metadata epub.Metadata) error {
	if metadata.Series == "" {
		return nil
	}
	id, err := findOrCreateEntityByName(ctx, q, entitySeries, metadata.Series)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `UPDATE books SET series_id = ?, series_index = ? WHERE id = ?`,
		id, metadata.SeriesIndex, bookID)
	return err
}

// linkBookNames finds or creates each named entity and links it to the book.
// Authors take positions 1, 2, and so on in name order. A name that resolves
// to an entity the book already links is skipped. It returns the linked ids.
func linkBookNames(ctx context.Context, tx *sql.Tx, bookID string, kind entityKind, names []string) (map[string]struct{}, error) {
	cfg := entityConfigs[kind]
	ids := make(map[string]struct{}, len(names))
	for i, name := range names {
		id, err := findOrCreateEntityByName(ctx, tx, kind, name)
		if err != nil {
			return nil, err
		}
		insert := `INSERT INTO ` + cfg.link + ` (book_id, ` + cfg.column + `) VALUES (?, ?)`
		args := []any{bookID, id}
		if kind == entityAuthors {
			insert = `INSERT INTO book_authors (book_id, author_id, position) VALUES (?, ?, ?)`
			args = append(args, i+1)
		}
		if _, err := tx.ExecContext(ctx, insert+` ON CONFLICT(book_id, `+cfg.column+`) DO NOTHING`, args...); err != nil {
			return nil, err
		}
		ids[id] = struct{}{}
	}
	return ids, nil
}

// deleteEntityIfUnreferenced removes an entity that no book uses. A tag that
// a tag visibility rule uses stays, so that removing the last tagged book
// never widens what a restricted account can see.
func deleteEntityIfUnreferenced(ctx context.Context, q library.Queryable, kind entityKind, id string) error {
	c := entityConfigs[kind]
	from := c.link
	if from == "" {
		from = "books"
	}
	used := `SELECT 1 FROM ` + from + ` WHERE ` + c.column + ` = ?`
	args := []any{id, id}
	if kind == entityTags {
		used += ` UNION ALL SELECT 1 FROM user_tag_rules WHERE tag_id = ?`
		args = append(args, id)
	}
	_, err := q.ExecContext(ctx, `DELETE FROM `+c.table+` WHERE id = ? AND NOT EXISTS (`+used+`)`, args...)
	return err
}
