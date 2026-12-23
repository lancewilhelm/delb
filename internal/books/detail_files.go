package books

import (
	"bytes"
	"database/sql"
	"errors"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/comic"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/storage"
)

// File-only uploads leave the catalog and each reader's records independent of the uploaded metadata.
func (s *Service) handleBookFileUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID, replaceID := r.PathValue("id"), r.PathValue("fileId")
	if err := library.AssertBookEditor(ctx, s.db, userID, bookID); err != nil {
		s.writeErr(w, "book file access", err)
		return
	}
	parts, err := ReadBoundedMultipart(r, maxBookUploadBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if len(parts) != 1 || parts[0].Filename == "" || len(parts[0].Data) == 0 {
		httpapi.WriteError(w, 400, "Choose one nonempty book file.")
		return
	}
	file := parts[0]
	format := strings.TrimPrefix(strings.ToLower(path.Ext(file.Filename)), ".")
	format, file.Data, err = PrepareUpload(format, file.Data)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if !IsSupportedBookFormat(format) {
		httpapi.WriteError(w, 400, "Unsupported book format.")
		return
	}
	if format == "epub" {
		if _, err := epub.ReadUpload(file.Data, "Untitled", false); err != nil {
			httpapi.WriteError(w, 400, "Invalid EPUB file.")
			return
		}
	}
	if format == "cbz" {
		if _, err := comic.ReadUpload(file.Data, "Untitled", false); err != nil {
			httpapi.WriteError(w, 400, invalidCBZ)
			return
		}
	}
	if format == "pdf" && !bytes.Contains(file.Data[:min(len(file.Data), 1024)], []byte("%PDF-")) {
		httpapi.WriteError(w, 400, "Invalid PDF file.")
		return
	}
	if format == "mobi" || format == "azw3" {
		if err := mobi.Validate(file.Data); err != nil {
			httpapi.WriteError(w, 400, "Invalid MOBI/AZW3 file.")
			return
		}
	}
	err = storage.WithBookStorageLock(ctx, s.libraryDir, bookID, func() error {
		relDir, _, err := storage.ResolveBookStorageDir(ctx, s.db, s.libraryDir, bookID)
		if err != nil {
			return err
		}
		newID := uuid.NewString()
		rel := path.Join(relDir, newID+"."+format)
		if replaceID != "" {
			var old, oldFormat string
			err = s.db.QueryRowContext(ctx, "SELECT relative_path, format FROM book_files WHERE book_id=? AND id=?", bookID, replaceID).Scan(&old, &oldFormat)
			if errors.Is(err, sql.ErrNoRows) {
				return httpapi.NewError(409, "The file has changed. Reload the book before replacing it.")
			}
			if err != nil {
				return err
			}
			if !strings.EqualFold(oldFormat, format) {
				return httpapi.NewError(400, "Choose a replacement in the same format.")
			}
			// Older imports can share a path. Allocate a private copy when another record uses the old file.
			var shared bool
			err = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM book_files WHERE relative_path=? AND id<>? UNION ALL SELECT 1 FROM books WHERE cover_image_path=?)", old, replaceID, old).Scan(&shared)
			if err != nil {
				return err
			}
			if !shared && strings.EqualFold(path.Ext(old), "."+format) {
				rel = old
			}
		} else {
			var exists bool
			if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM book_files WHERE book_id=? AND lower(format)=?)", bookID, format).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return httpapi.NewError(409, "This format already exists. Choose Replace on the file.")
			}
		}
		target, err := storage.ResolveUnderLibrary(s.libraryDir, rel)
		if err != nil {
			return err
		}
		return storage.WriteBookAssetFiles(ctx, s.db, s.libraryDir, bookID, filepath.Dir(target), []storage.CoverUpdateFile{{TargetPath: target, Data: file.Data}}, nil, func(op string) error {
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			if err = library.AssertBookEditor(ctx, tx, userID, bookID); err != nil {
				return err
			}
			if replaceID != "" {
				result, err := tx.ExecContext(ctx, "DELETE FROM book_files WHERE book_id=? AND id=?", bookID, replaceID)
				if err != nil {
					return err
				}
				n, err := result.RowsAffected()
				if err != nil {
					return err
				}
				if n != 1 {
					return httpapi.NewError(409, "The selected file has changed.")
				}
				if format == "epub" {
					if _, err := tx.ExecContext(ctx, "DELETE FROM user_book_reading_position WHERE book_id=?", bookID); err != nil {
						return err
					}
				}
			}
			now := time.Now().Unix()
			if _, err = tx.ExecContext(ctx, "INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES (?,?,?,?,?)", newID, bookID, format, rel, now); err != nil {
				return err
			}
			if err = storage.RecordOperation(ctx, tx, op, bookID, "cover", now); err != nil {
				return err
			}
			return tx.Commit()
		})
	})
	if err != nil {
		s.writeErr(w, "attach book file", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"success": true})
}
