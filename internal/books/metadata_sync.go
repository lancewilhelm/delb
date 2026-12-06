package books

import (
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

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, format, relative_path
		FROM book_files
		WHERE book_id = ?
		ORDER BY created_at ASC, id ASC
	`, bookID)
	if err != nil {
		return BookMetadataSyncStatus{}, err
	}
	type fileRow struct {
		id           string
		format       string
		relativePath string
	}
	var bookFiles []fileRow
	for rows.Next() {
		var f fileRow
		if err := rows.Scan(&f.id, &f.format, &f.relativePath); err != nil {
			_ = rows.Close()
			return BookMetadataSyncStatus{}, err
		}
		bookFiles = append(bookFiles, f)
	}
	if err := rows.Close(); err != nil {
		return BookMetadataSyncStatus{}, err
	}
	if err := rows.Err(); err != nil {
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

	epubCount := 0
	outOfSyncCount := 0
	unreadableCount := 0

	for _, f := range bookFiles {
		normFormat := strings.ToLower(strings.TrimSpace(f.format))
		if normFormat != "epub" {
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

		epubCount++
		entry := BookFileMetadataSyncStatus{
			FileID:       f.id,
			Format:       f.format,
			RelativePath: f.relativePath,
			Diffs:        make([]epub.MetadataFieldDiff, 0),
		}

		absPath, rerr := storage.ResolveUnderLibrary(s.libraryDir, f.relativePath)
		if rerr != nil {
			unreadableCount++
			entry.Status = FileMetadataStatusUnreadable
			entry.Message = "The EPUB file path is invalid."
			out.Files = append(out.Files, entry)
			continue
		}
		raw, rerr := storage.ReadRegularFile(absPath, maxBookUploadBytes)
		if rerr != nil {
			unreadableCount++
			entry.Status = FileMetadataStatusUnreadable
			if errors.Is(rerr, os.ErrNotExist) {
				entry.Message = "The EPUB file is missing from library storage."
			} else if errors.Is(rerr, storage.ErrFileReadLimit) {
				entry.Message = "The EPUB file exceeds the supported size limit."
			} else {
				entry.Message = "The EPUB file could not be read from disk."
			}
			out.Files = append(out.Files, entry)
			continue
		}

		embedded, ierr := epub.InspectMetadata(raw, nil)
		if ierr != nil {
			unreadableCount++
			entry.Status = FileMetadataStatusUnreadable
			var epubErr *epub.Error
			if errors.As(ierr, &epubErr) && strings.TrimSpace(epubErr.Message) != "" {
				entry.Message = epubErr.Message
			} else {
				entry.Message = "The EPUB file could not be inspected because it is invalid or damaged."
			}
			out.Files = append(out.Files, entry)
			continue
		}

		diffs := epub.DiffMetadata(catalog, embedded)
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
	case epubCount == 0:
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
// book has at least one EPUB file. Repeated calls while a queued task exists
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

	var hasEPUB bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM book_files WHERE book_id = ? AND lower(format) = 'epub'
		)
	`, bookID).Scan(&hasEPUB); err != nil {
		return nil, false, err
	}
	if !hasEPUB {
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
	targetFormat := "epub"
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
		) VALUES (?, ?, ?, NULL, ?, 0, ?, NULL, ?, ?, NULL, NULL, ?)
	`, taskID, bookID, FileTaskKindSyncMetadata, targetFormat,
		FileTaskStatusQueued, reqByVal, now, now); err != nil {
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}

	s.notifyFileTasks()

	nowISO := formatUnixSecISO(now)
	targetCopy := targetFormat
	dto := BookFileTaskDTO{
		ID:              taskID,
		BookID:          bookID,
		Kind:            FileTaskKindSyncMetadata,
		SourceFileID:    nil,
		TargetFormat:    &targetCopy,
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
		rows, err := s.db.QueryContext(ctx, `
			SELECT id, relative_path
			FROM book_files
			WHERE book_id = ? AND lower(format) = 'epub'
			ORDER BY created_at ASC, id ASC
		`, task.BookID)
		if err != nil {
			return err
		}
		type epubFile struct {
			id           string
			relativePath string
		}
		var epubFiles []epubFile
		for rows.Next() {
			var ef epubFile
			if err := rows.Scan(&ef.id, &ef.relativePath); err != nil {
				_ = rows.Close()
				return err
			}
			epubFiles = append(epubFiles, ef)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}

		if len(epubFiles) == 0 {
			now := time.Now().UTC().Unix()
			_, err := s.db.ExecContext(ctx, `
				UPDATE book_file_tasks
				SET status = ?, error = NULL, finished_at = ?, updated_at = ?
				WHERE id = ?
			`, FileTaskStatusSucceeded, now, now, task.ID)
			return err
		}

		updates := make([]storage.CoverUpdateFile, 0, len(epubFiles))
		for _, ef := range epubFiles {
			absPath, err := storage.ResolveUnderLibrary(s.libraryDir, ef.relativePath)
			if err != nil {
				return &userFacingTaskError{message: "An EPUB file path for this book is invalid."}
			}
			raw, err := storage.ReadRegularFile(absPath, maxBookUploadBytes)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return &userFacingTaskError{message: "An EPUB file for this book is missing from library storage."}
				}
				if errors.Is(err, storage.ErrFileReadLimit) {
					return &userFacingTaskError{message: "An EPUB file for this book exceeds the supported size limit."}
				}
				return err
			}

			res, err := epub.SetMetadata(raw, catalog, epub.MetadataMutationOptions{
				RepairMimetype: true,
			})
			if err != nil {
				return err
			}
			updates = append(updates, storage.CoverUpdateFile{
				TargetPath: absPath,
				Data:       res.Data,
			})
		}

		targetDirAbs := filepath.Dir(updates[0].TargetPath)
		return storage.WriteBookAssetFiles(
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
				if _, err := tx.ExecContext(ctx, `
					UPDATE book_file_tasks
					SET status = ?, error = NULL, finished_at = ?, updated_at = ?
					WHERE id = ?
				`, FileTaskStatusSucceeded, now, now, task.ID); err != nil {
					return err
				}
				return tx.Commit()
			},
		)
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
		httpapi.WriteError(w, http.StatusBadRequest, "This book does not have an EPUB file to sync.")
		return
	}

	httpapi.WriteJSON(w, http.StatusAccepted, map[string]any{
		"success": true,
		"data": map[string]any{
			"task": task,
		},
	})
}
