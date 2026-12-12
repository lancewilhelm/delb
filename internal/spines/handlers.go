package spines

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/storage"
)

const (
	maxSpineUploadBodyBytes   int64 = SpineMaxBytes + 1024*1024
	maxSpineDeleteBodyBytes   int64 = 4096
	maxAdminChatGPTBodyBytes  int64 = 4096
	maxSpineGenBodyBytes      int64 = SpineMaxBytes + 64*1024
	maxProviderResponseBytes  int64 = 16 * 1024 * 1024
	maxPromptInstructionChars       = 2000
)

var strictBase64Re = regexp.MustCompile(`^[A-Za-z0-9+/]*={0,2}$`)

func rejectCrossSite(w http.ResponseWriter, r *http.Request) bool {
	sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
	if sfs == "cross-site" || sfs == "same-site" {
		httpapi.WriteError(w, http.StatusForbidden, "Cross-site requests are not allowed.")
		return true
	}
	return false
}

func assertAdminDB(ctx context.Context, q library.Queryable, userID string) error {
	var role string
	err := q.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ? LIMIT 1`, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && role != "admin" && role != "owner") {
		return httpapi.NewError(http.StatusForbidden, "Administrator access required")
	}
	return err
}

func accountHeadersFromJWT(token string) map[string]string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims map[string]any
	if err := json.Unmarshal(decoded, &claims); err != nil || claims == nil {
		return nil
	}
	authData, ok := claims["https://api.openai.com/auth"].(map[string]any)
	if !ok || authData == nil {
		return nil
	}
	headers := map[string]string{}
	if accountID, ok := authData["chatgpt_account_id"].(string); ok {
		headers["ChatGPT-Account-ID"] = accountID
	}
	if res, ok := authData["chatgpt_data_residency"].(string); ok {
		headers["x-openai-internal-codex-residency"] = res
	} else if res, ok := authData["chatgpt_compute_residency"].(string); ok {
		headers["x-openai-internal-codex-residency"] = res
	}
	return headers
}

// spineSlot is one stored spine image for each book: the bookshelf spine or
// the mini cover spine. serveSpineSlot runs the same GET, POST, and DELETE flow
// for both, and the slot supplies the names, messages, and writes that differ.
type spineSlot struct {
	route string
	// from is a table or subquery with one row for each book that has a spine and the columns
	// revision, edits, image_path, original_path, original_type, image_base64, and original_base64.
	from            string
	fileBase        string
	etagTag         string
	badVariant      string
	missing         string
	conflict        string
	savedLog        string
	acceptsSettings bool
	render          func(raw []byte, edits SpineEdits) ([]byte, string, error)
	clear           func(ctx context.Context, tx *sql.Tx, bookID, revision string) (sql.Result, error)
	save            func(ctx context.Context, tx *sql.Tx, bookID string, row savedSpine) error
}

type savedSpine struct {
	contentType, edits, revision, imagePath, sourcePath, settings string
	now                                                           int64
}

var bookSpineSlot = spineSlot{
	route:      "/api/books/{id}/spine",
	from:       "book_spines",
	fileBase:   "spine",
	badVariant: "Invalid spine variant",
	missing:    "No spine artwork",
	conflict:   "Spine artwork changed. Reload before saving.",
	savedLog:   "book spine saved",
	render:     RenderSpine,
	clear: func(ctx context.Context, tx *sql.Tx, bookID, revision string) (sql.Result, error) {
		return tx.ExecContext(ctx, `DELETE FROM book_spines WHERE book_id = ? AND revision = ?`, bookID, revision)
	},
	save: func(ctx context.Context, tx *sql.Tx, bookID string, row savedSpine) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO book_spines (book_id, original_base64, original_type, image_base64, edits, revision, image_path, original_path)
			VALUES (?, '', ?, '', ?, ?, ?, ?)
			ON CONFLICT(book_id) DO UPDATE SET
				original_base64 = '',
				original_type = excluded.original_type,
				image_base64 = '',
				edits = excluded.edits,
				revision = excluded.revision,
				image_path = excluded.image_path,
				original_path = excluded.original_path
		`, bookID, row.contentType, row.edits, row.revision, row.imagePath, row.sourcePath)
		return err
	},
}

