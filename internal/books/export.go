package books

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/storage"
)

// maxExportZIPBytes caps the ebook bytes in one ZIP export. The number of books
// has no limit of its own.
const maxExportZIPBytes int64 = 2 << 30

func errExportTooLarge() error {
	return httpapi.NewError(http.StatusRequestEntityTooLarge, "A ZIP export can contain at most 2 GiB of ebook files. Select fewer books or file formats.")
}

type bookExportRequest struct {
	bulkBookSelection
	AllVisible bool   `json:"allVisible"`
	Format     string `json:"format"`
	FileFormat string `json:"fileFormat"`
}

func (request *bookExportRequest) validate() error {
	if request.AllVisible && len(request.BookIDs) > 0 {
		return httpapi.NewError(http.StatusBadRequest, "Choose either selected books or all visible books")
	}
	if !request.AllVisible {
		if err := request.bulkBookSelection.validate(); err != nil {
			return err
		}
	}
	switch request.Format {
	case "csv", "json":
		return nil
	case "zip":
		if request.FileFormat == "" {
			request.FileFormat = "all"
		}
		if request.FileFormat == "all" || IsSupportedBookFormat(request.FileFormat) {
			return nil
		}
		return httpapi.NewError(http.StatusBadRequest, "Choose all formats, EPUB, PDF, MOBI, or AZW3 for ZIP export")
	default:
		return httpapi.NewError(http.StatusBadRequest, "Choose ZIP, CSV, or JSON for export")
	}
}

type exportBook struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Authors         []string `json:"authors"`
	Series          *string  `json:"series"`
	SeriesIndex     *float64 `json:"seriesIndex"`
	Publisher       *string  `json:"publisher"`
	Published       *string  `json:"published"`
	Language        *string  `json:"language"`
	Pages           *int64   `json:"pages"`
	Genres          []string `json:"genres"`
	Tags            []string `json:"tags"`
	ISBN            string   `json:"isbn"`
	Formats         []string `json:"formats"`
	Status          *string  `json:"status"`
	Rating          *float64 `json:"rating"`
	ProgressPercent *float64 `json:"progressPercent"`
}

type exportCatalog[Book any] struct {
	ExportedAt time.Time `json:"exportedAt"`
	Count      int       `json:"count"`
	Books      []Book    `json:"books"`
}

type exportFile struct {
	Format string `json:"format"`
	Path   string `json:"path"`
}

type exportBookRecord struct {
	exportBook
	files []exportFile
}

