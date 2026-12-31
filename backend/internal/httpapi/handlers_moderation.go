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
	"elenchi/internal/snapshot"
)

// Moderation (F-11, §10.7). Every decision is an audited moderation_action. Hiding
// masks text but keeps structure (P7); retracting takes an objection out of the
// computation; suspension blocks an account except for reading its notifications and
// appealing. An appeal is decided by a moderator other than the one who acted.

// ---- hidden content ---------------------------------------------------------------

func hiddenText(ctx context.Context) string {
	return i18n.Words{i18n.EN: "[Hidden by moderation]", i18n.FR: "[Masqué par la modération]", i18n.ES: "[Oculto por la moderación]",
		i18n.DE: "[Von der Moderation ausgeblendet]", i18n.IT: "[Nascosto dalla moderazione]", i18n.PT: "[Ocultado pela moderação]"}.For(ctx)
}

// hiddenSet returns which of ids are currently hidden (typ: statement | contribution).
// Within a transaction, q has to be its own: with another connection, enough of them at once wait for each other for ever.
func (s *Server) hiddenSet(ctx context.Context, q *db.Queries, typ string, ids []uuid.UUID) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out
	}
	rows, err := q.ListHidden(ctx, db.ListHiddenParams{TargetType: typ, Ids: ids})
	if err != nil {
		s.Log.Error("hidden lookup", "err", err)
		return out
	}
	for _, id := range rows {
		out[id] = true
	}
	return out
}

func (s *Server) maskStatement(ctx context.Context, id uuid.UUID, text string) string {
	if s.hiddenSet(ctx, s.Store.Q, "statement", []uuid.UUID{id})[id] {
		return hiddenText(ctx)
	}
	return text
}

func (s *Server) maskContribution(ctx context.Context, c db.Contribution) string {
	return postText(ctx, c.Text, s.hiddenSet(ctx, s.Store.Q, "contribution", []uuid.UUID{c.ID})[c.ID], c.WithdrawnAt, c.RedactedAt)
}

// maskSnapshot hides masked statement texts in a snapshot used for display (summary).
func (s *Server) maskSnapshot(ctx context.Context, q *db.Queries, snap *snapshot.Snapshot) {
	ids := make([]uuid.UUID, 0, len(snap.Statements))
	for _, st := range snap.Statements {
		if id, err := uuid.Parse(st.ID); err == nil {
			ids = append(ids, id)
		}
	}
	hidden := s.hiddenSet(ctx, q, "statement", ids)
	for i, st := range snap.Statements {
		if id, err := uuid.Parse(st.ID); err == nil && hidden[id] {
			snap.Statements[i].Text = hiddenText(ctx)
		}
	}
}

// ---- the queue ----------------------------------------------------------------------

type reportTarget struct {
	text     string
	author   uuid.NullUUID
	debateID uuid.NullUUID
	hidden   bool
}

func (s *Server) resolveTarget(ctx context.Context, q *db.Queries, typ string, id uuid.UUID) (reportTarget, error) {
	var t reportTarget
	switch typ {
	case "contribution":
		c, err := q.GetContribution(ctx, id)
		if err != nil {
			return t, err
		}
		t.text, t.author, t.debateID = c.Text, pg.UUID(c.AuthorID), pg.UUID(c.DebateID)
		t.hidden = s.hiddenSet(ctx, q, "contribution", []uuid.UUID{id})[id]
	case "statement":
		st, err := q.GetStatement(ctx, id)
		if err != nil {
			return t, err
		}
		t.text, t.author = st.Text, st.CreatedBy
		t.hidden = s.hiddenSet(ctx, q, "statement", []uuid.UUID{id})[id]
		if ds, err := q.ListStatementDebates(ctx, []uuid.UUID{id}); err == nil && len(ds) > 0 {
			t.debateID = pg.UUID(ds[0])
		}
	case "conflict":
		c, err := q.GetConflict(ctx, id)
		if err != nil {
			return t, err
		}
		t.author, t.debateID = c.CreatedBy, pg.UUID(c.DebateID)
		t.hidden = c.ReviewStatus == db.ReviewStatusRETRACTED && !c.WithdrawnAt.Valid // or else its author can put it back
		if c.SourceStatementID.Valid {
			if st, err := q.GetStatement(ctx, c.SourceStatementID.UUID); err == nil {
				t.text = st.Text
			}
		}
		if c.Rationale.Valid && c.Rationale.String != "" {
			t.text = strings.TrimSpace(t.text + " — " + c.Rationale.String)
		}
	case "claim_set":
		t.hidden = s.hiddenSet(ctx, q, "claim_set", []uuid.UUID{id})[id]
		c, err := q.GetShownClaimSet(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) { // private again, or deleted: the report can still be closed
			t.text = "—"
			return t, nil
		} else if err != nil {
			return t, err
		}
		t.text, t.author, t.debateID = c.Name, pg.UUID(c.UserID), pg.UUID(c.DebateID)
	case "user":
		u, err := q.GetUser(ctx, id)
		if err != nil {
			return t, err
		}
		t.text, t.author, t.hidden = "@"+u.Handle, pg.UUID(u.ID), u.ModerationStatus == "SUSPENDED"
	default:
		return t, errUnprocessable("invalid_target", "unknown report target type")
	}
	return t, nil
}

