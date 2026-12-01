package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadRegularFileBounds(t *testing.T) {
	const maxBytes = 5
	dir := t.TempDir()
	for _, payload := range []string{"1234", "12345", "123456"} {
		path := filepath.Join(dir, "sample")
		if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		data, err := ReadRegularFile(path, maxBytes)
		if len(payload) > maxBytes {
			if data != nil || !errors.Is(err, ErrFileReadLimit) {
				t.Fatalf("over-limit file: %q, %v", data, err)
			}
			continue
		}
		if string(data) != payload || err != nil {
			t.Fatalf("ReadRegularFile = %q, %v, want %q, nil", data, err, payload)
		}
	}
	if data, err := ReadRegularFile(dir, maxBytes); data != nil || !errors.Is(err, ErrFileReadLimit) {
		t.Fatalf("directory: %q, %v", data, err)
	}
	if data, err := ReadRegularFile(filepath.Join(dir, "missing"), maxBytes); data != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %q, %v", data, err)
	}
}
