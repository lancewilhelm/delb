package books

import (
	"bytes"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/storage"
)

const (
	maxBookUploadBytes  = 512 * 1024 * 1024
	maxCoverUploadBytes = 25 * 1024 * 1024
	maxCoverBodyBytes   = 26 * 1024 * 1024
	maxCoverPixels      = 100_000_000
)

var (
	supportedBookFormats = []string{"epub", "pdf", "mobi", "azw3", "cbz"}
	preferredDownloadOrd = []string{"epub", "pdf", "azw3", "mobi", "cbz"}
	downloadMimeByFormat = map[string]string{
		"epub": "application/epub+zip",
		"pdf":  "application/pdf",
		"mobi": "application/x-mobipocket-ebook",
		"azw3": "application/vnd.amazon.ebook",
		"cbz":  "application/vnd.comicbook+zip",
	}
	// coverExtByFormat maps a sniffed cover format to its stored extension.
	coverExtByFormat = map[string]string{
		"jpeg": "jpg", "jpg": "jpg", "png": "png", "webp": "webp", "gif": "gif", "tiff": "tiff", "tif": "tiff",
	}
	coverSourceCandidates = []string{
		"cover.jpg", "cover.jpeg", "cover.png", "cover.webp", "cover.gif",
		"cover.svg", "cover.avif", "cover.tif", "cover.tiff",
		"cover.source.jpg", "cover.source.jpeg", "cover.source.png", "cover.source.webp",
		"source.jpg", "source.jpeg", "source.png", "source.webp",
		"thumb.webp",
	}
	oldCoverSourceRe = regexp.MustCompile(`(?i)^(cover|source)(\.(source))?\.(jpg|jpeg|png|webp|gif|avif|tif|tiff)$`)
)

// MultipartPart represents one decoded part of a bounded multipart request.
type MultipartPart struct {
	Name        string
	Filename    string
	ContentType string
	Data        []byte
}

// ReadBoundedMultipart parses a multipart request within the given byte limit.
func ReadBoundedMultipart(r *http.Request, maxBytes int64) ([]MultipartPart, error) {
	if r.ContentLength > maxBytes {
		return nil, httpapi.NewError(http.StatusRequestEntityTooLarge, "Upload exceeds size limit")
	}
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil || !strings.HasPrefix(strings.ToLower(mediaType), "multipart/") {
		return nil, httpapi.NewError(http.StatusBadRequest, "Missing form data")
	}
	boundary := params["boundary"]
	if boundary == "" {
		return nil, httpapi.NewError(http.StatusBadRequest, "Missing form data")
	}

	raw, err := httpapi.ReadBodyBounded(r, maxBytes)
	if err != nil {
		return nil, err
	}
	mr := multipart.NewReader(bytes.NewReader(raw), boundary)
	var parts []MultipartPart
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, httpapi.NewError(http.StatusBadRequest, "Invalid multipart form data")
		}
		data, rerr := io.ReadAll(p)
		_ = p.Close()
		if rerr != nil {
			return nil, httpapi.NewError(http.StatusBadRequest, "Failed to read multipart part")
		}
		parts = append(parts, MultipartPart{
			Name:        p.FormName(),
			Filename:    p.FileName(),
			ContentType: p.Header.Get("Content-Type"),
			Data:        data,
		})
	}
	return parts, nil
}

func IsSupportedBookFormat(ext string) bool {
	return slices.Contains(supportedBookFormats, ext)
}

