package books

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/pdf"
	"github.com/lancewilhelm/delb/internal/storage"
)

const (
	MetadataSyncStatusInSync          = "in_sync"
	MetadataSyncStatusOutOfSync       = "out_of_sync"
	MetadataSyncStatusPending         = "pending"
	MetadataSyncStatusFailed          = "failed"
	MetadataSyncStatusUnsupportedOnly = "unsupported_only"
	MetadataSyncStatusNoFiles         = "no_files"

	FileMetadataStatusInSync            = "in_sync"
	FileMetadataStatusOutOfSync         = "out_of_sync"
	FileMetadataStatusUnreadable        = "unreadable"
	FileMetadataStatusUnsupportedFormat = "unsupported_format"

	signedEPUBSyncError = "Signed EPUBs cannot be modified without invalidating their signatures."
)

// MetadataSyncFormatsSQL is used by book and health queries to select supported formats.
const MetadataSyncFormatsSQL = "('epub', 'pdf', 'mobi', 'azw3')"

type metadataFormat struct {
	inspect func([]byte, epub.CatalogMetadata) ([]epub.MetadataFieldDiff, error)
	rewrite func([]byte, epub.CatalogMetadata) ([]byte, error)
}

var metadataFormats = map[string]metadataFormat{
	"epub": {
		inspect: func(raw []byte, catalog epub.CatalogMetadata) ([]epub.MetadataFieldDiff, error) {
			embedded, err := epub.InspectMetadata(raw, nil)
			if err != nil {
				return nil, err
			}
			return epub.DiffMetadata(catalog, embedded), nil
		},
		rewrite: func(raw []byte, catalog epub.CatalogMetadata) ([]byte, error) {
			res, err := epub.SetMetadata(raw, catalog, epub.MetadataMutationOptions{RepairMimetype: true})
			if err != nil {
				return nil, err
			}
			return res.Data, nil
		},
	},
	"mobi": {inspect: mobi.DiffMetadata, rewrite: mobi.SetMetadata},
	"azw3": {inspect: mobi.DiffMetadata, rewrite: mobi.SetMetadata},
	"pdf": {
		inspect: pdf.DiffMetadata,
		rewrite: func(raw []byte, catalog epub.CatalogMetadata) ([]byte, error) {
			return pdf.SetMetadata(raw, catalog, time.Time{})
		},
	},
}

type metadataSyncFile struct {
	id, format, relativePath string
}

