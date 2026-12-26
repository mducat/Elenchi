package httpapi

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
)

// Review policy (ADR-007, open question 4). Validating that an argument or objection is
// well-formed — and judging whether an answer settles a question — shapes what the
// engine computes, so it is the lever a fresh or coordinated account would pull. The
// policy decides who holds it; the author never reviews their own proposal.

func isModerator(u db.AppUser) bool {
	return u.Role == db.UserRoleMODERATOR || u.Role == db.UserRoleADMIN
}

func isAdmin(u db.AppUser) bool { return u.Role == db.UserRoleADMIN }

// canReview reports whether u may review under the configured policy, and if not, why
// (in the request language).
func (s *Server) canReview(ctx context.Context, q *db.Queries, u db.AppUser) (bool, string, error) {
	if isReviewer(u) {
		return true, "", nil
	}
	fr := i18n.FromContext(ctx) == i18n.FR
	switch s.Cfg.ReviewPolicy {
	case "reviewers":
		if fr {
			return false, "la relecture est réservée aux personnes ayant le rôle de relecteur", nil
		}
		return false, "reviewing is limited to people with the reviewer role", nil
	case "trusted":
		if age := time.Since(u.CreatedAt.Time); age < s.Cfg.ReviewMinAccountAge {
			days := int((s.Cfg.ReviewMinAccountAge-age).Hours()/24) + 1
			if fr {
				return false, fmt.Sprintf("les comptes peuvent relire après %s d’ancienneté (encore %d j)", humanDays(s.Cfg.ReviewMinAccountAge, fr), days), nil
			}
			return false, fmt.Sprintf("accounts can review once they are %s old (%d more day(s))", humanDays(s.Cfg.ReviewMinAccountAge, fr), days), nil
		}
		n, err := q.CountUserStatements(ctx, pg.UUID(u.ID))
		if err != nil {
			return false, "", err
		}
		if int(n) < s.Cfg.ReviewMinStatements {
			if fr {
				return false, fmt.Sprintf("rédigez au moins %d énoncés avant de relire (%d pour l’instant)", s.Cfg.ReviewMinStatements, n), nil
			}
			return false, fmt.Sprintf("write at least %d statements before reviewing (%d so far)", s.Cfg.ReviewMinStatements, n), nil
		}
	}
	return true, "", nil
}

func humanDays(d time.Duration, fr bool) string {
	n := int(d.Hours() / 24)
	if fr {
		return fmt.Sprintf("%d jour(s)", n)
	}
	return fmt.Sprintf("%d day(s)", n)
}

// checkReview refuses self-review and reviews the policy does not allow.
func (s *Server) checkReview(ctx context.Context, q *db.Queries, u db.AppUser, createdBy uuid.NullUUID) error {
	if createdBy.Valid && createdBy.UUID == u.ID {
		return errForbidden("self_review", "another participant must review this proposal")
	}
	ok, why, err := s.canReview(ctx, q, u)
	if err != nil {
		return err
	}
	if !ok {
		return errForbidden("review_not_allowed", why)
	}
	return nil
}

// promoteBootstrapAdmin gives the ADMIN role to handles listed in ELENCHI_ADMIN_HANDLES,
// so a fresh installation has someone who can assign roles.
func (s *Server) promoteBootstrapAdmin(ctx context.Context, u db.AppUser) db.AppUser {
	if u.Role == db.UserRoleADMIN || !slices.Contains(s.Cfg.AdminHandles, u.Handle) {
		return u
	}
	if err := s.Store.Q.SetUserRole(ctx, db.SetUserRoleParams{ID: u.ID, Role: db.UserRoleADMIN}); err != nil {
		s.Log.Error("bootstrap admin", "err", err)
		return u
	}
	u.Role = db.UserRoleADMIN
	return u
}

// userView is the User sent to the interface, with what the policies let them do.
func (s *Server) userView(ctx context.Context, u db.AppUser) api.User {
	out := toUser(u)
	ok, why, err := s.canReview(ctx, s.Store.Q, u)
	caps := api.Capabilities{Review: ok && err == nil, Moderate: isModerator(u), Admin: isAdmin(u)}
	scope := api.CapabilitiesModerateScope("none")
	if isModerator(u) {
		scope = "platform"
	} else if g, err := s.Store.Q.IsGroupModerator(ctx, u.ID); err == nil && g {
		caps.Moderate, scope = true, "groups"
	}
	caps.ModerateScope = &scope
	if why != "" {
		caps.ReviewReason = &why
	}
	out.Capabilities = &caps
	settings := userSettings(u)
	out.Settings = &settings
	return out
}