func (s *Server) ListModerationReports(ctx context.Context, req api.ListModerationReportsRequestObject) (api.ListModerationReportsResponseObject, error) {
	_, scope, err := s.moderationScope(ctx)
	if err != nil {
		return nil, err
	}
	status := "OPEN"
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	rows, err := s.Store.Q.ListReports(ctx, db.ListReportsParams{Status: status, MaxResults: 200})
	if err != nil {
		return nil, err
	}
	out := make([]api.ModerationReportView, 0, len(rows))
	for _, r := range rows {
		if !s.covers(ctx, s.Store.Q, scope, r.TargetType, r.TargetID) {
			continue // another group's business
		}
		v := api.ModerationReportView{Id: r.ID, TargetType: r.TargetType, TargetId: r.TargetID, Reason: r.Reason,
			Details: pg.StrPtr(r.Details), Status: string(r.Status), CreatedAt: ts(r.CreatedAt),
			ReporterHandle: r.ReporterHandle, ReportsOnTarget: int(r.ReportsOnTarget)}
		t, err := s.resolveTarget(ctx, s.Store.Q, r.TargetType, r.TargetID)
		if errors.Is(err, pgx.ErrNoRows) {
			v.TargetText = "—"
		} else if err != nil {
			return nil, err
		} else {
			v.TargetText = t.text
			if r.TargetType == "contribution" { // its author may have edited it since
				if v.TargetText, err = s.Store.Q.ContributionTextAt(ctx, db.ContributionTextAtParams{ID: r.TargetID, At: r.CreatedAt}); err != nil {
					return nil, err
				}
				edited := v.TargetText != t.text
				v.EditedSince = &edited
			}
			v.TargetHidden = &t.hidden
			v.DebateId = pg.UUIDOrNil(t.debateID)
			if t.author.Valid {
				if a, err := s.Store.Q.GetUser(ctx, t.author.UUID); err == nil {
					v.TargetAuthor = &a.Handle
				}
			}
		}
		out = append(out, v)
	}
	return api.ListModerationReports200JSONResponse(out), nil
}

// ---- acting -----------------------------------------------------------------------------

// allowedActions per target type. WARN, SUSPEND and REINSTATE apply to the target's author.
var allowedActions = map[string][]string{
	"contribution": {"HIDE", "RESTORE", "WARN", "SUSPEND", "REINSTATE", "DISMISS"},
	"statement":    {"HIDE", "RESTORE", "WARN", "SUSPEND", "REINSTATE", "DISMISS"},
	"claim_set":    {"HIDE", "RESTORE", "WARN", "SUSPEND", "REINSTATE", "DISMISS"},
	"conflict":     {"RETRACT", "WARN", "SUSPEND", "REINSTATE", "DISMISS"},
	"user":         {"WARN", "SUSPEND", "REINSTATE", "DISMISS"},
}

