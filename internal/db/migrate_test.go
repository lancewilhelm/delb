package db_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/db"
)

func TestParseDatabaseURL(t *testing.T) {
	cases := []struct {
		raw      string
		wantPath string
		wantMem  bool
		wantErr  bool
	}{
		{"", "data/delb.db", false, false},
		{"file:./data/delb.db", "data/delb.db", false, false},
		{"file:/tmp/delb.db", "/tmp/delb.db", false, false},
		{"file:///tmp/delb.db", "/tmp/delb.db", false, false},
		{"file:./data/delb.db?mode=rwc", "data/delb.db", false, false},
		{":memory:", ":memory:", true, false},
		{"file::memory:", ":memory:", true, false},
		{"./local.db", "local.db", false, false},
		{"libsql://remote.turso.io", "", false, true},
	}
	for _, tc := range cases {
		gotPath, gotMem, err := db.ParseDatabaseURL(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseDatabaseURL(%q): expected error, got nil", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseDatabaseURL(%q): unexpected error: %v", tc.raw, err)
			continue
		}
		if gotMem != tc.wantMem || gotPath != tc.wantPath {
			t.Errorf("ParseDatabaseURL(%q) = (%q, %v), want (%q, %v)", tc.raw, gotPath, gotMem, tc.wantPath, tc.wantMem)
		}
	}
}

func TestMigrateFreshAndIdempotent(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "delb.db")

	opened, err := db.Open(ctx, "file:"+dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.DB.Close()

	// Verify WAL mode and foreign_keys pragma.
	var journalMode string
	if err := opened.DB.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}
	var fk int
	if err := opened.DB.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}

	res, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS)
	if err != nil {
		t.Fatalf("Migrate fresh: %v", err)
	}
	if res.Applied != 13 {
		t.Fatalf("Applied = %d, want 13", res.Applied)
	}
	if res.BackupPath != "" {
		t.Fatalf("expected no backup on fresh DB, got %q", res.BackupPath)
	}

	var count int
	if err := opened.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM "__drizzle_migrations"`).Scan(&count); err != nil {
		t.Fatalf("count __drizzle_migrations: %v", err)
	}
	if count != 13 {
		t.Fatalf("__drizzle_migrations count = %d, want 13", count)
	}

	// Verify hash of the baseline matches sha256(0000_initial.sql).
	raw0, err := delb.MigrationsFS.ReadFile(".drizzle/migrations/0000_initial.sql")
	if err != nil {
		t.Fatalf("read 0000 sql: %v", err)
	}
	sum0 := sha256.Sum256(raw0)
	wantHash0 := hex.EncodeToString(sum0[:])
	var gotHash0 string
	var gotWhen0 int64
	if err := opened.DB.QueryRowContext(ctx, `SELECT hash, created_at FROM "__drizzle_migrations" ORDER BY created_at ASC LIMIT 1`).Scan(&gotHash0, &gotWhen0); err != nil {
		t.Fatalf("select first migration row: %v", err)
	}
	if gotHash0 != wantHash0 || gotWhen0 != 1795300000000 {
		t.Fatalf("first migration = (%q, %d), want (%q, 1795300000000)", gotHash0, gotWhen0, wantHash0)
	}

	// Verify the baseline has no collection model and has the visibility view.
	var leftover int
	if err := opened.DB.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE name IN ('collections', 'collection_members', 'collection_books', 'legacy_collection_books')`).Scan(&leftover); err != nil {
		t.Fatalf("check collection tables: %v", err)
	}
	if leftover != 0 {
		t.Fatalf("collection objects remaining = %d, want 0", leftover)
	}
	var viewCount int
	if err := opened.DB.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'view' AND name = 'visible_books'`).Scan(&viewCount); err != nil || viewCount != 1 {
		t.Fatalf("visible_books view = (%d, %v), want 1", viewCount, err)
	}

	// Second run must be a complete no-op with no backup created.
	res2, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS)
	if err != nil {
		t.Fatalf("Migrate idempotent: %v", err)
	}
	if res2.Applied != 0 || res2.BackupPath != "" {
		t.Fatalf("second Migrate = %+v, want zero applied and no backup", res2)
	}
}

func TestMigrateExistingDrizzleDBCreatesPreMigrationBackup(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "existing.db")

	opened, err := db.Open(ctx, "file:"+dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.DB.Close()

	// Step 1: Apply initial migration.
	fs1 := fstest.MapFS{
		"meta/_journal.json": &fstest.MapFile{Data: []byte(`{
			"version": "7",
			"dialect": "sqlite",
			"entries": [
				{"idx": 0, "version": "6", "when": 1000, "tag": "0000_init", "breakpoints": true}
			]
		}`)},
		"0000_init.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE items (id text PRIMARY KEY, name text NOT NULL);`)},
	}
	res1, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, fs1)
	if err != nil {
		t.Fatalf("Migrate v1: %v", err)
	}
	if res1.Applied != 1 {
		t.Fatalf("v1 applied = %d, want 1", res1.Applied)
	}
	if _, err := opened.DB.ExecContext(ctx, `INSERT INTO items (id, name) VALUES ('1', 'before')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}

	// Step 2: Add a second pending migration and re-run.
	fs2 := fstest.MapFS{
		"meta/_journal.json": &fstest.MapFile{Data: []byte(`{
			"version": "7",
			"dialect": "sqlite",
			"entries": [
				{"idx": 0, "version": "6", "when": 1000, "tag": "0000_init", "breakpoints": true},
				{"idx": 1, "version": "6", "when": 2000, "tag": "0001_add_col", "breakpoints": true}
			]
		}`)},
		"0000_init.sql":    fs1["0000_init.sql"],
		"0001_add_col.sql": &fstest.MapFile{Data: []byte(`ALTER TABLE items ADD COLUMN note text DEFAULT '';`)},
	}
	res2, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, fs2)
	if err != nil {
		t.Fatalf("Migrate v2: %v", err)
	}
	if res2.Applied != 1 {
		t.Fatalf("v2 applied = %d, want 1", res2.Applied)
	}
	if res2.BackupPath == "" {
		t.Fatalf("expected pre-migration backup path, got empty")
	}
	info, err := os.Stat(res2.BackupPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("backup file missing or empty: err=%v", err)
	}

	// Verify backup database contains the pre-migration row and does NOT have the new column.
	bakOpened, err := db.Open(ctx, "file:"+res2.BackupPath)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer bakOpened.DB.Close()
	var name string
	if err := bakOpened.DB.QueryRowContext(ctx, `SELECT name FROM items WHERE id = '1'`).Scan(&name); err != nil || name != "before" {
		t.Fatalf("backup row = (%q, %v), want ('before', nil)", name, err)
	}
	var migCount int
	if err := bakOpened.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM "__drizzle_migrations"`).Scan(&migCount); err != nil || migCount != 1 {
		t.Fatalf("backup migration count = (%d, %v), want 1", migCount, err)
	}
}