// POST /api/books/upload
func (s *Service) handleUploadBooks(w http.ResponseWriter, r *http.Request) {
	user := httpapi.SessionFromContext(r.Context()).User
	parts, err := ReadBoundedMultipart(r, maxBookUploadBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if len(parts) == 0 {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing form data")
		return
	}

	var fileParts []MultipartPart
	allowDuplicate := false
	var replaceBookID string

	for _, p := range parts {
		if p.Filename != "" {
			fileParts = append(fileParts, p)
			continue
		}
		switch p.Name {
		case "allowDuplicate":
			v := strings.ToLower(strings.TrimSpace(string(p.Data)))
			if v == "1" || v == "true" || v == "yes" || v == "on" {
				allowDuplicate = true
			}
		case "replaceBookId":
			if replaceBookID == "" {
				if v := strings.TrimSpace(string(p.Data)); v != "" {
					replaceBookID = v
				}
			}
		}
	}

	if err := library.RequireCatalogEditor(r.Context(), s.db, user.ID); err != nil {
		s.writeErr(w, "POST /api/books/upload auth failed", err)
		return
	}
	if len(fileParts) == 0 {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book file(s)")
		return
	}
	if replaceBookID != "" && !allowDuplicate {
		httpapi.WriteError(w, http.StatusBadRequest, "replaceBookId requires allowDuplicate=1")
		return
	}
	if replaceBookID != "" && len(fileParts) != 1 {
		httpapi.WriteError(w, http.StatusBadRequest, "replaceBookId is only supported for single-file uploads")
		return
	}

	type uploadResult struct {
		Success  bool   `json:"success"`
		Book     any    `json:"book,omitempty"`
		Filename string `json:"filename,omitempty"`
		Error    string `json:"error,omitempty"`
		Code     string `json:"code,omitempty"`
		Details  any    `json:"details,omitempty"`
		// TakenWishes left the reader's wishlist because of this file.
		TakenWishes []wish `json:"takenWishes,omitempty"`
	}

	results := make([]uploadResult, 0, len(fileParts))
	uploaded := make([]any, 0, len(fileParts))

	for _, fp := range fileParts {
		bookRes, perr := s.processOneBookUpload(r.Context(), fp, user.ID, allowDuplicate, replaceBookID)
		if perr != nil {
			s.logger.Error("POST /api/books/upload: failed to process one upload", "filename", fp.Filename, "error", perr)
			res := uploadResult{
				Success:  false,
				Filename: fp.Filename,
				Error:    perr.Error(),
			}
			var httpErr *httpapi.HTTPError
			if errors.As(perr, &httpErr) {
				res.Error = httpErr.Message
				if httpErr.Data != nil {
					res.Details = httpErr.Data
					if dm, ok := httpErr.Data.(map[string]any); ok {
						if code, ok := dm["code"].(string); ok {
							res.Code = code
						}
					}
				}
			}
			results = append(results, res)
			continue
		}
		uploaded = append(uploaded, bookRes)
		res := uploadResult{Success: true, Book: bookRes, Filename: fp.Filename}
		if id, ok := bookRes["id"].(string); ok {
			res.TakenWishes = s.takeWishes(r.Context(), user.ID, formEbook, "", id)
		}
		results = append(results, res)
	}

	s.logger.InfoContext(r.Context(), "book upload batch completed",
		"userId", user.ID,
		"uploaded", len(uploaded),
		"totalFiles", len(results),
	)

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"uploaded": uploaded,
			"results":  results,
		},
	})
}

