package config

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("API_ENV", EnvTest)
	t.Setenv("API_DATABASE_URL", "postgres://u:p@localhost:5432/db?sslmode=disable")
	t.Setenv("API_JWT_SECRET", strings.Repeat("s", minJWTSecretLen))
}

func TestLoadDefaults(t *testing.T) {
	setRequired(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTP.Port != 8080 {
		t.Errorf("HTTP.Port = %d, want 8080", cfg.HTTP.Port)
	}
	if cfg.JWT.AccessTTL != 15*time.Minute {
		t.Errorf("JWT.AccessTTL = %v, want 15m", cfg.JWT.AccessTTL)
	}
	if cfg.JWT.RefreshTTL != 720*time.Hour {
		t.Errorf("JWT.RefreshTTL = %v, want 720h", cfg.JWT.RefreshTTL)
	}
	if cfg.HTTP.MaxBodyBytes != 1<<20 {
		t.Errorf("HTTP.MaxBodyBytes = %d, want 1 MiB", cfg.HTTP.MaxBodyBytes)
	}
	if cfg.HTTP.LoginRateLimitPerMinute != 10 {
		t.Errorf("HTTP.LoginRateLimitPerMinute = %d, want 10", cfg.HTTP.LoginRateLimitPerMinute)
	}
	if cfg.JWT.RefreshReuseGrace != 15*time.Second {
		t.Errorf("JWT.RefreshReuseGrace = %v, want 15s", cfg.JWT.RefreshReuseGrace)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if len(cfg.CORSOrigins) != 1 || cfg.CORSOrigins[0] != "http://localhost:5173" {
		t.Errorf("CORSOrigins = %v, want default localhost:5173", cfg.CORSOrigins)
	}
	if cfg.Notifications.DefaultChannel != "zalo_manual" {
		t.Errorf("Notifications.DefaultChannel = %q, want zalo_manual", cfg.Notifications.DefaultChannel)
	}
	if cfg.Notifications.MaxMessageLen != 1000 {
		t.Errorf("Notifications.MaxMessageLen = %d, want 1000", cfg.Notifications.MaxMessageLen)
	}
	if cfg.Notifications.PaceMinSeconds != 3 {
		t.Errorf("Notifications.PaceMinSeconds = %d, want 3", cfg.Notifications.PaceMinSeconds)
	}
	if cfg.Notifications.PaceMaxSeconds != 8 {
		t.Errorf("Notifications.PaceMaxSeconds = %d, want 8", cfg.Notifications.PaceMaxSeconds)
	}
	if cfg.Notifications.MaxRunSize != 50 {
		t.Errorf("Notifications.MaxRunSize = %d, want 50", cfg.Notifications.MaxRunSize)
	}
	if cfg.Onboarding.InviteTTL != 72*time.Hour {
		t.Errorf("Onboarding.InviteTTL = %v, want 72h", cfg.Onboarding.InviteTTL)
	}
	if cfg.Onboarding.ResetTTL != 48*time.Hour {
		t.Errorf("Onboarding.ResetTTL = %v, want 48h", cfg.Onboarding.ResetTTL)
	}
	if cfg.Onboarding.ResetCooldown != 15*time.Minute {
		t.Errorf("Onboarding.ResetCooldown = %v, want 15m", cfg.Onboarding.ResetCooldown)
	}
	if cfg.Audit.BufferSize != 1024 {
		t.Errorf("Audit.BufferSize = %d, want 1024", cfg.Audit.BufferSize)
	}
	if cfg.Audit.BatchSize != 100 {
		t.Errorf("Audit.BatchSize = %d, want 100", cfg.Audit.BatchSize)
	}
	if cfg.Audit.FlushInterval != time.Second {
		t.Errorf("Audit.FlushInterval = %v, want 1s", cfg.Audit.FlushInterval)
	}
	if cfg.Audit.DrainTimeout != 5*time.Second {
		t.Errorf("Audit.DrainTimeout = %v, want 5s", cfg.Audit.DrainTimeout)
	}
}

func TestAuditConfigErrors(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(t *testing.T)
		wantSub string
	}{
		{
			name:    "non-positive buffer",
			mutate:  func(t *testing.T) { t.Setenv("API_AUDIT_BUFFER_SIZE", "0") },
			wantSub: "API_AUDIT_BUFFER_SIZE",
		},
		{
			name:    "non-positive batch",
			mutate:  func(t *testing.T) { t.Setenv("API_AUDIT_BATCH_SIZE", "0") },
			wantSub: "API_AUDIT_BATCH_SIZE",
		},
		{
			// audit_logs has 13 insert parameters; batches above 4000 rows
			// would overflow postgres' 65535-parameter statement limit.
			name:    "batch above postgres param limit",
			mutate:  func(t *testing.T) { t.Setenv("API_AUDIT_BATCH_SIZE", "5000") },
			wantSub: "API_AUDIT_BATCH_SIZE",
		},
		{
			name:    "non-positive flush interval",
			mutate:  func(t *testing.T) { t.Setenv("API_AUDIT_FLUSH_INTERVAL", "0s") },
			wantSub: "API_AUDIT_FLUSH_INTERVAL",
		},
		{
			name:    "non-positive drain timeout",
			mutate:  func(t *testing.T) { t.Setenv("API_AUDIT_DRAIN_TIMEOUT", "-1s") },
			wantSub: "API_AUDIT_DRAIN_TIMEOUT",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			tc.mutate(t)
			_, err := Load()
			if err == nil {
				t.Fatalf("Load() error = nil, want error containing %q", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("Load() error = %q, want substring %q", err, tc.wantSub)
			}
		})
	}
}

// TestOnboardingConfigOverrides proves the three onboarding knobs parse from
// their env vars, and that an unparseable or non-positive TTL is fatal rather
// than silently minting dead links.
func TestOnboardingConfigOverrides(t *testing.T) {
	setRequired(t)
	t.Setenv("API_INVITE_TTL", "24h")
	t.Setenv("API_RESET_TTL", "1h")
	t.Setenv("API_RESET_COOLDOWN", "5m")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Onboarding.InviteTTL != 24*time.Hour {
		t.Errorf("Onboarding.InviteTTL = %v, want 24h", cfg.Onboarding.InviteTTL)
	}
	if cfg.Onboarding.ResetTTL != time.Hour {
		t.Errorf("Onboarding.ResetTTL = %v, want 1h", cfg.Onboarding.ResetTTL)
	}
	if cfg.Onboarding.ResetCooldown != 5*time.Minute {
		t.Errorf("Onboarding.ResetCooldown = %v, want 5m", cfg.Onboarding.ResetCooldown)
	}
}

func TestOnboardingConfigErrors(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(t *testing.T)
		wantSub string
	}{
		{
			// The env library raises the parse error under the Go field name
			// before our validation runs; either way the failure is fatal.
			name:    "unparseable invite ttl",
			mutate:  func(t *testing.T) { t.Setenv("API_INVITE_TTL", "notaduration") },
			wantSub: "InviteTTL",
		},
		{
			name:    "non-positive reset ttl",
			mutate:  func(t *testing.T) { t.Setenv("API_RESET_TTL", "0s") },
			wantSub: "API_RESET_TTL",
		},
		{
			name:    "negative cooldown",
			mutate:  func(t *testing.T) { t.Setenv("API_RESET_COOLDOWN", "-1m") },
			wantSub: "API_RESET_COOLDOWN",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			tc.mutate(t)
			_, err := Load()
			if err == nil {
				t.Fatalf("Load() error = nil, want error containing %q", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("Load() error = %q, want substring %q", err, tc.wantSub)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(t *testing.T)
		wantSub string
	}{
		{
			name:    "missing database url",
			mutate:  func(t *testing.T) { t.Setenv("API_DATABASE_URL", "") },
			wantSub: "API_DATABASE_URL",
		},
		{
			name:    "short jwt secret",
			mutate:  func(t *testing.T) { t.Setenv("API_JWT_SECRET", "short") },
			wantSub: "API_JWT_SECRET",
		},
		{
			name:    "invalid env",
			mutate:  func(t *testing.T) { t.Setenv("API_ENV", "staging") },
			wantSub: "API_ENV",
		},
		{
			name:    "zero body cap",
			mutate:  func(t *testing.T) { t.Setenv("API_HTTP_MAX_BODY_BYTES", "0") },
			wantSub: "API_HTTP_MAX_BODY_BYTES",
		},
		{
			name:    "zero login rate limit",
			mutate:  func(t *testing.T) { t.Setenv("API_HTTP_LOGIN_RATE_LIMIT_PER_MINUTE", "0") },
			wantSub: "API_HTTP_LOGIN_RATE_LIMIT_PER_MINUTE",
		},
		{
			name:    "negative login rate limit",
			mutate:  func(t *testing.T) { t.Setenv("API_HTTP_LOGIN_RATE_LIMIT_PER_MINUTE", "-5") },
			wantSub: "API_HTTP_LOGIN_RATE_LIMIT_PER_MINUTE",
		},
		{
			name:    "malformed trusted proxy",
			mutate:  func(t *testing.T) { t.Setenv("API_HTTP_TRUSTED_PROXIES", "10.0.0.0/8,abc") },
			wantSub: "API_HTTP_TRUSTED_PROXIES",
		},
		{
			name:    "negative refresh reuse grace",
			mutate:  func(t *testing.T) { t.Setenv("API_JWT_REFRESH_REUSE_GRACE", "-1s") },
			wantSub: "API_JWT_REFRESH_REUSE_GRACE",
		},
		{
			name:    "invalid log level",
			mutate:  func(t *testing.T) { t.Setenv("API_LOG_LEVEL", "verbose") },
			wantSub: "API_LOG_LEVEL",
		},
		{
			name:    "wildcard cors origin",
			mutate:  func(t *testing.T) { t.Setenv("API_CORS_ORIGINS", "*") },
			wantSub: "API_CORS_ORIGINS",
		},
		{
			name:    "malformed cors origin",
			mutate:  func(t *testing.T) { t.Setenv("API_CORS_ORIGINS", "http://ok.example,bad.example") },
			wantSub: "API_CORS_ORIGINS",
		},
		{
			name:    "zero send pace minimum",
			mutate:  func(t *testing.T) { t.Setenv("API_NOTIFICATIONS_PACE_MIN_SECONDS", "0") },
			wantSub: "API_NOTIFICATIONS_PACE_MIN_SECONDS",
		},
		{
			name: "pace minimum above maximum",
			mutate: func(t *testing.T) {
				t.Setenv("API_NOTIFICATIONS_PACE_MIN_SECONDS", "10")
				t.Setenv("API_NOTIFICATIONS_PACE_MAX_SECONDS", "5")
			},
			wantSub: "API_NOTIFICATIONS_PACE_MAX_SECONDS",
		},
		{
			name:    "zero run size cap",
			mutate:  func(t *testing.T) { t.Setenv("API_NOTIFICATIONS_MAX_RUN_SIZE", "0") },
			wantSub: "API_NOTIFICATIONS_MAX_RUN_SIZE",
		},
		{
			name: "missing zalo credential key in production",
			mutate: func(t *testing.T) {
				t.Setenv("API_ENV", EnvProduction)
			},
			wantSub: "API_ZALO_CRED_KEY",
		},
		{
			name: "short zalo credential key in production",
			mutate: func(t *testing.T) {
				t.Setenv("API_ENV", EnvProduction)
				t.Setenv("API_ZALO_CRED_KEY", "too-short")
			},
			wantSub: "API_ZALO_CRED_KEY",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			tc.mutate(t)

			_, err := Load()
			if err == nil {
				t.Fatal("Load() expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error %q does not mention %q", err, tc.wantSub)
			}
		})
	}
}

func TestParsesOverrides(t *testing.T) {
	setRequired(t)
	t.Setenv("API_HTTP_PORT", "9999")
	t.Setenv("API_CORS_ORIGINS", "https://a.example,https://b.example")
	t.Setenv("API_HTTP_TRUSTED_PROXIES", "10.0.0.0/8, 172.18.0.1")
	t.Setenv("API_HTTP_LOGIN_RATE_LIMIT_PER_MINUTE", "1000")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTP.Port != 9999 {
		t.Errorf("HTTP.Port = %d, want 9999", cfg.HTTP.Port)
	}
	if len(cfg.CORSOrigins) != 2 {
		t.Errorf("CORSOrigins = %v, want 2 entries", cfg.CORSOrigins)
	}
	if cfg.HTTP.LoginRateLimitPerMinute != 1000 {
		t.Errorf("HTTP.LoginRateLimitPerMinute = %d, want 1000", cfg.HTTP.LoginRateLimitPerMinute)
	}
	if want := []string{"10.0.0.0/8", "172.18.0.1"}; !slices.Equal(cfg.HTTP.TrustedProxies, want) {
		t.Errorf("HTTP.TrustedProxies = %v, want %v", cfg.HTTP.TrustedProxies, want)
	}
}

// TestTrustedProxiesEmptyTrustsNone proves the unset and blank forms of the
// variable both resolve to an empty list rather than one empty entry.
func TestTrustedProxiesEmptyTrustsNone(t *testing.T) {
	setRequired(t)
	for _, v := range []string{"", " , "} {
		t.Setenv("API_HTTP_TRUSTED_PROXIES", v)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() with %q: %v", v, err)
		}
		if len(cfg.HTTP.TrustedProxies) != 0 {
			t.Errorf("TrustedProxies with %q = %v, want empty", v, cfg.HTTP.TrustedProxies)
		}
	}
}

// TestZaloCredKeyDevFallback proves a development/test process still starts
// without a configured Zalo credential key — it gets a random per-process one.
// Every account linked under that key becomes unreadable on the next start,
// which is the intended development trade-off.
func TestZaloCredKeyDevFallback(t *testing.T) {
	setRequired(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Zalo.CredKey) < minZaloCredKeyLen {
		t.Errorf("Zalo.CredKey length = %d, want >= %d", len(cfg.Zalo.CredKey), minZaloCredKeyLen)
	}
}

// TestZaloCredKeyDecodesConfiguredValue proves both documented encodings
// decode to a usable key rather than silently falling back to a random one —
// a fallback in production would orphan every linked account.
func TestZaloCredKeyDecodesConfiguredValue(t *testing.T) {
	want := strings.Repeat("k", minZaloCredKeyLen)
	cases := []struct {
		name string
		raw  string
	}{
		{"hex", hex.EncodeToString([]byte(want))},
		{"base64", base64.StdEncoding.EncodeToString([]byte(want))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("API_ZALO_CRED_KEY", tc.raw)

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if string(cfg.Zalo.CredKey) != want {
				t.Errorf("Zalo.CredKey = %q, want the decoded configured key", cfg.Zalo.CredKey)
			}
		})
	}
}

// TestZaloCredKeyIsStableAcrossLoads proves a configured key decodes to the
// same bytes every start: rotating it silently would make every stored
// credential undecryptable, so the value must never drift.
func TestZaloCredKeyIsStableAcrossLoads(t *testing.T) {
	setRequired(t)
	t.Setenv("API_ZALO_CRED_KEY", hex.EncodeToString([]byte(strings.Repeat("z", minZaloCredKeyLen))))

	first, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	second, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !bytes.Equal(first.Zalo.CredKey, second.Zalo.CredKey) {
		t.Error("Zalo.CredKey differs between loads of the same configuration")
	}
}
