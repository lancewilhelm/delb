package books

import (
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

const (
	epubExistsConflictMessage = "An EPUB already exists for this book. Replacing it clears saved reading positions for all readers while keeping reading status and progress history."
	recentFileTasksLimit      = 10
)

type createConversionRequest struct {
	SourceFileID    string `json:"sourceFileId"`
	ReplaceExisting bool   `json:"replaceExisting"`
}

// GET /api/books/{id}/file-tasks
func (s *Service) handleListBookFileTasks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}
	if err := library.AssertBookVisible(ctx, s.db, userID, bookID); err != nil {
		s.writeErr(w, "GET /api/books/{id}/file-tasks access failed", err)
		return
	}

	tasks, err := s.listRecentBookFileTasks(ctx, bookID, recentFileTasksLimit)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/file-tasks query failed", err)
		return
	}
	latestConversion, err := s.latestBookFileTaskByKind(ctx, bookID, FileTaskKindConvertEPUB)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/file-tasks latest query failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"latestConversion": latestConversion,
			"tasks":            tasks,
		},
	})
}

// POST /api/books/{id}/conversions
func (s *Service) handleCreateConversion(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		httpapi.WriteError(w, http.StatusUnsupportedMediaType, "Expected a JSON request")
		return
	}

	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}

	var input createConversionRequest
	if err := httpapi.DecodeJSON(r, &input, 4096, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	task, err := s.enqueueEPUBConversion(ctx, userID, bookID, input)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/conversions failed", err)
		return
	}
	s.notifyFileTasks()

	httpapi.WriteJSON(w, http.StatusAccepted, map[string]any{
		"success": true,
		"data": map[string]any{
			"task": task,
		},
	})
}

func (s *Service) enqueueEPUBConversion(
	ctx context.Context,
	userID, bookID string,
	input createConversionRequest,
) (BookFileTaskDTO, error) {
	if err := library.AssertBookEditor(ctx, s.db, userID, bookID); err != nil {
		return BookFileTaskDTO{}, err
	}

	sourceFileID := strings.TrimSpace(input.SourceFileID)
	if sourceFileID == "" {
		return BookFileTaskDTO{}, httpapi.NewError(http.StatusBadRequest, "Choose a MOBI or AZW3 file to convert.")
	}

	s.fileTaskEnqueueMu.Lock()
	defer s.fileTaskEnqueueMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return BookFileTaskDTO{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := library.AssertBookEditor(ctx, tx, userID, bookID); err != nil {
		return BookFileTaskDTO{}, err
	}

	var sourceFormat string
	err = tx.QueryRowContext(ctx, `
		SELECT format
		FROM book_files
		WHERE id = ? AND book_id = ?
		LIMIT 1
	`, sourceFileID, bookID).Scan(&sourceFormat)
	if errors.Is(err, sql.ErrNoRows) {
		return BookFileTaskDTO{}, httpapi.NewError(http.StatusBadRequest, "The selected source file does not belong to this book.")
	}
	if err != nil {
		return BookFileTaskDTO{}, err
	}
	normFormat := strings.ToLower(strings.TrimSpace(sourceFormat))
	if normFormat != "mobi" && normFormat != "azw3" {
		return BookFileTaskDTO{}, httpapi.NewError(http.StatusBadRequest, "Only MOBI and AZW3 files can be converted to EPUB.")
	}

	inProgress, err := conversionPending(ctx, tx, bookID)
	if err != nil {
		return BookFileTaskDTO{}, err
	}
	if inProgress {
		return BookFileTaskDTO{}, httpapi.NewErrorWithData(
			http.StatusConflict,
			"An EPUB conversion is already in progress for this book.",
			map[string]any{"code": "conversion_in_progress"},
		)
	}

	var hasEPUB bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM book_files WHERE book_id = ? AND lower(format) = 'epub'
		)
	`, bookID).Scan(&hasEPUB); err != nil {
		return BookFileTaskDTO{}, err
	}
	if hasEPUB && !input.ReplaceExisting {
		return BookFileTaskDTO{}, httpapi.NewErrorWithData(
			http.StatusConflict,
			epubExistsConflictMessage,
			map[string]any{"code": "epub_exists"},
		)
	}

	taskID, now, err := insertEPUBConversion(ctx, tx, userID, bookID, sourceFileID, input.ReplaceExisting)
	if err != nil {
		return BookFileTaskDTO{}, err
	}

	if err := tx.Commit(); err != nil {
		return BookFileTaskDTO{}, err
	}

	srcCopy := sourceFileID
	targetCopy := "epub"
	userCopy := userID
	nowISO := formatUnixSecISO(now)
	return BookFileTaskDTO{
		ID:              taskID,
		BookID:          bookID,
		Kind:            FileTaskKindConvertEPUB,
		SourceFileID:    &srcCopy,
		TargetFormat:    &targetCopy,
		ReplaceExisting: input.ReplaceExisting,
		Status:          FileTaskStatusQueued,
		Error:           nil,
		RequestedBy:     &userCopy,
		CreatedAt:       nowISO,
		StartedAt:       nil,
		FinishedAt:      nil,
		UpdatedAt:       nowISO,
	}, nil
}

func conversionPending(ctx context.Context, tx *sql.Tx, bookID string) (bool, error) {
	var pending bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM book_file_tasks
			WHERE book_id = ? AND kind = ? AND status IN (?, ?)
		)
	`, bookID, FileTaskKindConvertEPUB, FileTaskStatusQueued, FileTaskStatusRunning).Scan(&pending)
	return pending, err
}

func insertEPUBConversion(ctx context.Context, tx *sql.Tx, userID, bookID, sourceFileID string, replaceExisting bool) (string, int64, error) {
	now := time.Now().UTC().Unix()
	taskID := uuid.NewString()
	_, err := tx.ExecContext(ctx, `
		INSERT INTO book_file_tasks (
			id, book_id, kind, source_file_id, target_format,
			replace_existing, status, requested_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, 'epub', ?, ?, ?, ?, ?)
	`, taskID, bookID, FileTaskKindConvertEPUB, sourceFileID,
		replaceExisting, FileTaskStatusQueued, userID, now, now)
	return taskID, now, err
}

func (s *Service) listRecentBookFileTasks(ctx context.Context, bookID string, limit int) ([]BookFileTaskDTO, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, book_id, kind, source_file_id, target_format,
		       replace_existing, status, error, requested_by,
		       created_at, started_at, finished_at, updated_at
		FROM book_file_tasks
		WHERE book_id = ?
		ORDER BY created_at DESC, rowid DESC
		LIMIT ?
	`, bookID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]BookFileTaskDTO, 0)
	for rows.Next() {
		dto, err := scanBookFileTaskDTO(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, rows.Err()
}

func (s *Service) latestBookFileTaskByKind(ctx context.Context, bookID, kind string) (*BookFileTaskDTO, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, book_id, kind, source_file_id, target_format,
		       replace_existing, status, error, requested_by,
		       created_at, started_at, finished_at, updated_at
		FROM book_file_tasks
		WHERE book_id = ? AND kind = ?
		ORDER BY created_at DESC, rowid DESC
		LIMIT 1
	`, bookID, kind)
	dto, err := scanBookFileTaskDTO(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &dto, nil
}
