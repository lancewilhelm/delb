package books

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/lancewilhelm/delb/internal/comic"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

// GET /api/books/{id}/files/{fileId}/comic
func (s *Service) handleBookComic(w http.ResponseWriter, r *http.Request) {
	bookID, err := s.visibleBookID(r)
	if err != nil {
		s.writeErr(w, "GET comic visibility failed", err)
		return
	}
	s.writeComic(w, r, bookID, "/api/books/"+url.PathEscape(bookID))
}

// GET /api/books/{id}/files/{fileId}/comic/{version}/{page}
func (s *Service) handleBookComicPage(w http.ResponseWriter, r *http.Request) {
	if httpapi.RejectCrossSite(w, r) {
		return
	}
	bookID, err := s.visibleBookID(r)
	if err != nil {
		s.writeErr(w, "GET comic page visibility failed", err)
		return
	}
	s.writeComicPage(w, r, bookID, true)
}

// GET /api/shared/{token}/files/{fileId}/comic
func (s *Service) handleSharedComic(w http.ResponseWriter, r *http.Request) {
	shared, err := s.resolveShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		s.writeErr(w, "GET shared comic resolve failed", err)
		return
	}
	s.writeComic(w, r, shared.ID, "/api/shared/"+url.PathEscape(r.PathValue("token")))
}

// GET /api/shared/{token}/files/{fileId}/comic/{version}/{page}
func (s *Service) handleSharedComicPage(w http.ResponseWriter, r *http.Request) {
	if httpapi.RejectCrossSite(w, r) {
		return
	}
	shared, err := s.resolveShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		s.writeErr(w, "GET shared comic page resolve failed", err)
		return
	}
	s.writeComicPage(w, r, shared.ID, false)
}

func (s *Service) writeComicErr(w http.ResponseWriter, message string, err error) {
	switch {
	case errors.Is(err, comic.ErrPageNotFound):
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
	case errors.Is(err, comic.ErrInvalid):
		httpapi.WriteError(w, http.StatusUnprocessableEntity, "This comic could not be opened. "+invalidCBZ)
	default:
		s.writeErr(w, message, err)
	}
}

func (s *Service) writeComic(w http.ResponseWriter, r *http.Request, bookID, api string) {
	file, err := s.readerFile(r, bookID, r.PathValue("fileId"), "cbz")
	if err != nil {
		s.writeErr(w, "GET comic file failed", err)
		return
	}
	opened, err := comic.Open(file)
	if err != nil {
		s.writeComicErr(w, "GET comic open failed", err)
		return
	}
	version, err := epub.PublicationVersion(file)
	if err != nil {
		s.writeErr(w, "GET comic version failed", err)
		return
	}
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"comic":   opened,
			"baseUrl": api + "/files/" + url.PathEscape(r.PathValue("fileId")) + "/comic/" + version + "/",
		},
	})
}

func (s *Service) writeComicPage(w http.ResponseWriter, r *http.Request, bookID string, cacheable bool) {
	file, err := s.readerFile(r, bookID, r.PathValue("fileId"), "cbz")
	if err != nil {
		s.writeErr(w, "GET comic page file failed", err)
		return
	}
	number, err := strconv.Atoi(r.PathValue("page"))
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
		return
	}
	data, mediaType, err := comic.ReadPage(file, number)
	if err != nil {
		s.writeComicErr(w, "GET comic page read failed", err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mediaType)
	h.Set("Content-Security-Policy", publicationCSP+"; sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if cacheable {
		h.Set("Cache-Control", "private, no-cache")
		if version, err := epub.PublicationVersion(file); err == nil && version == r.PathValue("version") {
			h.Set("Cache-Control", "private, max-age=604800, immutable")
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
