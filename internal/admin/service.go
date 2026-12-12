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

// ServiceOptions configures the Admin Operations service (health, Calibre import/rescan, logs).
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
	return &Service{
		db:         opts.DB,
		auth:       opts.AuthService,
		books:      opts.BooksService,
		libraryDir: absDir(opts.LibraryDir, "library"),
		calibreDir: absDir(opts.CalibreDir, "calibre"),
		logs:       opts.LogManager,
		logger:     logger,
	}
}

// absDir returns dir, or fallback when dir is empty, made absolute when possible.
func absDir(dir, fallback string) string {
	if dir == "" {
		dir = fallback
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// RegisterRoutes mounts the admin routes onto mux.
func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	reqAdmin := func(h http.HandlerFunc) http.HandlerFunc {
		return httpapi.RequireAdminFunc(s.auth, s.logger, h)
	}
	mux.HandleFunc("POST /api/settings/admin/health", reqAdmin(s.handleAdminHealth))
	mux.HandleFunc("POST /api/settings/admin/metadata-sync", reqAdmin(s.handleAdminMetadataSync))
	mux.HandleFunc("POST /api/settings/admin/convert-epub", reqAdmin(s.handleAdminConvertEPUB))
	mux.HandleFunc("POST /api/settings/admin/calibre", reqAdmin(s.handleAdminCalibre))
	mux.HandleFunc("GET /api/settings/admin/logs", reqAdmin(s.handleAdminLogs))
	mux.HandleFunc("PUT /api/settings/admin/logs/level", rejectCrossSite(reqAdmin(s.handleAdminLogsLevel)))
	mux.HandleFunc("GET /api/settings/admin/logs/download", reqAdmin(s.handleAdminLogsDownload))
}

func (s *Service) writeErr(w http.ResponseWriter, logMsg string, err error) {
	httpapi.WriteHandlerError(w, s.logger, logMsg, err)
}