// /api/books/{id}/spine and /api/books/{id}/mini-cover/spine (GET, POST, DELETE, else 405)
func (s *Service) serveSpineSlot(w http.ResponseWriter, r *http.Request, slot spineSlot) {
	swu := httpapi.SessionFromContext(r.Context())
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}

	if err := library.AssertBookVisible(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, slot.route+" visibility failed", err)
		return
	}

	setSpineResponseHeaders(w)

	if r.Method == http.MethodGet {
		variant := r.URL.Query().Get("variant")
		if variant == "" {
			variant = "image"
		}
		if variant != "metadata" && variant != "image" && variant != "source" {
			httpapi.WriteError(w, http.StatusBadRequest, slot.badVariant)
			return
		}
		if variant == "metadata" {
			var rev, editsRaw string
			err := s.db.QueryRowContext(r.Context(), `SELECT revision, edits FROM `+slot.from+` WHERE book_id = ? LIMIT 1`, bookID).Scan(&rev, &editsRaw)
			if errors.Is(err, sql.ErrNoRows) {
				writeSpineMetadata(w, nil, "")
				return
			}
			if err != nil {
				s.writeErr(w, "GET "+slot.route+" metadata failed", err)
				return
			}
			writeSpineMetadata(w, &rev, editsRaw)
			return
		}

		if variant == "source" {
			if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
				s.writeErr(w, "GET "+slot.route+" source auth failed", err)
				return
			}
		}

		// Read only the lightweight indexed revision first so matching
		// If-None-Match requests return 304 without touching large image blobs.
		var rev string
		err := s.db.QueryRowContext(r.Context(), `SELECT revision FROM `+slot.from+` WHERE book_id = ? LIMIT 1`, bookID).Scan(&rev)
		if errors.Is(err, sql.ErrNoRows) {
			httpapi.WriteError(w, http.StatusNotFound, slot.missing)
			return
		}
		if err != nil {
			s.writeErr(w, "GET "+slot.route+" revision query failed", err)
			return
		}

		if writeSpineAssetCache(w, r, fmt.Sprintf("%s:%s%s:%s", bookID, slot.etagTag, variant, rev), rev) {
			return
		}

		// Read file path (or legacy base64 fallback) for the requested variant.
		typeCol, pathCol, b64Col := "'image/webp'", "image_path", "image_base64"
		if variant == "source" {
			typeCol, pathCol, b64Col = "original_type", "original_path", "original_base64"
		}
		var ct, relPath, rawB64 string
		err = s.db.QueryRowContext(r.Context(), `SELECT `+typeCol+`, `+pathCol+`, `+b64Col+` FROM `+slot.from+` WHERE book_id = ? LIMIT 1`, bookID).Scan(&ct, &relPath, &rawB64)
		if errors.Is(err, sql.ErrNoRows) {
			httpapi.WriteError(w, http.StatusNotFound, slot.missing)
			return
		}
		if err != nil {
			s.writeErr(w, "GET "+slot.route+" image query failed", err)
			return
		}

		data, err := s.readStoredSpineBytes(relPath, rawB64)
		if errors.Is(err, os.ErrNotExist) {
			httpapi.WriteError(w, http.StatusNotFound, slot.missing)
			return
		}
		if err != nil {
			s.writeErr(w, "GET "+slot.route+" read failed", err)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}

	if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, slot.route+" editor auth failed", err)
		return
	}

	if r.Method == http.MethodDelete {
		expectedRev, err := readSpineRevision(r)
		if err != nil {
			httpapi.WriteHTTPError(w, err)
			return
		}

		err = storage.WithBookStorageLock(r.Context(), s.libraryDir, bookID, func() error {
			var currentRev, imgPath, origPath string
			err := s.db.QueryRowContext(r.Context(), `
				SELECT revision, image_path, original_path FROM `+slot.from+` WHERE book_id = ? LIMIT 1
			`, bookID).Scan(&currentRev, &imgPath, &origPath)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && currentRev != expectedRev) {
				return httpapi.NewError(http.StatusConflict, slot.conflict)
			}
			if err != nil {
				return err
			}

			sources := s.existingAbsPaths(imgPath, origPath)
			commitDB := func(opID string) error {
				tx, err := s.db.BeginTx(r.Context(), nil)
				if err != nil {
					return err
				}
				defer func() { _ = tx.Rollback() }()
				if err := library.AssertBookEditor(r.Context(), tx, swu.User.ID, bookID); err != nil {
					return err
				}
				if opID != "" {
					if err := storage.RecordOperation(r.Context(), tx, opID, bookID, "delete", time.Now().UTC().Unix()); err != nil {
						return err
					}
				}
				res, err := slot.clear(r.Context(), tx, bookID, expectedRev)
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n == 0 {
					return httpapi.NewError(http.StatusConflict, slot.conflict)
				}
				return tx.Commit()
			}
			if len(sources) > 0 {
				if err := os.MkdirAll(s.libraryDir, 0o755); err != nil {
					return err
				}
				return storage.DeleteStoredFiles(r.Context(), s.libraryDir, bookID, sources, storage.DBDeleteDecision(s.db), commitDB)
			}
			return commitDB("")
		})
		if err != nil {
			s.writeErr(w, "DELETE "+slot.route+" failed", err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
		return
	}

	if r.Method != http.MethodPost {
		httpapi.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	upload, err := readSpineUpload(r)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	var settingsJSON string
	var parsedSettings *MiniCoverSettings
	if slot.acceptsSettings && upload.settings != nil && len(strings.TrimSpace(string(upload.settings.Data))) > 0 {
		var rawSettings any
		if json.Unmarshal(upload.settings.Data, &rawSettings) != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "Invalid mini cover settings")
			return
		}
		sVal, sok := ParseMiniCoverSettings(rawSettings)
		if !sok {
			httpapi.WriteError(w, http.StatusBadRequest, "Invalid mini cover settings")
			return
		}
		parsedSettings = sVal
		b, merr := json.Marshal(sVal)
		if merr != nil {
			s.writeErr(w, "POST "+slot.route+" marshal settings failed", merr)
			return
		}
		settingsJSON = string(b)
	}

	var newRevision string
	err = storage.WithBookStorageLock(r.Context(), s.libraryDir, bookID, func() error {
		var (
			prevRev      string
			prevOrigPath string
			prevOrigB64  string
			hasPrevious  bool
		)
		err := s.db.QueryRowContext(r.Context(), `
			SELECT revision, original_path, original_base64 FROM `+slot.from+` WHERE book_id = ? LIMIT 1
		`, bookID).Scan(&prevRev, &prevOrigPath, &prevOrigB64)
		if err == nil {
			hasPrevious = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if prevRev != upload.revision {
			return httpapi.NewError(http.StatusConflict, slot.conflict)
		}
		if upload.file == nil && !hasPrevious {
			return httpapi.NewError(http.StatusBadRequest, "Choose a spine image")
		}

		var original []byte
		if upload.file != nil {
			original = upload.file.Data
		} else {
			original, err = s.readStoredSpineBytes(prevOrigPath, prevOrigB64)
			if err != nil {
				return err
			}
		}

		renderedWebP, contentType, err := slot.render(original, *upload.edits)
		if err != nil {
			return httpapi.NewError(http.StatusBadRequest, "Use a static JPEG, PNG, WebP or AVIF under 10 MB and 24 megapixels.")
		}

		relDir, absDir, err := storage.ResolveBookStorageDir(r.Context(), s.db, s.libraryDir, bookID)
		if err != nil {
			return err
		}

		renderedName := slot.fileBase + ".webp"
		sourceName := slot.fileBase + ".source." + storage.SpineFileExt(contentType)

		newRevision = uuid.NewString()
		editsJSON, err := json.Marshal(upload.edits)
		if err != nil {
			return err
		}

		files := []storage.CoverUpdateFile{
			{TargetPath: filepath.Join(absDir, renderedName), Data: renderedWebP},
			{TargetPath: filepath.Join(absDir, sourceName), Data: original},
		}
		stale := s.existingAbsPaths(prevOrigPath)

		return storage.WriteBookAssetFiles(r.Context(), s.db, s.libraryDir, bookID, absDir, files, stale, func(opID string) error {
			tx, err := s.db.BeginTx(r.Context(), nil)
			if err != nil {
				return err
			}
			defer func() { _ = tx.Rollback() }()

			if err := library.AssertBookEditor(r.Context(), tx, swu.User.ID, bookID); err != nil {
				return err
			}
			var currentRev string
			err = tx.QueryRowContext(r.Context(), `SELECT revision FROM `+slot.from+` WHERE book_id = ? LIMIT 1`, bookID).Scan(&currentRev)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if currentRev != upload.revision {
				return httpapi.NewError(http.StatusConflict, slot.conflict)
			}

			now := time.Now().UTC().Unix()
			if err := storage.RecordOperation(r.Context(), tx, opID, bookID, "cover", now); err != nil {
				return err
			}
			if err := slot.save(r.Context(), tx, bookID, savedSpine{
				contentType: contentType,
				edits:       string(editsJSON),
				revision:    newRevision,
				imagePath:   relDir + "/" + renderedName,
				sourcePath:  relDir + "/" + sourceName,
				settings:    settingsJSON,
				now:         now,
			}); err != nil {
				return err
			}
			return tx.Commit()
		})
	})
	if err != nil {
		s.writeErr(w, "POST "+slot.route+" failed", err)
		return
	}

	s.logger.InfoContext(r.Context(), slot.savedLog,
		"bookId", bookID,
		"userId", swu.User.ID,
		"revision", newRevision,
	)

	resp := map[string]any{
		"success":  true,
		"revision": newRevision,
	}
	if parsedSettings != nil {
		resp["settings"] = parsedSettings
	}
	httpapi.WriteJSON(w, http.StatusOK, resp)
}

