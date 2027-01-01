package clientip

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientAddress(t *testing.T) {
	for _, tc := range []struct {
		name, trusted, peer, want string
		forwarded                 []string
	}{
		{name: "no header", peer: "203.0.113.9:4000", want: "203.0.113.9"},
		{name: "header from an untrusted peer", peer: "203.0.113.9:4000", forwarded: []string{"198.51.100.1"}, want: "203.0.113.9"},
		{name: "private peers are not trusted by default", peer: "172.17.0.1:4000", forwarded: []string{"198.51.100.1"}, want: "172.17.0.1"},
		{name: "trusted proxy", trusted: "172.16.0.0/12", peer: "172.17.0.1:4000", forwarded: []string{"198.51.100.1"}, want: "198.51.100.1"},
		{name: "client cannot prepend an address", trusted: "10.0.0.2", peer: "10.0.0.2:4000", forwarded: []string{"192.0.2.66, 198.51.100.1"}, want: "198.51.100.1"},
		{name: "chained trusted proxies", trusted: "10.0.0.0/8", peer: "10.0.0.2:4000", forwarded: []string{"192.0.2.66, 198.51.100.1", "10.0.0.3"}, want: "198.51.100.1"},
		{name: "malformed nearest hop", trusted: "10.0.0.2", peer: "10.0.0.2:4000", forwarded: []string{"198.51.100.1, unknown"}, want: "10.0.0.2"},
		{name: "IPv4-mapped peer", trusted: "10.0.0.2", peer: "[::ffff:10.0.0.2]:4000", forwarded: []string{"198.51.100.1"}, want: "198.51.100.1"},
		{name: "IPv4-mapped range, plain peer", trusted: "::ffff:192.0.2.0/120", peer: "192.0.2.42:4000", forwarded: []string{"198.51.100.1"}, want: "198.51.100.1"},
		{name: "IPv4-mapped range, mapped peer", trusted: "::ffff:192.0.2.0/120", peer: "[::ffff:192.0.2.42]:4000", forwarded: []string{"198.51.100.1"}, want: "198.51.100.1"},
		{name: "peer outside an IPv4-mapped range", trusted: "::ffff:192.0.2.0/120", peer: "192.0.3.42:4000", forwarded: []string{"198.51.100.1"}, want: "192.0.3.42"},
		{name: "IPv6 proxy", trusted: "fd00::/8", peer: "[fd00::2]:4000", forwarded: []string{"2001:db8::1"}, want: "2001:db8::1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trusted, err := ParseTrustedProxies(tc.trusted)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.peer
			for _, value := range tc.forwarded {
				req.Header.Add("X-Forwarded-For", value)
			}
			var got string
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = From(r) })
			Middleware(trusted, slog.New(slog.DiscardHandler))(next).ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want {
				t.Fatalf("client address = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUntrustedProxyWarnsOnce(t *testing.T) {
	var logs bytes.Buffer
	handler := Middleware(nil, slog.New(slog.NewTextHandler(&logs, nil)))(http.NotFoundHandler())
	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-For", "198.51.100.1")
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
	if n := strings.Count(logs.String(), "DELB_TRUSTED_PROXIES"); n != 1 {
		t.Fatalf("warnings = %d, want 1: %s", n, logs.String())
	}
}

func TestParseTrustedProxiesRejectsNames(t *testing.T) {
	if _, err := ParseTrustedProxies("10.0.0.1, proxy.example.invalid"); err == nil {
		t.Fatal("a host name must be rejected")
	}
}