func (s *Service) processOneBookUpload(
	ctx context.Context,
	part MultipartPart,
	userID string,
	allowDuplicate bool,
	replaceBookID string,
) (map[string]any, error) {
	if part.Filename == "" || part.Data == nil {
		return nil, httpapi.NewError(http.StatusBadRequest, "Missing book file")
	}
	bookID := replaceBookID
	if bookID == "" {
		bookID = uuid.NewString()
	}

	var out map[string]any
	err := storage.WithBookStorageLock(ctx, s.libraryDir, bookID, func() error {
		ext := strings.TrimPrefix(strings.ToLower(path.Ext(part.Filename)), ".")
		ext, data, err := PrepareUpload(ext, part.Data)
		if err != nil {
			return err
		}
		part.Data = data
		if ext == "" || !IsSupportedBookFormat(ext) {
			return httpapi.NewError(http.StatusBadRequest, "Unsupported upload format. Supported: .epub, .pdf, .mobi, .azw3, .cbz, .cbr, .cb7, .cbt")
		}

		fallbackTitle := strings.TrimSuffix(path.Base(part.Filename), path.Ext(part.Filename))
		if fallbackTitle == "" {
			fallbackTitle = "Untitled"
		}

		contents, err := ReadUploadContents(ext, part.Data, fallbackTitle, replaceBookID == "")
		if err != nil {
			if ext == "mobi" || ext == "azw3" {
				return httpapi.NewError(http.StatusBadRequest, "Invalid MOBI/AZW3 file.")
			}
			if ext == "cbz" {
				return httpapi.NewError(http.StatusBadRequest, invalidCBZ)
			}
			return err
		}
		metadata := contents.Metadata
		embeddedCover := contents.Cover
		var identifiers []IdentifierInput
		if metadata.ISBN != "" {
			identifiers = append(identifiers, IdentifierInput{Type: "isbn", Value: metadata.ISBN})
		}
		if metadata.UUID != "" {
			identifiers = append(identifiers, IdentifierInput{Type: "uuid", Value: metadata.UUID})
		}

		var existingCoverImagePath *string
		if replaceBookID != "" {
			if !allowDuplicate {
				return httpapi.NewError(http.StatusBadRequest, "Missing allowDuplicate for replace")
			}
			var existingCover sql.NullString
			err := s.db.QueryRowContext(ctx, `SELECT cover_image_path FROM books WHERE id = ? LIMIT 1`, replaceBookID).Scan(&existingCover)
			if errors.Is(err, sql.ErrNoRows) {
				return httpapi.NewError(http.StatusNotFound, "Book not found")
			}
			if err != nil {
				return err
			}
			if err := library.AssertBookEditor(ctx, s.db, userID, replaceBookID); err != nil {
				return err
			}
			existingCoverImagePath = sqlutil.NullStringPtr(existingCover)
		}

		if !allowDuplicate {
			candidates, err := FindPossibleDuplicates(ctx, s.db, userID, metadata.Title, metadata.Author, identifiers, 8)
			if err != nil {
				return err
			}
			if len(candidates) > 0 {
				identsOut := identifiers
				if identsOut == nil {
					identsOut = make([]IdentifierInput, 0)
				}
				return httpapi.NewErrorWithData(http.StatusConflict, "Possible duplicate", map[string]any{
					"code": "possible_duplicate",
					"incoming": map[string]any{
						"title":       metadata.Title,
						"author":      metadata.Author,
						"identifiers": identsOut,
						"filename":    part.Filename,
					},
					"candidates": candidates,
				})
			}
		}

		safeTitle := storage.ToSafePathSegment(metadata.Title, "Untitled", 80)
		relativePath := storage.BuildBookStorageRelativePath(
			[]string{metadata.Author},
			metadata.Title,
			bookID,
			safeTitle+"-"+uuid.NewString()+"."+ext,
		)
		absolutePath, err := storage.ResolveUnderLibrary(s.libraryDir, relativePath)
		if err != nil {
			return err
		}
		bookDirAbs := filepath.Dir(absolutePath)

		var creation *storage.StoredCreateHandle
		if replaceBookID != "" {
			if err := os.MkdirAll(bookDirAbs, 0o755); err != nil {
				return err
			}
		} else {
			creation, err = storage.BeginStoredCreate(s.libraryDir, bookID, bookDirAbs, absolutePath, storage.DBCreateDecision(s.db))
			if err != nil {
				return err
			}
		}

		finalizing := false
		defer func() {
			if creation != nil && !finalizing {
				_ = creation.Finish(ctx)
			}
		}()

		if err := storage.WriteFileSyncExclusive(absolutePath, part.Data); err != nil {
			return err
		}
		readBack, err := os.ReadFile(absolutePath)
		if err != nil || !bytes.Equal(readBack, part.Data) {
			return errors.New("Uploaded file failed verification")
		}

		coverImagePath := existingCoverImagePath
		// An SVG can carry scripts, and Delb cannot make a thumbnail from one.
		if embeddedCover != nil && !strings.Contains(strings.ToLower(embeddedCover.MediaType), "svg") {
			// The bytes decide the extension; the book's declared type can be wrong.
			srcExt := "bin"
			if meta, serr := SniffImageMeta(embeddedCover.Data); serr == nil && coverExtByFormat[meta.Format] != "" {
				srcExt = coverExtByFormat[meta.Format]
			} else if e := extFromMime(embeddedCover.MediaType); e != "" {
				srcExt = e
			}
			srcAbs := filepath.Join(bookDirAbs, "cover."+srcExt)
			_ = os.WriteFile(srcAbs, embeddedCover.Data, 0o644)

			thumbBytes, terr := GenerateCoverThumb(embeddedCover.Data, 320)
			if terr != nil {
				thumbBytes = embeddedCover.Data
			}
			thumbRel := storage.BuildBookStorageRelativePath([]string{metadata.Author}, metadata.Title, bookID, "thumb.webp")
			thumbAbs := filepath.Join(bookDirAbs, "thumb.webp")
			if werr := os.WriteFile(thumbAbs, thumbBytes, 0o644); werr == nil {
				coverImagePath = &thumbRel
			}
		}

		now := time.Now().UTC().Unix()
		var descPtr, langPtr, pubPtr *string
		var pubAtPtr *int64
		if metadata.Description != "" {
			d := metadata.Description
			descPtr = &d
		}
		if metadata.Language != "" {
			l := metadata.Language
			langPtr = &l
		}
		if metadata.Published != "" {
			p := metadata.Published
			pubPtr = &p
			pubAtPtr = NormalizePublishedAtUnix(metadata.Published)
		}

		persist := func(operationID string) error {
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			defer func() { _ = tx.Rollback() }()

			if replaceBookID != "" {
				if err := library.AssertBookEditor(ctx, tx, userID, bookID); err != nil {
					return err
				}
			} else if err := library.RequireCatalogEditor(ctx, tx, userID); err != nil {
				return err
			}
			if operationID != "" {
				kind := "create"
				if replaceBookID != "" {
					kind = "replace"
				}
				if err := storage.RecordOperation(ctx, tx, operationID, bookID, kind, now); err != nil {
					return err
				}
			}

			if replaceBookID != "" {
				if _, err := tx.ExecContext(ctx, `
					UPDATE books
					SET title = ?, sort_title = ?, description = ?, published = ?, published_at = ?, language = ?, updated_at = ?
					WHERE id = ?
				`, metadata.Title, MakeTitleSortKey(metadata.Title), descPtr, pubPtr, pubAtPtr, langPtr, now, bookID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM book_authors WHERE book_id = ?`, bookID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM book_identifiers WHERE book_id = ?`, bookID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM book_files WHERE book_id = ?`, bookID); err != nil {
					return err
				}
			} else {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO books (
						id, added_by_user_id, added_at,
						title, sort_title, description, published, published_at,
						language, cover_image_path, created_by_user_id, created_at, updated_at
					) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				`, bookID, userID, now,
					metadata.Title, MakeTitleSortKey(metadata.Title), descPtr, pubPtr, pubAtPtr,
					langPtr, coverImagePath, userID, now, now); err != nil {
					return err
				}
			}

			aid, err := findOrCreateEntityByName(ctx, tx, entityAuthors, metadata.Author)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO book_authors (book_id, author_id, position) VALUES (?, ?, 1)
			`, bookID, aid); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO book_files (id, book_id, format, relative_path, created_at)
				VALUES (?, ?, ?, ?, ?)
			`, uuid.NewString(), bookID, ext, relativePath, now); err != nil {
				return err
			}
			for _, ident := range identifiers {
				t := strings.ToLower(strings.TrimSpace(ident.Type))
				v := strings.TrimSpace(ident.Value)
				if t != "" && v != "" {
					if err := UpsertBookIdentifier(ctx, tx, bookID, IdentifierInput{Type: t, Value: v}); err != nil {
						return err
					}
				}
			}
			if err := SetImportedSeries(ctx, tx, bookID, metadata); err != nil {
				return err
			}
			if len(metadata.Subjects) > 0 {
				if replaceBookID != "" {
					if _, err := tx.ExecContext(ctx, `DELETE FROM book_genres WHERE book_id = ?`, bookID); err != nil {
						return err
					}
				}
				if _, err := linkBookNames(ctx, tx, bookID, entityGenres, metadata.Subjects); err != nil {
					return err
				}
			}
			return tx.Commit()
		}

		if replaceBookID != "" {
			oldPaths, err := queryStringColumn(ctx, s.db, `SELECT relative_path FROM book_files WHERE book_id = ?`, bookID)
			if err != nil {
				return err
			}
			var sources []string
			for _, p := range oldPaths {
				if p == "" || (existingCoverImagePath != nil && p == *existingCoverImagePath) {
					continue
				}
				var dummy string
				if s.db.QueryRowContext(ctx, `SELECT id FROM book_files WHERE relative_path = ? AND book_id != ? LIMIT 1`, p, bookID).Scan(&dummy) == nil {
					continue
				}
				if s.db.QueryRowContext(ctx, `SELECT id FROM books WHERE cover_image_path = ? AND id != ? LIMIT 1`, p, bookID).Scan(&dummy) == nil {
					continue
				}
				abs, rerr := storage.ResolveUnderLibrary(s.libraryDir, p)
				if rerr == nil {
					if _, serr := os.Stat(abs); serr == nil {
						sources = append(sources, abs)
					}
				}
			}
			if err := storage.DeleteStoredFiles(ctx, s.libraryDir, bookID, sources, storage.DBDeleteDecision(s.db), persist); err != nil {
				return err
			}
		} else {
			opID := ""
			if creation != nil {
				opID = creation.ID
			}
			if err := persist(opID); err != nil {
				return err
			}
		}

		finalizing = true
		if creation != nil {
			if err := creation.Finish(ctx); err != nil {
				return err
			}
		}

		out = map[string]any{
			"id":             bookID,
			"title":          metadata.Title,
			"author":         metadata.Author,
			"format":         ext,
			"relativePath":   relativePath,
			"coverImagePath": coverImagePath,
			"createdAt":      formatUnixSecISO(now),
		}
		return nil
	})
	return out, err
}

