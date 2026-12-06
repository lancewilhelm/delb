// Package kosync serves the KOReader Progress Sync protocol.
package kosync

import (
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/ereader"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/logging"
)

const basePath = "/api/kosync"

var documentPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Options struct {
	DB          *sql.DB
	Connections *ereader.Store
	LibraryDir  string
	Logger      *slog.Logger
}

type Server struct {
	db          *sql.DB
	connections *ereader.Store
	libraryDir  string
	logger      *slog.Logger
	failures    *auth.RateLimiter
}

func NewServer(opts Options) *Server {
	return &Server{
		db: opts.DB, connections: opts.Connections,
		libraryDir: opts.LibraryDir, logger: opts.Logger,
		failures: auth.NewRateLimiter(auth.RateLimitConfig{MaxRequests: 30, Window: 10 * time.Second}),
	}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+basePath+"/users/create", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusForbidden, "Create an e-reader connection in Delb Settings -> Connections instead.")
	})
	mux.HandleFunc("GET "+basePath+"/users/auth", s.requireConnection(func(w http.ResponseWriter, r *http.Request, p ereader.Principal) {
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"authorized": "OK"})
	}))
	mux.HandleFunc("PUT "+basePath+"/syncs/progress", s.requireConnection(s.putProgress))
	mux.HandleFunc("GET "+basePath+"/syncs/progress/{document}", s.requireConnection(s.getProgress))
}

func (s *Server) requireConnection(next func(http.ResponseWriter, *http.Request, ereader.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		username, key := r.Header.Get("x-auth-user"), r.Header.Get("x-auth-key")
		if username == "" || key == "" {
			writeError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		// Use the peer address, as the OPDS catalog does.
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			peer = r.RemoteAddr
		}
		if retry := s.failures.RetryAfter(peer); retry > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		principal, err := s.connections.VerifyKOSync(r.Context(), username, key)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if principal == nil {
			s.failures.Allow(peer)
			writeError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		logging.SetRequestUserID(r.Context(), principal.UserID)
		next(w, r, *principal)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	httpapi.WriteJSON(w, status, map[string]string{"message": message})
}

func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.ErrorContext(r.Context(), "KOSync request failed", "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "Internal Server Error")
}

type progressUpdate struct {
	Document   string   `json:"document"`
	Progress   *string  `json:"progress"`
	Percentage *float64 `json:"percentage"`
	Device     string   `json:"device"`
	DeviceID   string   `json:"device_id"`
}

type progressRecord struct {
	Document   string  `json:"document"`
	Progress   string  `json:"progress"`
	Percentage float64 `json:"percentage"`
	Device     string  `json:"device"`
	DeviceID   string  `json:"device_id"`
	Timestamp  int64   `json:"timestamp"`
}

var errRevoked = errors.New("e-reader connection revoked")

func (s *Server) putProgress(w http.ResponseWriter, r *http.Request, principal ereader.Principal) {
	var body progressUpdate
	if err := httpapi.DecodeJSON(r, &body, 64<<10, false); err != nil {
		var invalid *httpapi.HTTPError
		if errors.As(err, &invalid) {
			writeError(w, invalid.Status, invalid.Message)
		} else {
			writeError(w, http.StatusBadRequest, "Invalid request body")
		}
		return
	}
	if !documentPattern.MatchString(body.Document) || body.Progress == nil ||
		body.Percentage == nil || *body.Percentage < 0 || *body.Percentage > 1 {
		writeError(w, http.StatusBadRequest, "Invalid progress fields")
		return
	}

	update := progressRecord{
		Document: body.Document, Progress: *body.Progress, Percentage: *body.Percentage,
		Device: body.Device, DeviceID: body.DeviceID,
	}
	timestamp, err := s.saveProgress(r.Context(), principal, update)
	if errors.Is(err, errRevoked) {
		writeError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, struct {
		Document  string `json:"document"`
		Timestamp int64  `json:"timestamp"`
	}{body.Document, timestamp})
}

func (s *Server) getProgress(w http.ResponseWriter, r *http.Request, principal ereader.Principal) {
	document := r.PathValue("document")
	if !documentPattern.MatchString(document) {
		writeError(w, http.StatusBadRequest, "Invalid document hash")
		return
	}
	progress, err := s.readProgress(r.Context(), principal.UserID, document)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if progress == nil {
		httpapi.WriteJSON(w, http.StatusOK, struct{}{})
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, progress)
}
