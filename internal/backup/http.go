package backup

import (
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

const adminPath = "/api/settings/admin/backups"

// RunRecord is one backup attempt, as the status page shows it.
type RunRecord struct {
	ID         int64     `json:"id"`
	Trigger    string    `json:"trigger"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	FileName   string    `json:"fileName,omitempty"`
	SizeBytes  int64     `json:"sizeBytes,omitempty"`
	Error      string    `json:"error,omitempty"`
}

// Status is what Settings → Admin → Backups shows.
type Status struct {
	Available        bool       `json:"available"`
	Settings         Settings   `json:"settings"`
	DefaultDirectory string     `json:"defaultDirectory"`
	Directory        string     `json:"directory"`
	InsideDataFolder bool       `json:"insideDataFolder"`
	Running          bool       `json:"running"`
	NextRunAt        *time.Time `json:"nextRunAt"`
	LastRun          *RunRecord `json:"lastRun"`
	LastSuccess      *RunRecord `json:"lastSuccess"`
	Backups          []File     `json:"backups"`
	BackupsError     string     `json:"backupsError,omitempty"`
}

// Status reports the saved settings, schedule, and recent results.
func (s *Service) Status(ctx context.Context) (Status, error) {
	st := Status{Available: s.available, Settings: DefaultSettings(), Backups: []File{}}
	if !s.available {
		return st, nil
	}
	saved, err := loadSettings(ctx, s.db)
	if err != nil {
		return st, err
	}
	st.Settings = saved.Settings
	st.DefaultDirectory = s.DefaultDirectory()
	st.Directory = s.directory(saved.Settings)
	st.InsideDataFolder = within(realPath(st.Directory), realPath(s.dbDir))
	st.Running = s.running.Load()

	if next, enabled, err := s.nextRun(ctx); err != nil {
		return st, err
	} else if enabled {
		if now := s.now(); next.Before(now) {
			next = now
		}
		st.NextRunAt = &next
	}
	if st.LastRun, err = s.readRun(ctx, `ORDER BY id DESC LIMIT 1`); err != nil {
		return st, err
	}
	if st.LastSuccess, err = s.readRun(ctx, `WHERE status = 'succeeded' ORDER BY id DESC LIMIT 1`); err != nil {
		return st, err
	}
	if files, err := listBackups(st.Directory); err != nil {
		st.BackupsError = "Delb could not read the backup folder"
	} else {
		st.Backups = files
	}
	return st, nil
}

func (s *Service) readRun(ctx context.Context, tail string) (*RunRecord, error) {
	var r RunRecord
	var started, finished int64
	var size sql.NullInt64
	var file, msg sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, trigger, status, started_at, finished_at, file_name, size_bytes, error
		FROM backup_runs `+tail).Scan(&r.ID, &r.Trigger, &r.Status, &started, &finished, &file, &size, &msg)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.StartedAt = time.Unix(started, 0).UTC()
	r.FinishedAt = time.Unix(finished, 0).UTC()
	r.FileName, r.SizeBytes, r.Error = file.String, size.Int64, msg.String
	return &r, nil
}

// HTTPHandlers serves the backup admin API.
type HTTPHandlers struct {
	svc  *Service
	auth *auth.Service
}

// NewHTTPHandlers wraps svc for the admin API.
func NewHTTPHandlers(svc *Service, authSvc *auth.Service) *HTTPHandlers {
	return &HTTPHandlers{svc: svc, auth: authSvc}
}

// RegisterRoutes mounts the backup admin routes onto mux.
func (h *HTTPHandlers) RegisterRoutes(mux *http.ServeMux) {
	reqAdmin := func(next http.HandlerFunc) http.HandlerFunc {
		return httpapi.RequireAdminFunc(h.auth, h.svc.logger, next)
	}
	mux.HandleFunc("GET "+adminPath, reqAdmin(h.handleStatus))
	mux.HandleFunc("PUT "+adminPath, reqAdmin(h.handleSave))
	mux.HandleFunc("POST "+adminPath+"/run", reqAdmin(h.handleRun))
}

func (h *HTTPHandlers) writeStatus(w http.ResponseWriter, r *http.Request, code int) {
	w.Header().Set("Cache-Control", "private, no-store")
	st, err := h.svc.Status(r.Context())
	if err != nil {
		httpapi.WriteHandlerError(w, h.svc.logger, "read backup status failed", err)
		return
	}
	httpapi.WriteJSON(w, code, st)
}

func (h *HTTPHandlers) handleStatus(w http.ResponseWriter, r *http.Request) {
	h.writeStatus(w, r, http.StatusOK)
}

func (h *HTTPHandlers) handleSave(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		httpapi.WriteError(w, http.StatusUnsupportedMediaType, "Expected a JSON request")
		return
	}
	var form Settings
	if err := httpapi.DecodeJSON(r, &form, 8192, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	err := h.svc.Save(r.Context(), form, sessionUserID(r))
	var bad InputError
	switch {
	case errors.Is(err, ErrUnavailable):
		httpapi.WriteError(w, http.StatusServiceUnavailable, "Backups are not available for an in-memory database")
	case errors.As(err, &bad):
		httpapi.WriteError(w, http.StatusBadRequest, bad.Message)
	case err != nil:
		httpapi.WriteHandlerError(w, h.svc.logger, "save backup settings failed", err)
	default:
		h.svc.logger.InfoContext(r.Context(), "admin updated backup settings", "actorUserId", sessionUserID(r))
		h.writeStatus(w, r, http.StatusOK)
	}
}

func (h *HTTPHandlers) handleRun(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	err := h.svc.RunNow(sessionUserID(r))
	switch {
	case errors.Is(err, ErrUnavailable):
		httpapi.WriteError(w, http.StatusServiceUnavailable, "Backups are not available for an in-memory database")
	case errors.Is(err, ErrBusy):
		httpapi.WriteError(w, http.StatusConflict, "A backup is already running")
	case err != nil:
		httpapi.WriteHandlerError(w, h.svc.logger, "start backup failed", err)
	default:
		h.writeStatus(w, r, http.StatusAccepted)
	}
}

func sessionUserID(r *http.Request) string {
	if swu := httpapi.SessionFromContext(r.Context()); swu != nil {
		return swu.User.ID
	}
	return ""
}