func (s *Service) metadataSyncFiles(ctx context.Context, bookID string) ([]metadataSyncFile, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, format, relative_path
		FROM book_files
		WHERE book_id = ?
		ORDER BY created_at ASC, id ASC
	`, bookID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var files []metadataSyncFile
	for rows.Next() {
		var file metadataSyncFile
		if err := rows.Scan(&file.id, &file.format, &file.relativePath); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func (s *Service) readMetadataSyncFile(f metadataSyncFile) (string, []byte, error) {
	label := strings.ToUpper(strings.TrimSpace(f.format))
	absPath, err := storage.ResolveUnderLibrary(s.libraryDir, f.relativePath)
	if err != nil {
		return "", nil, &userFacingTaskError{message: fmt.Sprintf("The %s file path is invalid.", label)}
	}
	raw, err := storage.ReadRegularFile(absPath, maxBookUploadBytes)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", nil, &userFacingTaskError{message: fmt.Sprintf("The %s file is missing from library storage.", label)}
	case errors.Is(err, storage.ErrFileReadLimit):
		return "", nil, &userFacingTaskError{message: fmt.Sprintf("The %s file exceeds the supported size limit.", label)}
	case err != nil:
		return "", nil, &userFacingTaskError{message: fmt.Sprintf("The %s file could not be read from disk.", label)}
	}
	return absPath, raw, nil
}

type BookFileMetadataSyncStatus struct {
	FileID       string                   `json:"fileId"`
	Format       string                   `json:"format"`
	RelativePath string                   `json:"relativePath"`
	Status       string                   `json:"status"`
	Message      string                   `json:"message,omitempty"`
	Diffs        []epub.MetadataFieldDiff `json:"diffs"`
}

type BookMetadataSyncStatus struct {
	BookID        string                       `json:"bookId"`
	OverallStatus string                       `json:"overallStatus"`
	Files         []BookFileMetadataSyncStatus `json:"files"`
	LatestTask    *BookFileTaskDTO             `json:"latestTask"`
}

// LoadBookCatalogMetadata reads the authoritative catalog fields for a book
// into the epub.CatalogMetadata representation used for inspection and writing.
func (s *Service) LoadBookCatalogMetadata(ctx context.Context, bookID string) (epub.CatalogMetadata, error) {
	var (
		title   string
		desc    sql.NullString
		pub     sql.NullString
		lang    sql.NullString
		pubName sql.NullString
		serName sql.NullString
		serIdx  sql.NullFloat64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT b.title, b.description, b.published, b.language, p.name, s.name, b.series_index
		FROM books b
		LEFT JOIN publishers p ON p.id = b.publisher_id
		LEFT JOIN series s ON s.id = b.series_id
		WHERE b.id = ?
		LIMIT 1
	`, bookID).Scan(&title, &desc, &pub, &lang, &pubName, &serName, &serIdx)
	if errors.Is(err, sql.ErrNoRows) {
		return epub.CatalogMetadata{}, httpapi.NewError(http.StatusNotFound, "Book not found")
	}
	if err != nil {
		return epub.CatalogMetadata{}, err
	}

	authors, err := s.loadOrderedBookAuthors(ctx, bookID)
	if err != nil {
		return epub.CatalogMetadata{}, err
	}

	genres, err := queryStringColumn(ctx, s.db, `
		SELECT g.name
		FROM book_genres bg
		INNER JOIN genres g ON g.id = bg.genre_id
		WHERE bg.book_id = ?
		ORDER BY g.name ASC
	`, bookID)
	if err != nil {
		return epub.CatalogMetadata{}, err
	}

	tags, err := queryStringColumn(ctx, s.db, `
		SELECT t.name
		FROM book_tags bt
		INNER JOIN tags t ON t.id = bt.tag_id
		WHERE bt.book_id = ?
		ORDER BY t.name ASC
	`, bookID)
	if err != nil {
		return epub.CatalogMetadata{}, err
	}
	subjects := uniqByLower(append(genres, tags...))

	isbn, err := s.loadPrimaryBookISBN(ctx, bookID)
	if err != nil {
		return epub.CatalogMetadata{}, err
	}

	var seriesIndex *float64
	if serIdx.Valid {
		v := serIdx.Float64
		seriesIndex = &v
	}

	return epub.CatalogMetadata{
		Title:       strings.TrimSpace(title),
		Authors:     authors,
		Description: strings.TrimSpace(desc.String),
		Publisher:   strings.TrimSpace(pubName.String),
		Published:   strings.TrimSpace(pub.String),
		Language:    strings.TrimSpace(lang.String),
		Subjects:    subjects,
		SeriesName:  strings.TrimSpace(serName.String),
		SeriesIndex: seriesIndex,
		ISBN:        isbn,
	}, nil
}

