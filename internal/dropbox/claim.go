package dropbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/storage"
)

const invalidClaimTargetMsg = "Dropbox claim has no valid retained importing user. Review the file and retry it explicitly."

func finishCommittedDropboxClaim(input, destination string, removeDecision func() error) error {
	same, err := storage.SameFileContents(input, destination)
	if err != nil || !same {
		return fmt.Errorf("Dropbox committed copy cannot be verified: %s", input)
	}
	if err := os.Remove(input); err != nil {
		return err
	}
	return removeDecision()
}

func retainDropboxClaimTarget(ctx context.Context, q library.Queryable, operationID string, target Target) (Target, error) {
	encoded, err := json.Marshal(target)
	if err != nil {
		return Target{}, err
	}
	if _, err := q.ExecContext(ctx, `
		INSERT INTO system_state (key, value)
		VALUES (?, ?)
		ON CONFLICT DO NOTHING
	`, "dropbox-claim:"+operationID, string(encoded)); err != nil {
		return Target{}, err
	}
	return readDropboxClaimTarget(ctx, q, operationID)
}

func readDropboxClaimTarget(ctx context.Context, q library.Queryable, operationID string) (Target, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT value FROM system_state WHERE key = ? LIMIT 1`, "dropbox-claim:"+operationID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Target{}, errors.New(invalidClaimTargetMsg)
	}
	if err != nil {
		return Target{}, err
	}
	var parsed struct {
		OwnerUserID *string `json:"ownerUserId"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return Target{}, errors.New(invalidClaimTargetMsg)
	}
	if parsed.OwnerUserID == nil || strings.TrimSpace(*parsed.OwnerUserID) == "" {
		return Target{}, errors.New(invalidClaimTargetMsg)
	}
	return Target{OwnerUserID: *parsed.OwnerUserID}, nil
}

func removeDropboxClaimTarget(ctx context.Context, q library.Queryable, operationID string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM system_state WHERE key IN (?, ?)`, "dropbox-claim:"+operationID, claimAttemptKey(operationID))
	return err
}

// maxInterruptedAttempts allows for a restart or power loss during an import.
const maxInterruptedAttempts = 2

func claimAttemptKey(operationID string) string {
	return "dropbox-claim-attempt:" + operationID
}

// beginClaimAttempt records that an import is starting. The record survives
// only when the process dies before endClaimAttempt, for example when a file
// exhausts memory. It returns an error once that has happened too often, so
// that one file cannot stop the server at every start.
func beginClaimAttempt(ctx context.Context, q library.Queryable, operationID string) error {
	var attempt int
	if err := q.QueryRowContext(ctx, `
		INSERT INTO system_state (key, value) VALUES (?, '1')
		ON CONFLICT(key) DO UPDATE SET value = CAST(CAST(value AS INTEGER) + 1 AS TEXT)
		RETURNING CAST(value AS INTEGER)
	`, claimAttemptKey(operationID)).Scan(&attempt); err != nil {
		return err
	}
	if attempt > maxInterruptedAttempts {
		return fmt.Errorf("Delb stopped %d times while it imported this file. Check the file before you try it again.", attempt-1)
	}
	return nil
}

func endClaimAttempt(ctx context.Context, q library.Queryable, operationID string) {
	_, _ = q.ExecContext(context.WithoutCancel(ctx), `DELETE FROM system_state WHERE key = ?`, claimAttemptKey(operationID))
}