// /api/settings/admin/chatgpt-image (GET, POST, DELETE, else 405)
func (s *Service) handleAdminChatGPTImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && rejectCrossSite(w, r) {
		return
	}
	swu, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.logger.Error("/api/settings/admin/chatgpt-image auth failed", "error", err)
		httpapi.WriteError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if swu == nil {
		httpapi.WriteError(w, http.StatusUnauthorized, "Sign in to Delb first.")
		return
	}
	if err := assertAdminDB(r.Context(), s.db, swu.User.ID); err != nil {
		s.writeErr(w, "/api/settings/admin/chatgpt-image admin check failed", err)
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")

	switch r.Method {
	case http.MethodGet:
		status, err := s.codex.ConnectionStatus(r.Context())
		if err != nil {
			s.writeErr(w, "GET /api/settings/admin/chatgpt-image status failed", err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, status)
		return

	case http.MethodDelete:
		if err := s.codex.Disconnect(r.Context()); err != nil {
			s.writeErr(w, "DELETE /api/settings/admin/chatgpt-image disconnect failed", err)
			return
		}
		s.logger.InfoContext(r.Context(), "admin disconnected ChatGPT image connection", "actorUserId", swu.User.ID)
		httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"connected": false})
		return

	case http.MethodPost:
		body, err := httpapi.ReadRequiredJSONObject(r, maxAdminChatGPTBodyBytes)
		if err != nil {
			httpapi.WriteHTTPError(w, err)
			return
		}
		var action string
		if json.Unmarshal(body["action"], &action) != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "Invalid request.")
			return
		}

		authorize := func() error {
			current, aerr := s.auth.Authenticate(nil, r)
			if aerr != nil {
				return aerr
			}
			if current == nil || current.Session.ID != swu.Session.ID {
				return errors.New("Session expired")
			}
			return assertAdminDB(r.Context(), s.db, swu.User.ID)
		}

		if action == "start" {
			res, err := s.codex.StartConnection(r.Context(), swu.User.ID, swu.Session.ID, authorize)
			if err != nil {
				s.writeErr(w, "POST /api/settings/admin/chatgpt-image start failed", err)
				return
			}
			s.logger.InfoContext(r.Context(), "admin started ChatGPT image sign-in flow", "actorUserId", swu.User.ID)
			httpapi.WriteJSON(w, http.StatusOK, res)
			return
		}
		if action == "poll" {
			var attemptID string
			if attRaw, ok := body["attemptId"]; ok && json.Unmarshal(attRaw, &attemptID) == nil {
				connected, err := s.codex.PollConnection(r.Context(), swu.User.ID, swu.Session.ID, attemptID, authorize)
				if err != nil {
					s.writeErr(w, "POST /api/settings/admin/chatgpt-image poll failed", err)
					return
				}
				if connected {
					s.logger.InfoContext(r.Context(), "admin connected ChatGPT image integration", "actorUserId", swu.User.ID)
				}
				httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"connected": connected})
				return
			}
		}
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid request.")
		return

	default:
		httpapi.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed.")
	}
}

