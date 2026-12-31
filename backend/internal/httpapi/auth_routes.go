package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/pg"
)

// These routes are browser redirects and cookie plumbing, so they live outside the
// generated JSON contract:
//
//	GET  /api/v1/auth/session   → {"mode":"dev|oidc","user":{…}|null,"login_url":"…","site":"…"}
//	GET  /api/v1/auth/login     → 302 to the identity provider (?return=/path)
//	GET  /api/v1/auth/callback  → 302 back to the app with a session cookie
//	POST /api/v1/auth/logout    → 204, session deleted
func (s *Server) mountAuth(r interface {
	Get(string, http.HandlerFunc)
	Post(string, http.HandlerFunc)
}) {
	r.Get("/auth/session", s.authSession)
	r.Get("/auth/login", s.authLogin)
	r.Get("/auth/callback", s.authCallback)
	r.Post("/auth/logout", s.authLogout)
}

func tsAt(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func (s *Server) authSession(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"mode": s.Cfg.AuthMode, "user": nil}
	if s.Cfg.AuthMode == "oidc" {
		out["login_url"] = "/api/v1/auth/login"
		out["site"] = s.Cfg.PublicURL // sign-in only works there: the launcher opens it
	}
	if u, ok := currentUser(r.Context()); ok {
		out["user"] = s.userView(r.Context(), u)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	if s.OIDC == nil {
		writeError(w, http.StatusNotFound, "oidc_disabled", "login is only available with ELENCHI_AUTH_MODE=oidc")
		return
	}
	target, err := s.OIDC.Begin(w, r.URL.Query().Get("return"))
	if err != nil {
		mapError(s.Log, w, r, err)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) authCallback(w http.ResponseWriter, r *http.Request) {
	if s.OIDC == nil {
		writeError(w, http.StatusNotFound, "oidc_disabled", "login is only available with ELENCHI_AUTH_MODE=oidc")
		return
	}
	id, err := s.OIDC.Complete(r.Context(), w, r)
	if err != nil {
		s.Log.Warn("login failed", "err", err.Error())
		http.Redirect(w, r, s.Cfg.PublicURL+"/?login=failed", http.StatusFound)
		return
	}
	u, err := s.userForIdentity(r, id)
	if err != nil {
		mapError(s.Log, w, r, err)
		return
	}
	if u.DeletedAt.Valid || u.ModerationStatus == "SUSPENDED" {
		http.Redirect(w, r, s.Cfg.PublicURL+"/?login=unavailable", http.StatusFound)
		return
	}
	token := auth.RandomToken()
	if err := s.Store.Q.CreateSession(r.Context(), db.CreateSessionParams{
		IDHash: auth.HashToken(token), UserID: u.ID, ExpiresAt: tsAt(time.Now().Add(s.Cfg.SessionTTL)),
	}); err != nil {
		mapError(s.Log, w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookie, Value: token, Path: "/", MaxAge: int(s.Cfg.SessionTTL.Seconds()),
		HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, s.Cfg.PublicURL+id.Return, http.StatusFound)
}

// userForIdentity finds the account for an issuer+subject, creating it on first
// login with a unique handle derived from the provider's display name.
func (s *Server) userForIdentity(r *http.Request, id auth.Identity) (db.AppUser, error) {
	ctx := r.Context()
	u, err := s.Store.Q.GetUserByOIDCSubject(ctx, pg.Text(id.Subject))
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return u, err
	}
	base := auth.HandleBase(id.SuggestedName)
	for i := 1; i <= 50; i++ {
		h := base
		if i > 1 {
			h = fmt.Sprintf("%s-%d", base, i)
		}
		if i == 50 {
			h = base + "-" + auth.RandomToken()[:6]
		}
		taken, err := s.Store.Q.HandleTaken(ctx, h)
		if err != nil {
			return u, err
		}
		if taken {
			continue
		}
		err = s.Store.InTx(ctx, func(q *db.Queries) error {
			var err error
			u, err = q.CreateOIDCUser(ctx, db.CreateOIDCUserParams{ID: uuid.New(), Handle: h, OidcSubject: pg.Text(id.Subject)})
			if err != nil {
				return err
			}
			return events.Append(ctx, q, service, events.Event{Type: "UserRegistered", AggregateType: "user", AggregateID: u.ID, Actor: pg.UUID(u.ID)})
		})
		if err == nil {
			return u, nil
		}
		// Lost a race on the handle or the subject: retry / re-read.
		if again, gerr := s.Store.Q.GetUserByOIDCSubject(ctx, pg.Text(id.Subject)); gerr == nil {
			return again, nil
		}
	}
	return u, errors.New("could not allocate a handle")
}

func (s *Server) authLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookie); err == nil && c.Value != "" {
		_ = s.Store.Q.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: auth.SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}
