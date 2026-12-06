package books

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/storage"
)

type mergeFile struct {
	id, format, storedPath string
}

type mergeArtwork struct {
	bookID, image, source string
}

type mergeAssets struct {
	relDir, dir string
	files       []mergeFile
	cover       string
	spine, mini mergeArtwork
	writes      []storage.CoverUpdateFile
}

func (s *Service) planMergeAssets(ctx context.Context, request mergeBooksRequest) (mergeAssets, error) {
	primary := request.PrimaryBookID
	relDir, dir, err := storage.ResolveBookStorageDir(ctx, s.db, s.libraryDir, primary)
	if err != nil {
		return mergeAssets{}, err
	}
	assets := mergeAssets{relDir: relDir, dir: dir}
	formats, err := queryStringColumn(ctx, s.db, `SELECT lower(format) FROM book_files WHERE book_id = ?`, primary)
	if err != nil {
		return assets, err
	}
	seen := make(map[string]bool, len(formats))
	for _, format := range formats {
		seen[format] = true
	}

	var hasCover, hasSpine, hasMini bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(TRIM(cover_image_path), '') != '',
		       EXISTS(SELECT 1 FROM book_spines WHERE book_id = books.id),
		       EXISTS(SELECT 1 FROM book_mini_covers WHERE book_id = books.id)
		FROM books WHERE id = ?
	`, primary).Scan(&hasCover, &hasSpine, &hasMini); err != nil {
		return assets, err
	}

	for _, secondary := range request.SecondaryBookIDs {
		if err := s.planMergeFiles(ctx, &assets, seen, secondary); err != nil {
			return assets, err
		}
		if !hasCover && assets.cover == "" {
			if err := s.planMergeCover(ctx, &assets, secondary); err != nil {
				return assets, err
			}
		}
		if !hasSpine && assets.spine.bookID == "" {
			assets.spine, err = s.planMergeArtwork(ctx, &assets, secondary, `
				SELECT image_path, original_path FROM book_spines WHERE book_id = ?
			`)
			if err != nil {
				return assets, err
			}
		}
		if !hasMini && assets.mini.bookID == "" {
			assets.mini, err = s.planMergeArtwork(ctx, &assets, secondary, `
				SELECT spine_image_path, spine_source_path FROM book_mini_covers WHERE book_id = ?
			`)
			if err != nil {
				return assets, err
			}
		}
	}
	return assets, nil
}

func (s *Service) planMergeFiles(ctx context.Context, assets *mergeAssets, seen map[string]bool, secondary string) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT lower(format), relative_path FROM book_files WHERE book_id = ? ORDER BY created_at, id
	`, secondary)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var format, stored string
		if err := rows.Scan(&format, &stored); err != nil {
			return err
		}
		if seen[format] {
			continue
		}
		source, err := storage.ResolveUnderLibrary(s.libraryDir, stored)
		if err != nil {
			return err
		}
		id := uuid.NewString()
		ext := strings.ToLower(filepath.Ext(source))
		if ext == "" {
			ext = "." + filepath.Base(format)
		}
		dest, err := assets.addCopy(source, id+ext, maxBookUploadBytes)
		if errors.Is(err, os.ErrNotExist) {
			return httpapi.NewError(http.StatusConflict, "A selected book is missing a file on disk. Restore the file before merging.")
		}
		if err != nil {
			return fmt.Errorf("copy %s file from %s: %w", format, secondary, err)
		}
		seen[format] = true
		assets.files = append(assets.files, mergeFile{id: id, format: format, storedPath: dest})
	}
	return rows.Err()
}

func coverPathsForMerge(cover string) []string {
	cover = path.Clean(storage.NormalizePosix(strings.TrimSpace(cover)))
	dir := path.Dir(cover)
	paths := []string{cover}
	for _, name := range coverSourceCandidates {
		paths = append(paths, path.Join(dir, name))
	}
	return dedupeStrings(paths)
}

