// Package ereader manages per-device credentials for e-reader protocols.
package ereader

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,64}$`)

const lastUsedInterval = 5 * time.Minute

type Store struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewStore(db *sql.DB, logger *slog.Logger) *Store {
	return &Store{db: db, logger: logger}
}

// Principal identifies the connection and the user whose access rules apply.
type Principal struct {
	UserID       string
	ConnectionID string
}

type Connection struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"createdAt"`
}

type listedConnection struct {
	Connection
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

type createdConnection struct {
	Connection
	Password string `json:"password"`
}

func (s *Store) list(ctx context.Context, userID string) ([]listedConnection, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, username, created_at, last_used_at
		FROM reader_connections WHERE user_id = ?
		ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	connections := []listedConnection{}
	for rows.Next() {
		var connection listedConnection
		var created int64
		var lastUsed sql.NullInt64
		if err := rows.Scan(&connection.ID, &connection.Name, &connection.Username, &created, &lastUsed); err != nil {
			return nil, err
		}
		connection.CreatedAt = time.UnixMilli(created).UTC()
		if lastUsed.Valid {
			value := time.UnixMilli(lastUsed.Int64).UTC()
			connection.LastUsedAt = &value
		}
		connections = append(connections, connection)
	}
	return connections, rows.Err()
}

func (s *Store) create(ctx context.Context, userID, name string, username *string) (createdConnection, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(utf16.Encode([]rune(name))) > 80 {
		return createdConnection{}, httpapi.NewError(http.StatusBadRequest, "Enter a connection name of up to 80 characters.")
	}
	if username != nil && !usernamePattern.MatchString(*username) {
		return createdConnection{}, httpapi.NewError(http.StatusBadRequest, "Use 3–64 lowercase letters, digits, periods, underscores, or hyphens for the username.")
	}

	var secret [24]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return createdConnection{}, err
	}
	password := base64.RawURLEncoding.EncodeToString(secret[:])
	basicDigest := sha256.Sum256([]byte(password))
	// KOReader sends the lowercase hex MD5 of the device password as x-auth-key.
	// Store a SHA-256 digest of that value so it cannot be replayed from the DB.
	md5Key := md5.Sum([]byte(password))
	kosyncDigest := sha256.Sum256([]byte(hex.EncodeToString(md5Key[:])))
	connection := createdConnection{
		Connection: Connection{ID: uuid.NewString(), Name: name, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)},
		Password:   password,
	}
	for range 4 {
		if username != nil {
			connection.Username = *username
		} else {
			var suffix [6]byte
			if _, err := rand.Read(suffix[:]); err != nil {
				return createdConnection{}, err
			}
			connection.Username = "reader-" + hex.EncodeToString(suffix[:])
		}
		result, err := s.db.ExecContext(ctx, `
			INSERT INTO reader_connections (id, user_id, name, username, secret_sha256, kosync_key_sha256, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(username) DO NOTHING`,
			connection.ID, userID, name, connection.Username, hex.EncodeToString(basicDigest[:]),
			hex.EncodeToString(kosyncDigest[:]), connection.CreatedAt.UnixMilli())
		if err != nil {
			return createdConnection{}, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return createdConnection{}, err
		}
		if count == 1 {
			return connection, nil
		}
		if username != nil {
			return createdConnection{}, httpapi.NewError(http.StatusConflict, "That e-reader username is already in use.")
		}
	}
	return createdConnection{}, errors.New("could not allocate an e-reader username")
}

func (s *Store) revoke(ctx context.Context, userID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM reader_connections WHERE id = ? AND user_id = ?`, id, userID)
	return err
}

func (s *Store) VerifyBasic(ctx context.Context, username, password string) (*Principal, error) {
	return s.verify(ctx, username, password, false)
}

// VerifyKOSync verifies the lowercase hex MD5 key sent by KOReader.
func (s *Store) VerifyKOSync(ctx context.Context, username, md5Key string) (*Principal, error) {
	return s.verify(ctx, username, md5Key, true)
}

func (s *Store) verify(ctx context.Context, username, secret string, kosync bool) (*Principal, error) {
	if !usernamePattern.MatchString(username) {
		return nil, nil
	}
	var principal Principal
	var basicDigest, kosyncDigest string
	var lastUsed, banned, banExpires sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT rc.id, rc.user_id, rc.secret_sha256, rc.kosync_key_sha256, rc.last_used_at, u.banned, u.ban_expires
		FROM reader_connections rc JOIN users u ON u.id = rc.user_id
		WHERE rc.username = ?`, username).Scan(
		&principal.ConnectionID, &principal.UserID, &basicDigest, &kosyncDigest, &lastUsed, &banned, &banExpires)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("look up e-reader connection: %w", err)
	}

	digest := basicDigest
	if kosync {
		digest = kosyncDigest
	}
	actual := sha256.Sum256([]byte(secret))
	matches := subtle.ConstantTimeCompare([]byte(digest), []byte(hex.EncodeToString(actual[:]))) == 1
	now := time.Now()
	if !matches || err != nil ||
		(banned.Int64 != 0 && (!banExpires.Valid || banExpires.Int64 > now.Unix())) {
		return nil, nil
	}

	cutoff := now.Add(-lastUsedInterval).UnixMilli()
	if !lastUsed.Valid || lastUsed.Int64 <= cutoff {
		_, err := s.db.ExecContext(ctx, `
			UPDATE reader_connections SET last_used_at = ?
			WHERE id = ? AND (last_used_at IS NULL OR last_used_at <= ?)`,
			now.UnixMilli(), principal.ConnectionID, cutoff)
		if err != nil {
			s.logger.WarnContext(ctx, "could not record e-reader connection use", "error", err)
		}
	}
	return &principal, nil
}
