package backup

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lancewilhelm/delb/internal/storage"
)

// Run triggers.
const (
	TriggerScheduled = "scheduled"
	TriggerManual    = "manual"
)

// Run results.
const (
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
)

// Delb keeps at least minKeptRuns and at most maxKeptRuns run records.
const (
	minKeptRuns = 100
	maxKeptRuns = 10_000
)

// maxTimerWait bounds how long the scheduler sleeps before it recomputes the
// next run, so a clock change cannot delay a backup for long.
const maxTimerWait = time.Hour

var (
	// ErrUnavailable means that the database cannot be backed up, for example
	// because it is in memory.
	ErrUnavailable = errors.New("backups are not available for this database")
	// ErrBusy means that a backup is already running.
	ErrBusy = errors.New("a backup is already running")
)

// Options configures a Service.
type Options struct {
	DB         *sql.DB
	DBPath     string
	IsMemory   bool
	LibraryDir string
	// DropboxDir returns the configured Dropbox folder. Backups may not be
	// written inside it.
	DropboxDir func(context.Context) string
	Logger     *slog.Logger
	// Now replaces time.Now in tests.
	Now func() time.Time
}

// Service runs scheduled and on-demand backups.
type Service struct {
	db         *sql.DB
	dbDir      string
	available  bool
	libraryDir string
	dropboxDir func(context.Context) string
	logger     *slog.Logger
	now        func() time.Time

	runMu   sync.Mutex
	running atomic.Bool
	wake    chan struct{}

	mu          sync.Mutex
	ctx         context.Context
	lastAttempt time.Time
	wg          sync.WaitGroup
}

// NewService constructs a Service. Call Start to begin scheduling.
func NewService(opts Options) *Service {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	dbDir := ""
	if opts.DBPath != "" {
		if abs, err := filepath.Abs(opts.DBPath); err == nil {
			dbDir = filepath.Dir(abs)
		}
	}
	libraryDir := opts.LibraryDir
	if abs, err := filepath.Abs(libraryDir); err == nil && libraryDir != "" {
		libraryDir = abs
	}
	return &Service{
		db:         opts.DB,
		dbDir:      dbDir,
		available:  !opts.IsMemory && dbDir != "",
		libraryDir: libraryDir,
		dropboxDir: opts.DropboxDir,
		logger:     logger,
		now:        now,
		wake:       make(chan struct{}, 1),
	}
}

// DefaultDirectory is the backup folder that Delb uses when none is saved.
func (s *Service) DefaultDirectory() string {
	if s.dbDir == "" {
		return ""
	}
	return filepath.Join(s.dbDir, "backups")
}

func (s *Service) directory(settings Settings) string {
	if settings.Directory != "" {
		return settings.Directory
	}
	return s.DefaultDirectory()
}

// Start schedules backups until ctx is cancelled. It waits for storage
// recovery first.
func (s *Service) Start(ctx context.Context, gate *storage.RecoveryGate) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	if !s.available {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if gate != nil {
			if err := gate.Wait(ctx); err != nil {
				if ctx.Err() == nil {
					s.logger.Error("Storage recovery failed; scheduled backups did not start", "error", err)
				}
				return
			}
		}
		s.loop(ctx)
	}()
}

// Wait blocks until the scheduler and any running backup have stopped.
func (s *Service) Wait() {
	s.wg.Wait()
}

func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) loop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		next, enabled, err := s.nextRun(ctx)
		if err != nil {
			s.logger.Error("Could not read the backup schedule", "error", err)
			next, enabled = s.now().Add(time.Minute), true
		}
		var timer *time.Timer
		var fire <-chan time.Time
		if enabled {
			wait := next.Sub(s.now())
			if wait <= 0 && err == nil {
				s.runScheduled(ctx)
				continue
			}
			timer = time.NewTimer(min(max(wait, time.Second), maxTimerWait))
			fire = timer.C
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-fire:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

func (s *Service) runScheduled(ctx context.Context) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	s.mu.Lock()
	s.lastAttempt = s.now()
	s.mu.Unlock()
	if _, err := s.run(ctx, TriggerScheduled, ""); err != nil && ctx.Err() == nil {
		s.logger.Error("Scheduled backup failed", "error", err)
	}
}

// nextRun returns when the next scheduled backup is due and whether the
// schedule is enabled. A time in the past means that a run is due now, which
// also happens once after Delb restarts having missed a scheduled time.
func (s *Service) nextRun(ctx context.Context) (time.Time, bool, error) {
	st, err := loadSettings(ctx, s.db)
	if err != nil || !st.Enabled {
		return time.Time{}, false, err
	}
	anchor := st.UpdatedAt
	var lastStart sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `
		SELECT max(started_at) FROM backup_runs WHERE trigger = ?
	`, TriggerScheduled).Scan(&lastStart); err != nil {
		return time.Time{}, true, err
	}
	if lastStart.Valid {
		if t := time.Unix(lastStart.Int64, 0); t.After(anchor) {
			anchor = t
		}
	}
	s.mu.Lock()
	if s.lastAttempt.After(anchor) {
		anchor = s.lastAttempt
	}
	s.mu.Unlock()
	return st.NextRun(anchor), true, nil
}

