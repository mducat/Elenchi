// Command api serves the Elenchi REST API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"elenchi/db/migrations"
	"elenchi/internal/auth"
	"elenchi/internal/config"
	"elenchi/internal/doi"
	"elenchi/internal/httpapi"
	"elenchi/internal/live"
	"elenchi/internal/store"
	"elenchi/internal/webpage"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level()}))
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if pending, err := migrations.Pending(ctx, cfg.DatabaseURL); err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	} else if len(pending) > 0 {
		log.Error("the database schema is out of date: run the Migrate configuration (or `make migrate`), then start the API again",
			"pending_migrations", pending)
		os.Exit(1)
	}

	st, err := store.Open(ctx, cfg.DatabaseURL, cfg.AGEProjection)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	hub := &live.Hub{URL: cfg.DatabaseURL, Log: log}
	go hub.Run(ctx)
	srv := &httpapi.Server{Store: st, Log: log, Cfg: cfg, Live: hub}
	if cfg.DOILookup {
		srv.DOI = doi.New()
	}
	if cfg.PageCopy {
		srv.Pages = webpage.New()
	}
	if cfg.MetricsEnabled {
		srv.Metrics = httpapi.NewAPIMetrics(srv)
		if cfg.MetricsToken == "" {
			log.Info("metrics served at /metrics without a token: keep that path private (ELENCHI_METRICS_TOKEN)")
		}
	}
	if cfg.AuthMode == "oidc" {
		o, err := signIn(ctx, log, auth.Config{
			Issuer: cfg.OIDCIssuer, Discovery: cfg.OIDCDiscovery, Prompt: cfg.OIDCPrompt,
			ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			Scopes: cfg.OIDCScopes, PublicURL: cfg.PublicURL, Secret: cfg.SessionSecret, Secure: cfg.CookieSecure,
		})
		if err != nil {
			log.Error("oidc", "err", err)
			os.Exit(1)
		}
		srv.OIDC = o
		go func() { // purge expired sessions
			for range time.Tick(time.Hour) {
				if n, err := st.Q.DeleteExpiredSessions(context.Background()); err == nil && n > 0 {
					log.Info("expired sessions purged", "count", n)
				}
			}
		}()
	} else {
		log.Warn("dev auth mode: the X-Elenchi-User header is trusted — never expose this server publicly")
	}
	h, err := srv.Router()
	if err != nil {
		log.Error("router", "err", err)
		os.Exit(1)
	}
	hs := &http.Server{
		Addr: cfg.HTTPAddr, Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second,
	}
	go func() {
		log.Info("api listening", "env_file", cfg.EnvFile, "addr", cfg.HTTPAddr, "auth_mode", cfg.AuthMode, "public_url", cfg.PublicURL)
		if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listen", "err", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = hs.Shutdown(shutdown)
	log.Info("api stopped")
}

// signIn waits for a provider that starts at the same time as the API (deploy/server).
func signIn(ctx context.Context, log *slog.Logger, cfg auth.Config) (*auth.OIDC, error) {
	deadline := time.Now().Add(3 * time.Minute)
	for {
		o, err := auth.New(ctx, cfg)
		if err == nil || ctx.Err() != nil || time.Now().After(deadline) {
			return o, err
		}
		log.Warn("the sign-in provider does not answer yet", "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func level() slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(os.Getenv("ELENCHI_LOG_LEVEL"))); err != nil {
		return slog.LevelInfo
	}
	return l
}
