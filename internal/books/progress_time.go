package books

import (
	"database/sql/driver"
	"time"

	"modernc.org/sqlite"
)

// ManualProgressTime distinguishes a calendar date from an exact occurrence time.
type ManualProgressTime struct {
	UnixSeconds int64
	DateOnly    bool
}

func (when ManualProgressTime) atSaveTime(savedAt time.Time) int64 {
	occurred := time.Unix(when.UnixSeconds, 0).In(time.Local)
	if when.DateOnly && sameProgressDay(occurred, savedAt.In(time.Local)) {
		return savedAt.Unix()
	}
	return when.UnixSeconds
}

func sameProgressDay(a, b time.Time) bool {
	year, month, day := a.Date()
	otherYear, otherMonth, otherDay := b.Date()
	return year == otherYear && month == otherMonth && day == otherDay
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("delb_progress_event_time", 3, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		occurredSec, occurredOK := args[1].(int64)
		createdSec, createdOK := args[2].(int64)
		if args[0] == "manual" && occurredOK && createdOK {
			occurred := time.Unix(occurredSec, 0).In(time.Local)
			created := time.Unix(createdSec, 0).In(time.Local)
			hour, minute, second := occurred.Clock()
			// Older date-only entries for the day they were logged used local midnight.
			if hour == 0 && minute == 0 && second == 0 && sameProgressDay(occurred, created) {
				return createdSec, nil
			}
		}
		return args[1], nil
	})
}

const progressEventTimeSQL = `delb_progress_event_time(source, occurred_at, created_at)`

const progressHistoryOrderSQL = progressEventTimeSQL + ` DESC, (source IN ('manual', 'kosync')) DESC, occurred_at DESC, created_at DESC, rowid DESC`