// GET /api/books/{id}/cover
func (s *Service) handleGetBookCover(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}
	variant, ok := coverVariant(r)
	if !ok && variant != "spine" {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid variant")
		return
	}

	coverImagePath, err := visibleCoverImagePath(r.Context(), s.db, userID, bookID)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	// Versioned cover URLs include `?v=<updatedAtMs>` so edits/uploads
	// immediately cache-bust to a new URL. Allow short private browser
	// caching + stale-while-revalidate to eliminate redundant round-trips
	// across grid -> detail navigation while never caching in shared proxies.
	cacheControl := "private, max-age=0, must-revalidate"
	if strings.TrimSpace(r.URL.Query().Get("v")) != "" {
		cacheControl = "private, max-age=300, stale-while-revalidate=3600"
	}
	s.serveBookCover(w, r, bookID, coverImagePath, variant, cacheControl)
}

// visibleCoverImagePath returns the stored cover path of a book that userID
// can see. A hidden book, a book without a cover, and a failed lookup are all
// 404 Not found.
func visibleCoverImagePath(ctx context.Context, db *sql.DB, userID, bookID string) (string, error) {
	var coverImagePath sql.NullString
	err := db.QueryRowContext(ctx, `
		SELECT b.cover_image_path
		FROM books b
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE b.id = ?
		LIMIT 1
	`, userID, bookID).Scan(&coverImagePath)
	if err != nil || !coverImagePath.Valid || strings.TrimSpace(coverImagePath.String) == "" {
		return "", httpapi.NewError(http.StatusNotFound, "Not found")
	}
	return coverImagePath.String, nil
}

