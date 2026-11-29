package auth

import "net/http"

// SignInForm shares the rate limit, credentials, and session cookie with the JSON sign-in API.
func (s *Service) SignInForm(w http.ResponseWriter, r *http.Request) *APIError {
	if err := s.rateLimitError(w, r, "sign-in"); err != nil {
		return err
	}
	// A cross-site HTML form can submit without a cookie or Fetch Metadata.
	if r.Header.Get("Origin") == "" && r.Header.Get("Referer") == "" {
		return &APIError{Status: http.StatusForbidden, Message: "Missing sign-in origin"}
	}
	if err := s.ValidateCSRF(r); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		return &APIError{Status: http.StatusBadRequest, Message: "Invalid sign-in form"}
	}
	_, err := s.signInWithPassword(w, r, r.PostForm.Get("email"), r.PostForm.Get("password"))
	return err
}