func (s *Service) planMergeCover(ctx context.Context, assets *mergeAssets, secondary string) error {
	var cover string
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(TRIM(cover_image_path), '') FROM books WHERE id = ?`, secondary).Scan(&cover); err != nil {
		return err
	}
	if cover == "" {
		return nil
	}
	for _, stored := range coverPathsForMerge(cover) {
		source, err := storage.ResolveUnderLibrary(s.libraryDir, stored)
		if err != nil {
			return err
		}
		dest, err := assets.addCopy(source, filepath.Base(source), maxCoverUploadBytes)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if assets.cover == "" {
			assets.cover = dest
		}
	}
	return nil
}

func (s *Service) planMergeArtwork(ctx context.Context, assets *mergeAssets, secondary, query string) (mergeArtwork, error) {
	var artwork mergeArtwork
	err := s.db.QueryRowContext(ctx, query, secondary).Scan(&artwork.image, &artwork.source)
	if errors.Is(err, sql.ErrNoRows) {
		return artwork, nil
	}
	if err != nil {
		return artwork, err
	}

	artwork.bookID = secondary
	for _, stored := range []*string{&artwork.image, &artwork.source} {
		if *stored == "" {
			continue
		}
		source, err := storage.ResolveUnderLibrary(s.libraryDir, *stored)
		if err != nil {
			return artwork, err
		}
		*stored, err = assets.addCopy(source, uuid.NewString()+filepath.Ext(source), maxCoverUploadBytes)
		if err != nil {
			return artwork, err
		}
	}
	return artwork, nil
}

func (assets *mergeAssets) addCopy(source, name string, readLimit int64) (string, error) {
	info, err := os.Lstat(source)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("merge source is not a regular file: %s", source)
	}
	target := filepath.Join(assets.dir, name)
	relative := path.Join(assets.relDir, name)
	if target == source {
		return relative, nil
	}
	if _, err := os.Lstat(target); err == nil {
		return "", httpapi.NewError(http.StatusConflict, "A file already uses the destination for a merged asset.")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	update := storage.CoverUpdateFile{TargetPath: target}
	if info.Size() > readLimit {
		// Calibre imports can have files larger than the browser upload limit.
		update.SourcePath = source
	} else {
		update.Data, err = storage.ReadRegularFile(source, readLimit)
		if err != nil {
			return "", err
		}
	}
	assets.writes = append(assets.writes, update)
	return relative, nil
}

func (assets mergeAssets) apply(ctx context.Context, tx *sql.Tx, primary string, now int64) error {
	for _, file := range assets.files {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES (?, ?, ?, ?, ?)
		`, file.id, primary, file.format, file.storedPath, now); err != nil {
			return err
		}
	}
	if assets.cover != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE books SET cover_image_path = ? WHERE id = ?`, assets.cover, primary); err != nil {
			return err
		}
	}
	if assets.spine.bookID != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE book_spines SET book_id = ?, image_path = ?, original_path = ? WHERE book_id = ?
		`, primary, assets.spine.image, assets.spine.source, assets.spine.bookID); err != nil {
			return err
		}
	}
	if assets.mini.bookID != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE book_mini_covers SET book_id = ?, spine_image_path = ?, spine_source_path = ? WHERE book_id = ?
		`, primary, assets.mini.image, assets.mini.source, assets.mini.bookID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) mergeDeleteSources(ctx context.Context, tx *sql.Tx, secondaries []string, assets mergeAssets) (map[string][]string, error) {
	merging := make(map[string]bool, len(secondaries))
	for _, id := range secondaries {
		merging[id] = true
	}
	// One path can be stored with or without the library prefix, or shared
	// between different asset tables. Compare the resolved paths.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, cover_image_path, 1 FROM books WHERE COALESCE(TRIM(cover_image_path), '') != ''
		UNION ALL SELECT book_id, relative_path, 0 FROM book_files
		UNION ALL SELECT book_id, image_path, 0 FROM book_spines WHERE image_path != ''
		UNION ALL SELECT book_id, original_path, 0 FROM book_spines WHERE original_path != ''
		UNION ALL SELECT book_id, spine_image_path, 0 FROM book_mini_covers WHERE spine_image_path != ''
		UNION ALL SELECT book_id, spine_source_path, 0 FROM book_mini_covers WHERE spine_source_path != ''
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	retained := make(map[string]bool)
	retainedPaths := []string{assets.spine.image, assets.spine.source, assets.mini.image, assets.mini.source}
	if assets.cover != "" {
		retainedPaths = append(retainedPaths, coverPathsForMerge(assets.cover)...)
	}
	for _, stored := range retainedPaths {
		if stored == "" {
			continue
		}
		absolute, err := storage.ResolveUnderLibrary(s.libraryDir, stored)
		if err != nil {
			return nil, err
		}
		retained[absolute] = true
	}
	candidates := make(map[string][]string)
	for rows.Next() {
		var id, stored string
		var cover bool
		if err := rows.Scan(&id, &stored, &cover); err != nil {
			return nil, err
		}
		paths := []string{stored}
		if cover {
			paths = coverPathsForMerge(stored)
		}
		for _, rel := range paths {
			absolute, err := storage.ResolveUnderLibrary(s.libraryDir, rel)
			if err != nil {
				if merging[id] {
					return nil, err
				}
				continue
			}
			if merging[id] {
				candidates[id] = append(candidates[id], absolute)
			} else {
				retained[absolute] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sources := make(map[string][]string, len(candidates))
	for _, id := range secondaries {
		for _, src := range candidates[id] {
			if retained[src] {
				continue
			}
			retained[src] = true
			info, err := os.Lstat(src)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("merge delete source is not a regular file: %s", src)
			}
			sources[id] = append(sources[id], src)
		}
	}
	return sources, nil
}