func (s *Server) ActOnReport(ctx context.Context, req api.ActOnReportRequestObject) (api.ActOnReportResponseObject, error) {
	mod, scope, err := s.moderationScope(ctx)
	if err != nil {
		return nil, err
	}
	action := string(req.Body.Action)
	reason := strings.TrimSpace(req.Body.Reason)
	var out db.ModerationAction
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		rep, err := q.GetReport(ctx, req.ReportId)
		if err != nil {
			return err
		}
		ok := false
		for _, a := range allowedActions[rep.TargetType] {
			ok = ok || a == action
		}
		if !ok {
			return errUnprocessable("invalid_action", action+" does not apply to a "+rep.TargetType)
		}
		if !s.covers(ctx, q, scope, rep.TargetType, rep.TargetID) {
			return errNotFound("report")
		}
		if !scope.platform && !groupModeratorActions[action] {
			return errForbidden("platform_moderators_only", "suspending an account is decided by the platform's moderators")
		}
		t, err := s.resolveTarget(ctx, q, rep.TargetType, rep.TargetID)
		if err != nil {
			return err
		}
		if t.author.Valid && t.author.UUID == mod.ID {
			return errForbidden("conflict_of_interest", "another moderator must handle reports about your own content")
		}
		if action == "SUSPEND" && t.author.Valid {
			if target, err := q.GetUser(ctx, t.author.UUID); err == nil && isModerator(target) && !isAdmin(mod) {
				return errForbidden("admins_only", "only an administrator can suspend a moderator")
			}
		}
		out, err = q.CreateModerationAction(ctx, db.CreateModerationActionParams{
			ID: uuid.New(), ReportID: pg.UUID(rep.ID), ModeratorID: mod.ID, Action: db.ModerationActionKind(action),
			TargetType: rep.TargetType, TargetID: rep.TargetID, AffectedUser: t.author, Reason: reason,
		})
		if err != nil {
			return err
		}
		if err := applyModeration(ctx, q, out, false); err != nil {
			return err
		}
		status := db.ReportStatusACTIONED
		if action == "DISMISS" {
			status = db.ReportStatusDISMISSED
		}
		if err := q.ResolveReportsOnTarget(ctx, db.ResolveReportsOnTargetParams{Status: status, Resolution: pg.Text(action + ": " + reason),
			ResolvedBy: pg.UUID(mod.ID), TargetType: rep.TargetType, TargetID: rep.TargetID}); err != nil {
			return err
		}
		if action != "DISMISS" && action != "RESTORE" && action != "REINSTATE" {
			if err := notify.Send(ctx, q, notify.Notification{To: t.author, Type: notify.Moderation, DebateID: t.debateID.UUID,
				SubjectType: "moderation_action", SubjectID: out.ID, Actor: pg.UUID(mod.ID)}); err != nil {
				return err
			}
		}
		return events.Append(ctx, q, service, events.Event{Type: events.ModerationActionRecorded, AggregateType: "moderation_action",
			AggregateID: out.ID, Actor: pg.UUID(mod.ID), Payload: map[string]any{"action": action, "target_type": rep.TargetType,
				"target_id": rep.TargetID, "report_id": rep.ID}})
	})
	if err != nil {
		return nil, err
	}
	return api.ActOnReport201JSONResponse(s.actionView(ctx, out)), nil
}

// applyModeration carries out an action, or undoes it when an appeal reverses it.
func applyModeration(ctx context.Context, q *db.Queries, a db.ModerationAction, reverse bool) error {
	switch a.Action {
	case db.ModerationActionKindHIDE:
		if reverse {
			return q.UnhideTarget(ctx, db.UnhideTargetParams{TargetType: a.TargetType, TargetID: a.TargetID})
		}
		return q.HideTarget(ctx, db.HideTargetParams{TargetType: a.TargetType, TargetID: a.TargetID, ActionID: a.ID})
	case db.ModerationActionKindRESTORE:
		if reverse {
			return q.HideTarget(ctx, db.HideTargetParams{TargetType: a.TargetType, TargetID: a.TargetID, ActionID: a.ID})
		}
		return q.UnhideTarget(ctx, db.UnhideTargetParams{TargetType: a.TargetType, TargetID: a.TargetID})
	case db.ModerationActionKindRETRACT:
		if reverse { // back to peer review rather than straight to VALIDATED
			return q.ReopenConflict(ctx, a.TargetID)
		}
		return q.RetractConflict(ctx, a.TargetID)
	case db.ModerationActionKindARCHIVE, db.ModerationActionKindUNARCHIVE:
		if (a.Action == db.ModerationActionKindARCHIVE) != reverse {
			return q.ArchiveDebate(ctx, a.TargetID)
		}
		return q.UnarchiveDebate(ctx, a.TargetID)
	case db.ModerationActionKindDELETE, db.ModerationActionKindUNDELETE:
		if (a.Action == db.ModerationActionKindDELETE) != reverse {
			return q.DeleteDebate(ctx, a.TargetID)
		}
		return q.RestoreDebate(ctx, a.TargetID)
	case db.ModerationActionKindSUSPEND, db.ModerationActionKindREINSTATE:
		if !a.AffectedUser.Valid {
			return nil
		}
		suspend := (a.Action == db.ModerationActionKindSUSPEND) != reverse
		status := "ACTIVE"
		if suspend {
			status = "SUSPENDED"
		}
		return q.SetUserModerationStatus(ctx, db.SetUserModerationStatusParams{ID: a.AffectedUser.UUID, ModerationStatus: status})
	}
	return nil // WARN and DISMISS change nothing but the record
}

