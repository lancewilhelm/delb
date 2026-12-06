package ereader

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

type HTTPHandlers struct {
	store *Store
	auth  *auth.Service
	log   *slog.Logger
}

func NewHTTPHandlers(store *Store, authService *auth.Service) *HTTPHandlers {
	return &HTTPHandlers{store: store, auth: authService, log: store.logger}
}

func (h *HTTPHandlers) RegisterRoutes(mux *http.ServeMux) {
	for method, handler := range map[string]http.HandlerFunc{
		http.MethodGet: h.list, http.MethodPost: h.create, http.MethodDelete: h.revoke,
	} {
		mux.Handle(method+" /api/reader-connections", httpapi.RequireSessionFunc(h.auth, h.log, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			session := httpapi.SessionFromContext(r.Context()).Session
			if session.ImpersonatedBy != nil && *session.ImpersonatedBy != "" {
				httpapi.WriteError(w, http.StatusUnauthorized, "Sign in to manage e-reader connections.")
				return
			}
			if err := h.auth.ValidateCSRF(r); err != nil {
				httpapi.WriteError(w, err.Status, err.Message)
				return
			}
			handler(w, r)
		}))
	}
}

func (h *HTTPHandlers) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.list(r.Context(), httpapi.SessionFromContext(r.Context()).User.ID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func (h *HTTPHandlers) create(w http.ResponseWriter, r *http.Request) {
	body, err := httpapi.ReadRequiredJSONObject(r, 4096)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	var name string
	if json.Unmarshal(body["name"], &name) != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Enter a connection name.")
		return
	}
	var username *string
	if raw, supplied := body["username"]; supplied {
		if json.Unmarshal(raw, &username) != nil || username == nil {
			httpapi.WriteError(w, http.StatusBadRequest, "Enter a valid e-reader username.")
			return
		}
	}
	out, err := h.store.create(r.Context(), httpapi.SessionFromContext(r.Context()).User.ID, name, username)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, out)
}

func (h *HTTPHandlers) revoke(w http.ResponseWriter, r *http.Request) {
	body, err := httpapi.ReadRequiredJSONObject(r, 4096)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	var id string
	if json.Unmarshal(body["id"], &id) != nil || strings.TrimSpace(id) == "" || len(id) > 128 {
		httpapi.WriteError(w, http.StatusBadRequest, "Enter a connection ID.")
		return
	}
	if err := h.store.revoke(r.Context(), httpapi.SessionFromContext(r.Context()).User.ID, id); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *HTTPHandlers) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if !httpapi.WriteHTTPError(w, err) {
		h.log.ErrorContext(r.Context(), "e-reader connections API failed", "method", r.Method, "error", err)
		httpapi.WriteError(w, http.StatusInternalServerError, "Internal Server Error")
	}
}
