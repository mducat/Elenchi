// Package config loads process configuration from environment variables.
// Secrets (API keys, DB passwords) come from the environment / a secret store and
// are never logged (§12.7).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL    string
	HTTPAddr       string
	AllowedOrigins []string
	AuthMode       string // "dev" (trusted handle header, local only) or "oidc"

	// OIDC login (AuthMode "oidc"). The API runs the authorization-code flow with
	// PKCE itself and keeps sessions server-side (HttpOnly cookie).
	OIDCIssuer       string
	OIDCDiscovery    string // where the API reaches the provider, when not at the issuer URL
	OIDCPrompt       string // "login": the provider asks for the password at each sign-in
	OIDCClientID     string
	OIDCClientSecret string
	OIDCScopes       []string
	PublicURL        string        // origin the browser uses, e.g. http://localhost:5173
	SessionSecret    []byte        // signs the short-lived login-flow cookie
	SessionTTL       time.Duration // sliding session lifetime
	CookieSecure     bool
	LogLevel         string

	// Who may validate others' arguments and objections, and judge answers (ADR-007):
	//   open      — any signed-in participant but the author (default; fine for testing)
	//   trusted   — reviewers, moderators, admins, and participants whose account is at
	//               least ReviewMinAccountAge old and who wrote ReviewMinStatements statements
	//   reviewers — only users with the REVIEWER, MODERATOR or ADMIN role
	ReviewPolicy        string
	ReviewMinAccountAge time.Duration
	ReviewMinStatements int
	// Handles promoted to ADMIN when they sign in (bootstraps role management).
	AdminHandles []string

	// Write rate limit per user (anti-brigading, §10.7).
	WritesPerMinute int
	WriteBurst      int

	// Worker
	WorkerConcurrency int
	JobTimeout        time.Duration
	LeaseTimeout      time.Duration
	PollInterval      time.Duration

	// Extraction (§6).
	RedactPII bool // mask emails and phone numbers first
	// Kill switch for automated processing (§12.10).
	ExtractionEnabled bool

	AGEProjection bool

	DOILookup bool // ask Crossref what a publication is
	PageCopy  bool // copy a public page into a private debate, for a member

	// Observability (§12.9).
	MetricsEnabled    bool   // serve /metrics on the API
	MetricsToken      string // when set, scrapers must send it as a bearer token
	WorkerMetricsAddr string // worker's /metrics listener, e.g. :9091 ("" = off)

	EnvFile string // .env file that was loaded, if any (logged at startup)
}

// DefaultDatabaseURL targets the docker-compose database. It is published on host
// port 5433 (not 5432) so it cannot collide with a PostgreSQL installed natively on
// the machine; 127.0.0.1 avoids "localhost" resolving to IPv6 (::1) first.
const DefaultDatabaseURL = "postgres://elenchi:elenchi@127.0.0.1:5433/elenchi?sslmode=disable"

// DatabaseURL loads .env (if any) and returns DATABASE_URL or the default.
// Used by tools such as cmd/migrate that do not need the full configuration.
func DatabaseURL() string {
	loadDotEnv()
	return env("DATABASE_URL", DefaultDatabaseURL)
}