// coverVariant reads the ?variant= query parameter, which defaults to thumb.
// The signed-in cover route also accepts spine, for GenerateCoverSpine.
func coverVariant(r *http.Request) (string, bool) {
	variant := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("variant")))
	if variant == "" {
		variant = "thumb"
	}
	return variant, variant == "thumb" || variant == "source"
}

// coverThumbFile returns the absolute path of the thumbnail for the cover
// stored at coverImagePath. It falls back to the cover itself, and returns ""
// when neither file exists.
func coverThumbFile(libraryDir, coverImagePath string) (string, error) {
	coverRel := strings.TrimPrefix(storage.NormalizePosix(strings.TrimSpace(coverImagePath)), "library/")
	for _, rel := range []string{path.Join(path.Dir(coverRel), "thumb.webp"), coverRel} {
		abs, err := storage.ResolveUnderLibrary(libraryDir, rel)
		if err != nil {
			return "", err
		}
		if fileExistsNonEmpty(abs) {
			return abs, nil
		}
	}
	return "", nil
}

// serveBookCover writes the cover image stored at coverImagePath for bookID.
// The caller has already checked that the requester may see the book.
func (s *Service) serveBookCover(w http.ResponseWriter, r *http.Request, bookID, coverImagePath, variant, cacheControl string) {
	relFromLibrary := strings.TrimPrefix(storage.NormalizePosix(strings.TrimSpace(coverImagePath)), "library/")
	coverDirPosix := path.Dir(relFromLibrary)

	var chosenAbs string
	if variant == "thumb" || variant == "spine" {
		var err error
		chosenAbs, err = coverThumbFile(s.libraryDir, coverImagePath)
		if err != nil {
			httpapi.WriteHTTPError(w, err)
			return
		}
	} else {
		var err error
		chosenAbs, err = findBookCoverSource(s.libraryDir, coverDirPosix)
		if err != nil {
			httpapi.WriteHTTPError(w, err)
			return
		}
	}

	if chosenAbs == "" {
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
		return
	}

	st, err := os.Stat(chosenAbs)
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
		return
	}
	etagVariant := variant
	if variant == "spine" {
		etagVariant = coverSpineVersion
	}
	rawEtag := fmt.Sprintf("%s:%s:%d:%d", bookID, etagVariant, st.Size(), st.ModTime().UnixMilli())
	sum := sha1.Sum([]byte(rawEtag))
	etag := `"` + hex.EncodeToString(sum[:]) + `"`

	setHeaders := func() {
		// Libraries may still hold SVG covers, which can carry scripts.
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		w.Header().Set("Cache-Control", cacheControl)
		w.Header().Set("ETag", etag)
		w.Header().Set("Vary", "Cookie")
	}

	if httpapi.MatchesIfNoneMatch(r.Header.Get("If-None-Match"), etag) {
		setHeaders()
		w.WriteHeader(http.StatusNotModified)
		return
	}

	data, err := os.ReadFile(chosenAbs)
	contentType := CoverContentType(filepath.Ext(chosenAbs), data)
	if err == nil && variant == "spine" {
		contentType = "image/jpeg"
		data, err = GenerateCoverSpine(data)
	}
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
		return
	}
	setHeaders()
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// ResolveBookCoverSourcePath locates the absolute file path of a book's source
// cover image if the book is visible to userID, mirroring server/utils/books/cover-delivery.ts.
func ResolveBookCoverSourcePath(ctx context.Context, db *sql.DB, libraryDir, userID, bookID string) (string, error) {
	coverImagePath, err := visibleCoverImagePath(ctx, db, userID, bookID)
	if err != nil {
		return "", err
	}
	relFromLibrary := strings.TrimPrefix(storage.NormalizePosix(strings.TrimSpace(coverImagePath)), "library/")
	coverDirPosix := path.Dir(relFromLibrary)
	return findBookCoverSource(libraryDir, coverDirPosix)
}

