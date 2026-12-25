package config

import (
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/lancewilhelm/delb/internal/clientip"
	"github.com/lancewilhelm/delb/internal/logging"
)

// DefaultDevSecret matches Better Auth's built-in development fallback so the
// Go server and Nitro share the same signing key during local development if
// neither BETTER_AUTH_SECRET nor AUTH_SECRET is set.
const DefaultDevSecret = "better-auth-secret-12345678901234567890"

// ExampleSecret is the placeholder in the Docker Compose example. Production
// refuses it, because anyone who reads the docs knows it.
const ExampleSecret = "replace-with-a-random-32-byte-secret"

// RecommendedSecretLength is the shortest secret that can also encrypt
// stored credentials (see internal/secretbox).
const RecommendedSecretLength = 32

const (
	DefaultCodexAuthURL = "https://auth.openai.com"
	DefaultCodexAPIURL  = "https://chatgpt.com"
)

type Config struct {
	Host             string
	Port             string
	DatabaseURL      string
	LibraryDir       string
	AuthSecret       string
	AuthURL          string
	TrustedOrigins   []string
	TrustedProxies   []netip.Prefix
	UpstreamURL      string
	CodexAuthURL     string
	CodexAPIURL      string
	GoogleTestURL    string
	LogLevel         slog.Level
	LogFormat        logging.Format
	LogDir           string
	LogMaxFileBytes  int64
	LogMaxFiles      int
	LogMaxTotalBytes int64
	IsProduction     bool
	AutoMigrate      bool
	// Warnings are problems that do not stop the server. main logs them
	// once the logger is ready.
	Warnings []string
}

