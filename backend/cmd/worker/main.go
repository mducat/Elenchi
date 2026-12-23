// Command worker runs asynchronous jobs: LLM-assisted extraction and argumentation
// evaluations (ADR-002). Scale it horizontally; jobs are leased with SKIP LOCKED.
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

	"elenchi/internal/config"
	"elenchi/internal/extraction"
	"elenchi/internal/live"
	"elenchi/internal/metrics"
	"elenchi/internal/pipeline"
	"elenchi/internal/queue"
	"elenchi/internal/store"
)

func main() {
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(os.Getenv("ELENCHI_LOG_LEVEL"))) // empty/invalid → info
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DatabaseURL, cfg.AGEProjection)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	var provider extraction.Provider = extraction.Heuristic{}
	switch cfg.LLMProvider {
	case "anthropic":
		provider = &extraction.Anthropic{APIKey: cfg.LLMAPIKey, Model: cfg.LLMModel, BaseURL: cfg.LLMBaseURL}
	case "local":
		provider = &extraction.OpenAICompatible{BaseURL: cfg.LocalLLMURL, Model: cfg.LocalLLMModel, APIKey: cfg.LocalLLMAPIKey,
			JSONMode: cfg.LocalLLMJSONMode, MaxTokens: cfg.LocalLLMMaxTokens}
		log.Info("local LLM", "url", cfg.LocalLLMURL, "json_mode", cfg.LocalLLMJSONMode, "job_timeout", cfg.JobTimeout.String())
	}
	provider = extraction.NewLimited(provider, cfg.LLMConcurrency)

	// Metrics: job and model-call latency, tokens, projections (§12.9).
	reg := &metrics.Registry{}
	wm := metrics.NewWorker(reg)
	if cfg.WorkerMetricsAddr != "" {
		go func() {
			mux := http.NewServeMux()
			mux.Handle("/metrics", metrics.Handler(reg, cfg.MetricsToken))
			log.Info("worker metrics listening", "addr", cfg.WorkerMetricsAddr)
			srv := &http.Server{Addr: cfg.WorkerMetricsAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("worker metrics", "err", err)
			}
		}()
	}
	if cfg.AGEProjection {
		hub := &live.Hub{URL: cfg.DatabaseURL, Log: log}
		go hub.Run(ctx)
		go (&pipeline.Projector{Store: st, Hub: hub, Log: log, Metrics: wm}).Run(ctx)
		log.Info("graph projection enabled (Apache AGE)")
	}

	host, _ := os.Hostname()
	r := &queue.Runner{
		Q: st.Q, Concurrency: cfg.WorkerConcurrency, PollInterval: cfg.PollInterval,
		JobTimeout: cfg.JobTimeout, LeaseTimeout: cfg.LeaseTimeout, WorkerID: host, Log: log, Metrics: wm,
		Handlers: map[string]queue.Handler{
			queue.KindExtraction: (&pipeline.Extractor{Store: st, Provider: provider, Redact: cfg.RedactPII, Enabled: cfg.ExtractionEnabled, Log: log, Metrics: wm}).Handle,
			queue.KindEvaluation: (&pipeline.Evaluator{Store: st, AGEProjection: cfg.AGEProjection, Log: log}).Handle,
		},
	}
	log.Info("worker started", "env_file", cfg.EnvFile, "provider", provider.Name(), "model", provider.ModelID(), "concurrency", cfg.WorkerConcurrency)
	_ = r.Run(ctx)
	log.Info("worker stopped")
}
