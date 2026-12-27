package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"elenchi/internal/auth"
	"elenchi/internal/db"
)

type ctxKey int

const userKey ctxKey = 1

// DevUserHeader carries the participant handle in development auth mode.
//
// SECURITY: dev mode trusts this header and must never be exposed publicly.
// Use ELENCHI_AUTH_MODE=oidc for anything reachable by others.
const DevUserHeader = "X-Elenchi-User"

var handleRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)

// authenticate resolves the current user from the dev header or the session cookie,
// depending on the auth mode. Anonymous requests pass through; handlers that mutate
// state call requireUser.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isLLMRoute(r) {
			s.authenticateLLM(w, r, next)
			return
		}
		if strings.HasPrefix(bearer(r), llmKeyPrefix) || strings.HasPrefix(bearer(r), connectorKeyPrefix) {
			writeError(w, http.StatusForbidden, "llm_key_elsewhere", "this key only opens "+llmRoutes)
			return
		}
		var (
			u   db.AppUser
			ok  bool
			err error
		)
		if s.Cfg.AuthMode == "oidc" {
			u, ok, err = s.sessionUser(r)
		} else {
			u, ok, err = s.devUser(r)
		}
		if err != nil {
			mapError(s.Log, w, r, err)
			return
		}
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if u.DeletedAt.Valid || (u.ModerationStatus == "SUSPENDED" && !allowedWhileSuspended(r)) {
			writeError(w, http.StatusForbidden, "account_unavailable", "this account cannot act")
			return
		}
		u = s.promoteBootstrapAdmin(r.Context(), u)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	})
}

func (s *Server) devUser(r *http.Request) (db.AppUser, bool, error) {
	h := r.Header.Get(DevUserHeader)
	if h == "" {
		return db.AppUser{}, false, nil
	}
	if !handleRe.MatchString(h) {
		return db.AppUser{}, false, &apiError{http.StatusUnauthorized, "invalid_identity", "handle must match " + handleRe.String()}
	}
	u, err := s.Store.Q.GetUserByHandle(r.Context(), h) // most often: to write at each request would wait for whoever else uses the account
	if !errors.Is(err, pgx.ErrNoRows) {
		return u, err == nil, err
	}
	u, err = s.Store.Q.UpsertUserByHandle(r.Context(), db.UpsertUserByHandleParams{ID: uuid.New(), Handle: h})
	return u, err == nil, err
}

func (s *Server) sessionUser(r *http.Request) (db.AppUser, bool, error) {
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil || c.Value == "" {
		return db.AppUser{}, false, nil
	}
	hash := auth.HashToken(c.Value)
	row, err := s.Store.Q.GetSessionUser(r.Context(), hash)
	if err != nil {
		return db.AppUser{}, false, nil // unknown or expired session = anonymous
	}
	// Sliding expiry, refreshed at most hourly to keep writes rare.
	if time.Since(row.LastSeenAt.Time) > time.Hour {
		_ = s.Store.Q.TouchSession(r.Context(), db.TouchSessionParams{IDHash: hash, ExpiresAt: tsAt(time.Now().Add(s.Cfg.SessionTTL))})
	}
	return row.AppUser, true, nil
}

// csrf protects cookie-authenticated writes: a state-changing request must come
// from an allowed origin (§12.7). SameSite=Lax cookies already block most
// cross-site posts; this closes the remaining gaps (e.g. same-site subdomains).
func (s *Server) csrf(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range append([]string{s.Cfg.PublicURL}, s.Cfg.AllowedOrigins...) {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			allowed[u.Scheme+"://"+u.Host] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Cfg.AuthMode != "oidc" || isLLMRoute(r) /* no cookie counts there */ || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			if ref, err := url.Parse(r.Header.Get("Referer")); err == nil && ref.Host != "" {
				origin = ref.Scheme + "://" + ref.Host
			}
		}
		if !allowed[origin] {
			writeError(w, http.StatusForbidden, "cross_site_request", "request origin not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func currentUser(ctx context.Context) (db.AppUser, bool) {
	u, ok := ctx.Value(userKey).(db.AppUser)
	return u, ok
}

func requireUser(ctx context.Context) (db.AppUser, error) {
	u, ok := currentUser(ctx)
	if !ok {
		return db.AppUser{}, errUnauthenticated()
	}
	return u, nil
}

func isReviewer(u db.AppUser) bool {
	return u.Role == db.UserRoleREVIEWER || u.Role == db.UserRoleMODERATOR || u.Role == db.UserRoleADMIN
}

// allowedWhileSuspended: a suspended account can still see why (its notifications and
// the action) and appeal it — nothing else.
func allowedWhileSuspended(r *http.Request) bool {
	p := r.URL.Path
	switch {
	case p == "/api/v1/auth/session", p == "/api/v1/auth/logout", p == "/api/v1/notifications":
		return true
	case strings.HasPrefix(p, "/api/v1/moderation/actions/"):
		rest := strings.TrimPrefix(p, "/api/v1/moderation/actions/")
		return (r.Method == http.MethodGet && !strings.Contains(rest, "/")) ||
			(r.Method == http.MethodPost && strings.HasSuffix(rest, "/appeal"))
	}
	return false
}