func findBookCoverSource(libraryDir, coverDirPosix string) (string, error) {
	for _, relPosix := range CoverSourcePaths(coverDirPosix) {
		abs, err := storage.ResolveUnderLibrary(libraryDir, relPosix)
		if err != nil {
			return "", err
		}
		if fileExistsNonEmpty(abs) {
			return abs, nil
		}
	}
	return "", httpapi.NewError(http.StatusNotFound, "Not found")
}

// CoverSourcePaths lists the managed source cover paths in preference order.
func CoverSourcePaths(coverDir string) []string {
	paths := make([]string, 0, len(coverSourceCandidates))
	for _, candidate := range coverSourceCandidates {
		paths = append(paths, path.Join(coverDir, candidate))
	}
	return paths
}

// DownloadMIMEType returns the media type for a supported ebook format.
func DownloadMIMEType(format string) string {
	return downloadMimeByFormat[format]
}

// CoverContentType returns the media type of a stored cover from its first
// bytes, because thumb.webp usually holds a JPEG. The extension decides when
// the bytes are not a known image.
func CoverContentType(ext string, head []byte) string {
	if sniffed := http.DetectContentType(head); strings.HasPrefix(sniffed, "image/") {
		return sniffed
	}
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".avif":
		return "image/avif"
	case ".tif", ".tiff":
		return "image/tiff"
	default:
		return "application/octet-stream"
	}
}

