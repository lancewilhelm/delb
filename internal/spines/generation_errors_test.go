package spines

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

func TestProviderTransportError(t *testing.T) {
	refused := errors.New("connection refused")
	for _, test := range []struct {
		name      string
		clientErr error
		err       error
		message   string
	}{
		{"client left", context.Canceled, context.Canceled, "closed the connection"},
		{"provider too slow", nil, fmt.Errorf("post: %w", context.DeadlineExceeded), "within 5 minutes"},
		{"provider unreachable", nil, refused, "could not reach ChatGPT"},
	} {
		got := providerTransportError(test.clientErr, test.err)
		var shown *httpapi.HTTPError
		if !errors.As(got, &shown) || !strings.Contains(shown.Message, test.message) {
			t.Errorf("%s: got %v, want a message with %q", test.name, got, test.message)
		}
		if !errors.Is(got, test.err) {
			t.Errorf("%s: the cause is missing from %v", test.name, got)
		}
	}
}
