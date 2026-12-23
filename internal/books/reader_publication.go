package books

import (
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/storage"
)

// publicationCSP applies to every document and resource that the reader loads
// from inside a book. Book files are untrusted input, so scripts, plugins,
// forms, and requests to other origins are blocked. The reader page itself
// styles and measures the section documents from the parent frame.
const publicationCSP = "default-src 'self' data: blob:; " +
	"script-src 'none'; object-src 'none'; frame-src 'none'; worker-src 'none'; " +
	"connect-src 'none'; form-action 'none'; base-uri 'self'; " +
	"style-src 'self' data: 'unsafe-inline'; frame-ancestors 'self'"

func (s *Service) registerReaderRoutes(mux *http.ServeMux, reqSess func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/books/{id}/files/{fileId}/publication", reqSess(s.handleBookPublication))
	mux.HandleFunc("GET /api/books/{id}/files/{fileId}/publication/{version}/{path...}", reqSess(s.handleBookPublicationResource))
	mux.HandleFunc("GET /api/books/{id}/files/{fileId}/comic", reqSess(s.handleBookComic))
	mux.HandleFunc("GET /api/books/{id}/files/{fileId}/comic/{version}/{page}", reqSess(s.handleBookComicPage))
	mux.HandleFunc("GET /api/shared/{token}/files/{fileId}/comic", sharedResponse(s.handleSharedComic))
	mux.HandleFunc("GET /api/shared/{token}/files/{fileId}/comic/{version}/{page}", sharedResponse(s.handleSharedComicPage))
	mux.HandleFunc("GET /api/shared/{token}/files/{fileId}/publication", sharedResponse(s.handleSharedPublication))
	mux.HandleFunc("GET /api/shared/{token}/files/{fileId}/publication/{version}/{path...}", sharedResponse(s.handleSharedPublicationResource))
}

// readerFile returns the absolute path of one file of bookID in a format.
func (s *Service) readerFile(r *http.Request, bookID, fileID, format string) (string, error) {
	var rel string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT relative_path FROM book_files
		WHERE id = ? AND book_id = ? AND lower(trim(format)) = ?
		LIMIT 1
	`, fileID, bookID, format).Scan(&rel)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpapi.NewError(http.StatusNotFound, "Book file not found")
	}
	if err != nil {
		return "", err
	}
	return storage.ResolveUnderLibrary(s.libraryDir, rel)
}

// visibleBookID returns the book id when the signed-in reader can see it.
func (s *Service) visibleBookID(r *http.Request) (string, error) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	var id string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT book_id FROM visible_books WHERE user_id = ? AND book_id = ? LIMIT 1
	`, userID, bookID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpapi.NewError(http.StatusNotFound, "Book not found")
	}
	return id, err
}

// GET /api/books/{id}/files/{fileId}/publication
func (s *Service) handleBookPublication(w http.ResponseWriter, r *http.Request) {
	bookID, err := s.visibleBookID(r)
	if err != nil {
		s.writeErr(w, "GET publication visibility failed", err)
		return
	}
	base := "/api/books/" + url.PathEscape(bookID) + "/files/" + url.PathEscape(r.PathValue("fileId")) + "/publication/"
	s.writePublication(w, r, bookID, base)
}

// GET /api/books/{id}/files/{fileId}/publication/{version}/{path...}
func (s *Service) handleBookPublicationResource(w http.ResponseWriter, r *http.Request) {
	if httpapi.RejectCrossSite(w, r) {
		return
	}
	bookID, err := s.visibleBookID(r)
	if err != nil {
		s.writeErr(w, "GET publication resource visibility failed", err)
		return
	}
	s.writePublicationResource(w, r, bookID, true)
}

// GET /api/shared/{token}/files/{fileId}/publication
func (s *Service) handleSharedPublication(w http.ResponseWriter, r *http.Request) {
	shared, err := s.resolveShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		s.writeErr(w, "GET shared publication resolve failed", err)
		return
	}
	base := "/api/shared/" + url.PathEscape(r.PathValue("token")) + "/files/" + url.PathEscape(r.PathValue("fileId")) + "/publication/"
	s.writePublication(w, r, shared.ID, base)
}

// GET /api/shared/{token}/files/{fileId}/publication/{version}/{path...}
func (s *Service) handleSharedPublicationResource(w http.ResponseWriter, r *http.Request) {
	if httpapi.RejectCrossSite(w, r) {
		return
	}
	shared, err := s.resolveShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		s.writeErr(w, "GET shared publication resource resolve failed", err)
		return
	}
	s.writePublicationResource(w, r, shared.ID, false)
}

func (s *Service) writePublication(w http.ResponseWriter, r *http.Request, bookID, base string) {
	file, err := s.readerFile(r, bookID, r.PathValue("fileId"), "epub")
	if err != nil {
		s.writeErr(w, "GET publication file failed", err)
		return
	}
	pub, err := epub.OpenPublication(file)
	if err != nil {
		var epubErr *epub.Error
		if errors.As(err, &epubErr) {
			httpapi.WriteError(w, http.StatusUnprocessableEntity, "This EPUB could not be opened: "+epubErr.Message)
			return
		}
		s.writeErr(w, "GET publication open failed", err)
		return
	}
	version, err := epub.PublicationVersion(file)
	if err != nil {
		s.writeErr(w, "GET publication version failed", err)
		return
	}
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"publication": pub,
			"baseUrl":     base + version + "/",
		},
	})
}

func (s *Service) writePublicationResource(w http.ResponseWriter, r *http.Request, bookID string, cacheable bool) {
	file, err := s.readerFile(r, bookID, r.PathValue("fileId"), "epub")
	if err != nil {
		s.writeErr(w, "GET publication resource file failed", err)
		return
	}
	pub, err := epub.OpenPublication(file)
	if err != nil {
		httpapi.WriteError(w, http.StatusUnprocessableEntity, "This EPUB could not be opened")
		return
	}
	entryPath := r.PathValue("path")
	data, err := pub.ReadResource(file, entryPath)
	switch {
	case errors.Is(err, epub.ErrResourceNotFound):
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
		return
	case errors.Is(err, epub.ErrResourceTooLarge):
		httpapi.WriteError(w, http.StatusRequestEntityTooLarge, "This part of the book is too large to display")
		return
	case err != nil:
		s.writeErr(w, "GET publication resource read failed", err)
		return
	}

	contentType := pub.MediaType(entryPath)
	// A section document that is not well-formed XML can be reloaded as HTML.
	if r.URL.Query().Get("as") == "html" && strings.Contains(contentType, "xhtml") {
		contentType = "text/html"
	}
	csp := publicationCSP
	// Opened directly in a tab, a book document gets an opaque origin, so it
	// cannot read the reader's session.
	if r.Header.Get("Sec-Fetch-Dest") == "document" {
		csp += "; sandbox"
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if cacheable {
		version, err := epub.PublicationVersion(file)
		if err == nil && version == r.PathValue("version") {
			h.Set("Cache-Control", "private, max-age=604800, immutable")
		} else {
			h.Set("Cache-Control", "private, no-cache")
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