// POST /api/books/{id}/cover
func (s *Service) handleUploadBookCover(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}

	parts, err := ReadBoundedMultipart(r, maxCoverBodyBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if len(parts) == 0 {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing form data")
		return
	}

	var coverData []byte
	for _, p := range parts {
		if p.Name == "file" && p.Data != nil {
			coverData = p.Data
			break
		}
	}
	if coverData == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing cover file")
		return
	}

	var respData map[string]any
	err = storage.WithBookStorageLock(r.Context(), s.libraryDir, bookID, func() error {
		var title string
		var coverImagePath sql.NullString
		err := s.db.QueryRowContext(r.Context(), `
			SELECT b.title, b.cover_image_path
			FROM books b
			INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
			WHERE b.id = ?
			LIMIT 1
		`, userID, bookID).Scan(&title, &coverImagePath)
		if errors.Is(err, sql.ErrNoRows) {
			return httpapi.NewError(http.StatusNotFound, "Book not found")
		}
		if err != nil {
			return err
		}
		if err := library.AssertBookEditor(r.Context(), s.db, userID, bookID); err != nil {
			return err
		}

		files, err := listBookFilesDTO(r.Context(), s.db, bookID)
		if err != nil {
			return err
		}

		var bookDirAbs string
		if len(files) > 0 {
			preferred := files[0]
			for _, f := range files {
				if strings.EqualFold(f.Format, "epub") {
					preferred = f
					break
				}
			}
			if preferred.RelativePath == "" {
				return httpapi.NewError(http.StatusConflict, "Book file path missing; cannot store cover")
			}
			fileAbs, err := storage.ResolveUnderLibrary(s.libraryDir, preferred.RelativePath)
			if err != nil {
				return err
			}
			bookDirAbs = filepath.Dir(fileAbs)
		} else if coverImagePath.Valid && strings.TrimSpace(coverImagePath.String) != "" {
			covAbs, err := storage.ResolveUnderLibrary(s.libraryDir, strings.TrimSpace(coverImagePath.String))
			if err != nil {
				return err
			}
			bookDirAbs = filepath.Dir(covAbs)
		} else {
			canonicalDir, err := storage.CanonicalBookDirForCover(r.Context(), s.db, bookID, title)
			if err != nil {
				return err
			}
			dirAbs, err := storage.ResolveUnderLibrary(s.libraryDir, canonicalDir)
			if err != nil {
				return err
			}
			bookDirAbs = dirAbs
		}

		if err := os.MkdirAll(bookDirAbs, 0o755); err != nil {
			return err
		}

		decision := storage.DBCoverDecision(s.db, bookID)
		prevCoverPtr := sqlutil.NullStringPtr(coverImagePath)
		recRes, err := storage.RecoverPendingCoverUpdates(r.Context(), bookDirAbs, s.libraryDir, prevCoverPtr, bookID, &decision)
		if err != nil {
			return err
		}
		fallbackSet := make(map[string]struct{})
		for _, p := range recRes.BackupFallbackPaths {
			fallbackSet[p] = struct{}{}
		}

		if len(coverData) > maxCoverUploadBytes {
			return httpapi.NewError(http.StatusRequestEntityTooLarge, "Cover image exceeds the 25 MiB upload limit")
		}

		meta, err := SniffImageMeta(coverData)
		if err != nil {
			return httpapi.NewError(http.StatusUnsupportedMediaType, "Unsupported or invalid cover image")
		}
		if int64(meta.Width)*int64(meta.Height) > maxCoverPixels {
			return httpapi.NewError(http.StatusRequestEntityTooLarge, "Cover image exceeds the 100 megapixel limit")
		}

		ext, ok := coverExtByFormat[meta.Format]
		if !ok {
			return httpapi.NewError(http.StatusUnsupportedMediaType, "Unsupported cover image format")
		}

		img, _, err := DecodeImageAndOrient(coverData)
		if err != nil {
			return httpapi.NewError(http.StatusUnsupportedMediaType, "Unsupported or invalid cover image")
		}
		thumbData, err := EncodeCoverThumb(ResizeMaxWidth(img, 320))
		if err != nil {
			return err
		}
		embeddedJpeg, err := EncodeJPEG(img, 95)
		if err != nil {
			return err
		}

		sourceAbs := filepath.Join(bookDirAbs, "cover."+ext)
		thumbAbs := filepath.Join(bookDirAbs, "thumb.webp")
		relThumb, err := filepath.Rel(s.libraryDir, thumbAbs)
		if err != nil {
			return err
		}
		thumbRelPosix := storage.BaseDir + "/" + filepath.ToSlash(relThumb)

		updates := []storage.CoverUpdateFile{
			{TargetPath: sourceAbs, Data: coverData},
			{TargetPath: thumbAbs, Data: thumbData},
		}

		epubWarnings := make([]string, 0)
		var epubFiles []bookFileDTO
		for _, f := range files {
			if strings.EqualFold(f.Format, "epub") {
				epubFiles = append(epubFiles, f)
			}
		}
		for _, ef := range epubFiles {
			epubAbs, err := storage.ResolveUnderLibrary(s.libraryDir, ef.RelativePath)
			if err != nil {
				return err
			}
			epubBytes, err := os.ReadFile(epubAbs)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return httpapi.NewErrorWithData(
						http.StatusConflict,
						"An associated EPUB file is missing. Restore the file or correct its library entry, then retry the cover upload.",
						map[string]any{
							"code":         "EPUB_FILE_MISSING",
							"relativePath": ef.RelativePath,
						},
					)
				}
				return err
			}
			res, err := epub.SetCover(epubBytes, embeddedJpeg, "image/jpeg", epub.CoverMutationOptions{
				RepairMimetype: true,
			})
			if err != nil {
				var epubErr *epub.Error
				if errors.As(err, &epubErr) {
					return httpapi.NewErrorWithData(
						http.StatusUnprocessableEntity,
						"EPUB cover update failed: "+epubErr.Message,
						map[string]any{"code": string(epubErr.Code)},
					)
				}
				return err
			}
			verified, err := epub.InspectCover(res.Data, nil)
			if err != nil || verified == nil || verified.MediaType != "image/jpeg" {
				return httpapi.NewErrorWithData(
					http.StatusUnprocessableEntity,
					"EPUB cover update failed: Rewritten EPUB did not contain the expected JPEG cover: "+ef.RelativePath,
					map[string]any{"code": string(epub.ErrInvalidEpub)},
				)
			}
			for _, wmsg := range res.Warnings {
				epubWarnings = append(epubWarnings, ef.RelativePath+": "+wmsg)
			}
			updates = append(updates, storage.CoverUpdateFile{
				TargetPath: epubAbs,
				Data:       res.Data,
			})
		}

		commitRes, err := storage.CommitCoverUpdate(r.Context(), storage.CommitCoverUpdateOptions{
			OperationParent:        bookDirAbs,
			AllowedRoot:            s.libraryDir,
			PreviousCoverImagePath: prevCoverPtr,
			ExpectedCoverImagePath: thumbRelPosix,
			BookID:                 bookID,
			Files:                  updates,
			Decision:               &decision,
			CommitDatabase: func(opID string) error {
				tx, err := s.db.BeginTx(r.Context(), nil)
				if err != nil {
					return err
				}
				defer func() { _ = tx.Rollback() }()
				if err := library.AssertBookEditor(r.Context(), tx, userID, bookID); err != nil {
					return err
				}
				now := time.Now().UTC().Unix()
				if err := storage.RecordOperation(r.Context(), tx, opID, bookID, "cover", now); err != nil {
					return err
				}
				if _, err := tx.ExecContext(r.Context(), `
					UPDATE books SET cover_image_path = ?, updated_at = ? WHERE id = ?
				`, thumbRelPosix, now, bookID); err != nil {
					return err
				}
				return tx.Commit()
			},
			RollbackDatabase: func() error {
				_, err := s.db.ExecContext(r.Context(), `
					UPDATE books SET cover_image_path = ?, updated_at = ? WHERE id = ?
				`, prevCoverPtr, time.Now().UTC().Unix(), bookID)
				return err
			},
		})
		if err != nil {
			var stErr *storage.CoverUpdateStorageError
			if errors.As(err, &stErr) {
				return httpapi.NewErrorWithData(
					http.StatusInsufficientStorage,
					"Library storage could not safely replace an existing cover file",
					map[string]any{"code": stErr.Code},
				)
			}
			return err
		}

		for _, p := range commitRes.BackupFallbackPaths {
			fallbackSet[p] = struct{}{}
		}

		// Clean prior source variants best-effort.
		targetSourceLower := strings.ToLower(filepath.Base(sourceAbs))
		if dirEntries, derr := os.ReadDir(bookDirAbs); derr == nil {
			for _, de := range dirEntries {
				if de.IsDir() || !de.Type().IsRegular() {
					continue
				}
				if !oldCoverSourceRe.MatchString(de.Name()) {
					continue
				}
				if strings.ToLower(de.Name()) == targetSourceLower {
					continue
				}
				_ = os.Remove(filepath.Join(bookDirAbs, de.Name()))
			}
		}

		respData = map[string]any{
			"coverImagePath":   thumbRelPosix,
			"embeddedEpubs":    len(epubFiles),
			"totalEpubs":       len(epubFiles),
			"storageFallbacks": len(fallbackSet),
			"warnings":         epubWarnings,
		}
		return nil
	})
	if err != nil {
		s.writeErrWithFallback(w, "POST /api/books/{id}/cover failed", "Failed to upload cover", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    respData,
	})
}

