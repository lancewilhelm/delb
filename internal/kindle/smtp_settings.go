package kindle

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/secretbox"
)

const smtpSettingsID = "kindleSMTP"

var ErrSMTPUnavailable = errors.New("This Delb server needs a BETTER_AUTH_SECRET of at least 32 characters to save SMTP settings")

// SMTPSettings holds the server's saved relay and its delivery preference.
// The throttle is shared across settings changes and requests.
type SMTPSettings struct {
	db       *sql.DB
	box      *secretbox.Box
	throttle throttle
}

type smtpRecord struct {
	Config         *SMTPConfig `json:"config,omitempty"`
	SealedPassword string      `json:"sealedPassword,omitempty"`
	PreferSMTP     bool        `json:"preferSMTP"`
}

type SMTPDetails struct {
	SMTPConfig
	PasswordSaved bool `json:"passwordSaved"`
	NeedsPassword bool `json:"needsPassword"`
}

type SMTPSelection struct {
	Details    *SMTPDetails
	Sender     *SMTP
	PreferSMTP bool
}

func NewSMTPSettings(db *sql.DB, authSecret string) *SMTPSettings {
	box, _ := secretbox.New(authSecret, "delb-kindle-smtp-v1")
	return &SMTPSettings{db: db, box: box, throttle: newThrottle()}
}

func (s *SMTPSettings) Available() bool { return s.box != nil }

func (s *SMTPSettings) Read(ctx context.Context) (SMTPSelection, error) {
	record, err := readSMTPRecord(s.db.QueryRowContext(ctx, `SELECT value FROM global_secrets WHERE id = ?`, smtpSettingsID))
	if err != nil {
		return SMTPSelection{}, err
	}
	selection := SMTPSelection{PreferSMTP: record.PreferSMTP}
	if record.Config == nil {
		return selection, nil
	}
	selection.Details = &SMTPDetails{SMTPConfig: *record.Config, PasswordSaved: record.SealedPassword != ""}
	password, err := s.password(record.SealedPassword)
	if err != nil {
		selection.Details.NeedsPassword = true
		return selection, nil
	}
	selection.Sender = newSMTP(*record.Config, password, s.throttle)
	return selection, nil
}

// Save replaces the relay and selects SMTP in one transaction. An empty
// password refers to the stored one only for the same relay and login.
func (s *SMTPSettings) Save(ctx context.Context, form SMTPForm) error {
	if !s.Available() {
		return ErrSMTPUnavailable
	}
	form.Host = strings.ToLower(strings.TrimSpace(form.Host))
	form.From = strings.TrimSpace(form.From)
	form.Username = strings.TrimSpace(form.Username)
	if form.Host == "smtp.gmail.com" {
		form.Password = strings.ReplaceAll(strings.TrimSpace(form.Password), " ", "")
	}
	return s.update(ctx, func(record *smtpRecord) error {
		config := record.Config
		if form.Password == "" && form.Username != "" && config != nil &&
			config.Host == form.Host && config.Port == form.Port && config.Username == form.Username {
			password, err := s.password(record.SealedPassword)
			if err != nil {
				return SMTPInputError("Enter the SMTP password again")
			}
			form.Password = password
		}
		if err := validateSMTP(form); err != nil {
			return err
		}
		var sealed string
		if form.Password != "" {
			var err error
			sealed, err = s.box.Seal([]byte(form.Password), smtpSettingsID)
			if err != nil {
				return err
			}
		}
		*record = smtpRecord{Config: &form.SMTPConfig, SealedPassword: sealed, PreferSMTP: true}
		return nil
	})
}

func (s *SMTPSettings) PreferSMTP(ctx context.Context, prefer bool) error {
	return s.update(ctx, func(record *smtpRecord) error {
		record.PreferSMTP = prefer
		return nil
	})
}

func (s *SMTPSettings) Remove(ctx context.Context) error {
	return s.update(ctx, func(record *smtpRecord) error {
		record.Config = nil
		record.SealedPassword = ""
		return nil
	})
}

func (s *SMTPSettings) password(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	if !s.Available() {
		return "", ErrSMTPUnavailable
	}
	plain, err := s.box.Open(sealed, smtpSettingsID)
	return string(plain), err
}

func readSMTPRecord(row *sql.Row) (smtpRecord, error) {
	var raw string
	var record smtpRecord
	err := row.Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return record, nil
	}
	if err != nil {
		return record, err
	}
	err = json.Unmarshal([]byte(raw), &record)
	return record, err
}

func (s *SMTPSettings) update(ctx context.Context, apply func(*smtpRecord) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	record, err := readSMTPRecord(tx.QueryRowContext(ctx, `SELECT value FROM global_secrets WHERE id = ?`, smtpSettingsID))
	if err != nil {
		return err
	}
	if err := apply(&record); err != nil {
		return err
	}
	if record.Config == nil && !record.PreferSMTP {
		_, err = tx.ExecContext(ctx, `DELETE FROM global_secrets WHERE id = ?`, smtpSettingsID)
	} else {
		raw, marshalErr := json.Marshal(record)
		if marshalErr != nil {
			return marshalErr
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO global_secrets (id, value, updated_at) VALUES (?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at
		`, smtpSettingsID, string(raw), time.Now().UnixMilli())
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
