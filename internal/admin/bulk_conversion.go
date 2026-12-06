package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

func (s *Service) checkConversionCandidates(ctx context.Context, userID string, sampleLimit int) (healthCheckResult, error) {
	count, candidates, err := books.InspectConversionCandidates(ctx, s.db, userID, sampleLimit)
	if err != nil {
		return healthCheckResult{}, err
	}
	check := healthCheckResult{
		ID:      "books.convertible-without-epub",
		Name:    "MOBI or AZW3 books without an EPUB",
		Status:  healthOK,
		Message: "No MOBI or AZW3 books are missing an EPUB",
		Meta:    map[string]any{"count": count},
	}
	if count > 0 {
		check.Status = healthWarn
		check.Message = fmt.Sprintf("%d books have a MOBI or AZW3 file and no EPUB", count)
		if count == 1 {
			check.Message = "1 book has a MOBI or AZW3 file and no EPUB"
		}
		check.HowToFix = "Use Convert MOBI/AZW3 to EPUB to queue conversions in the background."
	}
	for _, candidate := range candidates {
		check.Sample = append(check.Sample, map[string]any{"id": candidate.ID, "title": candidate.Title})
	}
	return check, nil
}

func (s *Service) handleAdminConvertEPUB(w http.ResponseWriter, r *http.Request) {
	swu, ok := s.requireAdminOrOwner(w, r)
	if !ok {
		return
	}
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if s.books == nil {
		httpapi.WriteError(w, http.StatusInternalServerError, "Books service is not configured")
		return
	}
	var body map[string]json.RawMessage
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	if len(body) > 0 {
		httpapi.WriteError(w, http.StatusBadRequest, "Expected an empty JSON object")
		return
	}

	result, err := s.books.QueueEPUBBackfill(r.Context(), swu.User.ID)
	if err != nil {
		s.writeErr(w, "admin EPUB backfill enqueue failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": result})
}