func Load() (Config, error) {
	nodeEnv := strings.TrimSpace(os.Getenv("NODE_ENV"))
	isProd := strings.EqualFold(nodeEnv, "production")

	host := resolveHost()
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "3000"
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		databaseURL = "file:./data/delb.db"
	}

	secret := strings.TrimSpace(os.Getenv("BETTER_AUTH_SECRET"))
	if secret == "" {
		secret = strings.TrimSpace(os.Getenv("AUTH_SECRET"))
	}
	if secret == "" {
		if isProd {
			return Config{}, fmt.Errorf("BETTER_AUTH_SECRET must be set in production")
		}
		secret = DefaultDevSecret
	} else if isProd && secret == DefaultDevSecret {
		return Config{}, fmt.Errorf("BETTER_AUTH_SECRET must not use the default development secret in production")
	} else if isProd && secret == ExampleSecret {
		return Config{}, fmt.Errorf("BETTER_AUTH_SECRET is still the placeholder from the Docker Compose example; replace it with the output of `openssl rand -hex 32`")
	}
	var warnings []string
	if isProd && len(secret) < RecommendedSecretLength {
		warnings = append(warnings, fmt.Sprintf("BETTER_AUTH_SECRET is shorter than %d characters. Send to Kindle email and spine generation cannot store their credentials until you replace it with the output of `openssl rand -hex 32`. Changing the secret signs everyone out.", RecommendedSecretLength))
	}

	authURL := strings.TrimRight(strings.TrimSpace(os.Getenv("BETTER_AUTH_URL")), "/")
	var trustedOrigins []string
	if raw := strings.TrimSpace(os.Getenv("BETTER_AUTH_TRUSTED_ORIGINS")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimRight(strings.TrimSpace(part), "/"); trimmed != "" {
				trustedOrigins = append(trustedOrigins, trimmed)
			}
		}
	}

	trustedProxies, err := clientip.ParseTrustedProxies(os.Getenv("DELB_TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid DELB_TRUSTED_PROXIES: %w", err)
	}

	// httpURL reads an http(s) URL from key without trailing slashes, or
	// fallback when key is unset. urlErr keeps the first invalid URL.
	var urlErr error
	httpURL := func(key, fallback string) string {
		raw := strings.TrimRight(strings.TrimSpace(os.Getenv(key)), "/")
		if raw == "" {
			return fallback
		}
		if u, err := url.Parse(raw); urlErr == nil && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "") {
			urlErr = fmt.Errorf("invalid %s %q", key, raw)
		}
		return raw
	}
	upstreamURL := httpURL("DELB_UPSTREAM_URL", "")
	codexAuthURL := httpURL("DELB_CODEX_AUTH_URL", DefaultCodexAuthURL)
	codexAPIURL := httpURL("DELB_CODEX_API_URL", DefaultCodexAPIURL)
	// DELB_TEST_GOOGLE_URL points Gmail connections at a fake Google for tests
	// and the verification demo. Production leaves it unset.
	googleTestURL := httpURL("DELB_TEST_GOOGLE_URL", "")
	if urlErr != nil {
		return Config{}, urlErr
	}

	autoMigrate := !slices.Contains([]string{"false", "0", "no"}, strings.ToLower(strings.TrimSpace(os.Getenv("DELB_AUTO_MIGRATE"))))

	libraryDir := strings.TrimSpace(os.Getenv("DELB_LIBRARY_DIR"))
	if libraryDir == "" {
		libraryDir = "library"
	}
	absLibraryDir, err := filepath.Abs(libraryDir)
	if err != nil {
		return Config{}, fmt.Errorf("resolve library directory %q: %w", libraryDir, err)
	}

	logDir := strings.TrimSpace(os.Getenv("DELB_LOG_DIR"))
	if logDir != "" {
		absLogDir, err := filepath.Abs(logDir)
		if err != nil {
			return Config{}, fmt.Errorf("resolve log directory %q: %w", logDir, err)
		}
		logDir = absLogDir
	}

	return Config{
		Host:             host,
		Port:             port,
		DatabaseURL:      databaseURL,
		LibraryDir:       absLibraryDir,
		AuthSecret:       secret,
		AuthURL:          authURL,
		TrustedOrigins:   trustedOrigins,
		TrustedProxies:   trustedProxies,
		UpstreamURL:      upstreamURL,
		CodexAuthURL:     codexAuthURL,
		CodexAPIURL:      codexAPIURL,
		GoogleTestURL:    googleTestURL,
		LogLevel:         parseLogLevel(os.Getenv("LOG_LEVEL")),
		LogFormat:        logging.ParseFormat(os.Getenv("LOG_FORMAT")),
		LogDir:           logDir,
		LogMaxFileBytes:  parsePositive(os.Getenv("DELB_LOG_MAX_FILE_BYTES"), logging.DefaultMaxFileBytes),
		LogMaxFiles:      parsePositive(os.Getenv("DELB_LOG_MAX_FILES"), logging.DefaultMaxFiles),
		LogMaxTotalBytes: parsePositive(os.Getenv("DELB_LOG_MAX_TOTAL_BYTES"), logging.DefaultMaxTotalBytes),
		IsProduction:     isProd,
		AutoMigrate:      autoMigrate,
		Warnings:         warnings,
	}, nil
}

func (c Config) ListenAddr() string {
	return c.Host + ":" + c.Port
}

func resolveHost() string {
	if h := strings.TrimSpace(os.Getenv("HOST")); h != "" {
		return h
	}
	if h := strings.TrimSpace(os.Getenv("HOSTNAME")); h != "" {
		switch h {
		case "0.0.0.0", "127.0.0.1", "localhost", "::", "::1":
			return h
		}
	}
	// Empty host binds dual-stack (":PORT") so both IPv4 127.0.0.1 and IPv6 ::1
	// localhost requests work seamlessly.
	return ""
}

func parseLogLevel(raw string) slog.Level {
	lvl, err := logging.ParseLevel(raw)
	if err != nil {
		return slog.LevelInfo
	}
	return lvl
}

func parsePositive[T int | int64](raw string, fallback T) T {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 || int64(T(n)) != n {
		return fallback
	}
	return T(n)
}