// ---- appeals -----------------------------------------------------------------------------

func (s *Server) AppealModerationAction(ctx context.Context, req api.AppealModerationActionRequestObject) (api.AppealModerationActionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	a, err := s.Store.Q.GetModerationAction(ctx, req.ActionId)
	if err != nil {
		return nil, err
	}
	if !a.AffectedUser.Valid || a.AffectedUser.UUID != u.ID {
		return nil, errNotFound("moderation action")
	}
	switch a.Action {
	case db.ModerationActionKindDISMISS, db.ModerationActionKindRESTORE, db.ModerationActionKindREINSTATE, db.ModerationActionKindUNARCHIVE, db.ModerationActionKindUNDELETE:
		return nil, errUnprocessable("nothing_to_appeal", "this action did not restrict you")
	}
	out, err := s.Store.Q.AppealModerationAction(ctx, db.AppealModerationActionParams{ID: a.ID, AppealText: pg.Text(strings.TrimSpace(req.Body.Text))})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errConflict("already_appealed", "this action has already been appealed")
	} else if err != nil {
		return nil, err
	}
	return api.AppealModerationAction200JSONResponse(s.actionView(ctx, out)), nil
}

func (s *Server) DecideAppeal(ctx context.Context, req api.DecideAppealRequestObject) (api.DecideAppealResponseObject, error) {
	mod, scope, err := s.moderationScope(ctx)
	if err != nil {
		return nil, err
	}
	var out db.ModerationAction
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		a, err := q.GetModerationAction(ctx, req.ActionId)
		if err != nil {
			return err
		}
		if !s.covers(ctx, q, scope, a.TargetType, a.TargetID) {
			return errNotFound("moderation action")
		}
		if a.ModeratorID == mod.ID || (a.AffectedUser.Valid && a.AffectedUser.UUID == mod.ID) {
			return errForbidden("second_moderator", "an appeal is decided by a moderator other than the one who acted")
		}
		status := db.AppealStatusUPHELD
		if req.Body.Decision == "REVERSE" {
			status = db.AppealStatusREVERSED
		}
		out, err = q.DecideAppeal(ctx, db.DecideAppealParams{ID: a.ID, AppealStatus: status, DecidedBy: pg.UUID(mod.ID),
			AppealReason: pg.Text(strings.TrimSpace(req.Body.Reason))})
		if errors.Is(err, pgx.ErrNoRows) {
			return errConflict("no_pending_appeal", "there is no pending appeal on this action")
		} else if err != nil {
			return err
		}
		if status == db.AppealStatusREVERSED {
			if err := applyModeration(ctx, q, out, true); err != nil {
				return err
			}
		}
		if err := notify.Send(ctx, q, notify.Notification{To: out.AffectedUser, Type: notify.Moderation,
			SubjectType: "moderation_action", SubjectID: out.ID, Actor: pg.UUID(mod.ID)}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.ModerationActionRecorded, AggregateType: "moderation_action",
			AggregateID: out.ID, Actor: pg.UUID(mod.ID), Payload: map[string]any{"appeal": string(status)}})
	})
	if err != nil {
		return nil, err
	}
	return api.DecideAppeal200JSONResponse(s.actionView(ctx, out)), nil
}

// ---- audit log and roles ----------------------------------------------------------------

