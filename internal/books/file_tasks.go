package books

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/pdf"
	"github.com/lancewilhelm/delb/internal/storage"
)

const (
	FileTaskKindConvertEPUB  = "convert_epub"
	FileTaskKindSyncMetadata = "sync_metadata"

	FileTaskStatusQueued    = "queued"
	FileTaskStatusRunning   = "running"
	FileTaskStatusSucceeded = "succeeded"
	FileTaskStatusFailed    = "failed"

	interruptedFileTaskError = "Interrupted by server restart. Retry to run again."
	drmProtectedFileError    = "This file is DRM-protected and cannot be converted."
	existingEPUBTaskError    = "An EPUB file already exists for this book. Confirm replacement to overwrite it."
)

type BookFileTaskDTO struct {
	ID              string  `json:"id"`
	BookID          string  `json:"bookId"`
	Kind            string  `json:"kind"`
	SourceFileID    *string `json:"sourceFileId"`
	TargetFormat    *string `json:"targetFormat"`
	ReplaceExisting bool    `json:"replaceExisting"`
	Status          string  `json:"status"`
	Error           *string `json:"error"`
	RequestedBy     *string `json:"requestedBy"`
	CreatedAt       string  `json:"createdAt"`
	StartedAt       *string `json:"startedAt"`
	FinishedAt      *string `json:"finishedAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

type fileTaskRecord struct {
	ID              string
	BookID          string
	Kind            string
	SourceFileID    sql.NullString
	TargetFormat    sql.NullString
	ReplaceExisting bool
	RequestedBy     sql.NullString
}

type userFacingTaskError struct {
	message string
}

func (e *userFacingTaskError) Error() string {
	return e.message
}

// Start launches the background file task runner after storage recovery completes.
func (s *Service) Start(ctx context.Context, gate *storage.RecoveryGate) {
	s.startOnce.Do(func() {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			if gate != nil {
				if err := gate.Wait(ctx); err != nil {
					if ctx.Err() == nil {
						s.logger.Error("Storage recovery failed; file task runner did not start", "error", err)
					}
					return
				}
			}
			if err := s.RecoverInterruptedFileTasks(ctx); err != nil && ctx.Err() == nil {
				s.logger.Error("Could not recover interrupted file tasks", "error", err)
			}
			s.fileTaskLoop(ctx)
		}()
	})
}

// Wait blocks until the background file task runner has stopped.
func (s *Service) Wait() {
	s.wg.Wait()
}

func (s *Service) notifyFileTasks() {
	if s.wake == nil {
		return
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) fileTaskLoop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		if err := s.ProcessPendingFileTasks(ctx); err != nil && ctx.Err() == nil {
			s.logger.Error("Failed to process pending file tasks", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		}
	}
}

// RecoverInterruptedFileTasks marks any tasks left in the running state from an
// earlier process as failed so they stay visible and retryable without crash-looping.
func (s *Service) RecoverInterruptedFileTasks(ctx context.Context) error {
	now := time.Now().UTC().Unix()
	_, err := s.db.ExecContext(ctx, `
		UPDATE book_file_tasks
		SET status = ?, error = ?, finished_at = ?, updated_at = ?
		WHERE status = ?
	`, FileTaskStatusFailed, interruptedFileTaskError, now, now, FileTaskStatusRunning)
	return err
}

// ProcessPendingFileTasks runs all queued file tasks in creation order.
func (s *Service) ProcessPendingFileTasks(ctx context.Context) error {
	s.fileTaskRunMu.Lock()
	defer s.fileTaskRunMu.Unlock()

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		task, ok, err := s.claimNextQueuedFileTask(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		s.executeFileTask(ctx, task)
	}
}

func (s *Service) claimNextQueuedFileTask(ctx context.Context) (fileTaskRecord, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fileTaskRecord{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var rec fileTaskRecord
	var replaceInt int
	err = tx.QueryRowContext(ctx, `
		SELECT id, book_id, kind, source_file_id, target_format, replace_existing, requested_by
		FROM book_file_tasks
		WHERE status = ?
		ORDER BY created_at ASC, rowid ASC
		LIMIT 1
	`, FileTaskStatusQueued).Scan(
		&rec.ID,
		&rec.BookID,
		&rec.Kind,
		&rec.SourceFileID,
		&rec.TargetFormat,
		&replaceInt,
		&rec.RequestedBy,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return fileTaskRecord{}, false, nil
	}
	if err != nil {
		return fileTaskRecord{}, false, err
	}
	rec.ReplaceExisting = replaceInt != 0

	now := time.Now().UTC().Unix()
	res, err := tx.ExecContext(ctx, `
		UPDATE book_file_tasks
		SET status = ?, started_at = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, FileTaskStatusRunning, now, now, rec.ID, FileTaskStatusQueued)
	if err != nil {
		return fileTaskRecord{}, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fileTaskRecord{}, false, err
	}
	if n != 1 {
		return fileTaskRecord{}, false, nil
	}
	if err := tx.Commit(); err != nil {
		return fileTaskRecord{}, false, err
	}
	return rec, true, nil
}

