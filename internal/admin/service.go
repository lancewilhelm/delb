package admin

import (
	"database/sql"
	"log/slog"
	"net/http"
	"path/filepath"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/logging"
)

const iso8601Millis = "2006-01-02T15:04:05.000Z"

// ServiceOptions configures the Admin Operations service (health, Calibre import/rescan, nuke, logs).
type ServiceOptions struct {
	DB           *sql.DB
	AuthService  *auth.Service
	BooksService *books.Service
	LibraryDir   string
	CalibreDir   string
	LogManager   *logging.Manager
	Logger       *slog.Logger
}

// Service implements Phase 2D admin HTTP routes.
type Service struct {
	db         *sql.DB
	auth       *auth.Service
	books      *books.Service
	libraryDir string
	calibreDir string
	logs       *logging.Manager
	logger     *slog.Logger
}

// NewService constructs an admin Service.
func NewService(opts ServiceOptions) *Service {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	libraryDir := opts.LibraryDir
	if libraryDir == "" {
		libraryDir = "library"
	}
	if abs, err := filepath.Abs(libraryDir); err == nil {
		libraryDir = abs
	}
	calibreDir := opts.CalibreDir
	if calibreDir == "" {
		calibreDir = "calibre"
	}
	if abs, err := filepath.Abs(calibreDir); err == nil {
		calibreDir = abs
	}
	return &Service{
		db:         opts.DB,
		auth:       opts.AuthService,
		books:      opts.BooksService,
		libraryDir: libraryDir,
		calibreDir: calibreDir,
		logs:       opts.LogManager,
		logger:     logger,
	}
}

// RegisterRoutes mounts the admin routes onto mux.
func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/settings/admin/health", s.handleAdminHealth)
	mux.HandleFunc("POST /api/settings/admin/metadata-sync", s.handleAdminMetadataSync)
	mux.HandleFunc("POST /api/settings/admin/convert-epub", s.handleAdminConvertEPUB)
	mux.HandleFunc("POST /api/settings/admin/calibre", s.handleAdminCalibre)
	mux.HandleFunc("GET /api/settings/admin/logs", s.handleAdminLogs)
	mux.HandleFunc("PUT /api/settings/admin/logs/level", s.handleAdminLogsLevel)
	mux.HandleFunc("GET /api/settings/admin/logs/download", s.handleAdminLogsDownload)
	mux.HandleFunc("GET /api/nuke", s.handleNuke)
}

func (s *Service) requireAdminOrOwner(w http.ResponseWriter, r *http.Request) (*auth.SessionWithUser, bool) {
	swu, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.logger.ErrorContext(r.Context(), "session lookup failed", "path", r.URL.Path, "error", err)
		httpapi.WriteError(w, http.StatusInternalServerError, "Internal Server Error")
		return nil, false
	}
	if swu == nil {
		httpapi.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return nil, false
	}
	logging.SetRequestUserID(r.Context(), swu.User.ID)
	if swu.User.Role != "admin" && swu.User.Role != "owner" {
		httpapi.WriteError(w, http.StatusForbidden, "Forbidden")
		return nil, false
	}
	return swu, true
}

func (s *Service) writeErr(w http.ResponseWriter, logMsg string, err error) {
	httpapi.WriteHandlerError(w, s.logger, logMsg, err)
}
