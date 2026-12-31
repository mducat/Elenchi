package httpapi

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/i18n"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
)

// A moderator takes a debate that is over out of the way. Archived, it leaves the lists and the search, and stays readable
// at its address with nothing changing in it. Deleted, it exists for nobody but moderation, which can restore it: the claims
// that it shares with other debates stay there. Its sub-questions go with it and come back with it.

func (s *Server) maySetAside(ctx context.Context, u db.AppUser, debate uuid.UUID) (bool, error) {
	return s.Store.Q.MaySetAside(ctx, db.MaySetAsideParams{ID: debate, UserID: u.ID, Admin: isAdmin(u), Moderator: isModerator(u)})
}

func noReason(ctx context.Context) string {
	return i18n.Words{i18n.EN: "No reason given", i18n.FR: "Sans motif", i18n.ES: "Sin motivo", i18n.DE: "Ohne Angabe von Gründen",
		i18n.IT: "Nessun motivo indicato", i18n.PT: "Sem motivo informado"}.For(ctx)
}

func (s *Server) ModerateDebate(ctx context.Context, req api.ModerateDebateRequestObject) (api.ModerateDebateResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	may, err := s.maySetAside(ctx, u, req.DebateId)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound("debate")
	} else if err != nil {
		return nil, err
	}
	if !may {
		if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
			return nil, err
		}
		return nil, errForbidden("moderators_only", "this requires the moderator role")
	}
	action, reason := db.ModerationActionKind(req.Body.Action), ""
	if req.Body.Reason != nil {
		reason = strings.TrimSpace(*req.Body.Reason)
	}
	var out db.ModerationAction
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, req.DebateId)
		if err != nil {
			return err
		}
		if err := canSetAside(ctx, q, d, action); err != nil {
			return err
		}
		var author uuid.NullUUID // who is told, and may appeal
		if d.CreatedBy != u.ID {
			author = pg.UUID(d.CreatedBy)
		}
		if len([]rune(reason)) < 3 {
			if author.Valid {
				return errUnprocessable("moderation_reason", "say why to whoever opened this debate")
			}
			reason = noReason(ctx)
		}
		if out, err = q.CreateModerationAction(ctx, db.CreateModerationActionParams{ID: uuid.New(), ModeratorID: u.ID, Action: action,
			TargetType: "debate", TargetID: d.ID, AffectedUser: author, Reason: reason}); err != nil {
			return err
		}
		if err := applyModeration(ctx, q, out, false); err != nil {
			return err
		}
		if err := notify.Send(ctx, q, notify.Notification{To: author, Type: notify.Moderation, DebateID: d.ID,
			SubjectType: "moderation_action", SubjectID: out.ID, Actor: pg.UUID(u.ID)}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.ModerationActionRecorded, AggregateType: "moderation_action",
			AggregateID: out.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"action": action, "target_type": "debate", "target_id": d.ID}})
	})
	if err != nil {
		return nil, err
	}
	return api.ModerateDebate201JSONResponse(s.actionView(ctx, out)), nil
}

// canSetAside refuses what changes nothing, what would leave agents at work in a debate that is out of the way, and a
// sub-question that would come back without its debate.
func canSetAside(ctx context.Context, q *db.Queries, d db.Debate, action db.ModerationActionKind) error {
	switch action {
	case db.ModerationActionKindARCHIVE, db.ModerationActionKindDELETE:
		if d.DeletedAt.Valid || action == db.ModerationActionKindARCHIVE && d.ArchivedAt.Valid {
			return errConflict("already_set_aside", "this debate is already archived or deleted")
		}
		busy, err := q.AgentsAtWork(ctx, d.ID)
		if err == nil && busy {
			err = errConflict("agents_at_work", "agents are still at work in this debate: stop them first")
		}
		return err
	case db.ModerationActionKindUNARCHIVE:
		if d.DeletedAt.Valid || !d.ArchivedAt.Valid {
			return errConflict("not_set_aside", "this debate is not archived")
		}
	case db.ModerationActionKindUNDELETE:
		if !d.DeletedAt.Valid {
			return errConflict("not_set_aside", "this debate is not deleted")
		}
		if d.ParentID.Valid {
			p, err := q.GetDebate(ctx, d.ParentID.UUID)
			if err == nil && p.DeletedAt.Valid {
				err = errConflict("restore_parent_first", "this is a sub-question of a deleted debate: restore that one first")
			}
			return err
		}
	default:
		return errUnprocessable("invalid_action", "this does not apply to a debate")
	}
	return nil
}

func (s *Server) ListDebatesSetAside(ctx context.Context, _ api.ListDebatesSetAsideRequestObject) (api.ListDebatesSetAsideResponseObject, error) {
	u, _, err := s.moderationScope(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListSetAside(ctx, db.ListSetAsideParams{UserID: u.ID, Admin: isAdmin(u), Moderator: isModerator(u), MaxResults: 200})
	if err != nil {
		return nil, err
	}
	out := api.ListDebatesSetAside200JSONResponse{}
	for _, r := range rows {
		v := api.DebateSetAside{Id: r.ID, Title: r.Title, Question: r.Question, AuthorHandle: r.Author, State: api.ARCHIVED, Since: ts(r.ArchivedAt)}
		if r.DeletedAt.Valid {
			v.State, v.Since = api.DELETED, ts(r.DeletedAt)
		}
		if r.Moderator != "" {
			v.ModeratorHandle, v.Reason = &r.Moderator, &r.Reason
		}
		out = append(out, v)
	}
	return out, nil
}

// titleOf names the debate that an action is about, for whoever may set it aside and for whom the action concerns.
func (s *Server) titleOf(ctx context.Context, a db.ModerationAction) *string {
	u, ok := currentUser(ctx)
	if !ok || a.TargetType != "debate" {
		return nil
	}
	if !a.AffectedUser.Valid || a.AffectedUser.UUID != u.ID {
		if may, err := s.maySetAside(ctx, u, a.TargetID); err != nil || !may {
			return nil
		}
	}
	d, err := s.Store.Q.GetDebate(ctx, a.TargetID)
	if err != nil {
		return nil
	}
	return &d.Title
}
