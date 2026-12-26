package httpapi

import (
	"context"
	"slices"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/i18n"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
)

// notifyObjection tells the author of the targeted statement or argument.
func notifyObjection(ctx context.Context, q *db.Queries, c db.Conflict, actor uuid.UUID) error {
	var to uuid.NullUUID
	switch {
	case c.TargetStatementID.Valid:
		st, err := q.GetStatement(ctx, c.TargetStatementID.UUID)
		if err != nil {
			return err
		}
		to = st.CreatedBy
	case c.TargetInferenceID.Valid:
		inf, err := q.GetInference(ctx, c.TargetInferenceID.UUID)
		if err != nil {
			return err
		}
		to = inf.CreatedBy
	}
	return notify.Send(ctx, q, notify.Notification{To: to, Type: notify.Objection, DebateID: c.DebateID,
		SubjectType: "conflict", SubjectID: c.ID, Actor: pg.UUID(actor)})
}

func (s *Server) ListNotifications(ctx context.Context, _ api.ListNotificationsRequestObject) (api.ListNotificationsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	q := s.Store.Q
	rows, err := q.ListNotifications(ctx, db.ListNotificationsParams{UserID: u.ID, MaxResults: 40})
	if err != nil {
		return nil, err
	}
	unread, err := q.CountUnreadNotifications(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := api.ListNotifications200JSONResponse{Items: []api.Notification{}, Unread: int(unread)}
	out.AwaitingReview = slices.Grow(out.AwaitingReview, 1) // [] rather than null when nothing awaits
	for _, n := range rows {
		item := api.Notification{Id: n.ID, Type: api.NotificationType(n.Type), SubjectType: n.SubjectType, SubjectId: n.SubjectID,
			DebateId: pg.UUIDOrNil(n.DebateID), CreatedAt: ts(n.CreatedAt), Read: n.ReadAt.Valid, ActorHandle: pg.StrPtr(n.ActorHandle)}
		text, stmt := s.describeSubject(ctx, n.SubjectType, n.SubjectID)
		if text != "" {
			item.Text = &text
		}
		if stmt != uuid.Nil {
			item.StatementId = &stmt
		}
		if n.Type == notify.ProposalRejected && n.ActorID.Valid {
			if past, err := q.ListReviews(ctx, n.SubjectID); err == nil {
				for _, r := range past {
					if r.ReviewerID == n.ActorID.UUID && r.Reason.Valid {
						why := truncate(r.Reason.String, 280)
						item.Reason = &why
					}
				}
			}
		}
		out.Items = append(out.Items, item)
	}
	if ok, _, err := s.canReview(ctx, s.Store.Q, u); err == nil && ok {
		debates, err := q.ListReviewableDebates(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		for _, d := range debates {
			out.AwaitingReview = append(out.AwaitingReview, struct {
				Count    int       `json:"count"`
				DebateId uuid.UUID `json:"debate_id"`
				Title    string    `json:"title"`
			}{Count: int(d.Awaiting), DebateId: d.ID, Title: d.Title})
		}
	}
	return out, nil
}

func (s *Server) MarkNotificationsRead(ctx context.Context, req api.MarkNotificationsReadRequestObject) (api.MarkNotificationsReadResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil || req.Body.Ids == nil {
		err = s.Store.Q.MarkAllNotificationsRead(ctx, u.ID)
	} else {
		err = s.Store.Q.MarkNotificationsRead(ctx, db.MarkNotificationsReadParams{UserID: u.ID, Ids: *req.Body.Ids})
	}
	if err != nil {
		return nil, err
	}
	return api.MarkNotificationsRead204Response{}, nil
}

// describeSubject resolves, at read time, a short text for a notification and the
// statement to open. Hidden content stays hidden; a vanished subject yields "".
func (s *Server) describeSubject(ctx context.Context, typ string, id uuid.UUID) (string, uuid.UUID) {
	q := s.Store.Q
	stmt := func(sid uuid.UUID) string {
		st, err := q.GetStatement(ctx, sid)
		if err != nil {
			return ""
		}
		return s.maskStatement(ctx, st.ID, st.Text)
	}
	conclusion := func(infID uuid.UUID) uuid.UUID {
		inf, err := q.GetInference(ctx, infID)
		if err != nil {
			return uuid.Nil
		}
		return inf.ConclusionID
	}
	switch typ {
	case "statement":
		st, err := q.GetCurrentStatement(ctx, id)
		if err != nil {
			return "", uuid.Nil
		}
		return truncate(s.maskStatement(ctx, st.ID, st.Text), 140), st.ID
	case "conflict":
		c, err := q.GetConflict(ctx, id)
		if err != nil {
			return "", uuid.Nil
		}
		target := c.TargetStatementID.UUID
		if c.TargetInferenceID.Valid {
			target = conclusion(c.TargetInferenceID.UUID)
		}
		text := ""
		if c.SourceStatementID.Valid {
			text = stmt(c.SourceStatementID.UUID)
		} else if c.SourceInferenceID.Valid {
			text = stmt(conclusion(c.SourceInferenceID.UUID))
		}
		return truncate(text, 140), target
	case "inference":
		cid := conclusion(id)
		return truncate(stmt(cid), 140), cid
	case "critical_question":
		cq, err := q.GetCriticalQuestion(ctx, id)
		if err != nil {
			return "", uuid.Nil
		}
		target := uuid.Nil
		if cq.InferenceID.Valid {
			target = conclusion(cq.InferenceID.UUID)
		}
		return truncate(cqPrompt(i18n.FromContext(ctx), cq), 140), target
	case "research_task":
		t, err := q.GetTask(ctx, id)
		if err != nil {
			return "", uuid.Nil
		}
		return truncate(t.Title, 140), uuid.Nil
	case "contribution":
		c, err := q.GetContribution(ctx, id)
		if err != nil || c.RedactedAt.Valid {
			return "", uuid.Nil
		}
		return truncate(s.maskContribution(ctx, c), 140), uuid.Nil
	case "debate":
		d, err := q.GetDebate(ctx, id)
		if err != nil {
			return "", uuid.Nil
		}
		return truncate(d.Title, 140), uuid.Nil
	case "moderation_action":
		a, err := q.GetModerationAction(ctx, id)
		if err != nil {
			return "", uuid.Nil
		}
		return truncate(a.Reason, 140), uuid.Nil
	}
	return "", uuid.Nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
