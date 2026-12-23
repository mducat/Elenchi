// Package config loads process configuration from environment variables.
// Secrets (API keys, DB passwords) come from the environment / a secret store and
// are never logged or sent to the LLM (§12.7).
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

	// LLM extraction (§6). Provider "heuristic" (offline rules, default), "anthropic"
	// (Claude API) or "local" (any OpenAI-compatible server: Ollama, LM Studio…).
	LLMProvider    string
	LLMModel       string
	LLMAPIKey      string
	LLMBaseURL     string
	LLMConcurrency int
	RedactPII      bool

	LocalLLMURL       string // OpenAI-compatible base URL, e.g. http://localhost:11434/v1
	LocalLLMModel     string
	LocalLLMAPIKey    string
	LocalLLMJSONMode  string // schema | object | none
	LocalLLMMaxTokens int
	// Kill switch for automated processing (§12.10).
	ExtractionEnabled bool

	AGEProjection bool

	// Observability (§12.9).
	MetricsEnabled    bool               // serve /metrics on the API
	MetricsToken      string             // when set, scrapers must send it as a bearer token
	WorkerMetricsAddr string             // worker's /metrics listener, e.g. :9091 ("" = off)
	LLMPrices         map[string][2]float64 // model → price per million input / output tokens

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
		HTTPAddr:            env("ELENCHI_HTTP_ADDR", ":8080"),
		AllowedOrigins:      split(env("ELENCHI_ALLOWED_ORIGINS", "http://localhost:5173")),
		AuthMode:            env("ELENCHI_AUTH_MODE", "dev"),
		OIDCIssuer:          os.Getenv("ELENCHI_OIDC_ISSUER"),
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
		LLMProvider:         env("ELENCHI_LLM_PROVIDER", "heuristic"),
		LLMModel:            env("ELENCHI_LLM_MODEL", "claude-sonnet-5-5"),
		LLMAPIKey:           os.Getenv("ANTHROPIC_API_KEY"),
		LLMBaseURL:          os.Getenv("ELENCHI_LLM_BASE_URL"),
		LLMConcurrency:      envInt("ELENCHI_LLM_CONCURRENCY", 2),
		RedactPII:           envBool("ELENCHI_REDACT_PII", true),
		LocalLLMURL:         env("ELENCHI_LOCAL_LLM_URL", "http://localhost:11434/v1"),
		LocalLLMModel:       env("ELENCHI_LOCAL_LLM_MODEL", "qwen2.5:7b-instruct"),
		LocalLLMAPIKey:      os.Getenv("ELENCHI_LOCAL_LLM_API_KEY"),
		LocalLLMJSONMode:    env("ELENCHI_LOCAL_LLM_JSON_MODE", "schema"),
		LocalLLMMaxTokens:   envInt("ELENCHI_LOCAL_LLM_MAX_TOKENS", 4096),
		ExtractionEnabled:   envBool("ELENCHI_EXTRACTION_ENABLED", true),
		AGEProjection:       envBool("ELENCHI_AGE_PROJECTION", false),
		MetricsEnabled:      envBool("ELENCHI_METRICS_ENABLED", true),
		MetricsToken:        os.Getenv("ELENCHI_METRICS_TOKEN"),
		WorkerMetricsAddr:   os.Getenv("ELENCHI_WORKER_METRICS_ADDR"),
	}
	prices, err := parsePrices(os.Getenv("ELENCHI_LLM_PRICES"))
	if err != nil {
		return c, err
	}
	c.LLMPrices = prices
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
	switch c.LLMProvider {
	case "heuristic", "anthropic", "local":
	default:
		return c, fmt.Errorf("ELENCHI_LLM_PROVIDER=%q: expected heuristic, anthropic or local", c.LLMProvider)
	}
	switch c.LocalLLMJSONMode {
	case "schema", "object", "none":
	default:
		return c, fmt.Errorf("ELENCHI_LOCAL_LLM_JSON_MODE=%q: expected schema, object or none", c.LocalLLMJSONMode)
	}
	// Local inference is slower: give jobs more time unless explicitly configured.
	if _, set := os.LookupEnv("ELENCHI_JOB_TIMEOUT"); !set && c.LLMProvider == "local" {
		c.JobTimeout = 6 * time.Minute
	}
	if c.LLMProvider == "anthropic" && c.LLMAPIKey == "" {
		return c, fmt.Errorf("ELENCHI_LLM_PROVIDER=anthropic requires ANTHROPIC_API_KEY")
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

// parsePrices reads "model=in:out,model2=in:out" (prices per million tokens, any currency).
func parsePrices(v string) (map[string][2]float64, error) {
	out := map[string][2]float64{}
	for _, item := range strings.Split(v, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		model, pair, ok := strings.Cut(item, "=")
		in, outp, ok2 := strings.Cut(pair, ":")
		if !ok || !ok2 {
			return nil, fmt.Errorf("ELENCHI_LLM_PRICES: %q is not model=input:output", item)
		}
		a, err1 := strconv.ParseFloat(strings.TrimSpace(in), 64)
		b, err2 := strconv.ParseFloat(strings.TrimSpace(outp), 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("ELENCHI_LLM_PRICES: %q: prices must be numbers", item)
		}
		out[strings.TrimSpace(model)] = [2]float64{a, b}
	}
	return out, nil
}
