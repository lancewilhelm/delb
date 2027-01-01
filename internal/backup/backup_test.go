package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/testfixture"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func mustLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestNextRun(t *testing.T) {
	ny := mustLocation(t, "America/New_York")
	daily := Settings{Frequency: FrequencyDaily, TimeOfDay: "03:30", TimeZone: "America/New_York"}
	weekly := Settings{Frequency: FrequencyWeekly, TimeOfDay: "22:00", Weekday: int(time.Sunday), TimeZone: "America/New_York"}
	interval := Settings{Frequency: FrequencyInterval, IntervalHours: 6}

	cases := []struct {
		name     string
		settings Settings
		anchor   time.Time
		want     time.Time
	}{
		{"daily later today", daily, time.Date(2026, 12, 5, 1, 0, 0, 0, ny), time.Date(2026, 12, 5, 3, 30, 0, 0, ny)},
		{"daily at the scheduled time moves to tomorrow", daily, time.Date(2026, 12, 5, 3, 30, 0, 0, ny), time.Date(2026, 12, 6, 3, 30, 0, 0, ny)},
		{"daily uses the saved time zone", daily, time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 6, 3, 30, 0, 0, ny)},
		{"daily across the spring daylight saving change", Settings{Frequency: FrequencyDaily, TimeOfDay: "02:30", TimeZone: "America/New_York"},
			time.Date(2026, 3, 7, 12, 0, 0, 0, ny), time.Date(2026, 3, 8, 3, 30, 0, 0, ny)},
		{"weekly later this week", weekly, time.Date(2026, 12, 2, 12, 0, 0, 0, ny), time.Date(2026, 12, 6, 22, 0, 0, 0, ny)},
		{"weekly after this week's time", weekly, time.Date(2026, 12, 6, 23, 0, 0, 0, ny), time.Date(2026, 12, 13, 22, 0, 0, 0, ny)},
		{"interval", interval, time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC), time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.settings.NextRun(tc.anchor); !got.Equal(tc.want) {
				t.Fatalf("NextRun(%s) = %s, want %s", tc.anchor, got, tc.want)
			}
		})
	}
}

func TestNormalizeRejectsInvalidSettings(t *testing.T) {
	valid := DefaultSettings()
	if _, err := valid.normalize(); err != nil {
		t.Fatalf("default settings: %v", err)
	}
	for name, change := range map[string]func(*Settings){
		"frequency":     func(s *Settings) { s.Frequency = "hourly" },
		"time":          func(s *Settings) { s.TimeOfDay = "24:00" },
		"weekday":       func(s *Settings) { s.Weekday = 7 },
		"interval":      func(s *Settings) { s.IntervalHours = 0 },
		"long interval": func(s *Settings) { s.IntervalHours = MaxIntervalHours + 1 },
		"time zone":     func(s *Settings) { s.TimeZone = "Mars/Olympus" },
		"local zone":    func(s *Settings) { s.TimeZone = "Local" },
		"keep":          func(s *Settings) { s.Keep = 0 },
		"large keep":    func(s *Settings) { s.Keep = MaxKeep + 1 },
		"relative dir":  func(s *Settings) { s.Directory = "backups" },
	} {
		t.Run(name, func(t *testing.T) {
			s := DefaultSettings()
			change(&s)
			var bad InputError
			if _, err := s.normalize(); !errors.As(err, &bad) {
				t.Fatalf("normalize error = %v, want InputError", err)
			}
		})
	}
}

func TestNormalizeAcceptsLongIntervalsAndRetention(t *testing.T) {
	s := DefaultSettings()
	s.Frequency, s.IntervalHours, s.Keep = FrequencyInterval, 8760, 10000
	if _, err := s.normalize(); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got, want := s.NextRun(start), start.AddDate(1, 0, 0); !got.Equal(want) {
		t.Fatalf("NextRun = %s, want %s", got, want)
	}
}

func TestRunHistoryFollowsRetention(t *testing.T) {
	for keep, want := range map[int]int{1: 100, 50: 100, 51: 102, 365: 730, 5000: 10000, MaxKeep: 10000} {
		if got := keptRuns(keep); got != want {
			t.Errorf("keptRuns(%d) = %d, want %d", keep, got, want)
		}
	}

	f := newFixture(t)
	s := DefaultSettings()
	s.Keep = 75
	f.save(s)
	if _, err := f.db.Exec(`
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 200)
		INSERT INTO backup_runs (id, trigger, status, started_at, finished_at)
		SELECT i, iif(i <= 3, 'scheduled', 'manual'), 'succeeded', i, i FROM n
	`); err != nil {
		t.Fatal(err)
	}
	count := func() (runs, oldest int) {
		t.Helper()
		if err := f.db.QueryRow(`SELECT count(*), min(id) FROM backup_runs`).Scan(&runs, &oldest); err != nil {
			t.Fatal(err)
		}
		return runs, oldest
	}
	// The newest 150 stay, and so does the last scheduled run.
	f.svc.pruneRuns(context.Background())
	if runs, oldest := count(); runs != 151 || oldest != 3 {
		t.Fatalf("%d runs from %d, want 151 from 3", runs, oldest)
	}
	// Without a scheduled run, only the limit counts.
	if _, err := f.db.Exec(`DELETE FROM backup_runs WHERE trigger = 'scheduled'`); err != nil {
		t.Fatal(err)
	}
	s.Keep = 1
	f.save(s)
	f.svc.pruneRuns(context.Background())
	if runs, oldest := count(); runs != 100 || oldest != 101 {
		t.Fatalf("%d runs from %d, want 100 from 101", runs, oldest)
	}
}

