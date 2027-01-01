package mobi

import (
	"errors"
	"strings"
	"testing"
)

// The size check takes a length so that the test needs no 512 MiB buffer.
func TestCheckFileSize(t *testing.T) {
	const limit = 512 << 20
	for _, size := range []int{0, 101 << 20, limit} {
		if err := checkFileSize(size); err != nil {
			t.Errorf("checkFileSize(%d) = %v", size, err)
		}
	}
	err := checkFileSize(limit + 1)
	var mobiErr *Error
	if !errors.As(err, &mobiErr) || mobiErr.Code != ErrFileTooLarge || !strings.Contains(err.Error(), "512 MiB") {
		t.Fatalf("checkFileSize over the limit = %v", err)
	}
}
