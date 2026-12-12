package users

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

type ServiceOptions struct {
	DB          *sql.DB
	AuthService *auth.Service
	Logger      *slog.Logger
}

type Service struct {
	db     *sql.DB
	auth   *auth.Service
	logger *slog.Logger
}

func NewService(opts ServiceOptions) *Service {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		db:     opts.DB,
		auth:   opts.AuthService,
		logger: logger,
	}
}

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings/admin/users/{id}/tag-rules", httpapi.RequireSessionFunc(s.auth, s.logger, s.handleGetTagRules))
	mux.HandleFunc("PUT /api/settings/admin/users/{id}/tag-rules", httpapi.RequireSessionFunc(s.auth, s.logger, s.handlePutTagRules))
}