func (s *Service) handleExportBooks(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	var request bookExportRequest
	if err := httpapi.DecodeJSON(r, &request, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if err := request.validate(); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	records, err := s.loadExportBooks(ctx, userID, request)
	if err != nil {
		s.writeErr(w, "load export books failed", err)
		return
	}
	if len(records) == 0 {
		httpapi.WriteError(w, http.StatusNotFound, "No visible books to export")
		return
	}
	exportedAt := time.Now().UTC()
	date := exportedAt.Format(time.DateOnly)
	if request.Format == "zip" {
		s.serveBookExportZIP(w, r, records, request.FileFormat, exportedAt)
		return
	}

	catalog := exportCatalog[exportBook]{
		ExportedAt: exportedAt,
		Count:      len(records),
		Books:      make([]exportBook, 0, len(records)),
	}
	for _, record := range records {
		catalog.Books = append(catalog.Books, record.exportBook)
	}
	var body bytes.Buffer
	contentType := "application/json; charset=utf-8"
	if request.Format == "csv" {
		contentType = "text/csv; charset=utf-8"
		err = writeExportCSV(&body, catalog.Books)
	} else {
		err = json.NewEncoder(&body).Encode(catalog)
	}
	if err != nil {
		s.writeErr(w, "encode book catalog export failed", err)
		return
	}
	setExportHeaders(w, contentType, "delb-catalog-"+date+"."+request.Format, int64(body.Len()))
	_, _ = body.WriteTo(w)
}

// Read one snapshot so catalog fields, tag visibility, and the caller's
// reading data all come from the same database state.
func (s *Service) loadExportBooks(ctx context.Context, userID string, request bookExportRequest) ([]exportBookRecord, error) {
	query := `
		SELECT b.id, b.title, ser.name, b.series_index, pub.name, b.published, b.language, b.pages,
		       (SELECT json_group_array(a.name ORDER BY coalesce(ba.position, 10000), a.name, a.id)
		        FROM book_authors ba JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = b.id),
		       (SELECT json_group_array(g.name ORDER BY g.name, g.id)
		        FROM book_genres bg JOIN genres g ON g.id = bg.genre_id WHERE bg.book_id = b.id),
		       (SELECT json_group_array(t.name ORDER BY t.name, t.id)
		        FROM book_tags bt JOIN tags t ON t.id = bt.tag_id WHERE bt.book_id = b.id),
		       (SELECT json_group_array(json_object('type', type, 'value', value) ORDER BY type)
		        FROM book_identifiers WHERE book_id = b.id AND lower(type) IN ('isbn13', 'isbn10', 'isbn')),
		       (SELECT json_group_array(
		                   json_object('format', lower(trim(format)), 'path', CASE WHEN ? THEN relative_path ELSE '' END)
		                   ORDER BY lower(trim(format)), relative_path, id)
		        FROM book_files WHERE book_id = b.id),
		       st.status, rating.rating, coalesce(pref.progress_sync_enabled, 0) <> 0,
		       pos.progress, pos.updated_at, log.progress_percent,
		       delb_progress_event_time(log.source, log.occurred_at, log.created_at)
		FROM books b
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		LEFT JOIN series ser ON ser.id = b.series_id
		LEFT JOIN publishers pub ON pub.id = b.publisher_id
		LEFT JOIN user_book_status st ON st.book_id = b.id AND st.user_id = vb.user_id
		LEFT JOIN book_ratings rating ON rating.book_id = b.id AND rating.user_id = vb.user_id
		LEFT JOIN user_book_preferences pref ON pref.book_id = b.id AND pref.user_id = vb.user_id
		LEFT JOIN user_book_reading_position pos ON pos.book_id = b.id AND pos.user_id = vb.user_id
		LEFT JOIN user_book_progress_log log ON log.id = (
			SELECT id FROM user_book_progress_log WHERE book_id = b.id AND user_id = vb.user_id
			ORDER BY ` + progressHistoryOrderSQL + ` LIMIT 1
		)
	`
	args := []any{request.Format == "zip", userID}
	if !request.AllVisible {
		// One bind parameter supports selections beyond SQLite's parameter limit.
		ids, err := json.Marshal(request.BookIDs)
		if err != nil {
			return nil, err
		}
		query += " WHERE b.id IN (SELECT value FROM json_each(?))"
		args = append(args, string(ids))
	}
	query += " ORDER BY b.title COLLATE NOCASE, b.id"
	return queryList(ctx, s.db, query, args, scanExportBook)
}

func scanExportBook(rows rowScanner) (exportBookRecord, error) {
	var record exportBookRecord
	var authors, genres, tags, identifiers, files []byte
	var rating, posUpdated, logEvent sql.NullInt64
	var posProgress, logProgress sql.NullFloat64
	var syncEnabled bool
	err := rows.Scan(
		&record.ID, &record.Title, &record.Series, &record.SeriesIndex, &record.Publisher,
		&record.Published, &record.Language, &record.Pages, &authors, &genres, &tags,
		&identifiers, &files, &record.Status, &rating, &syncEnabled,
		&posProgress, &posUpdated, &logProgress, &logEvent,
	)
	if err != nil {
		return record, err
	}
	var idents []IdentifierInput
	for _, field := range []struct {
		data []byte
		dest any
	}{
		{authors, &record.Authors}, {genres, &record.Genres}, {tags, &record.Tags},
		{identifiers, &idents}, {files, &record.files},
	} {
		if err := json.Unmarshal(field.data, field.dest); err != nil {
			return record, err
		}
	}
	record.ISBN = firstISBN(idents)
	formats := make([]string, 0, len(record.files))
	for _, file := range record.files {
		if IsSupportedBookFormat(file.Format) {
			formats = append(formats, file.Format)
		}
	}
	record.Formats = dedupeStrings(formats)
	if rating.Valid {
		stars := float64(rating.Int64) / 2
		record.Rating = &stars
	}
	var log *progressLogRow
	if logProgress.Valid {
		log = &progressLogRow{progressPercent: logProgress.Float64, eventAtSec: logEvent.Int64}
	}
	latest := computeLatestReadingProgress(
		log, sqlutil.NullFloat64Ptr(posProgress), sqlutil.NullInt64Ptr(posUpdated), syncEnabled,
	)
	if latest != nil {
		record.ProgressPercent = &latest.ProgressPercent
	}
	return record, nil
}

func setExportHeaders(w http.ResponseWriter, contentType, filename string, size int64) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("Cache-Control", "private, no-store")
}