// /api/books/{id}/spine-generate/connection (GET only; others return 405)
func (s *Service) handleSpineGenerateConnection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpapi.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	swu, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.logger.Error("GET /api/books/{id}/spine-generate/connection auth failed", "error", err)
		httpapi.WriteError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if swu == nil {
		httpapi.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book.")
		return
	}
	if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "GET /api/books/{id}/spine-generate/connection editor check failed", err)
		return
	}
	status, err := s.codex.ConnectionStatus(r.Context())
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/spine-generate/connection status failed", err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"connected": status.Connected})
}

// GET /api/books/{id}/spine-generate/series-references
func (s *Service) handleSpineGenerateSeriesReferences(w http.ResponseWriter, r *http.Request) {
	swu := httpapi.SessionFromContext(r.Context())
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book.")
		return
	}
	if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "GET /api/books/{id}/spine-generate/series-references editor check failed", err)
		return
	}
	refs, err := FindSeriesSpines(r.Context(), s.db, swu.User.ID, bookID, nil)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/spine-generate/series-references query failed", err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	httpapi.WriteJSON(w, http.StatusOK, refs)
}

// POST /api/books/{id}/spine-generate
func (s *Service) handleSpineGenerate(w http.ResponseWriter, r *http.Request) {
	if rejectCrossSite(w, r) {
		return
	}
	swu, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.logger.Error("POST /api/books/{id}/spine-generate auth failed", "error", err)
		httpapi.WriteError(w, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if swu == nil {
		httpapi.WriteError(w, http.StatusUnauthorized, "Sign in to Delb first.")
		return
	}
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book.")
		return
	}
	if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate editor check failed", err)
		return
	}

	parts, err := books.ReadBoundedMultipart(r, maxSpineGenBodyBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	var (
		prompt        string
		previous      []byte
		hasPrevious   bool
		seriesRefsRaw = "[]"
	)
	for _, p := range parts {
		switch p.Name {
		case "prompt":
			if prompt == "" {
				prompt = strings.TrimSpace(string(p.Data))
			}
		case "previous":
			if !hasPrevious {
				previous = p.Data
				hasPrevious = true
			}
		case "seriesReferences":
			seriesRefsRaw = string(p.Data)
		}
	}

	var rawSeriesRefs any
	if err := json.Unmarshal([]byte(seriesRefsRaw), &rawSeriesRefs); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid series references.")
		return
	}
	selectedSeriesSpines, ok := ParseSelectedSeriesSpines(rawSeriesRefs)
	if !ok {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid series references.")
		return
	}
	if hasPrevious && len(selectedSeriesSpines) >= MaxSeriesSpineReferences {
		httpapi.WriteError(w, http.StatusBadRequest, "Choose at most 14 series spines when updating a preview.")
		return
	}
	if len(utf16.Encode([]rune(prompt))) > maxPromptInstructionChars {
		httpapi.WriteError(w, http.StatusBadRequest, "Keep instructions under 2,000 characters.")
		return
	}

	coverAbs, err := books.ResolveBookCoverSourcePath(r.Context(), s.db, s.libraryDir, swu.User.ID, bookID)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate cover lookup failed", err)
		return
	}

	coverBytes, err := storage.ReadRegularFile(coverAbs, SpineMaxBytes)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "The cover or preview must be a static image under 10 MB and 24 megapixels.")
		return
	}
	coverSum := sha256.Sum256(coverBytes)
	coverHash := hex.EncodeToString(coverSum[:])

	normCover, err := NormalizeReferenceImage(coverBytes)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "The cover or preview must be a static image under 10 MB and 24 megapixels.")
		return
	}
	images := [][]byte{normCover}
	if hasPrevious {
		normPrev, perr := NormalizeReferenceImage(previous)
		if perr != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "The cover or preview must be a static image under 10 MB and 24 megapixels.")
			return
		}
		images = append(images, normPrev)
	}

	var bookTitle string
	err = s.db.QueryRowContext(r.Context(), `SELECT title FROM books WHERE id = ? LIMIT 1`, bookID).Scan(&bookTitle)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, http.StatusNotFound, "Book not found.")
		return
	}
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate book query failed", err)
		return
	}

	authorRows, err := s.db.QueryContext(r.Context(), `
		SELECT a.name
		FROM book_authors ba
		INNER JOIN authors a ON a.id = ba.author_id
		WHERE ba.book_id = ?
		ORDER BY ba.position
	`, bookID)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate authors query failed", err)
		return
	}
	authorNames := make([]string, 0)
	for authorRows.Next() {
		var name string
		if err := authorRows.Scan(&name); err != nil {
			_ = authorRows.Close()
			s.writeErr(w, "POST /api/books/{id}/spine-generate authors scan failed", err)
			return
		}
		authorNames = append(authorNames, name)
	}
	if err := authorRows.Close(); err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate authors close failed", err)
		return
	}
	if err := authorRows.Err(); err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate authors err", err)
		return
	}

	template, err := readSpineGenerationPromptTemplate(r.Context(), s.db)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate prompt read failed", err)
		return
	}

	seriesSpines, err := FindSeriesSpines(r.Context(), s.db, swu.User.ID, bookID, selectedSeriesSpines)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate series spines failed", err)
		return
	}
	for _, sp := range seriesSpines {
		decoded, derr := s.readStoredSpineBytes(sp.ImagePath, sp.ImageBase64)
		if derr != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "A selected series spine could not be used. Reload the references and try again.")
			return
		}
		normSpine, nerr := NormalizeReferenceImage(decoded)
		if nerr != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "A selected series spine could not be used. Reload the references and try again.")
			return
		}
		images = append(images, normSpine)
	}

	conn, err := s.codex.GetConnection(r.Context())
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate get connection failed", err)
		return
	}
	if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate pre-call editor check failed", err)
		return
	}
	currentConn, err := s.codex.IsCurrentConnection(r.Context(), conn.Generation)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate current connection check failed", err)
		return
	}
	if !currentConn {
		httpapi.WriteError(w, http.StatusConflict, "ChatGPT connection changed. Try again.")
		return
	}
	if _, err := FindSeriesSpines(r.Context(), s.db, swu.User.ID, bookID, selectedSeriesSpines); err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate pre-call series check failed", err)
		return
	}

	instructions := BuildSpineGenerationPrompt(PromptBuildOptions{
		Template:             template,
		Title:                bookTitle,
		Authors:              authorNames,
		HasPrevious:          hasPrevious,
		SeriesReferenceCount: len(seriesSpines),
		Instructions:         prompt,
	})

	type imageEntry struct {
		ImageURL string `json:"image_url"`
	}
	reqImages := make([]imageEntry, len(images))
	for i, imgBytes := range images {
		reqImages[i] = imageEntry{
			ImageURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(imgBytes),
		}
	}
	payloadBytes, err := json.Marshal(map[string]any{
		"model":      "gpt-image-2",
		"prompt":     instructions,
		"n":          1,
		"quality":    "medium",
		"size":       "1024x1536",
		"background": "opaque",
		"images":     reqImages,
	})
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate marshal payload failed", err)
		return
	}

	failureMsg := "ChatGPT could not generate the spine. Your account may not support this experimental feature, or the service may be unavailable."
	callCtx, cancel := context.WithTimeout(r.Context(), 300*time.Second)
	defer cancel()

	providerReq, err := http.NewRequestWithContext(
		callCtx,
		http.MethodPost,
		s.codex.apiBaseURL+"/backend-api/codex/images/edits",
		bytes.NewReader(payloadBytes),
	)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadGateway, failureMsg)
		return
	}
	providerReq.Header.Set("Content-Type", "application/json")
	providerReq.Header.Set("Authorization", "Bearer "+conn.AccessToken)
	providerReq.Header.Set("User-Agent", "Delb/0.1")
	providerReq.Header.Set("originator", "delb")
	providerReq.Header.Set("x-codex-image-turn-id", uuid.NewString())
	for k, v := range accountHeadersFromJWT(conn.AccessToken) {
		providerReq.Header.Set(k, v)
	}

	genStart := time.Now()
	s.logger.InfoContext(r.Context(), "starting spine generation",
		"bookId", bookID,
		"userId", swu.User.ID,
		"hasPrevious", hasPrevious,
		"seriesReferences", len(seriesSpines),
	)

	providerResp, err := s.codex.client.Do(providerReq)
	if err != nil {
		s.logger.ErrorContext(r.Context(), "spine generation provider request failed",
			"bookId", bookID,
			"userId", swu.User.ID,
			"durationMs", time.Since(genStart).Milliseconds(),
			"error", err,
		)
		httpapi.WriteError(w, http.StatusBadGateway, failureMsg)
		return
	}
	respBody, readErr := io.ReadAll(io.LimitReader(providerResp.Body, maxProviderResponseBytes+1))
	_ = providerResp.Body.Close()

	if providerResp.StatusCode < 200 || providerResp.StatusCode >= 300 {
		s.logger.WarnContext(r.Context(), "spine generation provider returned non-2xx",
			"bookId", bookID,
			"userId", swu.User.ID,
			"providerStatus", providerResp.StatusCode,
			"durationMs", time.Since(genStart).Milliseconds(),
		)
		if providerResp.StatusCode == http.StatusUnauthorized || providerResp.StatusCode == http.StatusForbidden {
			failureMsg = "ChatGPT rejected this request. Ask an administrator to reconnect or check whether the account supports Codex image generation."
		} else if providerResp.StatusCode == http.StatusTooManyRequests {
			failureMsg = "ChatGPT reached a usage limit. Try again later."
		}
		httpapi.WriteError(w, http.StatusBadGateway, failureMsg)
		return
	}
	if readErr != nil || int64(len(respBody)) > maxProviderResponseBytes {
		s.logger.ErrorContext(r.Context(), "spine generation provider response unreadable or oversized",
			"bookId", bookID,
			"durationMs", time.Since(genStart).Milliseconds(),
			"error", readErr,
		)
		httpapi.WriteError(w, http.StatusBadGateway, failureMsg)
		return
	}

	var parsed struct {
		Data []struct {
			B64JSON *string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil ||
		len(parsed.Data) == 0 ||
		parsed.Data[0].B64JSON == nil ||
		!strictBase64Re.MatchString(*parsed.Data[0].B64JSON) {
		httpapi.WriteError(w, http.StatusBadGateway, failureMsg)
		return
	}
	generatedBytes, err := base64.StdEncoding.DecodeString(*parsed.Data[0].B64JSON)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadGateway, failureMsg)
		return
	}
	if _, _, err := RenderSpine(generatedBytes, DefaultSpineEdits()); err != nil {
		httpapi.WriteError(w, http.StatusBadGateway, failureMsg)
		return
	}

	// Post-generation re-verification: session, editor role, connection, series refs, cover hash.
	latest, err := s.auth.Authenticate(nil, r)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate post-auth failed", err)
		return
	}
	if latest == nil || latest.Session.ID != swu.Session.ID {
		httpapi.WriteError(w, http.StatusUnauthorized, "Your session expired.")
		return
	}
	if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate post-editor check failed", err)
		return
	}
	stillCurrent, err := s.codex.IsCurrentConnection(r.Context(), conn.Generation)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate post-connection check failed", err)
		return
	}
	if !stillCurrent {
		httpapi.WriteError(w, http.StatusConflict, "ChatGPT connection changed. The preview was discarded.")
		return
	}
	if _, err := FindSeriesSpines(r.Context(), s.db, swu.User.ID, bookID, selectedSeriesSpines); err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate post-series check failed", err)
		return
	}

	curCoverAbs, err := books.ResolveBookCoverSourcePath(r.Context(), s.db, s.libraryDir, swu.User.ID, bookID)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/spine-generate post-cover lookup failed", err)
		return
	}
	curCoverBytes, err := storage.ReadRegularFile(curCoverAbs, SpineMaxBytes)
	if err != nil {
		httpapi.WriteError(w, http.StatusConflict, "The cover changed while generating. Generate again using the new cover.")
		return
	}
	curSum := sha256.Sum256(curCoverBytes)
	if hex.EncodeToString(curSum[:]) != coverHash {
		httpapi.WriteError(w, http.StatusConflict, "The cover changed while generating. Generate again using the new cover.")
		return
	}

	s.logger.InfoContext(r.Context(), "spine generation completed",
		"bookId", bookID,
		"userId", swu.User.ID,
		"bytes", len(generatedBytes),
		"durationMs", time.Since(genStart).Milliseconds(),
	)

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", SniffOutputMime(generatedBytes))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(generatedBytes)
}
