package kosync

import (
	"context"
	"crypto/md5"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/lancewilhelm/delb/internal/storage"
)

const sampleSize = 1024

// partialMD5 implements KOReader's util.partialMD5. The first sample starts
// at zero, then each offset from 1024 through 1 GiB is four times the last.
func partialMD5(file io.ReaderAt, size int64) (string, error) {
	hash := md5.New()
	var sample [sampleSize]byte
	for offset := int64(0); offset < size && offset <= 1<<30; {
		chunk := sample[:min(int64(sampleSize), size-offset)]
		if _, err := file.ReadAt(chunk, offset); err != nil {
			return "", err
		}
		_, _ = hash.Write(chunk)
		if offset == 0 {
			offset = sampleSize
		} else {
			offset *= 4
		}
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

type fileIdentity struct {
	id, bookID, relativePath string
}

type fileHash struct {
	fileIdentity
	digest string
	size   int64
	mtime  int64
}

type documentMatch struct {
	file      fileIdentity
	ambiguous bool
}

func (m *documentMatch) add(file fileIdentity) {
	if m.file.bookID == "" {
		m.file = file
	} else if m.file.bookID != file.bookID {
		m.ambiguous = true
	}
}

func (s *Server) matchDocument(ctx context.Context, userID, document string) (fileIdentity, []fileHash, error) {
	root, err := os.OpenRoot(s.libraryDir)
	if errors.Is(err, os.ErrNotExist) {
		return fileIdentity{}, nil, nil
	}
	if err != nil {
		return fileIdentity{}, nil, err
	}
	defer root.Close()

	rows, err := s.db.QueryContext(ctx, `
		SELECT f.id, f.book_id, f.relative_path, lower(trim(f.format)), b.title,
			coalesce(h.partial_md5, ''), coalesce(h.file_size, 0), coalesce(h.file_mtime_ns, 0)
		FROM visible_books v JOIN book_files f ON f.book_id = v.book_id
		JOIN books b ON b.id = f.book_id
		LEFT JOIN book_file_koreader_hashes h ON h.file_id = f.id
		WHERE v.user_id = ?
	`, userID)
	if err != nil {
		return fileIdentity{}, nil, err
	}
	defer rows.Close()

	var binary, filename documentMatch
	var refreshed []fileHash
	for rows.Next() {
		var cached fileHash
		var format, title string
		if err := rows.Scan(&cached.id, &cached.bookID, &cached.relativePath, &format, &title,
			&cached.digest, &cached.size, &cached.mtime); err != nil {
			return fileIdentity{}, nil, err
		}
		relativePath := strings.TrimPrefix(storage.NormalizePosix(cached.relativePath), storage.BaseDir+"/")
		info, err := root.Stat(filepath.FromSlash(relativePath))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}

		current := cached
		if cached.digest == "" || cached.size != info.Size() || cached.mtime != info.ModTime().UnixNano() {
			current.digest, current.size, current.mtime = refreshHash(root, relativePath)
			if current.digest != "" {
				refreshed = append(refreshed, current)
			}
		}
		if current.digest == document {
			binary.add(current.fileIdentity)
		}
		if filenameDigest(storage.BookDownloadFilename(title, format)) == document ||
			filenameDigest(path.Base(relativePath)) == document {
			filename.add(current.fileIdentity)
		}
	}
	if err := rows.Err(); err != nil {
		return fileIdentity{}, nil, err
	}
	if binary.file.bookID != "" {
		filename = binary
	}
	if filename.ambiguous {
		return fileIdentity{}, refreshed, nil
	}
	return filename.file, refreshed, nil
}

func filenameDigest(name string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(name)))
}

func refreshHash(root *os.Root, relativePath string) (string, int64, int64) {
	file, err := root.Open(filepath.FromSlash(relativePath))
	if err != nil {
		return "", 0, 0
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() {
		return "", 0, 0
	}
	digest, err := partialMD5(file, before.Size())
	if err != nil {
		return "", 0, 0
	}
	after, err := file.Stat()
	if err != nil || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return "", 0, 0
	}
	return digest, before.Size(), before.ModTime().UnixNano()
}

func cacheHashes(ctx context.Context, tx *sql.Tx, refreshed []fileHash) error {
	for _, file := range refreshed {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_file_koreader_hashes (file_id, partial_md5, file_size, file_mtime_ns)
			SELECT id, ?, ?, ? FROM book_files WHERE id = ? AND relative_path = ?
			ON CONFLICT(file_id) DO UPDATE SET partial_md5 = excluded.partial_md5,
				file_size = excluded.file_size, file_mtime_ns = excluded.file_mtime_ns
		`, file.digest, file.size, file.mtime, file.id, file.relativePath); err != nil {
			return err
		}
	}
	return nil
}

// Check a match again after the filesystem scan, inside the transaction
// that reads or writes private progress.
func visibleMatchedBook(ctx context.Context, tx *sql.Tx, userID string, file fileIdentity) (sql.NullString, error) {
	if file.id == "" {
		return sql.NullString{}, nil
	}
	var bookID sql.NullString
	err := tx.QueryRowContext(ctx, `
		SELECT f.book_id FROM book_files f
		JOIN visible_books v ON v.book_id = f.book_id AND v.user_id = ?
		WHERE f.id = ? AND f.book_id = ? AND f.relative_path = ?
	`, userID, file.id, file.bookID, file.relativePath).Scan(&bookID)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.NullString{}, nil
	}
	return bookID, err
}