func writeExportCSV(w io.Writer, books []exportBook) error {
	csvWriter := csv.NewWriter(w)
	csvWriter.UseCRLF = true
	if err := csvWriter.Write([]string{
		"id", "title", "authors", "series", "series_index", "publisher", "published", "language",
		"pages", "genres", "tags", "isbn", "formats", "status", "rating", "progress_percent",
	}); err != nil {
		return err
	}
	for _, book := range books {
		var pages string
		if book.Pages != nil {
			pages = strconv.FormatInt(*book.Pages, 10)
		}
		if err := csvWriter.Write([]string{
			spreadsheetText(book.ID), spreadsheetText(book.Title), spreadsheetText(strings.Join(book.Authors, "; ")),
			spreadsheetText(stringOrEmpty(book.Series)), exportNumber(book.SeriesIndex), spreadsheetText(stringOrEmpty(book.Publisher)),
			spreadsheetText(stringOrEmpty(book.Published)), spreadsheetText(stringOrEmpty(book.Language)),
			pages, spreadsheetText(strings.Join(book.Genres, "; ")), spreadsheetText(strings.Join(book.Tags, "; ")),
			spreadsheetText(book.ISBN), strings.Join(book.Formats, "; "), spreadsheetText(stringOrEmpty(book.Status)),
			exportNumber(book.Rating), exportNumber(book.ProgressPercent),
		}); err != nil {
			return err
		}
	}
	csvWriter.Flush()
	return csvWriter.Error()
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func exportNumber(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

// RFC 4180 quoting preserves the cell boundary, but spreadsheets can still
// evaluate text as a formula. Prefix formula-like text with an apostrophe.
func spreadsheetText(value string) string {
	first, _ := utf8.DecodeRuneInString(value)
	nonSpace, _ := utf8.DecodeRuneInString(strings.TrimLeftFunc(value, unicode.IsSpace))
	if first == '\t' || first == '\r' || first == '\n' || strings.ContainsRune("=+-@＝＋－＠", nonSpace) {
		return "'" + value
	}
	return value
}

type exportZIPBook struct {
	exportBook
	Filenames []string `json:"filenames"`
}

type exportSkippedFile struct {
	BookID string `json:"bookId"`
	Format string `json:"format"`
	Reason string `json:"reason"`
}

type exportZIPManifest struct {
	exportCatalog[exportZIPBook]
	SkippedFiles []exportSkippedFile `json:"skippedFiles,omitempty"`
}

func (s *Service) serveBookExportZIP(w http.ResponseWriter, r *http.Request, records []exportBookRecord, format string, exportedAt time.Time) {
	// Stage the ZIP on disk so that validation and archive errors can return JSON
	// before any download bytes are sent, without buffering ebooks in memory.
	archive, err := os.CreateTemp("", "delb-export-*.zip")
	if err != nil {
		s.writeErr(w, "create temporary book export failed", err)
		return
	}
	defer os.Remove(archive.Name())
	defer archive.Close()

	if err := s.writeExportZIP(r.Context(), archive, records, format, exportedAt); err != nil {
		s.writeErr(w, "write book export ZIP failed", err)
		return
	}
	size, err := archive.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = archive.Seek(0, io.SeekStart)
	}
	if err != nil {
		s.writeErr(w, "prepare book export ZIP failed", err)
		return
	}
	setExportHeaders(w, "application/zip", "delb-export-"+exportedAt.Format(time.DateOnly)+".zip", size)
	_, _ = io.Copy(w, archive)
}

func (s *Service) writeExportZIP(ctx context.Context, w io.Writer, records []exportBookRecord, format string, exportedAt time.Time) error {
	root, err := os.OpenRoot(s.libraryDir)
	if errors.Is(err, os.ErrNotExist) {
		return httpapi.NewError(http.StatusNotFound, "No matching ebook files are available to export")
	}
	if err != nil {
		return err
	}
	defer root.Close()

	// Reject an oversized export before staging up to 2 GiB of it on disk.
	if exceeds, err := exportExceeds(ctx, root, s.libraryDir, records, format, maxExportZIPBytes); err != nil {
		return err
	} else if exceeds {
		return errExportTooLarge()
	}

	archive := zip.NewWriter(w)
	manifest := exportZIPManifest{exportCatalog: exportCatalog[exportZIPBook]{ExportedAt: exportedAt}}
	names := make(map[string]int)
	remaining := maxExportZIPBytes
	for _, record := range records {
		entry := exportZIPBook{exportBook: record.exportBook}
		hasMatchingFormat := false
		for _, file := range record.files {
			if !exportsFormat(file.Format, format) {
				continue
			}
			hasMatchingFormat = true
			if err := ctx.Err(); err != nil {
				return err
			}
			source, reason := openExportFile(root, s.libraryDir, file.Path)
			if source == nil {
				manifest.SkippedFiles = append(manifest.SkippedFiles, exportSkippedFile{record.ID, file.Format, reason})
				continue
			}
			filename := exportZIPFilename(record.exportBook, file.Format, names)
			written, err := appendExportFile(ctx, archive, source, filename, remaining)
			if err != nil {
				return err
			}
			remaining -= written
			entry.Filenames = append(entry.Filenames, filename)
		}
		if !hasMatchingFormat {
			manifest.SkippedFiles = append(manifest.SkippedFiles, exportSkippedFile{record.ID, format, "No file in the requested format"})
		}
		if len(entry.Filenames) > 0 {
			manifest.Books = append(manifest.Books, entry)
		}
	}

	manifest.Count = len(manifest.Books)
	if manifest.Count == 0 {
		return httpapi.NewError(http.StatusNotFound, "No matching ebook files are available to export")
	}
	entry, err := archive.Create("catalog.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(entry).Encode(manifest); err != nil {
		return err
	}
	return archive.Close()
}

// exportsFormat reports whether an export of the requested format, or of "all"
// formats, includes a file.
func exportsFormat(fileFormat, requested string) bool {
	return IsSupportedBookFormat(fileFormat) && (requested == "all" || requested == fileFormat)
}

// exportExceeds reports whether the matching files hold more than limit bytes.
// It ignores files that it cannot read, because the export skips them.
func exportExceeds(ctx context.Context, root *os.Root, libraryDir string, records []exportBookRecord, format string, limit int64) (bool, error) {
	var total int64
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		for _, file := range record.files {
			if !exportsFormat(file.Format, format) {
				continue
			}
			info, _ := statExportFile(root, libraryDir, file.Path)
			if info == nil {
				continue
			}
			if total += info.size; total > limit {
				return true, nil
			}
		}
	}
	return false, nil
}