// GET /api/books/{id}/download
func (s *Service) handleDownloadBook(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}

	var title string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT b.title
		FROM books b
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE b.id = ?
		LIMIT 1
	`, userID, bookID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, http.StatusNotFound, "Book not found")
		return
	}
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/download query failed", err)
		return
	}
	s.serveBookFile(w, r, bookID, title)
}

// serveBookFile writes one of bookID's files, chosen by the ?fileId= and
// ?format= query parameters. The caller has already checked that the
// requester may see the book.
func (s *Service) serveBookFile(w http.ResponseWriter, r *http.Request, bookID, title string) {
	q := r.URL.Query()
	requestedFileID := strings.TrimSpace(q.Get("fileId"))
	requestedFormat := strings.ToLower(strings.TrimSpace(q.Get("format")))

	allFiles, err := listBookFilesDTO(r.Context(), s.db, bookID)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/download files failed", err)
		return
	}

	var normalized []bookFileDTO
	for _, f := range allFiles {
		f.Format = strings.ToLower(strings.TrimSpace(f.Format))
		if IsSupportedBookFormat(f.Format) {
			normalized = append(normalized, f)
		}
	}

	find := func(match func(f *bookFileDTO) bool) *bookFileDTO {
		for i := range normalized {
			if match(&normalized[i]) {
				return &normalized[i]
			}
		}
		return nil
	}
	withFormat := func(format string) *bookFileDTO {
		return find(func(f *bookFileDTO) bool { return f.Format == format })
	}

	var chosen *bookFileDTO
	if requestedFileID != "" {
		chosen = find(func(f *bookFileDTO) bool { return f.ID == requestedFileID })
		if chosen == nil {
			httpapi.WriteError(w, http.StatusNotFound, "Book file not found")
			return
		}
	}
	if requestedFormat != "" {
		fromFormat := withFormat(requestedFormat)
		if fromFormat == nil {
			httpapi.WriteError(w, http.StatusNotFound, "Book file not found")
			return
		}
		if chosen == nil {
			chosen = fromFormat
		}
	}
	for _, pref := range preferredDownloadOrd {
		if chosen == nil {
			chosen = withFormat(pref)
		}
	}
	if chosen == nil && len(normalized) > 0 {
		chosen = &normalized[0]
	}
	if chosen == nil || chosen.RelativePath == "" {
		httpapi.WriteError(w, http.StatusInternalServerError, "Book file path missing")
		return
	}

	fileAbs, err := storage.ResolveUnderLibrary(s.libraryDir, chosen.RelativePath)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	format := chosen.Format
	if format == "" {
		format = strings.TrimPrefix(strings.ToLower(filepath.Ext(fileAbs)), ".")
	}
	contentType, ok := downloadMimeByFormat[format]
	if !ok {
		httpapi.WriteError(w, http.StatusBadRequest, "Unsupported book format for download")
		return
	}

	f, err := os.Open(fileAbs)
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
		return
	}
	defer func() { _ = f.Close() }()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", storage.BookDownloadDisposition(title, format))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

// GET /api/books/{id}/files
func (s *Service) handleListBookFiles(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}
	visible, err := library.IsBookVisible(r.Context(), s.db, userID, bookID)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/files visibility failed", err)
		return
	}
	if !visible {
		httpapi.WriteError(w, http.StatusNotFound, "Book not found")
		return
	}
	files, err := listBookFilesDTO(r.Context(), s.db, bookID)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/files query failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"files": files},
	})
}