func Load() (Config, error) {
	envFile := loadDotEnv()
	c := Config{
		EnvFile:             envFile,
		DatabaseURL:         env("DATABASE_URL", DefaultDatabaseURL),
		AllowedOrigins:      split(env("ELENCHI_ALLOWED_ORIGINS", "http://localhost:5173")),
		AuthMode:            env("ELENCHI_AUTH_MODE", "dev"),
		OIDCIssuer:          os.Getenv("ELENCHI_OIDC_ISSUER"),
		OIDCDiscovery:       os.Getenv("ELENCHI_OIDC_DISCOVERY_URL"),
		OIDCPrompt:          os.Getenv("ELENCHI_OIDC_PROMPT"),
		OIDCClientID:        os.Getenv("ELENCHI_OIDC_CLIENT_ID"),
		OIDCClientSecret:    os.Getenv("ELENCHI_OIDC_CLIENT_SECRET"),
		OIDCScopes:          strings.Fields(env("ELENCHI_OIDC_SCOPES", "openid profile")),
		PublicURL:           strings.TrimRight(env("ELENCHI_PUBLIC_URL", "http://localhost:5173"), "/"),
		SessionSecret:       []byte(os.Getenv("ELENCHI_SESSION_SECRET")),
		SessionTTL:          envDur("ELENCHI_SESSION_TTL", 14*24*time.Hour),
		LogLevel:            env("ELENCHI_LOG_LEVEL", "info"),
		ReviewPolicy:        env("ELENCHI_REVIEW_POLICY", "open"),
		ReviewMinAccountAge: envDur("ELENCHI_REVIEW_MIN_ACCOUNT_AGE", 7*24*time.Hour),
		ReviewMinStatements: envInt("ELENCHI_REVIEW_MIN_STATEMENTS", 5),
		AdminHandles:        split(strings.ToLower(os.Getenv("ELENCHI_ADMIN_HANDLES"))),
		WritesPerMinute:     envInt("ELENCHI_WRITES_PER_MINUTE", 60),
		WriteBurst:          envInt("ELENCHI_WRITE_BURST", 20),
		WorkerConcurrency:   envInt("ELENCHI_WORKER_CONCURRENCY", 4),
		JobTimeout:          envDur("ELENCHI_JOB_TIMEOUT", 2*time.Minute),
		LeaseTimeout:        envDur("ELENCHI_LEASE_TIMEOUT", 10*time.Minute),
		PollInterval:        envDur("ELENCHI_POLL_INTERVAL", time.Second),
		RedactPII:           envBool("ELENCHI_REDACT_PII", true),
		ExtractionEnabled:   envBool("ELENCHI_EXTRACTION_ENABLED", true),
		AGEProjection:       envBool("ELENCHI_AGE_PROJECTION", false),
		DOILookup:           envBool("ELENCHI_DOI_LOOKUP", true),
		PageCopy:            envBool("ELENCHI_PAGE_COPY", true),
		MetricsEnabled:      envBool("ELENCHI_METRICS_ENABLED", true),
		MetricsToken:        os.Getenv("ELENCHI_METRICS_TOKEN"),
		WorkerMetricsAddr:   os.Getenv("ELENCHI_WORKER_METRICS_ADDR"),
	}
	// Without passwords, only this machine is served unless an address says otherwise.
	addr := ":8080"
	if c.AuthMode == "dev" {
		addr = "127.0.0.1:8080"
	}
	c.HTTPAddr = env("ELENCHI_HTTP_ADDR", addr)
	c.CookieSecure = envBool("ELENCHI_COOKIE_SECURE", strings.HasPrefix(c.PublicURL, "https://"))
	switch c.AuthMode {
	case "dev":
	case "oidc":
		var missing []string
		for k, v := range map[string]string{"ELENCHI_OIDC_ISSUER": c.OIDCIssuer, "ELENCHI_OIDC_CLIENT_ID": c.OIDCClientID} {
			if v == "" {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			return c, fmt.Errorf("ELENCHI_AUTH_MODE=oidc requires %s", strings.Join(missing, ", "))
		}
		if len(c.SessionSecret) < 32 {
			return c, fmt.Errorf("ELENCHI_AUTH_MODE=oidc requires ELENCHI_SESSION_SECRET of at least 32 characters")
		}
	default:
		return c, fmt.Errorf("ELENCHI_AUTH_MODE=%q: expected dev or oidc", c.AuthMode)
	}
	switch c.ReviewPolicy {
	case "open", "trusted", "reviewers":
	default:
		return c, fmt.Errorf("ELENCHI_REVIEW_POLICY=%q: expected open, trusted or reviewers", c.ReviewPolicy)
	}
	return c, nil
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func envDur(k string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
