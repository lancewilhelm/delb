package dropbox

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/db"
)

func TestClaimAttemptsStopAfterRepeatedCrashes(t *testing.T) {
	ctx := context.Background()
	opened, err := db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.DB.Close() })
	if _, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}

	// An attempt that ends, whatever its result, does not count.
	for range maxInterruptedAttempts + 2 {
		if err := beginClaimAttempt(ctx, opened.DB, "finished"); err != nil {
			t.Fatal(err)
		}
		endClaimAttempt(ctx, opened.DB, "finished")
	}

	for i := range maxInterruptedAttempts {
		if err := beginClaimAttempt(ctx, opened.DB, "crashing"); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if err := beginClaimAttempt(ctx, opened.DB, "crashing"); err == nil {
		t.Fatal("a file that keeps stopping the server must be refused")
	}
}
