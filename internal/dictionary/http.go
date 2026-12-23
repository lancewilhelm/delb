package dictionary

import (
	"log/slog"
	"net/http"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

// HTTPHandlers serves dictionary lookups to signed-in accounts.
type HTTPHandlers struct {
	auth   *auth.Service
	logger *slog.Logger
}

func NewHTTPHandlers(authSvc *auth.Service, logger *slog.Logger) *HTTPHandlers {
	return &HTTPHandlers{auth: authSvc, logger: logger}
}

func (h *HTTPHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/dictionary", httpapi.RequireSessionFunc(h.auth, h.logger, h.handleLookup))
}

func (h *HTTPHandlers) handleLookup(w http.ResponseWriter, r *http.Request) {
	word := r.URL.Query().Get("word")
	if Key(word) == "" || len(word) > MaxWordLength {
		httpapi.WriteError(w, http.StatusBadRequest, "Look up a word or a short phrase.")
		return
	}
	entries, err := Lookup(word)
	if err != nil {
		httpapi.WriteHandlerError(w, h.logger, "dictionary lookup failed", err)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"entries": entries},
	})
}
