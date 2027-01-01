// Package backup takes scheduled and on-demand snapshots of the SQLite
// database, verifies them, and applies retention.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Frequencies that a schedule can use.
const (
	FrequencyDaily    = "daily"
	FrequencyWeekly   = "weekly"
	FrequencyInterval = "interval"
)

// Limits on the values that an administrator can save.
const (
	MaxIntervalHours = 365 * 24
	MaxKeep          = 10_000
)

var timeOfDayPattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Settings is the saved backup configuration.
type Settings struct {
	Enabled       bool   `json:"enabled"`
	Frequency     string `json:"frequency"`
	TimeOfDay     string `json:"timeOfDay"`
	Weekday       int    `json:"weekday"`
	IntervalHours int    `json:"intervalHours"`
	TimeZone      string `json:"timeZone"`
	Directory     string `json:"directory"`
	Keep          int    `json:"keep"`
}

// DefaultSettings is the configuration before an administrator saves one.
func DefaultSettings() Settings {
	return Settings{
		Frequency:     FrequencyDaily,
		TimeOfDay:     "03:00",
		IntervalHours: 24,
		TimeZone:      "UTC",
		Keep:          7,
	}
}

// InputError reports a setting that an administrator must correct.
type InputError struct{ Message string }

func (e InputError) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return InputError{Message: fmt.Sprintf(format, args...)}
}

// normalize trims the settings and checks every field except the folder.
func (s Settings) normalize() (Settings, error) {
	s.Frequency = strings.TrimSpace(s.Frequency)
	s.TimeOfDay = strings.TrimSpace(s.TimeOfDay)
	s.TimeZone = strings.TrimSpace(s.TimeZone)
	s.Directory = strings.TrimSpace(s.Directory)
	switch s.Frequency {
	case FrequencyDaily, FrequencyWeekly, FrequencyInterval:
	default:
		return s, invalid("Choose a daily, weekly, or interval schedule")
	}
	if !timeOfDayPattern.MatchString(s.TimeOfDay) {
		return s, invalid("Enter the backup time as HH:MM in 24-hour time")
	}
	if s.Weekday < 0 || s.Weekday > 6 {
		return s, invalid("Choose a day of the week")
	}
	if s.IntervalHours < 1 || s.IntervalHours > MaxIntervalHours {
		return s, invalid("Choose an interval from 1 to %d hours", MaxIntervalHours)
	}
	if s.TimeZone == "" {
		s.TimeZone = "UTC"
	}
	if _, err := time.LoadLocation(s.TimeZone); err != nil || s.TimeZone == "Local" {
		return s, invalid("Choose a time zone such as America/New_York or UTC")
	}
	if s.Keep < 1 || s.Keep > MaxKeep {
		return s, invalid("Keep from 1 to %d backups", MaxKeep)
	}
	if s.Directory != "" {
		if !filepath.IsAbs(s.Directory) {
			return s, invalid("Enter an absolute backup folder, such as /backups")
		}
		s.Directory = filepath.Clean(s.Directory)
	}
	return s, nil
}

func (s Settings) location() *time.Location {
	if loc, err := time.LoadLocation(s.TimeZone); err == nil {
		return loc
	}
	return time.UTC
}

// NextRun returns the first scheduled time after anchor. When a daylight
// saving change skips the scheduled time on a given day, the backup runs right
// after the skipped hour instead.
func (s Settings) NextRun(anchor time.Time) time.Time {
	if s.Frequency == FrequencyInterval {
		return anchor.Add(time.Duration(s.IntervalHours) * time.Hour)
	}
	loc := s.location()
	local := anchor.In(loc)
	var hour, minute int
	_, _ = fmt.Sscanf(s.TimeOfDay, "%d:%d", &hour, &minute)
	at := func(daysAhead int) time.Time {
		t := time.Date(local.Year(), local.Month(), local.Day()+daysAhead, hour, minute, 0, 0, loc)
		if t.Hour() != hour || t.Minute() != minute {
			// The time falls in a daylight saving gap. If time.Date moved it
			// before the gap, shift it forward by the size of the gap. If it
			// is already after the gap, the two offsets match.
			_, before := t.Zone()
			_, after := t.Add(3 * time.Hour).Zone()
			t = t.Add(time.Duration(after-before) * time.Second)
		}
		return t
	}
	if s.Frequency == FrequencyWeekly {
		days := (s.Weekday - int(local.Weekday()) + 7) % 7
		next := at(days)
		if !next.After(anchor) {
			next = at(days + 7)
		}
		return next
	}
	next := at(0)
	if !next.After(anchor) {
		next = at(1)
	}
	return next
}

type storedSettings struct {
	Settings
	UpdatedAt time.Time
}

func loadSettings(ctx context.Context, db *sql.DB) (storedSettings, error) {
	st := storedSettings{Settings: DefaultSettings()}
	var enabled int
	var updated int64
	err := db.QueryRowContext(ctx, `
		SELECT enabled, frequency, time_of_day, weekday, interval_hours, time_zone, directory, keep, updated_at
		FROM backup_settings WHERE id = 1
	`).Scan(&enabled, &st.Frequency, &st.TimeOfDay, &st.Weekday, &st.IntervalHours, &st.TimeZone, &st.Directory, &st.Keep, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Enabled = enabled != 0
	st.UpdatedAt = time.Unix(updated, 0)
	return st, nil
}

func saveSettings(ctx context.Context, db *sql.DB, s Settings, userID string, now time.Time) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO backup_settings
			(id, enabled, frequency, time_of_day, weekday, interval_hours, time_zone, directory, keep, updated_by, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			enabled = excluded.enabled,
			frequency = excluded.frequency,
			time_of_day = excluded.time_of_day,
			weekday = excluded.weekday,
			interval_hours = excluded.interval_hours,
			time_zone = excluded.time_zone,
			directory = excluded.directory,
			keep = excluded.keep,
			updated_by = excluded.updated_by,
			updated_at = excluded.updated_at
	`, s.Enabled, s.Frequency, s.TimeOfDay, s.Weekday, s.IntervalHours, s.TimeZone, s.Directory, s.Keep, nullable(userID), now.Unix())
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// within reports whether path is dir or is inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// realPath resolves symbolic links in the longest existing prefix of path, so
// that a link cannot hide that a folder is inside the library.
func realPath(path string) string {
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// checkWritable creates dir if needed and confirms that Delb can write to it.
func checkWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return invalid("Delb cannot create the backup folder %s. Mount a writable volume there", dir)
	}
	probe, err := os.CreateTemp(dir, ".delb-backup-check-*")
	if err != nil {
		return invalid("Delb cannot write to the backup folder %s. Check that the volume is writable by the Delb user", dir)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}
