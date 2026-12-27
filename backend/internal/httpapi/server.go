// Package httpapi implements the versioned REST API (§12) on top of the
// oapi-codegen strict server interface generated from api/openapi.yaml.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"elenchi/db/migrations"
	api "elenchi/internal/apigen"
	"elenchi/internal/auth"
	"elenchi/internal/config"
	"elenchi/internal/documents"
	"elenchi/internal/i18n"
	"elenchi/internal/integrity"
	"elenchi/internal/live"
	"elenchi/internal/metrics"
	"elenchi/internal/store"
	"elenchi/internal/trace"
)

const service = "api"

type Server struct {
	Store *store.Store
	Log   *slog.Logger
	Cfg   config.Config
	OIDC  *auth.OIDC   // nil unless AuthMode == "oidc"
	Live  *live.Hub    // debate change notifications; nil disables /debates/{id}/events
	DOI   Publications // nil when DOIs are not looked for
	Pages Pages        // nil when no page of the web is copied
	// Metrics, when set, instruments requests and serves /metrics (Prometheus).
	Metrics *APIMetrics

	public publicIndex // statements of public debates, analysed for previews
	ideas  ideaTexts   // the claims that people can read, read for the ideas in them
}

var _ api.StrictServerInterface = (*Server)(nil)

// Router builds the HTTP handler.
func (s *Server) Router() (http.Handler, error) {
	spec, err := api.GetSwagger()
	if err != nil {
		return nil, err
	}
	limiter := integrity.NewLimiter(s.Cfg.WritesPerMinute, s.Cfg.WriteBurst)

	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, trace.Middleware, s.requestLog, middleware.Recoverer)
	if s.Metrics != nil {
		r.Use(s.Metrics.HTTP.Middleware)
	}
	r.Use(securityHeaders, s.cors)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			most := int64(maxBodyBytes)
			if addsDocument(r) {
				most = documents.MaxBytes
			}
			r.Body = http.MaxBytesReader(w, r.Body, most)
			next.ServeHTTP(w, r)
		})
	})

	if s.Metrics != nil {
		r.Method(http.MethodGet, "/metrics", metrics.Handler(s.Metrics.Registry, s.Cfg.MetricsToken))
	}
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.Store.Pool.Ping(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database not reachable")
			return
		}
		_, _ = w.Write([]byte("ready"))
	})

	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Use(built, i18n.Middleware)
		v1.Use(s.authenticate)
		v1.Use(s.csrf)
		v1.Use(limiter.Middleware(func(r *http.Request) string {
			if u, ok := currentUser(r.Context()); ok {
				return "u:" + u.ID.String()
			}
			if k, ok := currentLLM(r.Context()); ok {
				return "llm:" + k.UserID.String() // one allowance for all the models of a person
			}
			if c, ok := currentConnector(r.Context()); ok {
				return "connector:" + c.ID.String() // its agents have theirs
			}
			return "ip:" + r.RemoteAddr
		}))
		v1.Use(s.objectAccess) // private debates: objects addressed by id inherit their debate's visibility
		v1.Use(s.refuseClosed)
		v1.Use(s.documentUpload)
		// Server-Sent Events for job progress and debate updates, and login redirects (not part of the JSON contract).
		v1.Get("/jobs/{jobId}/events", s.jobEvents)
		v1.Get("/debates/{debateId}/events", s.debateEvents)
		s.mountAuth(v1)

		v1.Group(func(g chi.Router) {
			g.Use(nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
				SilenceServersWarning: true,
				ErrorHandler: func(w http.ResponseWriter, message string, statusCode int) {
					code := "invalid_request"
					if statusCode == http.StatusNotFound {
						code = "not_found"
					}
					writeError(w, statusCode, code, firstLine(message))
				},
			}))
			g.Use(s.idempotency)
			strict := api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
				RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
					writeError(w, http.StatusBadRequest, "invalid_request", firstLine(err.Error()))
				},
				ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
					mapError(s.Log, w, r, err)
				},
			})
			api.HandlerWithOptions(strict, api.ChiServerOptions{
				BaseRouter: g,
				ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
					writeError(w, http.StatusBadRequest, "invalid_request", firstLine(err.Error()))
				},
			})
		})
	})
	return r, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// built tells the site how old this build is (see migrations.Latest).
func built(next http.Handler) http.Handler {
	latest := migrations.Latest()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elenchi-Build", latest)
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// cors allows only configured origins (restrictive CORS, §12.7).
func (s *Server) cors(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range s.Cfg.AllowedOrigins {
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed[origin] {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Vary", "Origin")
			h.Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, "+DevUserHeader)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			h.Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requestLog logs method, route and latency — never bodies (§12.9).
func (s *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		level := slog.LevelInfo
		if r.URL.Path == connectorRoute && ww.Status() == http.StatusOK {
			level = slog.LevelDebug // it comes every few seconds
		}
		s.Log.Log(r.Context(), level, "http", "method", r.Method, "path", r.URL.Path, "status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds(), "request_id", middleware.GetReqID(r.Context()), "trace_id", trace.TraceID(r.Context()))
	})
}
