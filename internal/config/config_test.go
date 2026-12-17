package config_test

import (
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/config"
	"github.com/lancewilhelm/delb/internal/logging"
)

func TestConfigLoadDefaultsAndValidation(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("HOST", "")
	t.Setenv("HOSTNAME", "MyMac.local")
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("BETTER_AUTH_SECRET", "")
	t.Setenv("AUTH_SECRET", "")
	t.Setenv("BETTER_AUTH_URL", "http://localhost:3000/")
	t.Setenv("BETTER_AUTH_TRUSTED_ORIGINS", "http://localhost:3000, https://books.example.com/")
	t.Setenv("DELB_UPSTREAM_URL", "http://127.0.0.1:3001/")
	t.Setenv("DELB_CODEX_AUTH_URL", "")
	t.Setenv("DELB_CODEX_API_URL", "")
	t.Setenv("DELB_AUTO_MIGRATE", "")
	t.Setenv("DELB_TEST_GOOGLE_URL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load dev defaults: %v", err)
	}
	if cfg.CodexAuthURL != config.DefaultCodexAuthURL || cfg.CodexAPIURL != config.DefaultCodexAPIURL {
		t.Fatalf("Codex defaults = %q / %q", cfg.CodexAuthURL, cfg.CodexAPIURL)
	}
	if cfg.ListenAddr() != ":3000" {
		t.Fatalf("ListenAddr = %q, want :3000", cfg.ListenAddr())
	}
	if cfg.AuthSecret != config.DefaultDevSecret {
		t.Fatalf("dev fallback secret mismatch")
	}
	if cfg.AuthURL != "http://localhost:3000" {
		t.Fatalf("AuthURL = %q", cfg.AuthURL)
	}
	if len(cfg.TrustedOrigins) != 2 || cfg.TrustedOrigins[1] != "https://books.example.com" {
		t.Fatalf("TrustedOrigins = %v", cfg.TrustedOrigins)
	}
	if cfg.UpstreamURL != "http://127.0.0.1:3001" {
		t.Fatalf("UpstreamURL = %q", cfg.UpstreamURL)
	}
	if !cfg.AutoMigrate {
		t.Fatalf("AutoMigrate should default true")
	}

	// Production requires explicit non-default secret.
	t.Setenv("NODE_ENV", "production")
	if _, err := config.Load(); err == nil {
		t.Fatalf("expected error in production without BETTER_AUTH_SECRET")
	}
	t.Setenv("BETTER_AUTH_SECRET", config.DefaultDevSecret)
	if _, err := config.Load(); err == nil {
		t.Fatalf("expected error in production with default dev secret")
	}
	t.Setenv("BETTER_AUTH_SECRET", config.ExampleSecret)
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("expected the Compose example's placeholder secret to be refused, got %v", err)
	}
	t.Setenv("BETTER_AUTH_SECRET", "short-secret")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("a short secret should still start the server: %v", err)
	}
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], "shorter than 32 characters") {
		t.Fatalf("Warnings = %q, want one short-secret warning", cfg.Warnings)
	}
	t.Setenv("BETTER_AUTH_SECRET", "prod-secret-0123456789abcdef0123456789abcdef")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("expected success in production with strong secret: %v", err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("Warnings = %q, want none for a strong secret", cfg.Warnings)
	}

	// Custom Codex provider URLs validate scheme and trim trailing slash.
	t.Setenv("DELB_CODEX_AUTH_URL", "http://127.0.0.1:9999/")
	t.Setenv("DELB_CODEX_API_URL", "http://127.0.0.1:9998/")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("custom codex URLs: %v", err)
	}
	if cfg.CodexAuthURL != "http://127.0.0.1:9999" || cfg.CodexAPIURL != "http://127.0.0.1:9998" {
		t.Fatalf("custom codex URLs = %q / %q", cfg.CodexAuthURL, cfg.CodexAPIURL)
	}
	t.Setenv("DELB_CODEX_API_URL", "ftp://invalid.example")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error for invalid DELB_CODEX_API_URL scheme")
	}
	t.Setenv("DELB_CODEX_API_URL", "")

	t.Setenv("DELB_TEST_GOOGLE_URL", "http://127.0.0.1:9997/")
	if cfg, err = config.Load(); err != nil || cfg.GoogleTestURL != "http://127.0.0.1:9997" {
		t.Fatalf("DELB_TEST_GOOGLE_URL = %q, %v", cfg.GoogleTestURL, err)
	}
	t.Setenv("DELB_TEST_GOOGLE_URL", "google.example")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error for a DELB_TEST_GOOGLE_URL without a scheme")
	}
}

func TestConfigURLErrorsAutoMigrateAndLogLimits(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("BETTER_AUTH_SECRET", "")
	t.Setenv("AUTH_SECRET", "")
	t.Setenv("DELB_UPSTREAM_URL", "")
	t.Setenv("DELB_CODEX_AUTH_URL", "")
	t.Setenv("DELB_CODEX_API_URL", "")
	t.Setenv("DELB_TEST_GOOGLE_URL", "")

	// The first invalid URL in load order is reported.
	t.Setenv("DELB_CODEX_AUTH_URL", "mailto:x@example.invalid")
	t.Setenv("DELB_TEST_GOOGLE_URL", "google.example")
	if _, err := config.Load(); err == nil || err.Error() != `invalid DELB_CODEX_AUTH_URL "mailto:x@example.invalid"` {
		t.Fatalf("codex auth URL error = %v", err)
	}
	t.Setenv("DELB_UPSTREAM_URL", "http:///")
	if _, err := config.Load(); err == nil || err.Error() != `invalid DELB_UPSTREAM_URL "http:"` {
		t.Fatalf("upstream URL error = %v", err)
	}
	t.Setenv("DELB_UPSTREAM_URL", "")
	t.Setenv("DELB_CODEX_AUTH_URL", "")
	t.Setenv("DELB_TEST_GOOGLE_URL", "")

	for raw, want := range map[string]bool{"": true, "No": false, " FALSE ": false, "0": false, "off": true, "yes": true} {
		t.Setenv("DELB_AUTO_MIGRATE", raw)
		if cfg, err := config.Load(); err != nil || cfg.AutoMigrate != want {
			t.Errorf("DELB_AUTO_MIGRATE=%q AutoMigrate = %v, %v; want %v", raw, cfg.AutoMigrate, err, want)
		}
	}

	t.Setenv("DELB_LOG_MAX_FILE_BYTES", " 4096 ")
	t.Setenv("DELB_LOG_MAX_FILES", "-2")
	t.Setenv("DELB_LOG_MAX_TOTAL_BYTES", "lots")
	cfg, err := config.Load()
	if err != nil || cfg.LogMaxFileBytes != 4096 || cfg.LogMaxFiles != logging.DefaultMaxFiles || cfg.LogMaxTotalBytes != logging.DefaultMaxTotalBytes {
		t.Fatalf("log limits = %d/%d/%d, %v", cfg.LogMaxFileBytes, cfg.LogMaxFiles, cfg.LogMaxTotalBytes, err)
	}
	t.Setenv("DELB_LOG_MAX_FILES", "7")
	t.Setenv("DELB_LOG_MAX_FILE_BYTES", "0")
	if cfg, err = config.Load(); err != nil || cfg.LogMaxFiles != 7 || cfg.LogMaxFileBytes != logging.DefaultMaxFileBytes {
		t.Fatalf("log limits = %d/%d, %v", cfg.LogMaxFiles, cfg.LogMaxFileBytes, err)
	}
}