func (s *Server) ListModerationActions(ctx context.Context, req api.ListModerationActionsRequestObject) (api.ListModerationActionsResponseObject, error) {
	_, scope, err := s.moderationScope(ctx)
	if err != nil {
		return nil, err
	}
	pending := req.Params.Appeals != nil && *req.Params.Appeals
	rows, err := s.Store.Q.ListModerationActions(ctx, db.ListModerationActionsParams{PendingAppealsOnly: pending, MaxResults: 200})
	if err != nil {
		return nil, err
	}
	out := make([]api.ModerationAction, 0, len(rows))
	for _, r := range rows {
		if !s.covers(ctx, s.Store.Q, scope, r.TargetType, r.TargetID) {
			continue
		}
		a := db.ModerationAction{ID: r.ID, ReportID: r.ReportID, ModeratorID: r.ModeratorID, Action: r.Action,
			TargetType: r.TargetType, TargetID: r.TargetID, AffectedUser: r.AffectedUser, Reason: r.Reason, AppealStatus: r.AppealStatus,
			AppealText: r.AppealText, AppealReason: r.AppealReason, CreatedAt: r.CreatedAt}
		v := toActionView(a, r.ModeratorHandle, pg.StrPtr(r.AffectedHandle))
		v.DebateTitle = s.titleOf(ctx, a)
		out = append(out, v)
	}
	return api.ListModerationActions200JSONResponse(out), nil
}

func (s *Server) GetModerationAction(ctx context.Context, req api.GetModerationActionRequestObject) (api.GetModerationActionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	a, err := s.Store.Q.GetModerationAction(ctx, req.ActionId)
	if err != nil {
		return nil, err
	}
	if !a.AffectedUser.Valid || a.AffectedUser.UUID != u.ID {
		if _, scope, err := s.moderationScope(ctx); err != nil || !s.covers(ctx, s.Store.Q, scope, a.TargetType, a.TargetID) {
			return nil, errNotFound("moderation action")
		}
	}
	return api.GetModerationAction200JSONResponse(s.actionView(ctx, a)), nil
}

func (s *Server) SetUserRole(ctx context.Context, req api.SetUserRoleRequestObject) (api.SetUserRoleResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if !isAdmin(u) {
		return nil, errForbidden("admins_only", "only an administrator can change roles")
	}
	handle := strings.ToLower(strings.TrimSpace(req.Body.Handle))
	if handle == u.Handle && req.Body.Role != "ADMIN" {
		return nil, errForbidden("self_demotion", "ask another administrator to change your own role")
	}
	var updated db.AppUser
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		updated, err = q.SetUserRoleByHandle(ctx, db.SetUserRoleByHandleParams{Handle: handle, Role: db.UserRole(req.Body.Role)})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound("user")
		} else if err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: "UserRoleChanged", AggregateType: "user", AggregateID: updated.ID,
			Actor: pg.UUID(u.ID), Payload: map[string]any{"role": req.Body.Role}})
	})
	if err != nil {
		return nil, err
	}
	return api.SetUserRole200JSONResponse(toUser(updated)), nil
}

func (s *Server) actionView(ctx context.Context, a db.ModerationAction) api.ModerationAction {
	mod := ""
	if m, err := s.Store.Q.GetUser(ctx, a.ModeratorID); err == nil {
		mod = m.Handle
	}
	var affected *string
	if a.AffectedUser.Valid {
		if u, err := s.Store.Q.GetUser(ctx, a.AffectedUser.UUID); err == nil {
			affected = &u.Handle
		}
	}
	v := toActionView(a, mod, affected)
	v.DebateTitle = s.titleOf(ctx, a)
	return v
}

func toActionView(a db.ModerationAction, moderator string, affected *string) api.ModerationAction {
	return api.ModerationAction{Id: a.ID, ReportId: pg.UUIDOrNil(a.ReportID), ModeratorHandle: moderator, Action: string(a.Action),
		TargetType: a.TargetType, TargetId: a.TargetID, AffectedHandle: affected, Reason: a.Reason,
		AppealStatus: api.ModerationActionAppealStatus(a.AppealStatus), AppealText: pg.StrPtr(a.AppealText),
		AppealReason: pg.StrPtr(a.AppealReason), CreatedAt: ts(a.CreatedAt)}
}