type exportFileInfo struct {
	relative string
	size     int64
}

// statExportFile locates a managed file, or returns nil and the reason that
// the export skips it.
func statExportFile(root *os.Root, libraryDir, path string) (*exportFileInfo, string) {
	absolute, err := storage.ResolveUnderLibrary(libraryDir, path)
	if err != nil {
		return nil, "Invalid managed file path"
	}
	relative, err := filepath.Rel(libraryDir, absolute)
	if err != nil {
		return nil, "Invalid managed file path"
	}
	info, err := root.Stat(relative)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "File is missing"
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, "File is unreadable"
	}
	return &exportFileInfo{relative: relative, size: info.Size()}, ""
}

func openExportFile(root *os.Root, libraryDir, path string) (*os.File, string) {
	info, reason := statExportFile(root, libraryDir, path)
	if info == nil {
		return nil, reason
	}
	file, err := root.Open(info.relative)
	if err != nil {
		return nil, "File is unreadable"
	}
	return file, ""
}

func exportZIPFilename(book exportBook, format string, names map[string]int) string {
	author := "Unknown Author"
	if len(book.Authors) > 0 {
		author = storage.ToSafePathSegment(book.Authors[0], author, 26)
	}
	title := storage.ToSafePathSegment(book.Title, "Untitled", 30)
	base := author + " - " + title
	filename := base + "." + format
	key := strings.ToLower(filename)
	if names[key] == 0 {
		names[key] = 1
		return filename
	}
	for {
		names[key]++
		candidate := fmt.Sprintf("%s (%d).%s", base, names[key], format)
		candidateKey := strings.ToLower(candidate)
		if names[candidateKey] == 0 {
			names[candidateKey] = 1
			return candidate
		}
	}
}

func appendExportFile(ctx context.Context, archive *zip.Writer, source *os.File, filename string, remaining int64) (int64, error) {
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("managed ebook is not a regular file: %s", filename)
	}
	if info.Size() > remaining {
		return 0, errExportTooLarge()
	}
	// Ebook formats often already compress their contents.
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: filename, Method: zip.Store})
	if err != nil {
		return 0, err
	}
	reader := exportContextReader{ctx: ctx, reader: source}
	written, err := io.Copy(entry, io.LimitReader(reader, remaining+1))
	if err != nil {
		return 0, err
	}
	if written > remaining {
		return 0, errExportTooLarge()
	}
	if written != info.Size() {
		return 0, fmt.Errorf("managed ebook changed size during export: %s", filename)
	}
	return written, nil
}

type exportContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (reader exportContextReader) Read(buf []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.reader.Read(buf)
}