func TestMigrateSkipsExternalSchemaWithoutDrizzleTable(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "synthetic.db")

	opened, err := db.Open(ctx, "file:"+dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.DB.Close()

	// Simulate review/setup-demo.mjs creating tables directly without __drizzle_migrations.
	if _, err := opened.DB.ExecContext(ctx, `CREATE TABLE users (id text PRIMARY KEY)`); err != nil {
		t.Fatalf("create users: %v", err)
	}

	res, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS)
	if err != nil {
		t.Fatalf("Migrate external schema: %v", err)
	}
	if !res.SkippedExternalSchema || res.Applied != 0 {
		t.Fatalf("got %+v, want SkippedExternalSchema=true, Applied=0", res)
	}
}

// seedHistory creates a database that looks like it was migrated by an older
// release: a users table and one __drizzle_migrations row at lastCreatedAt.
func seedHistory(t *testing.T, lastCreatedAt int64) (*db.OpenResult, func()) {
	t.Helper()
	ctx := context.Background()
	opened, err := db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE users (id text PRIMARY KEY)`,
		`CREATE TABLE "__drizzle_migrations" (id SERIAL PRIMARY KEY, hash text NOT NULL, created_at numeric)`,
	} {
		if _, err := opened.DB.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if _, err := opened.DB.ExecContext(ctx, `INSERT INTO "__drizzle_migrations" (hash, created_at) VALUES ('old', ?)`, lastCreatedAt); err != nil {
		t.Fatalf("seed history: %v", err)
	}
	return opened, func() { _ = opened.DB.Close() }
}

func TestMigrateSkipsBaselineForDatabasesAtFinalPreBaselineMigration(t *testing.T) {
	// 1795300000000 is when 0022_single_library ran; such a database already
	// has the baseline schema, so only post-baseline migrations should apply.
	opened, done := seedHistory(t, 1795300000000)
	defer done()
	// Seed the baseline tables that later migrations alter, reference, or index.
	for _, stmt := range []string{
		`CREATE TABLE books (id text PRIMARY KEY NOT NULL, publisher_id text, series_id text, created_at integer NOT NULL)`,
		`CREATE TABLE book_authors (book_id text NOT NULL, author_id text NOT NULL)`,
		`CREATE TABLE book_spines (book_id text PRIMARY KEY NOT NULL, original_base64 text NOT NULL, original_type text NOT NULL, image_base64 text NOT NULL, edits text NOT NULL, revision text NOT NULL)`,
		`CREATE TABLE mcp_connections (id text PRIMARY KEY NOT NULL)`,
	} {
		if _, err := opened.DB.ExecContext(context.Background(), stmt); err != nil {
			t.Fatalf("seed baseline tables: %v", err)
		}
	}
	res, err := db.Migrate(context.Background(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if res.Applied != 12 || res.BackupPath == "" {
		t.Fatalf("got %+v, want 12 post-baseline migrations applied with backup", res)
	}
}

func TestMigrateRejectsDatabasesThatPredateTheBaseline(t *testing.T) {
	// 1795200000000 is when 0021 ran, one migration short of the baseline.
	opened, done := seedHistory(t, 1795200000000)
	defer done()
	_, err := db.Migrate(context.Background(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS)
	if !errors.Is(err, db.ErrPredatesBaseline) {
		t.Fatalf("Migrate error = %v, want ErrPredatesBaseline", err)
	}
	var tables int
	if err := opened.DB.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'books'`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("books table after refused migration = (%d, %v), want 0", tables, err)
	}
}

