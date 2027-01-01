package dropbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDropboxFileLimit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		size     int64
		tooLarge bool
	}{
		{"above the former 100 MiB limit", 101 << 20, false},
		{"above 512 MiB", 512<<20 + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The sparse file is not a comic, so an accepted size fails later.
			file := filepath.Join(t.TempDir(), "large.cb7")
			if err := os.WriteFile(file, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(file, tc.size); err != nil {
				t.Fatal(err)
			}
			_, err := ingestDropboxFile(t.Context(), nil, t.TempDir(), nil, file, "large.cb7", "op", Target{})
			if err == nil || errors.Is(err, errDropboxFileLimit) != tc.tooLarge {
				t.Fatalf("ingest error = %v, want size error %v", err, tc.tooLarge)
			}
		})
	}
}