type fixture struct {
	t       *testing.T
	db      *sql.DB
	svc     *Service
	library string
	dropbox string
	dataDir string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dataDir := t.TempDir()
	opened := testfixture.OpenMigratedDB(t, dataDir)
	f := &fixture{t: t, db: opened.DB, library: t.TempDir(), dropbox: t.TempDir(), dataDir: dataDir}
	f.svc = NewService(Options{
		DB:         opened.DB,
		DBPath:     opened.FilePath,
		LibraryDir: f.library,
		DropboxDir: func(context.Context) string { return f.dropbox },
		Logger:     quietLogger(),
	})
	return f
}

func (f *fixture) save(s Settings) {
	f.t.Helper()
	if err := f.svc.Save(context.Background(), s, ""); err != nil {
		f.t.Fatalf("Save: %v", err)
	}
}

func (f *fixture) run() (File, error) {
	f.t.Helper()
	f.svc.runMu.Lock()
	defer f.svc.runMu.Unlock()
	return f.svc.run(context.Background(), TriggerManual, "")
}

func TestBackupDuringWritesIsAStandaloneVerifiedDatabase(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(t.TempDir(), "backups")
	s := DefaultSettings()
	s.Directory = dir
	f.save(s)
	if _, err := f.db.Exec(`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('before', 'Before', 0, 0)`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ctx.Err() == nil; i++ {
			_, _ = f.db.Exec(`INSERT INTO tags (id, name, created_at, updated_at) VALUES (?, ?, 0, 0)`,
				fmt.Sprintf("tag-%d", i), fmt.Sprintf("Tag %d", i))
		}
	}()
	var files []File
	for range 3 {
		file, err := f.run()
		if err != nil {
			cancel()
			wg.Wait()
			t.Fatalf("run: %v", err)
		}
		files = append(files, file)
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	wg.Wait()

	for _, file := range files {
		path := filepath.Join(dir, file.Name)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %v, want 0600", file.Name, info.Mode().Perm())
		}
		copyDB, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			t.Fatal(err)
		}
		var check, name string
		if err := copyDB.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
			t.Fatalf("integrity_check = %q, %v", check, err)
		}
		if err := copyDB.QueryRow(`SELECT name FROM tags WHERE id = 'before'`).Scan(&name); err != nil || name != "Before" {
			t.Fatalf("committed row = %q, %v", name, err)
		}
		_ = copyDB.Close()
	}
	for _, name := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(filepath.Join(dir, files[0].Name+name)); !os.IsNotExist(err) {
			t.Fatalf("backup has a %s side file", name)
		}
	}
}

func TestRetentionKeepsTheNewestBackupsAndOtherFiles(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	s := DefaultSettings()
	s.Directory = dir
	s.Keep = 2
	f.save(s)
	old := []string{
		backupFileName(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)),
		backupFileName(time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)),
	}
	others := []string{"delb.db.pre-migration-20200101T000000.000Z.bak", "notes.txt", "delb-backup-manual-copy.db"}
	for _, name := range append(slices.Clone(old), others...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	file, err := f.run()
	if err != nil {
		t.Fatal(err)
	}
	backups, err := listBackups(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range backups {
		names = append(names, b.Name)
	}
	if want := []string{file.Name, old[1]}; !slices.Equal(names, want) {
		t.Fatalf("backups = %v, want %v", names, want)
	}
	for _, name := range others {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("retention removed %s: %v", name, err)
		}
	}
}

func TestFailedRunKeepsExistingBackupsAndRecordsTheError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	f := newFixture(t)
	dir := t.TempDir()
	s := DefaultSettings()
	s.Directory = dir
	s.Keep = 1
	f.save(s)
	good, err := f.run()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if _, err := f.run(); err == nil {
		t.Fatal("run into a read-only folder succeeded")
	}
	if _, err := os.Stat(filepath.Join(dir, good.Name)); err != nil {
		t.Fatalf("earlier backup is gone: %v", err)
	}
	st, err := f.svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.LastRun == nil || st.LastRun.Status != StatusFailed || st.LastRun.Error == "" {
		t.Fatalf("last run = %+v, want a failure with an error", st.LastRun)
	}
	if st.LastSuccess == nil || st.LastSuccess.FileName != good.Name {
		t.Fatalf("last success = %+v, want %s", st.LastSuccess, good.Name)
	}
}