func (s *Service) executeFileTask(ctx context.Context, task fileTaskRecord) {
	var err error
	switch task.Kind {
	case FileTaskKindConvertEPUB:
		err = s.executeConvertEPUBTask(ctx, task)
	case FileTaskKindSyncMetadata:
		err = s.executeSyncMetadataTask(ctx, task)
	default:
		err = &userFacingTaskError{message: "Unsupported file task."}
	}
	if err == nil {
		return
	}

	msg := classifyFileTaskError(ctx, task.Kind, err)
	s.logger.WarnContext(ctx, "book file task failed",
		"taskId", task.ID,
		"bookId", task.BookID,
		"kind", task.Kind,
		"error", err,
	)
	s.failFileTask(ctx, task.ID, msg)
}

func (s *Service) failFileTask(ctx context.Context, taskID, errMsg string) {
	now := time.Now().UTC().Unix()
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), `
		UPDATE book_file_tasks
		SET status = ?, error = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, FileTaskStatusFailed, errMsg, now, now, taskID, FileTaskStatusRunning); err != nil {
		s.logger.Error("Could not record file task failure", "taskId", taskID, "error", err)
	}
}

func pdfMetadataTaskError(err error) error {
	var userErr *userFacingTaskError
	if errors.As(err, &userErr) || errors.Is(err, pdf.ErrEncrypted) || errors.Is(err, pdf.ErrSigned) {
		return err
	}
	return &userFacingTaskError{message: "This PDF could not be updated because it is invalid, damaged, or uses an unsupported structure."}
}

func classifyFileTaskError(ctx context.Context, kind string, err error) string {
	var userErr *userFacingTaskError
	if errors.As(err, &userErr) && strings.TrimSpace(userErr.message) != "" {
		return userErr.message
	}
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return interruptedFileTaskError
	}
	if errors.Is(err, pdf.ErrEncrypted) || errors.Is(err, pdf.ErrSigned) {
		return err.Error()
	}
	var epubErr *epub.Error
	if errors.As(err, &epubErr) {
		switch epubErr.Code {
		case epub.ErrSignedEpub:
			return signedEPUBSyncError
		case epub.ErrArchiveLimitExceeded:
			return "This EPUB exceeds the archive size limit."
		case epub.ErrInvalidEpub:
			return "This EPUB could not be updated because it is invalid or damaged."
		default:
			if strings.TrimSpace(epubErr.Message) != "" {
				return epubErr.Message
			}
		}
	}
	var mobiErr *mobi.Error
	if errors.As(err, &mobiErr) {
		if kind == FileTaskKindSyncMetadata {
			return mobiErr.Message
		}
		switch mobiErr.Code {
		case mobi.ErrProtectedMobi:
			return drmProtectedFileError
		case mobi.ErrUnsupportedFormat:
			return "This file format is not supported for EPUB conversion."
		case mobi.ErrFileTooLarge:
			return "This file is too large to convert to EPUB."
		case mobi.ErrInvalidMobi:
			return "This file could not be converted because it is invalid or damaged."
		}
	}
	if kind == FileTaskKindSyncMetadata {
		return "Book file metadata update failed."
	}
	return "EPUB conversion failed."
}

func (s *Service) executeConvertEPUBTask(ctx context.Context, task fileTaskRecord) error {
	var title string
	var language, coverImagePath sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT title, language, cover_image_path
		FROM books
		WHERE id = ?
		LIMIT 1
	`, task.BookID).Scan(&title, &language, &coverImagePath)
	if errors.Is(err, sql.ErrNoRows) {
		return &userFacingTaskError{message: "Book no longer exists."}
	}
	if err != nil {
		return err
	}

	authors, err := s.loadOrderedBookAuthors(ctx, task.BookID)
	if err != nil {
		return err
	}

	if !task.SourceFileID.Valid || strings.TrimSpace(task.SourceFileID.String) == "" {
		return &userFacingTaskError{message: "The source file is no longer attached to this book."}
	}

	var srcFormat, srcRelPath string
	err = s.db.QueryRowContext(ctx, `
		SELECT format, relative_path
		FROM book_files
		WHERE id = ? AND book_id = ?
		LIMIT 1
	`, task.SourceFileID.String, task.BookID).Scan(&srcFormat, &srcRelPath)
	if errors.Is(err, sql.ErrNoRows) {
		return &userFacingTaskError{message: "The source file is no longer attached to this book."}
	}
	if err != nil {
		return err
	}

	normFormat := strings.ToLower(strings.TrimSpace(srcFormat))
	if normFormat != "mobi" && normFormat != "azw3" {
		return &userFacingTaskError{message: "Only MOBI and AZW3 files can be converted to EPUB."}
	}

	srcAbs, err := storage.ResolveUnderLibrary(s.libraryDir, srcRelPath)
	if err != nil {
		return &userFacingTaskError{message: "The source file path is invalid."}
	}
	raw, err := storage.ReadRegularFile(srcAbs, maxBookUploadBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &userFacingTaskError{message: "The source file is missing from library storage."}
		}
		if errors.Is(err, storage.ErrFileReadLimit) {
			return &userFacingTaskError{message: "The source file exceeds the conversion size limit."}
		}
		return err
	}

	coverBytes := s.loadBookCoverBytesForConversion(coverImagePath)

	converted, err := mobi.ConvertToEPUB(raw, mobi.ConvertOptions{
		Metadata: mobi.ConvertMetadata{
			Title:    title,
			Authors:  authors,
			Language: strings.TrimSpace(language.String),
			Cover:    coverBytes,
		},
	})
	if err != nil {
		return err
	}

	return storage.WithBookStorageLock(ctx, s.libraryDir, task.BookID, func() error {
		type existingFile struct {
			id           string
			relativePath string
		}
		rows, err := s.db.QueryContext(ctx, `
			SELECT id, relative_path
			FROM book_files
			WHERE book_id = ? AND lower(format) = 'epub'
			ORDER BY created_at ASC, id ASC
		`, task.BookID)
		if err != nil {
			return err
		}
		var existingEPUBs []existingFile
		for rows.Next() {
			var ef existingFile
			if err := rows.Scan(&ef.id, &ef.relativePath); err != nil {
				_ = rows.Close()
				return err
			}
			existingEPUBs = append(existingEPUBs, ef)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}

		if len(existingEPUBs) > 0 && !task.ReplaceExisting {
			return &userFacingTaskError{message: existingEPUBTaskError}
		}

		relDir, _, err := storage.ResolveBookStorageDir(ctx, s.db, s.libraryDir, task.BookID)
		if err != nil {
			return err
		}
		newID := uuid.NewString()
		rel := path.Join(relDir, newID+".epub")

		if len(existingEPUBs) == 1 {
			old := existingEPUBs[0]
			var shared bool
			err = s.db.QueryRowContext(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM book_files WHERE relative_path = ? AND id <> ?
					UNION ALL
					SELECT 1 FROM books WHERE cover_image_path = ?
				)
			`, old.relativePath, old.id, old.relativePath).Scan(&shared)
			if err != nil {
				return err
			}
			if !shared && strings.EqualFold(path.Ext(old.relativePath), ".epub") {
				if _, rerr := storage.ResolveUnderLibrary(s.libraryDir, old.relativePath); rerr == nil {
					rel = old.relativePath
				}
			}
		}

		var staleAbsPaths []string
		for _, old := range existingEPUBs {
			if old.relativePath == "" || old.relativePath == rel {
				continue
			}
			var shared bool
			err = s.db.QueryRowContext(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM book_files WHERE relative_path = ? AND (book_id <> ? OR lower(format) <> 'epub')
					UNION ALL
					SELECT 1 FROM books WHERE cover_image_path = ?
				)
			`, old.relativePath, task.BookID, old.relativePath).Scan(&shared)
			if err != nil {
				return err
			}
			if !shared {
				if absOld, rerr := storage.ResolveUnderLibrary(s.libraryDir, old.relativePath); rerr == nil {
					staleAbsPaths = append(staleAbsPaths, absOld)
				}
			}
		}

		target, err := storage.ResolveUnderLibrary(s.libraryDir, rel)
		if err != nil {
			return err
		}

		return storage.WriteBookAssetFiles(
			ctx,
			s.db,
			s.libraryDir,
			task.BookID,
			filepath.Dir(target),
			[]storage.CoverUpdateFile{{TargetPath: target, Data: converted.EPUB}},
			staleAbsPaths,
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

				var existingCount int
				if err := tx.QueryRowContext(ctx, `
					SELECT COUNT(*) FROM book_files WHERE book_id = ? AND lower(format) = 'epub'
				`, task.BookID).Scan(&existingCount); err != nil {
					return err
				}
				if existingCount > 0 && !task.ReplaceExisting {
					return &userFacingTaskError{message: existingEPUBTaskError}
				}

				if existingCount > 0 {
					if _, err := tx.ExecContext(ctx, `
						DELETE FROM book_files WHERE book_id = ? AND lower(format) = 'epub'
					`, task.BookID); err != nil {
						return err
					}
					if _, err := tx.ExecContext(ctx, `
						DELETE FROM user_book_reading_position WHERE book_id = ?
					`, task.BookID); err != nil {
						return err
					}
				}

				now := time.Now().UTC().Unix()
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO book_files (id, book_id, format, relative_path, created_at)
					VALUES (?, ?, 'epub', ?, ?)
				`, newID, task.BookID, rel, now); err != nil {
					return err
				}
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

func (s *Service) loadOrderedBookAuthors(ctx context.Context, bookID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.name
		FROM book_authors ba
		INNER JOIN authors a ON a.id = ba.author_id
		WHERE ba.book_id = ?
		ORDER BY COALESCE(ba.position, 2147483647) ASC, a.name ASC
	`, bookID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var authors []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			authors = append(authors, trimmed)
		}
	}
	return authors, rows.Err()
}

