package dropbox_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/dropbox"
	"github.com/lancewilhelm/delb/internal/storage"
)

func setupDropboxDB(t *testing.T) (*sql.DB, string, string, string) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()
	libDir := filepath.Join(tmp, "library")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	opened, err := db.Open(ctx, "file:"+filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = opened.DB.Close() })
	if _, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}

	now := time.Now().UTC().Unix()
	ownerID := uuid.NewString()
	outsiderID := uuid.NewString()

	for _, stmt := range []struct {
		q    string
		args []any
	}{
		{
			`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role) VALUES (?, 'Owner', 'owner@example.invalid', 1, ?, ?, 'owner')`,
			[]any{ownerID, now, now},
		},
		{
			`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role) VALUES (?, 'Outsider', 'outsider@example.invalid', 1, ?, ?, 'reader')`,
			[]any{outsiderID, now, now},
		},
	} {
		if _, err := opened.DB.Exec(stmt.q, stmt.args...); err != nil {
			t.Fatalf("seed failed: %v", err)
		}
	}

	return opened.DB, tmp, libDir, ownerID
}

func TestDropboxFreshIngestAndClaimRecovery(t *testing.T) {
	sqlDB, baseDir, libDir, ownerID := setupDropboxDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Unix()

	var outsiderID string
	_ = sqlDB.QueryRow(`SELECT id FROM users WHERE email = 'outsider@example.invalid'`).Scan(&outsiderID)

	// Configure global settings with stablePassesRequired=2
	cfgJSON, _ := json.Marshal(map[string]any{
		"dropbox": map[string]any{
			"enabled":              true,
			"pollIntervalMs":       50,
			"stablePassesRequired": 2,
			"targetUserId":         ownerID,
		},
	})
	if _, err := sqlDB.Exec(`
		INSERT INTO global_settings (user_id, settings, updated_at) VALUES (?, ?, ?)
	`, dropbox.GlobalSettingsID, string(cfgJSON), now); err != nil {
		t.Fatal(err)
	}

	dropboxDir := filepath.Join(baseDir, "dropbox")
	if err := os.MkdirAll(dropboxDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Retained claims keep their importing user. A legacy claim that still
	// carries collectionIds is accepted; a reader cannot import books.
	claimID := uuid.NewString()
	deniedID := uuid.NewString()
	unknownID := uuid.NewString()
	claimTargetJSON, _ := json.Marshal(map[string]any{"ownerUserId": ownerID, "collectionIds": []string{"legacy-collection"}})
	deniedTargetJSON, _ := json.Marshal(map[string]any{"ownerUserId": outsiderID})
	if _, err := sqlDB.Exec(`
		INSERT INTO system_state (key, value) VALUES (?, ?), (?, ?)
	`, "dropbox-claim:"+claimID, string(claimTargetJSON), "dropbox-claim:"+deniedID, string(deniedTargetJSON)); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dropboxDir, "Retained.pdf.delb-processing-"+claimID), []byte("retained bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropboxDir, "Denied.pdf.delb-processing-"+deniedID), []byte("denied bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropboxDir, "Unknown.pdf.delb-processing-"+unknownID), []byte("unknown bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Fresh file requiring 2 stable passes
	if err := os.WriteFile(filepath.Join(dropboxDir, "Fresh.pdf"), []byte("fresh pdf bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	watcher := dropbox.NewWatcher(dropbox.WatcherOptions{
		DB:         sqlDB,
		LibraryDir: libDir,
		BaseDir:    baseDir,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	// Pass 1: claims process immediately; Fresh.pdf is seen pass 1/2
	if err := watcher.ScanOnce(ctx); err != nil {
		t.Fatalf("ScanOnce pass 1: %v", err)
	}
	var freshCount int
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM books WHERE title = 'Fresh'`).Scan(&freshCount)
	if freshCount != 0 {
		t.Fatalf("Fresh.pdf should wait for 2 stable passes, got %d", freshCount)
	}

	// Verify the retained claim landed in the library with verified bytes
	var retainedBookID, addedBy string
	if err := sqlDB.QueryRow(`SELECT id, added_by_user_id FROM books WHERE title = 'Retained'`).Scan(&retainedBookID, &addedBy); err != nil {
		t.Fatalf("retained book missing: %v", err)
	}
	if addedBy != ownerID {
		t.Fatalf("retained claim added by %s, want %s", addedBy, ownerID)
	}
	var relPath string
	_ = sqlDB.QueryRow(`SELECT relative_path FROM book_files WHERE book_id = ?`, retainedBookID).Scan(&relPath)
	destAbs, _ := storage.ResolveUnderLibrary(libDir, relPath)
	gotBytes, err := os.ReadFile(destAbs)
	if err != nil || string(gotBytes) != "retained bytes" {
		t.Fatalf("retained file bytes mismatch: err=%v content=%q", err, string(gotBytes))
	}

	// Verify denied and unknown claims moved to dropbox/failed with error reasons
	failedEntries, err := os.ReadDir(filepath.Join(dropboxDir, "failed"))
	if err != nil {
		t.Fatal(err)
	}
	var reasons []string
	for _, e := range failedEntries {
		if strings.HasSuffix(e.Name(), ".error.txt") {
			b, _ := os.ReadFile(filepath.Join(dropboxDir, "failed", e.Name()))
			reasons = append(reasons, string(b))
		}
	}
	if len(reasons) != 2 {
		t.Fatalf("expected 2 failed error logs, got %d: %v", len(reasons), reasons)
	}
	joined := strings.Join(reasons, "\n")
	if !strings.Contains(joined, "retained importing user") || !strings.Contains(joined, "Editor or administrator access") {
		t.Fatalf("unexpected failed reasons: %s", joined)
	}

	// Pass 2: Fresh.pdf now reaches 2 stable passes and is ingested for the target user
	if err := watcher.ScanOnce(ctx); err != nil {
		t.Fatalf("ScanOnce pass 2: %v", err)
	}
	var freshAddedBy string
	if err := sqlDB.QueryRow(`SELECT added_by_user_id FROM books WHERE title = 'Fresh'`).Scan(&freshAddedBy); err != nil {
		t.Fatalf("fresh book missing after pass 2: %v", err)
	}
	if freshAddedBy != ownerID {
		t.Fatalf("fresh book added by %s, want %s", freshAddedBy, ownerID)
	}
}

func TestDropboxWatcherCleanShutdown(t *testing.T) {
	sqlDB, baseDir, libDir, _ := setupDropboxDB(t)
	ctx, cancel := context.WithCancel(context.Background())

	gate := storage.StartRecovery(ctx, sqlDB, libDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	watcher := dropbox.NewWatcher(dropbox.WatcherOptions{
		DB:         sqlDB,
		LibraryDir: libDir,
		BaseDir:    baseDir,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	watcher.Start(ctx, gate)

	time.Sleep(50 * time.Millisecond)
	cancel()

	done := make(chan struct{})
	go func() {
		watcher.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("dropbox watcher did not stop cleanly on context cancellation")
	}
}

func buildDropboxTestMobi(t *testing.T, title, author, description, lang, subject string) []byte {
	t.Helper()
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 180, G: 60, B: 60, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	type exthRec struct {
		typ  uint32
		data []byte
	}
	coverOff := make([]byte, 4)
	binary.BigEndian.PutUint32(coverOff, 0)
	exthRecs := []exthRec{
		{503, []byte(title)},
		{100, []byte(author)},
		{103, []byte(description)},
		{105, []byte(subject)},
		{524, []byte(lang)},
		{201, coverOff},
	}

	headerLen := uint32(232)
	rec0 := make([]byte, 16+headerLen)
	binary.BigEndian.PutUint16(rec0[0:2], 1)
	binary.BigEndian.PutUint16(rec0[8:10], 1)
	binary.BigEndian.PutUint16(rec0[10:12], 4096)
	copy(rec0[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec0[20:24], headerLen)
	binary.BigEndian.PutUint32(rec0[24:28], 2)
	binary.BigEndian.PutUint32(rec0[28:32], 65001)
	binary.BigEndian.PutUint32(rec0[36:40], 6)
	binary.BigEndian.PutUint32(rec0[108:112], 2)
	binary.BigEndian.PutUint32(rec0[128:132], 0x40)

	var body bytes.Buffer
	for _, r := range exthRecs {
		_ = binary.Write(&body, binary.BigEndian, r.typ)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(r.data)))
		body.Write(r.data)
	}
	exthHdr := make([]byte, 12)
	copy(exthHdr[0:4], "EXTH")
	binary.BigEndian.PutUint32(exthHdr[4:8], uint32(12+body.Len()))
	binary.BigEndian.PutUint32(exthHdr[8:12], uint32(len(exthRecs)))
	rec0 = append(rec0, exthHdr...)
	rec0 = append(rec0, body.Bytes()...)

	records := [][]byte{rec0, []byte("<html><body>text</body></html>"), pngBuf.Bytes()}
	hdr := make([]byte, 78)
	copy(hdr[0:32], "DropboxMobi")
	copy(hdr[60:68], "BOOKMOBI")
	binary.BigEndian.PutUint16(hdr[76:78], uint16(len(records)))

	table := make([]byte, len(records)*8)
	offset := uint32(78 + len(table) + 2)
	for i, r := range records {
		binary.BigEndian.PutUint32(table[i*8:i*8+4], offset)
		offset += uint32(len(r))
	}

	var out bytes.Buffer
	out.Write(hdr)
	out.Write(table)
	out.Write([]byte{0, 0})
	for _, r := range records {
		out.Write(r)
	}
	return out.Bytes()
}

func TestDropboxMobiIngestAndInvalidRejection(t *testing.T) {
	sqlDB, baseDir, libDir, ownerID := setupDropboxDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Unix()

	cfgJSON, _ := json.Marshal(map[string]any{
		"dropbox": map[string]any{
			"enabled":              true,
			"pollIntervalMs":       50,
			"stablePassesRequired": 1,
			"targetUserId":         ownerID,
		},
	})
	if _, err := sqlDB.Exec(`
		INSERT INTO global_settings (user_id, settings, updated_at) VALUES (?, ?, ?)
	`, dropbox.GlobalSettingsID, string(cfgJSON), now); err != nil {
		t.Fatal(err)
	}

	dropboxDir := filepath.Join(baseDir, "dropbox")
	if err := os.MkdirAll(dropboxDir, 0o755); err != nil {
		t.Fatal(err)
	}

	validBytes := buildDropboxTestMobi(t, "Neuromancer", "William Gibson", "Cyberspace console cowboy.", "en", "Cyberpunk")
	if err := os.WriteFile(filepath.Join(dropboxDir, "neuromancer.mobi"), validBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropboxDir, "corrupt.mobi"), []byte("bad mobi"), 0o644); err != nil {
		t.Fatal(err)
	}

	comicBytes, err := os.ReadFile("../comic/testdata/lzma2.cb7")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropboxDir, "comet.cb7"), comicBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	watcher := dropbox.NewWatcher(dropbox.WatcherOptions{
		DB:         sqlDB,
		LibraryDir: libDir,
		BaseDir:    baseDir,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	if err := watcher.ScanOnce(ctx); err != nil {
		t.Fatalf("ScanOnce: %v", err)
	}

	// A comic in a 7z archive is stored as a CBZ.
	var comicPath string
	if err := sqlDB.QueryRow(`SELECT f.relative_path FROM books b JOIN book_files f ON f.book_id = b.id WHERE b.title = 'The Paper Comet' AND f.format = 'cbz'`).Scan(&comicPath); err != nil {
		t.Fatalf("expected the comic: %v", err)
	}
	comicAbs, err := storage.ResolveUnderLibrary(libDir, comicPath)
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := os.ReadFile(comicAbs); err != nil || !strings.HasPrefix(string(stored), "PK") {
		t.Fatalf("stored comic is not a ZIP archive: %v", err)
	}

	var bookID, title, desc, lang, coverRel, author, genre string
	if err := sqlDB.QueryRow(`SELECT id, title, description, language, cover_image_path FROM books WHERE title = 'Neuromancer'`).
		Scan(&bookID, &title, &desc, &lang, &coverRel); err != nil {
		t.Fatalf("expected Neuromancer book row: %v", err)
	}
	if desc != "Cyberspace console cowboy." || lang != "en" || coverRel == "" {
		t.Fatalf("unexpected dropbox book metadata: desc=%q lang=%q cover=%q", desc, lang, coverRel)
	}
	coverAbs, err := storage.ResolveUnderLibrary(libDir, coverRel)
	if err != nil {
		t.Fatalf("resolve cover: %v", err)
	}
	if _, err := os.Stat(coverAbs); err != nil {
		t.Fatalf("expected cover file at %s: %v", coverAbs, err)
	}
	if err := sqlDB.QueryRow(`SELECT a.name FROM authors a JOIN book_authors ba ON ba.author_id = a.id WHERE ba.book_id = ?`, bookID).Scan(&author); err != nil || author != "William Gibson" {
		t.Fatalf("author = %q err=%v", author, err)
	}
	if err := sqlDB.QueryRow(`SELECT g.name FROM genres g JOIN book_genres bg ON bg.genre_id = g.id WHERE bg.book_id = ?`, bookID).Scan(&genre); err != nil || genre != "Cyberpunk" {
		t.Fatalf("genre = %q err=%v", genre, err)
	}

	// Corrupt MOBI should be rejected and moved to dropbox/failed.
	var totalBooks int
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM books`).Scan(&totalBooks)
	if totalBooks != 2 {
		t.Fatalf("expected 2 book rows, got %d", totalBooks)
	}
	failedEntries, err := os.ReadDir(filepath.Join(dropboxDir, "failed"))
	if err != nil {
		t.Fatalf("read failed dir: %v", err)
	}
	foundErr := false
	for _, e := range failedEntries {
		if strings.HasPrefix(e.Name(), "corrupt.") && strings.HasSuffix(e.Name(), ".mobi.error.txt") {
			b, rerr := os.ReadFile(filepath.Join(dropboxDir, "failed", e.Name()))
			if rerr != nil {
				t.Fatalf("read failed error file: %v", rerr)
			}
			if !strings.Contains(string(b), "INVALID_MOBI") {
				t.Fatalf("expected INVALID_MOBI reason, got %q", string(b))
			}
			foundErr = true
			break
		}
	}
	if !foundErr {
		t.Fatalf("expected corrupt.mobi error file in dropbox/failed, got %v", failedEntries)
	}
}

func TestDropboxMovesWrappingZip64OffsetToFailed(t *testing.T) {
	sqlDB, baseDir, libDir, ownerID := setupDropboxDB(t)
	dropboxDir := filepath.Join(baseDir, "dropbox")
	if err := os.MkdirAll(dropboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A ZIP64 locator whose record offset wraps when 56 is added to it.
	data := make([]byte, 98)
	binary.LittleEndian.PutUint32(data[56:], 0x07064b50)
	binary.LittleEndian.PutUint64(data[64:], 1<<64-16)
	binary.LittleEndian.PutUint32(data[76:], 0x06054b50)
	binary.LittleEndian.PutUint16(data[86:], 0xffff)
	claimID := uuid.NewString()
	if err := os.WriteFile(filepath.Join(dropboxDir, "Bad.epub.delb-processing-"+claimID), data, 0o644); err != nil {
		t.Fatal(err)
	}
	target, _ := json.Marshal(map[string]any{"ownerUserId": ownerID})
	if _, err := sqlDB.Exec(`INSERT INTO system_state (key, value) VALUES (?, ?)`, "dropbox-claim:"+claimID, string(target)); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO global_settings (user_id, settings, updated_at) VALUES (?, '{"dropbox":{"enabled":true}}', 0)`, dropbox.GlobalSettingsID); err != nil {
		t.Fatal(err)
	}

	watcher := dropbox.NewWatcher(dropbox.WatcherOptions{
		DB: sqlDB, LibraryDir: libDir, BaseDir: baseDir, Logger: slog.New(slog.DiscardHandler),
	})
	if err := watcher.ScanOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if failed, _ := filepath.Glob(filepath.Join(dropboxDir, "failed", "Bad.*.epub")); len(failed) != 1 {
		t.Fatalf("failed files = %v, want the bad EPUB", failed)
	}
	var left int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM system_state WHERE key LIKE 'dropbox-claim%'`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("claim records left = (%d, %v), want 0", left, err)
	}
}