// migrationsThrough returns the embedded migrations up to and including tag,
// as an older release would have shipped them.
func migrationsThrough(t *testing.T, tag string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	sqlFiles, err := fs.Glob(delb.MigrationsFS, ".drizzle/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range sqlFiles {
		data, err := fs.ReadFile(delb.MigrationsFS, name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	raw, err := fs.ReadFile(delb.MigrationsFS, ".drizzle/migrations/meta/_journal.json")
	if err != nil {
		t.Fatal(err)
	}
	var journal map[string]any
	if err := json.Unmarshal(raw, &journal); err != nil {
		t.Fatal(err)
	}
	entries := journal["entries"].([]any)
	for i, entry := range entries {
		if entry.(map[string]any)["tag"] == tag {
			journal["entries"] = entries[:i+1]
		}
	}
	if raw, err = json.Marshal(journal); err != nil {
		t.Fatal(err)
	}
	out[".drizzle/migrations/meta/_journal.json"] = &fstest.MapFile{Data: raw}
	return out
}

func TestMigrateReplacesPerReaderGmailWithOneServerSender(t *testing.T) {
	ctx := context.Background()
	opened, err := db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "gmail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer opened.DB.Close()
	if _, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, migrationsThrough(t, "0003_book_share_links")); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role)
		 VALUES ('reader-a', 'Reader A', 'a@example.invalid', 1, 0, 0, 'reader')`,
		`INSERT INTO kindle_gmail_connections
		 (user_id, sender_address, client_id, encrypted_client_secret, encrypted_refresh_token, granted_scope, created_at, updated_at)
		 VALUES ('reader-a', 'a@example.invalid', 'id.apps.googleusercontent.com', 'sealed', 'sealed', 'https://www.googleapis.com/auth/gmail.send', 0, 0)`,
	} {
		if _, err := opened.DB.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	res, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, migrationsThrough(t, "0004_kindle_gmail_sender"))
	if err != nil || res.Applied != 1 {
		t.Fatalf("Migrate = %+v, %v; want 0004 applied", res, err)
	}
	var old, sender int
	if err := opened.DB.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE name = 'kindle_gmail_connections'`).Scan(&old); err != nil || old != 0 {
		t.Fatalf("kindle_gmail_connections remains = (%d, %v)", old, err)
	}
	if err := opened.DB.QueryRowContext(ctx, `SELECT count(*) FROM kindle_gmail_sender`).Scan(&sender); err != nil || sender != 0 {
		t.Fatalf("kindle_gmail_sender rows = (%d, %v), want an empty table", sender, err)
	}
	insert := `INSERT INTO kindle_gmail_sender
		(id, sender_address, client_id, encrypted_client_secret, encrypted_refresh_token, granted_scope, connected_by, created_at, updated_at)
		VALUES (?, 'books@example.invalid', 'id.apps.googleusercontent.com', 'sealed', 'sealed', 'scope', 'reader-a', 0, 0)`
	if _, err := opened.DB.ExecContext(ctx, insert, 2); err == nil {
		t.Fatal("kindle_gmail_sender accepted a second row")
	}
	if _, err := opened.DB.ExecContext(ctx, insert, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := opened.DB.ExecContext(ctx, `DELETE FROM users WHERE id = 'reader-a'`); err != nil {
		t.Fatal(err)
	}
	var connectedBy *string
	if err := opened.DB.QueryRowContext(ctx, `SELECT connected_by FROM kindle_gmail_sender WHERE id = 1`).Scan(&connectedBy); err != nil || connectedBy != nil {
		t.Fatalf("connected_by after deleting the user = (%v, %v), want the row kept with NULL", connectedBy, err)
	}
}
