package storage_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/storage"
)

// A version 1 cover journal names no book, so recovery assigns it to the one
// book that owns its folder through a cover or a file, and refuses to guess
// when two books share the folder.
func TestRecoverBookCoversCountsCoverAndFileOwners(t *testing.T) {
	opened, err := db.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { opened.DB.Close() })
	if _, err := db.Migrate(t.Context(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}
	if _, err := opened.DB.Exec(`
		INSERT INTO books (id, title, created_at, updated_at, cover_image_path)
		VALUES ('book-a', 'A', 0, 0, NULL), ('book-b', 'B', 0, 0, 'library/shared/cover.webp');
		INSERT INTO book_files (id, book_id, format, relative_path, created_at)
		VALUES ('file-a', 'book-a', 'epub', 'library/shared/a.epub', 0);
	`); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	journalDir := filepath.Join(root, "library", "shared", ".cover-update-1")
	if err := os.MkdirAll(journalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journalDir, "journal.json"), []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	err = storage.RecoverBookCovers(t.Context(), opened.DB, root)
	if err == nil || !strings.Contains(err.Error(), "Ambiguous cover journal owner") {
		t.Fatalf("RecoverBookCovers() error = %v, want an ambiguous owner error", err)
	}
}
