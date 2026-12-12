package spines

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/storage"
)

const maxMiniCoverSettingsBodyBytes int64 = 16 * 1024

// MiniCoverSettings holds the saved per-book mini book cover configuration.
type MiniCoverSettings struct {
	SpineSource string  `json:"spineSource"`
	SpineFit    string  `json:"spineFit"`
	SpineOffset float64 `json:"spineOffset"`
	BackStyle   string  `json:"backStyle"`
	Orientation string  `json:"orientation"`
	Resolution  string  `json:"resolution"`
	BleedMm     int     `json:"bleedMm"`
	FoldMarks   bool    `json:"foldMarks"`
	TrimMarks   bool    `json:"trimMarks"`
}

func DefaultMiniCoverSettings() MiniCoverSettings {
	return MiniCoverSettings{
		SpineSource: "book",
		SpineFit:    "crop",
		SpineOffset: 0,
		BackStyle:   "same",
		Orientation: "ltr",
		Resolution:  "high",
		BleedMm:     0,
		FoldMarks:   true,
		TrimMarks:   false,
	}
}

func ParseMiniCoverSettings(raw any) (*MiniCoverSettings, bool) {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return nil, false
	}
	out := DefaultMiniCoverSettings()

	if v, ok := m["spineSource"]; ok {
		s, ok := v.(string)
		if !ok || (s != "mini" && s != "book" && s != "plain") {
			return nil, false
		}
		out.SpineSource = s
	}
	if v, ok := m["spineFit"]; ok {
		s, ok := v.(string)
		if !ok || (s != "crop" && s != "fit" && s != "stretch") {
			return nil, false
		}
		out.SpineFit = s
	}
	if v, ok := m["spineOffset"]; ok {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < -1 || f > 1 {
			return nil, false
		}
		out.SpineOffset = math.Round(f*100) / 100
	}
	if v, ok := m["backStyle"]; ok {
		s, ok := v.(string)
		if !ok || (s != "same" && s != "solid" && s != "blur") {
			return nil, false
		}
		out.BackStyle = s
	}
	if v, ok := m["orientation"]; ok {
		s, ok := v.(string)
		if !ok || (s != "ltr" && s != "rtl") {
			return nil, false
		}
		out.Orientation = s
	}
	if v, ok := m["resolution"]; ok {
		s, ok := v.(string)
		if !ok || (s != "standard" && s != "high") {
			return nil, false
		}
		out.Resolution = s
	}
	if v, ok := m["bleedMm"]; ok {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
			return nil, false
		}
		b := int(f)
		if b != 0 && b != 1 && b != 2 {
			return nil, false
		}
		out.BleedMm = b
	}
	if v, ok := m["foldMarks"]; ok {
		b, ok := v.(bool)
		if !ok {
			return nil, false
		}
		out.FoldMarks = b
	}
	if v, ok := m["trimMarks"]; ok {
		b, ok := v.(bool)
		if !ok {
			return nil, false
		}
		out.TrimMarks = b
	}
	return &out, true
}

func (s *Service) readStoredSpineBytes(relPath, fallbackB64 string) ([]byte, error) {
	if relPath != "" {
		absPath, err := storage.ResolveUnderLibrary(s.libraryDir, relPath)
		if err != nil {
			return nil, err
		}
		data, err := storage.ReadRegularFile(absPath, SpineMaxBytes)
		if err == nil {
			return data, nil
		}
		if !errors.Is(err, os.ErrNotExist) || fallbackB64 == "" {
			return nil, err
		}
	}
	if fallbackB64 == "" {
		return nil, os.ErrNotExist
	}
	return base64.StdEncoding.DecodeString(fallbackB64)
}

func (s *Service) existingAbsPaths(relPaths ...string) []string {
	var out []string
	seen := make(map[string]struct{}, len(relPaths))
	for _, rel := range relPaths {
		if rel == "" {
			continue
		}
		absPath, err := storage.ResolveUnderLibrary(s.libraryDir, rel)
		if err != nil {
			continue
		}
		cleaned := filepath.Clean(absPath)
		if _, ok := seen[cleaned]; ok {
			continue
		}
		if _, err := os.Stat(cleaned); err == nil {
			seen[cleaned] = struct{}{}
			out = append(out, cleaned)
		}
	}
	return out
}

