package books

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/storage"
)

type mergeBooksRequest struct {
	PrimaryBookID    string   `json:"primaryBookId"`
	SecondaryBookIDs []string `json:"secondaryBookIds"`
}

type mergeBooksResult struct {
	PrimaryBookID       string   `json:"primaryBookId"`
	MergedBookIDs       []string `json:"mergedBookIds"`
	FilesAdded          int      `json:"filesAdded"`
	ReadingRecordsMoved int64    `json:"readingRecordsMoved"`
}

func (s *Service) handleMergeBooks(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}

	var request mergeBooksRequest
	if err := httpapi.DecodeJSON(r, &request, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	request.PrimaryBookID = strings.TrimSpace(request.PrimaryBookID)
	if request.PrimaryBookID == "" || len(request.SecondaryBookIDs) == 0 {
		httpapi.WriteError(w, http.StatusBadRequest, "Choose a primary book and at least one duplicate.")
		return
	}
	for index, id := range request.SecondaryBookIDs {
		id = strings.TrimSpace(id)
		if id == "" || id == request.PrimaryBookID {
			httpapi.WriteError(w, http.StatusBadRequest, "The duplicates must be different books from the primary book.")
			return
		}
		request.SecondaryBookIDs[index] = id
	}
	request.SecondaryBookIDs = dedupeStrings(request.SecondaryBookIDs)

	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookIDs := append([]string{request.PrimaryBookID}, request.SecondaryBookIDs...)
	if err := assertMergeAccess(ctx, s.db, userID, bookIDs); err != nil {
		s.writeErr(w, "POST /api/books/merge access failed", err)
		return
	}
	slices.Sort(bookIDs)

	result := mergeBooksResult{PrimaryBookID: request.PrimaryBookID, MergedBookIDs: request.SecondaryBookIDs}
	err := s.withMergeLocks(ctx, bookIDs, func() error {
		if err := assertMergeAccess(ctx, s.db, userID, bookIDs); err != nil {
			return err
		}
		return s.mergeBooks(ctx, userID, bookIDs, request, &result)
	})
	if err != nil {
		s.writeErrWithFallback(w, "POST /api/books/merge failed", "Could not merge the selected books.", err)
		return
	}

	if _, _, err := s.EnqueueMetadataSync(context.WithoutCancel(ctx), request.PrimaryBookID, userID); err != nil {
		s.logger.WarnContext(ctx, "Enqueue metadata sync after book merge", "bookId", request.PrimaryBookID, "error", err)
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": result})
}

func assertMergeAccess(ctx context.Context, q library.Queryable, userID string, bookIDs []string) error {
	for _, id := range bookIDs {
		if err := library.AssertBookEditor(ctx, q, userID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) withMergeLocks(ctx context.Context, sortedIDs []string, work func() error) error {
	if len(sortedIDs) == 0 {
		return work()
	}
	return storage.WithBookStorageLock(ctx, s.libraryDir, sortedIDs[0], func() error {
		return s.withMergeLocks(ctx, sortedIDs[1:], work)
	})
}

func (s *Service) mergeBooks(ctx context.Context, userID string, bookIDs []string, request mergeBooksRequest, result *mergeBooksResult) error {
	primary := request.PrimaryBookID
	assets, err := s.planMergeAssets(ctx, request)
	if err != nil {
		return err
	}
	result.FilesAdded = len(assets.files)

	var deletes []*storage.StoredDelete
	committed := false
	commit := func(operationID string) error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := assertMergeAccess(ctx, tx, userID, bookIDs); err != nil {
			return err
		}

		sources, err := s.mergeDeleteSources(ctx, tx, request.SecondaryBookIDs, assets)
		if err != nil {
			return err
		}
		now := time.Now().Unix()
		for _, secondary := range request.SecondaryBookIDs {
			if len(sources[secondary]) != 0 {
				pending, err := storage.BeginStoredDelete(s.libraryDir, secondary, sources[secondary], true)
				if err != nil {
					return err
				}
				deletes = append(deletes, pending)
				if err := storage.RecordOperation(ctx, tx, pending.ID(), secondary, "delete", now); err != nil {
					return err
				}
			}
		}

		if err := assets.apply(ctx, tx, primary, now); err != nil {
			return err
		}
		for _, secondary := range request.SecondaryBookIDs {
			if err := mergeCatalog(ctx, tx, primary, secondary); err != nil {
				return err
			}
			moved, err := mergeReadingRecords(ctx, tx, primary, secondary)
			if err != nil {
				return err
			}
			result.ReadingRecordsMoved += moved
			if _, err := tx.ExecContext(ctx, `DELETE FROM books WHERE id = ?`, secondary); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE books SET updated_at = ? WHERE id = ?`, now, primary); err != nil {
			return err
		}
		if operationID != "" {
			if err := storage.RecordOperation(ctx, tx, operationID, primary, "cover", now); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		committed = true
		return nil
	}

	if len(assets.writes) == 0 {
		err = commit("")
	} else {
		err = storage.WriteBookAssetFiles(context.WithoutCancel(ctx), s.db, s.libraryDir, primary, assets.dir, assets.writes, nil, commit)
	}
	if err != nil && committed {
		// Recovery installs the committed primary assets before deleting any originals.
		s.logger.ErrorContext(ctx, "Finalize stored assets after book merge", "bookId", primary, "error", err)
		return nil
	}
	cleanupCtx := context.WithoutCancel(ctx)
	decision := storage.DBDeleteDecision(s.db)
	for _, pending := range deletes {
		if finishErr := pending.Finish(cleanupCtx, decision); finishErr != nil {
			s.logger.ErrorContext(ctx, "Finalize stored delete after book merge", "operationId", pending.ID(), "error", finishErr)
		}
	}
	return err
}

func mergeCatalog(ctx context.Context, tx *sql.Tx, primary, secondary string) error {
	var calibreID sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT calibre_book_id FROM books WHERE id = ?`, secondary).Scan(&calibreID); err != nil {
		return err
	}
	if calibreID.Valid {
		// The Calibre ID is unique across books, including within this transaction.
		if _, err := tx.ExecContext(ctx, `UPDATE books SET calibre_book_id = NULL WHERE id = ?`, secondary); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE books AS kept SET
			description = CASE WHEN COALESCE(TRIM(kept.description), '') = '' AND TRIM(secondary.description) != ''
				THEN secondary.description ELSE kept.description END,
			publisher_id = COALESCE(kept.publisher_id, secondary.publisher_id),
			published = CASE WHEN COALESCE(TRIM(kept.published), '') = '' AND TRIM(secondary.published) != ''
				THEN secondary.published ELSE kept.published END,
			published_at = COALESCE(kept.published_at, secondary.published_at),
			language = CASE WHEN COALESCE(TRIM(kept.language), '') = '' AND TRIM(secondary.language) != ''
				THEN secondary.language ELSE kept.language END,
			pages = COALESCE(kept.pages, secondary.pages),
			series_id = COALESCE(kept.series_id, secondary.series_id),
			series_index = CASE
				WHEN kept.series_id IS NULL AND secondary.series_id IS NOT NULL THEN secondary.series_index
				WHEN kept.series_id = secondary.series_id THEN COALESCE(kept.series_index, secondary.series_index)
				ELSE kept.series_index
			END,
			calibre_book_id = COALESCE(kept.calibre_book_id, ?),
			has_physical_copy = kept.has_physical_copy OR secondary.has_physical_copy,
			has_audiobook_copy = kept.has_audiobook_copy OR secondary.has_audiobook_copy
		FROM books AS secondary
		WHERE kept.id = ? AND secondary.id = ?
	`, calibreID, primary, secondary); err != nil {
		return err
	}

	for _, query := range []string{
		`INSERT INTO book_authors (book_id, author_id, position)
		 SELECT ?1, ba.author_id,
		        (SELECT COALESCE(MAX(position), -1) FROM book_authors WHERE book_id = ?1)
		          + ROW_NUMBER() OVER (ORDER BY ba.position, a.name, a.id)
		 FROM book_authors ba JOIN authors a ON a.id = ba.author_id
		 WHERE ba.book_id = ?2 AND NOT EXISTS (
		   SELECT 1 FROM book_authors WHERE book_id = ?1 AND author_id = ba.author_id
		 ) ON CONFLICT DO NOTHING`,
		`INSERT INTO book_tags (book_id, tag_id)
		 SELECT ?, tag_id FROM book_tags WHERE book_id = ? ON CONFLICT DO NOTHING`,
		`INSERT INTO book_genres (book_id, genre_id)
		 SELECT ?, genre_id FROM book_genres WHERE book_id = ? ON CONFLICT DO NOTHING`,
		`INSERT INTO book_identifiers (book_id, type, value)
		 SELECT ?, type, value FROM book_identifiers WHERE book_id = ? ON CONFLICT DO NOTHING`,
		`UPDATE book_shelf_dimensions AS secondary SET book_id = ?1
		 WHERE book_id = ?2 AND NOT EXISTS (
		   SELECT 1 FROM book_shelf_dimensions WHERE book_id = ?1
		 )`,
	} {
		if _, err := tx.ExecContext(ctx, query, primary, secondary); err != nil {
			return err
		}
	}
	return nil
}

func mergeReadingRecords(ctx context.Context, tx *sql.Tx, primary, secondary string) (int64, error) {
	var moved int64
	for _, table := range []string{
		"user_book_status", "book_ratings", "user_book_reviews", "user_book_reading_position",
		"user_book_preferences", "user_book_rationale", "personal_shelf_books",
		"book_notes", "book_quotes", "book_bookmarks", "user_book_progress_log", "user_book_reads", "user_reading_days", "book_share_links", "kosync_progress", "wishlist_items",
	} {
		query := `UPDATE ` + table + ` AS secondary SET book_id = ?1 WHERE book_id = ?2`
		switch table {
		case "book_notes", "book_quotes", "book_bookmarks", "user_book_progress_log", "user_book_reads", "book_share_links", "kosync_progress", "wishlist_items":
			// These rows have their own keys, so multiple rows can move for the same reader.
		default:
			ownerKey := "user_id"
			if table == "personal_shelf_books" {
				ownerKey = "shelf_id"
			}
			query += ` AND NOT EXISTS (SELECT 1 FROM ` + table + ` AS kept
				WHERE kept.book_id = ?1 AND kept.` + ownerKey + ` = secondary.` + ownerKey + `)`
		}
		if table == "user_reading_days" {
			// A day on which the reader read both entries keeps the primary's row.
			query = `UPDATE OR IGNORE user_reading_days SET book_id = ?1 WHERE book_id = ?2`
		}
		result, err := tx.ExecContext(ctx, query, primary, secondary)
		if err != nil {
			return 0, fmt.Errorf("merge %s: %w", table, err)
		}
		if table != "book_share_links" {
			count, err := result.RowsAffected()
			if err != nil {
				return 0, err
			}
			moved += count
		}
	}
	return moved, nil
}
