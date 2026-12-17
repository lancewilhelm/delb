package db_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/lancewilhelm/delb/internal/db"
)

func TestOpenReportsUnwritableDataFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to read-only folders")
	}
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	_, err := db.Open(context.Background(), "file:"+filepath.Join(dir, "delb.db"))
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Open = %v, want a permission error", err)
	}
}
