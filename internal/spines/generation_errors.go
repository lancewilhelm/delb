package spines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

const (
	spineGenerationTimeout  = 5 * time.Minute
	maxLoggedProviderReason = 500

	unusableProviderImageMsg = "ChatGPT answered without a usable image. Try again."
)

// generationFailure answers a failed spine generation and logs why it failed.
// The person sees only the message of the wrapped *HTTPError. The log also gets
// the step and the underlying cause.
type generationFailure struct {
	w      http.ResponseWriter
	r      *http.Request
	logger *slog.Logger
	bookID string
	userID string
	start  time.Time
}

func (f generationFailure) write(step string, err error) {
	var httpErr *httpapi.HTTPError
	if !errors.As(err, &httpErr) {
		httpErr = httpapi.NewError(http.StatusInternalServerError, "Delb had an internal error while generating the spine. Ask an administrator to check the server log.")
	}
	level := slog.LevelWarn
	if httpErr.Status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	f.logger.Log(f.r.Context(), level, "spine generation failed",
		"step", step,
		"bookId", f.bookID,
		"userId", f.userID,
		"status", httpErr.Status,
		"durationMs", time.Since(f.start).Milliseconds(),
		"error", err,
	)
	httpapi.WriteErrorWithData(f.w, httpErr.Status, httpErr.Message, httpErr.Data)
}

// withCause attaches a cause for the log to an error that a person may see.
func withCause(status int, message string, cause error) error {
	return causedBy(httpapi.NewError(status, message), cause)
}

func causedBy(shown *httpapi.HTTPError, cause error) error {
	if cause == nil {
		return shown
	}
	return fmt.Errorf("%w (cause: %w)", shown, cause)
}

// Provider failures use 503 rather than 502 or 504. A reverse proxy uses those
// two for its own failures and may replace the body, which holds the reason.
func providerFailure(message string, cause error) error {
	return withCause(http.StatusServiceUnavailable, message, cause)
}

// providerTransportError explains a request that got no complete answer.
// clientErr is the incoming request's context error.
func providerTransportError(clientErr, err error) error {
	switch {
	case clientErr != nil:
		return providerFailure("The browser or a reverse proxy closed the connection before ChatGPT finished.", err)
	case errors.Is(err, context.DeadlineExceeded):
		return providerFailure("ChatGPT did not finish the spine within 5 minutes. Try again.", err)
	default:
		return providerFailure("Delb could not reach ChatGPT. Check the server's internet connection, then try again.", err)
	}
}

// providerStatusError explains a non-2xx answer. The provider's own words go
// only to the log, because they can name the connected account.
func providerStatusError(status int, contentType string, body []byte) error {
	code, reason := providerReason(body)
	cause := fmt.Errorf("provider status %d, content type %q, code %q, message %q", status, contentType, code, reason)

	var message string
	switch {
	case strings.Contains(code, "moderation") || strings.Contains(code, "content_policy"):
		message = "ChatGPT's safety system rejected the cover, the reference spines, or the instructions. Change them, then try again."
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		message = fmt.Sprintf("ChatGPT rejected this request (HTTP %d). Ask an administrator to reconnect or check whether the account supports Codex image generation.", status)
	case status == http.StatusTooManyRequests:
		message = "ChatGPT reached a usage limit. Try again later."
	case status >= http.StatusInternalServerError:
		message = fmt.Sprintf("ChatGPT had a problem on its side (HTTP %d). Try again later.", status)
	default:
		message = fmt.Sprintf("ChatGPT did not accept this request (HTTP %d). The connected account may not support this experimental feature. An administrator can find the reason in the server log.", status)
	}
	return providerFailure(message, cause)
}

// providerReason reads the error code and message from the shapes that the
// provider uses: {"error": {"code", "type", "message"}} and {"detail": "..."}.
func providerReason(body []byte) (code, reason string) {
	var parsed struct {
		Error  json.RawMessage `json:"error"`
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return "", ""
	}
	var fields struct {
		Code    any    `json:"code"`
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if json.Unmarshal(parsed.Error, &fields) == nil {
		code, _ = fields.Code.(string)
		if code == "" {
			code = fields.Type
		}
		reason = fields.Message
	}
	if reason == "" {
		_ = json.Unmarshal(parsed.Detail, &reason)
	}
	return truncateReason(code), truncateReason(reason)
}

func truncateReason(s string) string {
	if runes := []rune(s); len(runes) > maxLoggedProviderReason {
		return string(runes[:maxLoggedProviderReason]) + "…"
	}
	return s
}
