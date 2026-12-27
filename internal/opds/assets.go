package opds

import (
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/storage"
)

func (s *Server) cover(w http.ResponseWriter, r *http.Request) {
	var stored sql.NullString
	err := s.db.QueryRowContext(r.Context(), `
		SELECT b.cover_image_path FROM books b WHERE b.id = ? AND `+library.VisibleBookFilter("b"),
		r.PathValue("id"), userID(r)).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	cover := strings.TrimSpace(stored.String)
	if cover == "" {
		http.NotFound(w, r)
		return
	}

	var candidates []string
	coverDir := path.Dir(libraryRelativePath(cover))
	switch r.URL.Query().Get("variant") {
	case "thumb":
		candidates = []string{path.Join(coverDir, "thumb.webp"), libraryRelativePath(cover)}
	case "", "source":
		candidates = append(books.CoverSourcePaths(coverDir), libraryRelativePath(cover))
	default:
		http.Error(w, "Invalid cover variant", http.StatusBadRequest)
		return
	}

	root, err := os.OpenRoot(s.libraryDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	for _, candidate := range candidates {
		file, info := openAsset(root, candidate)
		if file == nil {
			continue
		}
		defer file.Close()

		head := make([]byte, 512)
		n, _ := file.ReadAt(head, 0)
		w.Header().Set("Content-Type", books.CoverContentType(path.Ext(candidate), head[:n]))
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		http.ServeContent(w, r, info.Name(), info.ModTime(), file)
		return
	}
	http.NotFound(w, r)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	var stored, format, title string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT f.relative_path, lower(trim(f.format)), b.title
		FROM book_files f JOIN books b ON b.id = f.book_id
		WHERE b.id = ? AND f.id = ? AND `+library.VisibleBookFilter("b"),
		r.PathValue("id"), r.PathValue("fileId"), userID(r)).Scan(&stored, &format, &title)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	contentType := books.DownloadMIMEType(format)
	if contentType == "" {
		http.NotFound(w, r)
		return
	}

	root, err := os.OpenRoot(s.libraryDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	file, info := openAsset(root, libraryRelativePath(stored))
	if file == nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", storage.BookDownloadDisposition(title, format))
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func libraryRelativePath(stored string) string {
	return strings.TrimPrefix(storage.NormalizePosix(stored), storage.BaseDir+"/")
}

func openAsset(root *os.Root, relativePath string) (*os.File, os.FileInfo) {
	file, err := root.Open(filepath.FromSlash(relativePath))
	if err != nil {
		return nil, nil
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		_ = file.Close()
		return nil, nil
	}
	return file, info
}
