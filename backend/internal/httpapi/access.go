package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// Debate access (open question 8). A debate is PUBLIC — anyone reads and takes part —
// or PRIVATE to its group: only members learn that it exists. Everything addressed by
// id (a statement, an argument, an objection, a question…) inherits the visibility of
// the debate(s) it belongs to, so a private debate cannot leak through a direct link.
// Agents read one through the key of their exchange, which a member started.
// Refusals are 404, never 403: the response must not confirm that the object exists.

// deletedDebate is the visibility of one that moderation deleted: it is in no group either, until it is restored.
const deletedDebate = "DELETED"

type debateAccess struct {
	visible   bool
	groupID   uuid.NullUUID
	groupRole string // OWNER | MODERATOR | MEMBER | "" (not a member)
}

func (a debateAccess) groupModerator() bool {
	return a.groupRole == "OWNER" || a.groupRole == "MODERATOR"
}

func viewerID(ctx context.Context) uuid.NullUUID {
	if u, ok := currentUser(ctx); ok {
		return pg.UUID(u.ID)
	}
	return uuid.NullUUID{}
}

func (s *Server) accessTo(ctx context.Context, debateID uuid.UUID) (debateAccess, error) {
	return accessWith(ctx, s.Store.Q, debateID)
}

// accessWith is accessTo inside a transaction, which holds a connection already: to wait for a second one while others wait
// for what it locked would stop them all.
func accessWith(ctx context.Context, q *db.Queries, debateID uuid.UUID) (debateAccess, error) {
	row, err := q.DebateAccess(ctx, db.DebateAccessParams{ID: debateID, Viewer: viewerID(ctx)})
	if errors.Is(err, pgx.ErrNoRows) {
		return debateAccess{}, errNotFound("debate")
	}
	if err != nil {
		return debateAccess{}, err
	}
	a := debateAccess{groupID: row.GroupID, groupRole: row.GroupRole}
	if row.Visibility == deletedDebate { // for everybody: moderation lists it, to restore it
		return a, nil
	}
	a.visible = row.Visibility == "PUBLIC" || a.groupRole != ""
	if u, ok := currentUser(ctx); ok && row.Visibility != "PUBLIC" && isAdmin(u) {
		a.visible = true // administrators can always investigate
	}
	if k, ok := currentLLM(ctx); ok && !a.visible {
		if a.visible, err = q.KeyOpensDebate(ctx, db.KeyOpensDebateParams{DebateID: debateID, KeyID: k.ID}); err != nil {
			return a, err
		}
	}
	return a, nil
}

// readableDebate enforces object-level read authorization (IDOR protection, §12.7).
func (s *Server) readableDebate(ctx context.Context, id uuid.UUID) (db.Debate, error) {
	a, err := s.accessTo(ctx, id)
	if err != nil {
		return db.Debate{}, err
	}
	if !a.visible {
		return db.Debate{}, errNotFound("debate")
	}
	return s.Store.Q.GetDebate(ctx, id)
}

// objectVisible: an object is visible when at least one of its debates is. Objects
// that belong to no debate (a statement not yet placed anywhere) are visible.
func (s *Server) objectVisible(ctx context.Context, kind string, id uuid.UUID) (bool, error) {
	debates, err := s.Store.Q.DebatesOfObject(ctx, db.DebatesOfObjectParams{Kind: kind, ID: id})
	if err != nil {
		return false, err
	}
	if len(debates) == 0 {
		return true, nil
	}
	for _, d := range debates {
		a, err := s.accessTo(ctx, d)
		if err != nil {
			var ae *apiError
			if errors.As(err, &ae) {
				continue
			}
			return false, err
		}
		if a.visible {
			return true, nil
		}
	}
	return false, nil
}

// objectRoutes maps the id-addressed paths to the kind of object they address.
var objectRoute = regexp.MustCompile(`^/api/v1/(statements|inferences|conflicts|critical-questions|contributions|evaluations|tasks)/([0-9a-fA-F-]{36})(/|$)`)

var routeKind = map[string]string{
	"statements": "statement", "inferences": "inference", "conflicts": "conflict",
	"critical-questions": "critical_question", "contributions": "contribution", "evaluations": "evaluation", "tasks": "task",
}

// objectAccess refuses requests addressed to objects of debates the viewer cannot see,
// before any handler runs.
func (s *Server) objectAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := objectRoute.FindStringSubmatch(r.URL.Path)
		if m == nil {
			next.ServeHTTP(w, r)
			return
		}
		id, err := uuid.Parse(m[2])
		if err != nil {
			next.ServeHTTP(w, r) // the request validator reports the malformed id
			return
		}
		ok, err := s.objectVisible(r.Context(), routeKind[m[1]], id)
		if err != nil {
			mapError(s.Log, w, r, err)
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", m[1][:len(m[1])-1]+" not found")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// reportTargetVisible: only what the reporter can see can be reported.
func (s *Server) reportTargetVisible(ctx context.Context, targetType string, id uuid.UUID) (bool, error) {
	switch targetType {
	case "contribution", "statement", "conflict":
		return s.objectVisible(ctx, targetType, id)
	case "claim_set": // private until its author shows it
		if _, err := s.Store.Q.GetShownClaimSet(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		} else if err != nil {
			return false, err
		}
		return s.objectVisible(ctx, targetType, id)
	}
	return true, nil
}

// ---- moderation scope ----------------------------------------------------------------------

// modScope is what a moderator may act on: everything (platform moderators), or the
// debates of the groups they own or moderate.
type modScope struct {
	platform bool
	debates  map[uuid.UUID]bool
}

// groupModeratorActions are the actions a group may take on its own debates. Suspending an
// account affects the whole platform, so it stays with platform moderators.
var groupModeratorActions = map[string]bool{"HIDE": true, "RESTORE": true, "RETRACT": true, "WARN": true, "DISMISS": true}

func (s *Server) moderationScope(ctx context.Context) (db.AppUser, modScope, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return u, modScope{}, err
	}
	if isModerator(u) {
		return u, modScope{platform: true}, nil
	}
	ids, err := s.Store.Q.GroupModeratedDebates(ctx, u.ID)
	if err != nil {
		return u, modScope{}, err
	}
	if len(ids) == 0 {
		return u, modScope{}, errForbidden("moderators_only", "this requires the moderator role")
	}
	sc := modScope{debates: map[uuid.UUID]bool{}}
	for _, id := range ids {
		sc.debates[id] = true
	}
	return u, sc, nil
}

// covers reports whether the scope includes a report target.
func (s *Server) covers(ctx context.Context, q *db.Queries, sc modScope, targetType string, id uuid.UUID) bool {
	if sc.platform {
		return true
	}
	if targetType == "user" {
		return false
	}
	debates, err := q.DebatesOfObject(ctx, db.DebatesOfObjectParams{Kind: targetType, ID: id})
	if err != nil {
		return false
	}
	for _, d := range debates {
		if sc.debates[d] {
			return true
		}
	}
	return false
}
