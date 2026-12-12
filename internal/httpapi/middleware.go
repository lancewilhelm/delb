package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/logging"
)

type sessionContextKey struct{}

// WithSession attaches an authenticated session to ctx.
func WithSession(ctx context.Context, swu *auth.SessionWithUser) context.Context {
	return context.WithValue(ctx, sessionContextKey{}, swu)
}

// SessionFromContext returns the authenticated session stored by RequireSessionFunc / RequireAdminFunc.
func SessionFromContext(ctx context.Context) *auth.SessionWithUser {
	swu, _ := ctx.Value(sessionContextKey{}).(*auth.SessionWithUser)
	return swu
}

// RejectCrossSite answers 403 and returns true when the browser marks the
// request as cross-site or same-site.
func RejectCrossSite(w http.ResponseWriter, r *http.Request) bool {
	sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
	if sfs == "cross-site" || sfs == "same-site" {
		WriteError(w, http.StatusForbidden, "Cross-site requests are not allowed.")
		return true
	}
	return false
}

// RequireSessionFunc validates the delb.session_token cookie (refreshing it on the
// sliding window when appropriate) and injects the session into request context.
func RequireSessionFunc(authSvc *auth.Service, logger *slog.Logger, next http.HandlerFunc) http.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(w http.ResponseWriter, r *http.Request) {
		swu, err := authSvc.Authenticate(w, r)
		if err != nil {
			logger.ErrorContext(r.Context(), "session lookup failed", "path", r.URL.Path, "error", err)
			WriteError(w, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		if swu == nil {
			WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		logging.SetRequestUserID(r.Context(), swu.User.ID)
		next(w, r.WithContext(WithSession(r.Context(), swu)))
	}
}

// RequireAdminFunc validates the session and enforces that the authenticated
// user has role "admin" or "owner".
func RequireAdminFunc(authSvc *auth.Service, logger *slog.Logger, next http.HandlerFunc) http.HandlerFunc {
	return RequireSessionFunc(authSvc, logger, func(w http.ResponseWriter, r *http.Request) {
		swu := SessionFromContext(r.Context())
		if swu == nil || (swu.User.Role != "admin" && swu.User.Role != "owner") {
			WriteError(w, http.StatusForbidden, "Administrator access required")
			return
		}
		next(w, r)
	})
}