// RunNow starts an on-demand backup in the background.
func (s *Service) RunNow(userID string) error {
	if !s.available {
		return ErrUnavailable
	}
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()
	if ctx == nil {
		return ErrUnavailable
	}
	if !s.runMu.TryLock() {
		return ErrBusy
	}
	// Mark the run as started before returning, so a status request that
	// follows immediately reports it.
	s.running.Store(true)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.runMu.Unlock()
		if _, err := s.run(ctx, TriggerManual, userID); err != nil && ctx.Err() == nil {
			s.logger.Error("On-demand backup failed", "error", err)
		}
	}()
	return nil
}

// run takes one backup. The caller holds runMu.
//
// Delb records the run only after it finishes. A record written earlier would
// be inside the snapshot, and a database restored from that snapshot would
// show its own backup as still running.
func (s *Service) run(ctx context.Context, trigger, userID string) (File, error) {
	s.running.Store(true)
	defer s.running.Store(false)

	started := s.now()
	file, dir, keep, runErr := s.takeSnapshot(ctx, started)
	finished := s.now()
	status, errText := StatusSucceeded, ""
	if runErr != nil {
		status, errText = StatusFailed, runErr.Error()
	}
	// Record the result even when ctx was cancelled during shutdown.
	_, err := s.db.ExecContext(context.WithoutCancel(ctx), `
		INSERT INTO backup_runs (trigger, status, started_at, finished_at, file_name, size_bytes, error, requested_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, trigger, status, started.Unix(), finished.Unix(), nullable(file.Name), nullableSize(file), nullable(errText), nullable(userID))
	if err != nil {
		s.logger.Error("Could not record the backup result", "status", status, "error", err)
	}
	s.pruneRuns(ctx)
	if runErr != nil {
		return File{}, runErr
	}
	s.logger.Info("Database backup finished",
		"trigger", trigger,
		"file", file.Name,
		"sizeBytes", file.SizeBytes,
		"durationMs", finished.Sub(started).Milliseconds(),
	)

	// Retention runs only after a verified backup, so a failed run never
	// removes an older good backup.
	removed, err := applyRetention(dir, keep)
	if err != nil {
		s.logger.Warn("Could not remove old backups", "error", err)
	}
	if len(removed) > 0 {
		s.logger.Info("Removed old backups", "files", removed)
	}
	return file, nil
}

func nullableSize(f File) any {
	if f.Name == "" {
		return nil
	}
	return f.SizeBytes
}

// takeSnapshot writes one backup with the saved settings. It returns the
// backup, its folder, and how many backups to keep there.
func (s *Service) takeSnapshot(ctx context.Context, at time.Time) (File, string, int, error) {
	st, err := loadSettings(ctx, s.db)
	if err != nil {
		return File{}, "", 0, err
	}
	dir := s.directory(st.Settings)
	if err := s.checkDirectory(ctx, dir); err != nil {
		return File{}, "", 0, err
	}
	file, err := snapshot(ctx, s.db, dir, at)
	return file, dir, st.Keep, err
}

// checkDirectory rejects folders inside the managed library or the Dropbox
// folder, where Delb would treat backups as library content.
func (s *Service) checkDirectory(ctx context.Context, dir string) error {
	real := realPath(dir)
	if s.libraryDir != "" && within(real, realPath(s.libraryDir)) {
		return invalid("Choose a backup folder outside the library folder")
	}
	if s.dropboxDir != nil {
		if dropbox := s.dropboxDir(ctx); dropbox != "" && within(real, realPath(dropbox)) {
			return invalid("Choose a backup folder outside the Dropbox folder")
		}
	}
	return nil
}

// keptRuns is how many run records to keep along with keep backups. The double
// leaves room for failed runs, so a record outlives its backup.
func keptRuns(keep int) int {
	return max(minKeptRuns, min(keep*2, maxKeptRuns))
}

// pruneRuns removes old run records. The last scheduled run always stays,
// because nextRun counts from it.
func (s *Service) pruneRuns(ctx context.Context) {
	ctx = context.WithoutCancel(ctx)
	st, err := loadSettings(ctx, s.db)
	if err == nil {
		_, err = s.db.ExecContext(ctx, `
			DELETE FROM backup_runs
			WHERE id NOT IN (SELECT id FROM backup_runs ORDER BY id DESC LIMIT ?)
			  AND id IS NOT (SELECT max(id) FROM backup_runs WHERE trigger = ?)
		`, keptRuns(st.Keep), TriggerScheduled)
	}
	if err != nil {
		s.logger.Warn("Could not prune backup history", "error", err)
	}
}

// Save validates and stores new settings, then reschedules.
func (s *Service) Save(ctx context.Context, next Settings, userID string) error {
	if !s.available {
		return ErrUnavailable
	}
	next, err := next.normalize()
	if err != nil {
		return err
	}
	dir := s.directory(next)
	if err := s.checkDirectory(ctx, dir); err != nil {
		return err
	}
	if next.Enabled {
		if err := checkWritable(dir); err != nil {
			return err
		}
	}
	if err := saveSettings(ctx, s.db, next, userID, s.now()); err != nil {
		return err
	}
	s.notify()
	return nil
}