func (s *Service) loadBookCoverBytesForConversion(coverImagePath sql.NullString) []byte {
	if !coverImagePath.Valid || strings.TrimSpace(coverImagePath.String) == "" {
		return nil
	}
	relFromLibrary := strings.TrimPrefix(storage.NormalizePosix(strings.TrimSpace(coverImagePath.String)), "library/")
	coverDirPosix := path.Dir(relFromLibrary)

	chosenAbs, err := findBookCoverSource(s.libraryDir, coverDirPosix)
	if err != nil || chosenAbs == "" {
		if directAbs, derr := storage.ResolveUnderLibrary(s.libraryDir, relFromLibrary); derr == nil && fileExistsNonEmpty(directAbs) {
			chosenAbs = directAbs
		}
	}
	if chosenAbs == "" {
		return nil
	}

	raw, err := storage.ReadRegularFile(chosenAbs, maxCoverUploadBytes)
	if err != nil || len(raw) == 0 {
		return nil
	}
	if isDirectEPUBCoverImage(raw) {
		return raw
	}
	img, _, err := DecodeImageAndOrient(raw)
	if err != nil {
		return nil
	}
	encoded, err := EncodeJPEG(img, 95)
	if err != nil {
		return nil
	}
	return encoded
}

func isDirectEPUBCoverImage(data []byte) bool {
	switch {
	case len(data) >= 2 && data[0] == 0xff && data[1] == 0xd8:
		return true
	case len(data) >= 4 && bytes.Equal(data[0:4], []byte{0x89, 'P', 'N', 'G'}):
		return true
	case len(data) >= 3 && bytes.Equal(data[0:3], []byte("GIF")):
		return true
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return true
	default:
		return false
	}
}