// /api/books/{id}/mini-cover (GET, PUT, else 405)
func (s *Service) handleBookMiniCover(w http.ResponseWriter, r *http.Request) {
	swu := httpapi.SessionFromContext(r.Context())
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book id")
		return
	}

	if err := library.AssertBookVisible(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "/api/books/{id}/mini-cover visibility failed", err)
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")

	if r.Method == http.MethodGet {
		var (
			rev         string
			editsRaw    string
			settingsRaw string
			updatedAt   int64
		)
		err := s.db.QueryRowContext(r.Context(), `
			SELECT spine_revision, spine_edits, settings, updated_at
			FROM book_mini_covers
			WHERE book_id = ?
			LIMIT 1
		`, bookID).Scan(&rev, &editsRaw, &settingsRaw, &updatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			httpapi.WriteJSON(w, http.StatusOK, map[string]any{
				"hasSpine":      false,
				"spineRevision": nil,
				"spineEdits":    nil,
				"settings":      nil,
				"updatedAt":     nil,
			})
			return
		}
		if err != nil {
			s.writeErr(w, "GET /api/books/{id}/mini-cover query failed", err)
			return
		}

		var editsVal any
		if editsRaw != "" {
			_ = json.Unmarshal([]byte(editsRaw), &editsVal)
		}
		var settingsVal any
		if settingsRaw != "" && settingsRaw != "{}" {
			var parsed any
			if json.Unmarshal([]byte(settingsRaw), &parsed) == nil {
				if clean, ok := ParseMiniCoverSettings(parsed); ok {
					settingsVal = clean
				}
			}
		}
		var revPtr *string
		if rev != "" {
			revPtr = &rev
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{
			"hasSpine":      rev != "",
			"spineRevision": revPtr,
			"spineEdits":    editsVal,
			"settings":      settingsVal,
			"updatedAt":     time.Unix(updatedAt, 0).UTC().Format(time.RFC3339),
		})
		return
	}

	if r.Method != http.MethodPut {
		httpapi.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	if err := library.AssertBookEditor(r.Context(), s.db, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "PUT /api/books/{id}/mini-cover editor auth failed", err)
		return
	}

	raw, err := httpapi.ReadBodyBounded(r, maxMiniCoverSettingsBodyBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	var payload map[string]any
	if len(strings.TrimSpace(string(raw))) == 0 || json.Unmarshal(raw, &payload) != nil || payload == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid mini cover settings")
		return
	}
	settingsInput := any(payload)
	if nested, ok := payload["settings"]; ok {
		settingsInput = nested
	}
	parsed, ok := ParseMiniCoverSettings(settingsInput)
	if !ok {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid mini cover settings")
		return
	}
	settingsJSON, err := json.Marshal(parsed)
	if err != nil {
		s.writeErr(w, "PUT /api/books/{id}/mini-cover marshal failed", err)
		return
	}

	now := time.Now().UTC().Unix()
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.writeErr(w, "PUT /api/books/{id}/mini-cover begin tx failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if err := library.AssertBookEditor(r.Context(), tx, swu.User.ID, bookID); err != nil {
		s.writeErr(w, "PUT /api/books/{id}/mini-cover tx auth failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO book_mini_covers (book_id, settings, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(book_id) DO UPDATE SET
			settings = excluded.settings,
			updated_at = excluded.updated_at
	`, bookID, string(settingsJSON), now); err != nil {
		s.writeErr(w, "PUT /api/books/{id}/mini-cover upsert failed", err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.writeErr(w, "PUT /api/books/{id}/mini-cover commit failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success":  true,
		"settings": parsed,
	})
}

var miniCoverSpineSlot = spineSlot{
	route: "/api/books/{id}/mini-cover/spine",
	// A mini cover row can hold settings without a spine, so a row counts only
	// when it has a spine revision. Mini spines never had base64 copies.
	from: `(
		SELECT book_id, spine_revision AS revision, spine_edits AS edits,
			spine_image_path AS image_path, spine_source_path AS original_path,
			COALESCE(NULLIF(spine_original_type, ''), 'image/webp') AS original_type,
			'' AS image_base64, '' AS original_base64
		FROM book_mini_covers
		WHERE spine_revision != ''
	)`,
	fileBase:        "mini-spine",
	etagTag:         "mini:",
	badVariant:      "Invalid mini spine variant",
	missing:         "No mini cover spine",
	conflict:        "Mini cover spine changed. Reload before saving.",
	savedLog:        "mini cover spine saved",
	acceptsSettings: true,
	render:          RenderMiniSpine,
	clear: func(ctx context.Context, tx *sql.Tx, bookID, revision string) (sql.Result, error) {
		return tx.ExecContext(ctx, `
			UPDATE book_mini_covers
			SET spine_image_path = '',
			    spine_source_path = '',
			    spine_original_type = '',
			    spine_edits = '',
			    spine_revision = '',
			    updated_at = ?
			WHERE book_id = ? AND spine_revision = ?
		`, time.Now().UTC().Unix(), bookID, revision)
	},
	save: func(ctx context.Context, tx *sql.Tx, bookID string, row savedSpine) error {
		if row.settings != "" {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO book_mini_covers (book_id, spine_image_path, spine_source_path, spine_original_type, spine_edits, spine_revision, settings, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(book_id) DO UPDATE SET
					spine_image_path = excluded.spine_image_path,
					spine_source_path = excluded.spine_source_path,
					spine_original_type = excluded.spine_original_type,
					spine_edits = excluded.spine_edits,
					spine_revision = excluded.spine_revision,
					settings = excluded.settings,
					updated_at = excluded.updated_at
			`, bookID, row.imagePath, row.sourcePath, row.contentType, row.edits, row.revision, row.settings, row.now)
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO book_mini_covers (book_id, spine_image_path, spine_source_path, spine_original_type, spine_edits, spine_revision, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(book_id) DO UPDATE SET
				spine_image_path = excluded.spine_image_path,
				spine_source_path = excluded.spine_source_path,
				spine_original_type = excluded.spine_original_type,
				spine_edits = excluded.spine_edits,
				spine_revision = excluded.spine_revision,
				updated_at = excluded.updated_at
		`, bookID, row.imagePath, row.sourcePath, row.contentType, row.edits, row.revision, row.now)
		return err
	},
}
