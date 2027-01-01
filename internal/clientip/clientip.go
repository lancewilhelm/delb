// Package clientip decides which address a request came from. Rate limits,
// sign-in logs, and session records all use this one answer.
package clientip

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

type contextKey struct{}

// ParseTrustedProxies reads a comma-separated list of IP addresses and CIDR
// ranges.
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(part); err == nil {
			// Peers are compared as plain IPv4, so an IPv4-mapped range must be too.
			if prefix.Addr().Is4In6() && prefix.Bits() >= 96 {
				prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
			}
			out = append(out, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address or CIDR range", part)
		}
		addr = addr.Unmap()
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

// Middleware resolves the client address once and stores it for From. It reads
// X-Forwarded-For only when the connection comes from a trusted proxy, because
// any client can send that header.
func Middleware(trusted []netip.Prefix, logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	var warnOnce sync.Once
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip, ignored := resolve(r, trusted)
			if ignored {
				warnOnce.Do(func() {
					logger.WarnContext(r.Context(), "Ignoring X-Forwarded-For from an address that is not a trusted proxy. If this is your reverse proxy, add it to DELB_TRUSTED_PROXIES; until then, everyone behind it shares one sign-in limit.", "peer", ip)
				})
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, ip)))
		})
	}
}

// From returns the address that Middleware resolved, or the peer address when
// the middleware did not run.
func From(r *http.Request) string {
	if ip, ok := r.Context().Value(contextKey{}).(string); ok {
		return ip
	}
	return peerAddress(r)
}

func resolve(r *http.Request, trusted []netip.Prefix) (ip string, ignoredHeader bool) {
	peer := peerAddress(r)
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if strings.TrimSpace(forwarded) == "" {
		return peer, false
	}
	addr, err := netip.ParseAddr(peer)
	if err != nil || !contains(trusted, addr) {
		return peer, true
	}
	// Each proxy appends the address it saw, so only the entries to the right
	// of the first untrusted address are reliable.
	hops := strings.Split(forwarded, ",")
	client := peer
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		hop = hop.Unmap()
		client = hop.String()
		if !contains(trusted, hop) {
			break
		}
	}
	return client, false
}

func contains(prefixes []netip.Prefix, addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func peerAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil || host == "" {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	return host
}