// bookFileTaskColumns lists the book_file_tasks columns in the order that
// scanBookFileTaskDTO reads them.
const bookFileTaskColumns = `id, book_id, kind, source_file_id, target_format,
	replace_existing, status, error, requested_by,
	created_at, started_at, finished_at, updated_at`

func insertFileTask(
	ctx context.Context,
	tx *sql.Tx,
	bookID, kind string,
	sourceFileID, targetFormat *string,
	replaceExisting bool,
	requestedBy *string,
) (BookFileTaskDTO, error) {
	now := time.Now().UTC().Unix()
	return scanBookFileTaskDTO(tx.QueryRowContext(ctx, `
		INSERT INTO book_file_tasks (
			id, book_id, kind, source_file_id, target_format,
			replace_existing, status, requested_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING `+bookFileTaskColumns,
		uuid.NewString(), bookID, kind, sourceFileID, targetFormat,
		replaceExisting, FileTaskStatusQueued, requestedBy, now, now))
}

func scanBookFileTaskDTO(scanner interface{ Scan(...any) error }) (BookFileTaskDTO, error) {
	var dto BookFileTaskDTO
	var sourceFileID, targetFormat, taskErr, requestedBy sql.NullString
	var replaceInt int
	var createdAt, updatedAt int64
	var startedAt, finishedAt sql.NullInt64

	if err := scanner.Scan(
		&dto.ID,
		&dto.BookID,
		&dto.Kind,
		&sourceFileID,
		&targetFormat,
		&replaceInt,
		&dto.Status,
		&taskErr,
		&requestedBy,
		&createdAt,
		&startedAt,
		&finishedAt,
		&updatedAt,
	); err != nil {
		return BookFileTaskDTO{}, err
	}
	dto.SourceFileID = sqlutil.NullStringPtr(sourceFileID)
	dto.TargetFormat = sqlutil.NullStringPtr(targetFormat)
	dto.ReplaceExisting = replaceInt != 0
	dto.Error = sqlutil.NullStringPtr(taskErr)
	dto.RequestedBy = sqlutil.NullStringPtr(requestedBy)
	dto.CreatedAt = formatUnixSecISO(createdAt)
	dto.StartedAt = formatNullUnixSecISO(startedAt)
	dto.FinishedAt = formatNullUnixSecISO(finishedAt)
	dto.UpdatedAt = formatUnixSecISO(updatedAt)
	return dto, nil
}
