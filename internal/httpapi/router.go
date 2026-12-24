package httpapi

import (
	"database/sql"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/clientip"
	"github.com/lancewilhelm/delb/internal/kindle"
)

// RouteRegistrar is implemented by domain services that register their HTTP
// endpoints onto the root http.ServeMux.
type RouteRegistrar interface {
	RegisterRoutes(mux *http.ServeMux)
}

type RouterOptions struct {
	DB          *sql.DB
	Logger      *slog.Logger
	AuthService *auth.Service
	Services    []RouteRegistrar
	Middleware  []func(http.Handler) http.Handler
	// TrustedProxies may set X-Forwarded-For. Other peers are the client.
	TrustedProxies []netip.Prefix
	Upstream       http.Handler
	WebFS          fs.FS
}

// NewHandler constructs the root HTTP handler:
//   - Wraps all /api/* routes with any caller-supplied outer middleware (such
//     as startup storage recovery).
//   - Mounts /api/auth/* and all domain services (Settings, Users,
//     Books/Catalog/Reading/Search/Dashboard, Bookshelves/Shelves/Pictures,
//     Spines/SpineGeneration/ChatGPT-Image, Admin Health/Calibre, MCP
//     Connections & Streamable HTTP MCP Server).
//   - Handles all unknown /api/* paths directly in Go with a clean JSON 404.
//   - Proxies non-API frontend paths (/, assets) to Upstream when configured
//     (e.g. Vite HMR dev server), or serves the embedded SPA from WebFS in
//     standalone production mode. Kindle e-readers go to the Kindle view
//     instead, unless the reader chose the full app.
func NewHandler(opts RouterOptions) http.Handler {
	mux := http.NewServeMux()
	if opts.AuthService != nil {
		opts.AuthService.RegisterRoutes(mux)
	}
	for _, svc := range opts.Services {
		if svc != nil {
			svc.RegisterRoutes(mux)
		}
	}

	// Catch-all for any unknown /api/* route: return a clean JSON 404 in Go
	// without ever hitting Upstream or the SPA fallback.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "Not Found")
	})

	switch {
	case opts.Upstream != nil:
		mux.Handle("/", kindle.PreferKindleView(opts.Upstream))
	case opts.WebFS != nil:
		mux.Handle("/", kindle.PreferKindleView(NewSPAHandler(opts.WebFS)))
	default:
		// The /api/ catch-all above already answers every API path.
		mux.HandleFunc("/", http.NotFound)
	}

	var handler http.Handler = mux
	for i := len(opts.Middleware) - 1; i >= 0; i-- {
		if opts.Middleware[i] != nil {
			handler = opts.Middleware[i](handler)
		}
	}
	handler = SecurityHeadersMiddleware(handler)
	handler = GzipMiddleware(handler)
	handler = RecoveryMiddleware(opts.Logger)(handler)
	handler = AccessLogMiddleware(opts.Logger)(handler)
	handler = clientip.Middleware(opts.TrustedProxies, opts.Logger)(handler)
	return RequestIDMiddleware(handler)
}
