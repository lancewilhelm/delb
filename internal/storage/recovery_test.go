package storage

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoverStoredJournalTraversal(t *testing.T) {
	ctx := context.Background()
	type bookLock func(string, func() error) error
	recoveries := []struct {
		kind    string
		recover func(string, OperationDecision, bookLock) error
	}{
		{"create", func(root string, decision OperationDecision, lock bookLock) error {
			return RecoverStoredCreates(ctx, root, decision, lock)
		}},
		{"delete", func(root string, decision OperationDecision, lock bookLock) error {
			return RecoverStoredDeletes(ctx, root, decision, lock)
		}},
		{"move", func(root string, decision OperationDecision, lock bookLock) error {
			_, err := RecoverStoredMoves(ctx, root, decision, lock)
			return err
		}},
	}

	for _, recovery := range recoveries {
		t.Run(recovery.kind, func(t *testing.T) {
			root := t.TempDir()
			decision := memDecision(map[string]bool{"a": true, "d": true})
			if err := recovery.recover(filepath.Join(root, "missing"), decision, nil); err != nil {
				t.Fatalf("missing root: %v", err)
			}
			journal := func(id string) string {
				return filepath.Join(root, ".delb-"+recovery.kind+"-"+id, "journal.json")
			}
			mkdir := func(dir string) {
				t.Helper()
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write := func(path string, data []byte) {
				t.Helper()
				if err := os.WriteFile(path, data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, id := range []string{"d", "c", "b", "a"} {
				mkdir(filepath.Dir(journal(id)))
			}
			mkdir(filepath.Join(root, ".delb-preparing-"+recovery.kind+"-ignored"))
			for _, id := range []string{"a", "d"} {
				fixture := map[string]any{"version": 1, "id": id, "bookId": id}
				if recovery.kind == "create" {
					dir := filepath.Join(root, "book-"+id)
					mkdir(dir)
					file := filepath.Join(dir, "book.epub")
					write(file, []byte("synthetic book"))
					fixture["directory"], fixture["file"] = dir, file
				}
				data, err := json.Marshal(fixture)
				if err != nil {
					t.Fatal(err)
				}
				write(journal(id), data)
			}
			lock := func(id string, work func() error) error {
				if id == "a" {
					if err := os.Remove(filepath.Dir(journal("b"))); err != nil {
						return err
					}
				}
				return WithBookStorageLock(ctx, root, id, work)
			}
			err := recovery.recover(root, decision, lock)
			var pathErr *os.PathError
			if !errors.Is(err, os.ErrNotExist) || !errors.As(err, &pathErr) || pathErr.Path != journal("c") {
				t.Fatalf("first error = %v, want missing journal at %s", err, journal("c"))
			}
			if _, err := os.Stat(filepath.Dir(journal("a"))); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("journal a was not recovered before the error: %v", err)
			}

			write(journal("c"), []byte("{"))
			var syntaxErr *json.SyntaxError
			if err := recovery.recover(root, decision, lock); !errors.As(err, &syntaxErr) {
				t.Fatalf("malformed journal error = %v", err)
			}
			if _, err := os.Stat(journal("d")); err != nil {
				t.Fatalf("journal d was touched after the error: %v", err)
			}

			if err := os.Remove(journal("c")); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Dir(journal("c"))); err != nil {
				t.Fatal(err)
			}
			if err := recovery.recover(root, decision, lock); err != nil {
				t.Fatalf("retry recovery: %v", err)
			}
			if _, err := os.Stat(filepath.Dir(journal("d"))); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("journal d was not recovered on retry: %v", err)
			}
			if err := recovery.recover(root, decision, nil); err != nil {
				t.Fatalf("retry with no journals: %v", err)
			}
		})
	}
}

func TestRecoverDeletePrunesEmptyDirectoryFromEitherJournalFormat(t *testing.T) {
	for _, field := range []string{"pruneEmptyParents", "pruneEmptyDirs"} {
		t.Run(field, func(t *testing.T) {
			root := t.TempDir()
			bookDir := filepath.Join(root, "Duplicate book")
			if err := os.Mkdir(bookDir, 0o755); err != nil {
				t.Fatal(err)
			}
			// The committed delete removed the file before cleanup was interrupted.
			journal := map[string]any{
				"version": 1, "id": "op", "bookId": "duplicate",
				"sources": []string{filepath.Join(bookDir, "book.epub")}, field: true,
			}
			dir := filepath.Join(root, ".delb-delete-op")
			if err := publishStoredJournal(dir+".preparing", dir, journal); err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			decision := memDecision(map[string]bool{"op": true})
			if err := RecoverStoredDeletes(ctx, root, decision, func(id string, work func() error) error {
				return WithBookStorageLock(ctx, root, id, work)
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(bookDir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected recovery to remove the empty directory, got %v", err)
			}
		})
	}
}