func TestSaveRejectsFoldersInsideTheLibraryOrDropbox(t *testing.T) {
	f := newFixture(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.library, link); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"library":         f.library,
		"library subdir":  filepath.Join(f.library, "backups"),
		"library symlink": filepath.Join(link, "backups"),
		"dropbox":         filepath.Join(f.dropbox, "backups"),
	} {
		t.Run(name, func(t *testing.T) {
			s := DefaultSettings()
			s.Directory = dir
			var bad InputError
			if err := f.svc.Save(context.Background(), s, ""); !errors.As(err, &bad) {
				t.Fatalf("Save error = %v, want InputError", err)
			}
		})
	}
}

func TestSaveChecksThatAnEnabledFolderIsWritable(t *testing.T) {
	f := newFixture(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := DefaultSettings()
	s.Enabled = true
	s.Directory = filepath.Join(blocker, "backups")
	var bad InputError
	if err := f.svc.Save(context.Background(), s, ""); !errors.As(err, &bad) {
		t.Fatalf("Save error = %v, want InputError", err)
	}
}

func TestStatusUsesTheDefaultFolderInsideTheDataFolder(t *testing.T) {
	f := newFixture(t)
	st, err := f.svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(realPath(f.dataDir), "backups"); realPath(st.Directory) != want {
		t.Fatalf("directory = %s, want %s", st.Directory, want)
	}
	if !st.InsideDataFolder || st.NextRunAt != nil || st.Settings.Enabled {
		t.Fatalf("status = %+v, want a disabled schedule inside the data folder", st)
	}

	s := DefaultSettings()
	s.Directory = t.TempDir()
	f.save(s)
	if st, err = f.svc.Status(context.Background()); err != nil || st.InsideDataFolder {
		t.Fatalf("status = %+v, %v; want a folder outside the data folder", st, err)
	}
}

func TestSchedulerRunsADueBackupThatDoesNotRecordItself(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	s := DefaultSettings()
	s.Enabled = true
	s.Frequency = FrequencyInterval
	s.IntervalHours = 1
	s.Directory = dir
	f.save(s)
	twoHoursAgo := time.Now().Add(-2 * time.Hour).Unix()
	if _, err := f.db.Exec(`UPDATE backup_settings SET updated_at = ?`, twoHoursAgo); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	f.svc.Start(ctx, nil)
	t.Cleanup(func() {
		cancel()
		f.svc.Wait()
	})

	deadline := time.Now().Add(10 * time.Second)
	for {
		var succeeded int
		_ = f.db.QueryRow(`SELECT count(*) FROM backup_runs WHERE trigger = 'scheduled' AND status = 'succeeded'`).Scan(&succeeded)
		if succeeded == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("succeeded = %d, want 1", succeeded)
		}
		time.Sleep(20 * time.Millisecond)
	}
	st, err := f.svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.NextRunAt == nil || time.Until(*st.NextRunAt) < 50*time.Minute {
		t.Fatalf("next run = %v, want about an hour from now", st.NextRunAt)
	}
	if len(st.Backups) != 1 {
		t.Fatalf("backups = %+v, want 1", st.Backups)
	}

	// A database restored from this backup must not show the backup itself
	// as unfinished, so the snapshot holds no record of its own run.
	copyDB, err := sql.Open("sqlite", "file:"+filepath.Join(dir, st.Backups[0].Name)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	var runs int
	if err := copyDB.QueryRow(`SELECT count(*) FROM backup_runs`).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("runs inside the backup = %d, %v; want 0", runs, err)
	}
}

func TestRunNowRejectsASecondRunAndInMemoryDatabases(t *testing.T) {
	f := newFixture(t)
	s := DefaultSettings()
	s.Directory = t.TempDir()
	f.save(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		cancel()
		f.svc.Wait()
	}()
	f.svc.Start(ctx, nil)

	f.svc.runMu.Lock()
	if err := f.svc.RunNow(""); !errors.Is(err, ErrBusy) {
		t.Fatalf("RunNow while running = %v, want ErrBusy", err)
	}
	f.svc.runMu.Unlock()

	memory := NewService(Options{DB: f.db, IsMemory: true, Logger: quietLogger()})
	memory.Start(ctx, nil)
	if err := memory.RunNow(""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("RunNow on memory = %v, want ErrUnavailable", err)
	}
}

func TestBackupWorksWithoutAMigrationsTable(t *testing.T) {
	// The synthetic demo creates its schema without __drizzle_migrations.
	f := newFixture(t)
	if _, err := f.db.Exec(`DROP TABLE __drizzle_migrations`); err != nil {
		t.Fatal(err)
	}
	s := DefaultSettings()
	s.Directory = t.TempDir()
	f.save(s)
	if _, err := f.run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}
