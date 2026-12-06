// Package opds serves the authenticated OPDS 1.2 catalog.
package opds

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/ereader"
	"github.com/lancewilhelm/delb/internal/logging"
)

const challenge = `Basic realm="Delb OPDS", charset="UTF-8"`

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

func (s *Server) RegisterRoutes(root *http.ServeMux) {
	catalog := http.NewServeMux()
	catalog.HandleFunc("GET /opds", s.root)
	catalog.HandleFunc("GET /opds/{$}", s.root)
	catalog.HandleFunc("GET /opds/opensearch.xml", s.openSearch)
	catalog.HandleFunc("GET /opds/books", s.acquisition("All Books", bookSelection{}))
	catalog.HandleFunc("GET /opds/recent", s.acquisition("Recently Added", bookSelection{
		order: "b.created_at DESC, " + titleOrder,
	}))
	catalog.HandleFunc("GET /opds/search", s.search)
	catalog.HandleFunc("GET /opds/tbr", s.tbr)
	catalog.HandleFunc("GET /opds/books/{id}/cover", s.cover)
	catalog.HandleFunc("GET /opds/books/{id}/download/{fileId}", s.download)
	for _, group := range catalogGroups {
		catalog.HandleFunc("GET "+group.route, s.groupIndex(group))
		catalog.HandleFunc("GET "+group.route+"/{id}", s.groupBooks(group))
	}

	protected := s.requireConnection(catalog)
	root.Handle("/opds", protected)
	root.Handle("/opds/", protected)
}

type userKey struct{}

func userID(r *http.Request) string {
	return r.Context().Value(userKey{}).(string)
}

func (s *Server) requireConnection(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		username, password, ok := r.BasicAuth()
		if ok {
			// Use the peer address so clients cannot bypass the limit with a forged
			// forwarding header. Readers behind the same proxy share the window.
			peer, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				peer = r.RemoteAddr
			}
			if retry := s.failures.RetryAfter(peer); retry > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(retry))
			} else {
				principal, err := s.connections.VerifyBasic(r.Context(), username, password)
				if err != nil {
					s.internalError(w, r, err)
					return
				}
				if principal != nil {
					logging.SetRequestUserID(r.Context(), principal.UserID)
					next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, principal.UserID)))
					return
				}
				s.failures.Allow(peer)
			}
		}
		w.Header().Set("WWW-Authenticate", challenge)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}

func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.ErrorContext(r.Context(), "OPDS request failed", "path", r.URL.Path, "error", err)
	http.Error(w, "Internal Server Error", http.StatusInternalServerError)
}
