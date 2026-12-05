package backup

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	filePrefix     = "delb-backup-"
	fileSuffix     = ".db"
	tempPrefix     = ".delb-backup-"
	tempSuffix     = ".tmp"
	fileTimeLayout = "20060102T150405.000Z"
)

// backupNamePattern matches only the files that scheduled and on-demand
// backups create, so retention never removes anything else.
var backupNamePattern = regexp.MustCompile(`^delb-backup-\d{8}T\d{6}\.\d{3}Z\.db$`)

// File is one verified backup in the backup folder.
type File struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"sizeBytes"`
	CreatedAt time.Time `json:"createdAt"`
}

func backupFileName(at time.Time) string {
	return filePrefix + at.UTC().Format(fileTimeLayout) + fileSuffix
}

// snapshot writes a consistent copy of the database to dir, verifies it, and
// publishes it under its final name. It returns the published file.
func snapshot(ctx context.Context, db *sql.DB, dir string, at time.Time) (File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return File{}, fmt.Errorf("create backup folder: %w", err)
	}
	removeStaleTemps(dir)

	name := backupFileName(at)
	final := filepath.Join(dir, name)
	if _, err := os.Lstat(final); err == nil {
		return File{}, fmt.Errorf("a backup named %s already exists", name)
	}
	temp := filepath.Join(dir, tempPrefix+at.UTC().Format(fileTimeLayout)+tempSuffix)
	published := false
	defer func() {
		if !published {
			_ = os.Remove(temp)
		}
	}()

	// VACUUM INTO copies the database inside one read transaction, so the copy
	// includes every write that was committed before it started, even in WAL mode.
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, temp); err != nil {
		return File{}, fmt.Errorf("copy database: %w", err)
	}
	if err := os.Chmod(temp, 0o600); err != nil {
		return File{}, fmt.Errorf("restrict backup permissions: %w", err)
	}
	if err := verify(ctx, db, temp); err != nil {
		return File{}, err
	}
	if err := syncFile(temp); err != nil {
		return File{}, fmt.Errorf("flush backup: %w", err)
	}
	if err := os.Rename(temp, final); err != nil {
		return File{}, fmt.Errorf("publish backup: %w", err)
	}
	published = true
	_ = syncFile(dir)

	info, err := os.Stat(final)
	if err != nil {
		return File{}, fmt.Errorf("read published backup: %w", err)
	}
	return File{Name: name, SizeBytes: info.Size(), CreatedAt: at.UTC()}, nil
}

// verify opens the copy as a standalone database, runs an integrity check, and
// confirms that it has the same schema and applied migrations as the live
// database.
func verify(ctx context.Context, live *sql.DB, path string) error {
	copyDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return fmt.Errorf("open backup for verification: %w", err)
	}
	defer copyDB.Close()

	rows, err := copyDB.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return fmt.Errorf("check backup integrity: %w", err)
	}
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			rows.Close()
			return fmt.Errorf("check backup integrity: %w", err)
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("check backup integrity: %w", err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("backup failed its integrity check: %s", strings.Join(problems, "; "))
	}

	// The copy must have the same tables, indexes, views, and triggers as the
	// live database. Some databases, such as the synthetic demo, have no
	// __drizzle_migrations table, so compare migrations only when it exists.
	want, err := schemaObjects(ctx, live)
	if err != nil {
		return fmt.Errorf("list live schema: %w", err)
	}
	got, err := schemaObjects(ctx, copyDB)
	if err != nil {
		return fmt.Errorf("list backup schema: %w", err)
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("backup schema has %d objects, want %d", len(got), len(want))
	}
	if slices.Contains(want, "table:__drizzle_migrations") {
		var wantN, gotN int
		if err := live.QueryRowContext(ctx, `SELECT count(*) FROM __drizzle_migrations`).Scan(&wantN); err != nil {
			return fmt.Errorf("count live migrations: %w", err)
		}
		if err := copyDB.QueryRowContext(ctx, `SELECT count(*) FROM __drizzle_migrations`).Scan(&gotN); err != nil {
			return fmt.Errorf("count backup migrations: %w", err)
		}
		if gotN != wantN {
			return fmt.Errorf("backup has %d migrations, want %d", gotN, wantN)
		}
	}
	return nil
}

// schemaObjects lists the database's named schema objects as "type:name".
func schemaObjects(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT type || ':' || name FROM sqlite_master
		WHERE name NOT LIKE 'sqlite_%'
		ORDER BY type, name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func syncFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// removeStaleTemps deletes partial copies that an interrupted run left behind.
// The caller holds the run lock, so no other run is writing one.
func removeStaleTemps(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasPrefix(n, tempPrefix) && strings.HasSuffix(n, tempSuffix) {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
}

// listBackups returns the backups in dir, newest first.
func listBackups(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []File{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := []File{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !backupNamePattern.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(e.Name(), filePrefix), fileSuffix)
		created, err := time.Parse(fileTimeLayout, stamp)
		if err != nil {
			continue
		}
		files = append(files, File{Name: e.Name(), SizeBytes: info.Size(), CreatedAt: created})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name > files[j].Name })
	return files, nil
}

// applyRetention removes the oldest backups beyond keep and returns the names
// that it removed. It only considers files that match backupNamePattern.
func applyRetention(dir string, keep int) ([]string, error) {
	files, err := listBackups(dir)
	if err != nil {
		return nil, err
	}
	var removed []string
	var firstErr error
	for i := keep; i < len(files); i++ {
		if err := os.Remove(filepath.Join(dir, files[i].Name)); err != nil && !os.IsNotExist(err) {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		removed = append(removed, files[i].Name)
	}
	return removed, firstErr
}