func (s *Service) loadPrimaryBookISBN(ctx context.Context, bookID string) (string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT type, value
		FROM book_identifiers
		WHERE book_id = ?
		ORDER BY type ASC, value ASC
	`, bookID)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()

	var isbn13, isbnGeneric, isbn10 string
	normReplacer := strings.NewReplacer("-", "", "_", "", " ", "")
	for rows.Next() {
		var typ, val string
		if err := rows.Scan(&typ, &val); err != nil {
			return "", err
		}
		cleanedVal := strings.TrimSpace(val)
		if cleanedVal == "" {
			continue
		}
		switch normReplacer.Replace(strings.ToLower(strings.TrimSpace(typ))) {
		case "isbn13":
			if isbn13 == "" {
				isbn13 = cleanedVal
			}
		case "isbn":
			if isbnGeneric == "" {
				isbnGeneric = cleanedVal
			}
		case "isbn10":
			if isbn10 == "" {
				isbn10 = cleanedVal
			}
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if isbn13 != "" {
		return isbn13, nil
	}
	if isbnGeneric != "" {
		return isbnGeneric, nil
	}
	return isbn10, nil
}

// InspectBookMetadataSync compares a book's authoritative catalog metadata
// against each attached file and combines the result with the latest sync task.
func (s *Service) InspectBookMetadataSync(ctx context.Context, bookID string) (BookMetadataSyncStatus, error) {
	catalog, err := s.LoadBookCatalogMetadata(ctx, bookID)
	if err != nil {
		return BookMetadataSyncStatus{}, err
	}

	bookFiles, err := s.metadataSyncFiles(ctx, bookID)
	if err != nil {
		return BookMetadataSyncStatus{}, err
	}

	latestTask, err := s.latestBookFileTaskByKind(ctx, bookID, FileTaskKindSyncMetadata)
	if err != nil {
		return BookMetadataSyncStatus{}, err
	}

	out := BookMetadataSyncStatus{
		BookID:     bookID,
		Files:      make([]BookFileMetadataSyncStatus, 0, len(bookFiles)),
		LatestTask: latestTask,
	}

	supportedCount := 0
	outOfSyncCount := 0
	unreadableCount := 0

	for _, f := range bookFiles {
		normFormat := strings.ToLower(strings.TrimSpace(f.format))
		format, supported := metadataFormats[normFormat]
		if !supported {
			label := strings.ToUpper(normFormat)
			if label == "" {
				label = "this"
			}
			out.Files = append(out.Files, BookFileMetadataSyncStatus{
				FileID:       f.id,
				Format:       f.format,
				RelativePath: f.relativePath,
				Status:       FileMetadataStatusUnsupportedFormat,
				Message:      fmt.Sprintf("Metadata writing is not yet supported for %s files.", label),
				Diffs:        make([]epub.MetadataFieldDiff, 0),
			})
			continue
		}

		supportedCount++
		entry := BookFileMetadataSyncStatus{
			FileID:       f.id,
			Format:       f.format,
			RelativePath: f.relativePath,
			Diffs:        make([]epub.MetadataFieldDiff, 0),
		}

		_, raw, err := s.readMetadataSyncFile(f)
		if err != nil {
			unreadableCount++
			entry.Status = FileMetadataStatusUnreadable
			entry.Message = classifyFileTaskError(ctx, FileTaskKindSyncMetadata, err)
			out.Files = append(out.Files, entry)
			continue
		}

		diffs, err := format.inspect(raw, catalog)
		if err != nil {
			unreadableCount++
			entry.Status = FileMetadataStatusUnreadable
			if normFormat == "pdf" && !errors.Is(err, pdf.ErrEncrypted) && !errors.Is(err, pdf.ErrSigned) {
				entry.Message = "The PDF file could not be inspected because it is invalid, damaged, or uses an unsupported structure."
			} else {
				entry.Message = classifyFileTaskError(ctx, FileTaskKindSyncMetadata, err)
			}
			out.Files = append(out.Files, entry)
			continue
		}

		entry.Diffs = diffs
		if len(diffs) == 0 {
			entry.Status = FileMetadataStatusInSync
		} else {
			outOfSyncCount++
			entry.Status = FileMetadataStatusOutOfSync
		}
		out.Files = append(out.Files, entry)
	}

	switch {
	case len(bookFiles) == 0:
		out.OverallStatus = MetadataSyncStatusNoFiles
	case supportedCount == 0:
		out.OverallStatus = MetadataSyncStatusUnsupportedOnly
	case latestTask != nil && (latestTask.Status == FileTaskStatusQueued || latestTask.Status == FileTaskStatusRunning):
		out.OverallStatus = MetadataSyncStatusPending
	case latestTask != nil && latestTask.Status == FileTaskStatusFailed && (outOfSyncCount > 0 || unreadableCount > 0):
		out.OverallStatus = MetadataSyncStatusFailed
	case outOfSyncCount > 0:
		out.OverallStatus = MetadataSyncStatusOutOfSync
	case unreadableCount > 0:
		out.OverallStatus = MetadataSyncStatusFailed
	default:
		out.OverallStatus = MetadataSyncStatusInSync
	}

	return out, nil
}

// EnqueueMetadataSync queues a background sync_metadata task for bookID if the
// book has at least one supported file. Repeated calls while a queued task exists
// coalesce onto that queued task; calls while a task is actively running queue
// one follow-up task so concurrent edits are not dropped.
func (s *Service) EnqueueMetadataSync(ctx context.Context, bookID, requestedBy string) (*BookFileTaskDTO, bool, error) {
	bookID = strings.TrimSpace(bookID)
	if bookID == "" {
		return nil, false, nil
	}

	s.fileTaskEnqueueMu.Lock()
	defer s.fileTaskEnqueueMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var hasSupportedFiles bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM book_files WHERE book_id = ? AND lower(trim(format)) IN `+MetadataSyncFormatsSQL+`
		)
	`, bookID).Scan(&hasSupportedFiles); err != nil {
		return nil, false, err
	}
	if !hasSupportedFiles {
		return nil, false, nil
	}

	existingRow := tx.QueryRowContext(ctx, `
		SELECT id, book_id, kind, source_file_id, target_format,
		       replace_existing, status, error, requested_by,
		       created_at, started_at, finished_at, updated_at
		FROM book_file_tasks
		WHERE book_id = ? AND kind = ? AND status = ?
		ORDER BY created_at ASC, rowid ASC
		LIMIT 1
	`, bookID, FileTaskKindSyncMetadata, FileTaskStatusQueued)
	if existing, err := scanBookFileTaskDTO(existingRow); err == nil {
		s.notifyFileTasks()
		return &existing, true, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}

	now := time.Now().UTC().Unix()
	taskID := uuid.NewString()
	var reqByVal any
	var reqByPtr *string
	if trimmed := strings.TrimSpace(requestedBy); trimmed != "" {
		reqByVal = trimmed
		reqByPtr = &trimmed
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO book_file_tasks (
			id, book_id, kind, source_file_id, target_format,
			replace_existing, status, error, requested_by,
			created_at, started_at, finished_at, updated_at
		) VALUES (?, ?, ?, NULL, NULL, 0, ?, NULL, ?, ?, NULL, NULL, ?)
	`, taskID, bookID, FileTaskKindSyncMetadata,
		FileTaskStatusQueued, reqByVal, now, now); err != nil {
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}

	s.notifyFileTasks()

	nowISO := formatUnixSecISO(now)
	dto := BookFileTaskDTO{
		ID:              taskID,
		BookID:          bookID,
		Kind:            FileTaskKindSyncMetadata,
		SourceFileID:    nil,
		ReplaceExisting: false,
		Status:          FileTaskStatusQueued,
		Error:           nil,
		RequestedBy:     reqByPtr,
		CreatedAt:       nowISO,
		StartedAt:       nil,
		FinishedAt:      nil,
		UpdatedAt:       nowISO,
	}
	return &dto, true, nil
}

func (s *Service) executeSyncMetadataTask(ctx context.Context, task fileTaskRecord) error {
	catalog, err := s.LoadBookCatalogMetadata(ctx, task.BookID)
	if err != nil {
		var httpErr *httpapi.HTTPError
		if errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound {
			return &userFacingTaskError{message: "Book no longer exists."}
		}
		return err
	}

	return storage.WithBookStorageLock(ctx, s.libraryDir, task.BookID, func() error {
		files, err := s.metadataSyncFiles(ctx, task.BookID)
		if err != nil {
			return err
		}

		var updates []storage.CoverUpdateFile
		var failures []string
		for _, f := range files {
			normFormat := strings.ToLower(strings.TrimSpace(f.format))
			format, supported := metadataFormats[normFormat]
			if !supported {
				continue
			}
			path, raw, err := s.readMetadataSyncFile(f)
			if err == nil {
				var updated []byte
				updated, err = format.rewrite(raw, catalog)
				if err == nil && len(updated) > maxBookUploadBytes {
					err = &userFacingTaskError{message: fmt.Sprintf("Updating the %s metadata would exceed the supported file size limit.", strings.ToUpper(normFormat))}
				}
				if err == nil && !bytes.Equal(raw, updated) {
					updates = append(updates, storage.CoverUpdateFile{TargetPath: path, Data: updated})
				}
			}
			if err != nil {
				if normFormat == "pdf" {
					err = pdfMetadataTaskError(err)
				}
				failures = append(failures, classifyFileTaskError(ctx, FileTaskKindSyncMetadata, err))
			}
		}

		if err := ctx.Err(); err != nil {
			return err
		}
		taskStatus := FileTaskStatusSucceeded
		var taskError any
		if len(failures) > 0 {
			taskStatus = FileTaskStatusFailed
			taskError = strings.Join(uniqByLower(failures), " ")
		}

		if len(updates) > 0 {
			targetDirAbs := filepath.Dir(updates[0].TargetPath)
			err := storage.WriteBookAssetFiles(
				ctx,
				s.db,
				s.libraryDir,
				task.BookID,
				targetDirAbs,
				updates,
				nil,
				func(op string) error {
					tx, err := s.db.BeginTx(ctx, nil)
					if err != nil {
						return err
					}
					defer func() { _ = tx.Rollback() }()

					var bookExists int
					if err := tx.QueryRowContext(ctx, `SELECT 1 FROM books WHERE id = ? LIMIT 1`, task.BookID).Scan(&bookExists); err != nil {
						if errors.Is(err, sql.ErrNoRows) {
							return &userFacingTaskError{message: "Book no longer exists."}
						}
						return err
					}

					now := time.Now().UTC().Unix()
					if err := storage.RecordOperation(ctx, tx, op, task.BookID, "cover", now); err != nil {
						return err
					}
					return tx.Commit()
				},
			)
			if err != nil {
				return err
			}
		}

		// The journal decision commits before storage installs the new bytes.
		// Publish the final status after readers can open the updated files.
		now := time.Now().UTC().Unix()
		_, err = s.db.ExecContext(ctx, `
			UPDATE book_file_tasks
			SET status = ?, error = ?, finished_at = ?, updated_at = ?
			WHERE id = ?
		`, taskStatus, taskError, now, now, task.ID)
		return err
	})
}

// GET /api/books/{id}/metadata-sync
func (s *Service) handleGetBookMetadataSync(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}
	if err := library.AssertBookVisible(ctx, s.db, userID, bookID); err != nil {
		s.writeErr(w, "GET /api/books/{id}/metadata-sync access failed", err)
		return
	}

	status, err := s.InspectBookMetadataSync(ctx, bookID)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/metadata-sync inspect failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    status,
	})
}

// POST /api/books/{id}/metadata-sync
func (s *Service) handlePostBookMetadataSync(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}
	if err := library.AssertBookEditor(ctx, s.db, userID, bookID); err != nil {
		s.writeErr(w, "POST /api/books/{id}/metadata-sync access failed", err)
		return
	}

	task, queued, err := s.EnqueueMetadataSync(ctx, bookID, userID)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/metadata-sync enqueue failed", err)
		return
	}
	if !queued || task == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "This book does not have a supported file to sync.")
		return
	}

	httpapi.WriteJSON(w, http.StatusAccepted, map[string]any{
		"success": true,
		"data": map[string]any{
			"task": task,
		},
	})
}
