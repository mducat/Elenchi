package httpapi

import (
	"context"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
)

// An argument or an objection is a proposal. Someone else reviews it, and says why when they
// refuse it. Its author can then ask for another opinion, and can withdraw it at any time.

// minReason is how much it takes to say why, for a refusal as for an objection.
const minReason = 10

type proposal struct {
	kind      string // inference | conflict
	id        uuid.UUID
	debate    uuid.UUID
	author    uuid.NullUUID
	status    db.ReviewStatus
	withdrawn bool // by its author; moderation can retract an objection too
}

func lockInference(ctx context.Context, q *db.Queries, id uuid.UUID) (proposal, error) {
	i, err := q.LockInference(ctx, id)
	return proposal{"inference", i.ID, i.DebateID, i.CreatedBy, i.ReviewStatus, i.WithdrawnAt.Valid}, err
}

func lockConflict(ctx context.Context, q *db.Queries, id uuid.UUID) (proposal, error) {
	c, err := q.LockConflict(ctx, id)
	return proposal{"conflict", c.ID, c.DebateID, c.CreatedBy, c.ReviewStatus, c.WithdrawnAt.Valid}, err
}

// settle gives a proposal the status that its reviews say.
func (p proposal) settle(ctx context.Context, q *db.Queries) error {
	var err error
	if p.kind == "inference" {
		_, err = q.SettleInference(ctx, p.id)
	} else {
		_, err = q.SettleConflict(ctx, p.id)
	}
	return err
}

func (s *Server) review(ctx context.Context, q *db.Queries, u db.AppUser, p proposal, d api.ReviewDecision) error {
	if err := s.checkReview(ctx, q, u, p.author); err != nil {
		return err
	}
	past, err := q.ListReviews(ctx, p.id)
	if err != nil {
		return err
	}
	// What was validated stands until its words change: it can then be checked again.
	outdated := p.status == db.ReviewStatusVALIDATED && len(past) > 0 && past[len(past)-1].OutdatedAt.Valid
	if p.status != db.ReviewStatusPROPOSED && !outdated {
		return errConflict("already_reviewed", "this proposal does not await a review any more")
	}
	for _, r := range past {
		if r.ReviewerID == u.ID && r.Reply.Valid && !r.OutdatedAt.Valid {
			return errForbidden("second_reviewer", "you refused this proposal, and its author asked for somebody else's opinion")
		}
	}
	reason := ""
	if d.Reason != nil {
		reason = strings.TrimSpace(*d.Reason)
	}
	r := db.CreateReviewParams{ID: uuid.New(), DebateID: p.debate, ReviewerID: u.ID, Decision: db.ReviewStatusVALIDATED, Reason: pg.Text(reason)}
	outcome := notify.ProposalValidated
	if d.Decision == api.REJECT {
		if len([]rune(reason)) < minReason {
			return errUnprocessable("reason_required", "say why you refuse this proposal (≥ 10 characters)")
		}
		r.Decision, outcome = db.ReviewStatusREJECTED, notify.ProposalRejected
	}
	event := events.InferenceReviewed
	if p.kind == "inference" {
		r.InferenceID = pg.UUID(p.id)
	} else {
		r.ConflictID = pg.UUID(p.id)
		event = map[db.ReviewStatus]string{db.ReviewStatusVALIDATED: events.ConflictValidated, db.ReviewStatusREJECTED: events.ConflictRejected}[r.Decision]
	}
	if err := q.CreateReview(ctx, r); err != nil {
		return err
	}
	if err := p.settle(ctx, q); err != nil {
		return err
	}
	if err := notify.Send(ctx, q, notify.Notification{To: p.author, Type: outcome, DebateID: p.debate,
		SubjectType: p.kind, SubjectID: p.id, Actor: pg.UUID(u.ID)}); err != nil {
		return err
	}
	return events.Append(ctx, q, service, events.Event{Type: event, AggregateType: p.kind, AggregateID: p.id,
		Actor: pg.UUID(u.ID), Payload: map[string]any{"decision": r.Decision, "review": len(past) + 1}})
}

// own refuses what only the author of a proposal can do.
func (p proposal) own(u db.AppUser) error {
	if !p.author.Valid || p.author.UUID != u.ID {
		return errForbidden("not_author", "only the author of this proposal can do that")
	}
	return nil
}

// appeal sends a refused proposal back to review, by somebody else. Two refusals in a row settle
// it until its words change: nobody asks again and again until someone says yes.
func (p proposal) appeal(ctx context.Context, q *db.Queries, u db.AppUser, text string) error {
	if err := p.own(u); err != nil {
		return err
	}
	past, err := q.ListReviews(ctx, p.id)
	if err != nil {
		return err
	}
	if p.status != db.ReviewStatusREJECTED || len(past) == 0 {
		return errConflict("not_refused", "this proposal is not refused")
	}
	n := len(past)
	if n > 1 && past[n-2].Reply.Valid && !past[n-1].OutdatedAt.Valid {
		return errConflict("refused_twice", "two people refused this proposal: correct its words first")
	}
	text = strings.TrimSpace(text)
	if len([]rune(text)) < minReason {
		return errUnprocessable("reason_required", "say what the refusal missed (≥ 10 characters)")
	}
	if err := q.ContestReview(ctx, db.ContestReviewParams{ID: past[n-1].ID, Reply: pg.Text(text)}); err != nil {
		return err
	}
	if err := p.settle(ctx, q); err != nil {
		return err
	}
	return p.record(ctx, q, events.ReviewContested, u.ID)
}

func appealWith(text string) func(proposal, context.Context, *db.Queries, db.AppUser) error {
	return func(p proposal, ctx context.Context, q *db.Queries, u db.AppUser) error {
		return p.appeal(ctx, q, u, text)
	}
}

func (p proposal) withdraw(ctx context.Context, q *db.Queries, u db.AppUser) error {
	if err := p.own(u); err != nil {
		return err
	}
	switch {
	case p.withdrawn:
		return nil
	case p.status == db.ReviewStatusRETRACTED:
		return errConflict("retracted", "moderation retracted this proposal")
	case p.status == db.ReviewStatusREJECTED:
		return errConflict("refused", "this proposal is already out of the debate: it was refused")
	}
	return p.leave(ctx, q, u.ID)
}

// leave takes a proposal out of the debate for its author, or for the author of the post that makes it.
func (p proposal) leave(ctx context.Context, q *db.Queries, actor uuid.UUID) error {
	var err error
	if p.kind == "inference" {
		err = q.WithdrawInference(ctx, p.id)
	} else {
		err = q.WithdrawConflict(ctx, p.id)
	}
	if err != nil {
		return err
	}
	return p.record(ctx, q, events.ProposalWithdrawn, actor)
}

func (p proposal) putBack(ctx context.Context, q *db.Queries, u db.AppUser) error {
	if err := p.own(u); err != nil {
		return err
	}
	if !p.withdrawn {
		return nil
	}
	return p.comeBack(ctx, q, u.ID)
}

func (p proposal) comeBack(ctx context.Context, q *db.Queries, actor uuid.UUID) error {
	if err := p.settle(ctx, q); err != nil {
		return err
	}
	return p.record(ctx, q, events.ProposalPutBack, actor)
}

func (p proposal) record(ctx context.Context, q *db.Queries, event string, actor uuid.UUID) error {
	return events.Append(ctx, q, service, events.Event{Type: event, AggregateType: p.kind, AggregateID: p.id, Actor: pg.UUID(actor)})
}

// change applies one of the above to a proposal, which nobody else changes meanwhile.
func (s *Server) change(ctx context.Context, lock func(context.Context, *db.Queries, uuid.UUID) (proposal, error), id uuid.UUID,
	do func(proposal, context.Context, *db.Queries, db.AppUser) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		p, err := lock(ctx, q, id)
		if err != nil {
			return err
		}
		return do(p, ctx, q, u)
	})
}

func (s *Server) ReviewInference(ctx context.Context, req api.ReviewInferenceRequestObject) (api.ReviewInferenceResponseObject, error) {
	var inf db.Inference
	var premises, values []uuid.UUID
	err := s.change(ctx, lockInference, req.InferenceId, func(p proposal, ctx context.Context, q *db.Queries, u db.AppUser) error {
		err := s.review(ctx, q, u, p, *req.Body)
		if err != nil {
			return err
		}
		if inf, err = q.GetInference(ctx, p.id); err != nil {
			return err
		}
		ps, err := q.ListDebatePremises(ctx, p.debate)
		if err != nil {
			return err
		}
		for _, x := range ps {
			if x.InferenceID == p.id {
				premises = append(premises, x.StatementID)
			}
		}
		vs, err := q.ListDebateInferenceValues(ctx, p.debate)
		for _, v := range vs {
			if v.InferenceID == p.id {
				values = append(values, v.ValueID)
			}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.ReviewInference200JSONResponse(toInference(inf, premises, values)), nil
}

func (s *Server) ReviewConflict(ctx context.Context, req api.ReviewConflictRequestObject) (api.ReviewConflictResponseObject, error) {
	var c db.Conflict
	err := s.change(ctx, lockConflict, req.ConflictId, func(p proposal, ctx context.Context, q *db.Queries, u db.AppUser) error {
		err := s.review(ctx, q, u, p, *req.Body)
		if err == nil {
			c, err = q.GetConflict(ctx, p.id)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.ReviewConflict200JSONResponse(toConflict(c)), nil
}

func (s *Server) AppealInference(ctx context.Context, req api.AppealInferenceRequestObject) (api.AppealInferenceResponseObject, error) {
	return api.AppealInference204Response{}, s.change(ctx, lockInference, req.InferenceId, appealWith(req.Body.Text))
}

func (s *Server) AppealConflict(ctx context.Context, req api.AppealConflictRequestObject) (api.AppealConflictResponseObject, error) {
	return api.AppealConflict204Response{}, s.change(ctx, lockConflict, req.ConflictId, appealWith(req.Body.Text))
}

func (s *Server) WithdrawInference(ctx context.Context, req api.WithdrawInferenceRequestObject) (api.WithdrawInferenceResponseObject, error) {
	return api.WithdrawInference204Response{}, s.change(ctx, lockInference, req.InferenceId, proposal.withdraw)
}

func (s *Server) WithdrawConflict(ctx context.Context, req api.WithdrawConflictRequestObject) (api.WithdrawConflictResponseObject, error) {
	return api.WithdrawConflict204Response{}, s.change(ctx, lockConflict, req.ConflictId, proposal.withdraw)
}

func (s *Server) PutBackInference(ctx context.Context, req api.PutBackInferenceRequestObject) (api.PutBackInferenceResponseObject, error) {
	return api.PutBackInference204Response{}, s.change(ctx, lockInference, req.InferenceId, proposal.putBack)
}

func (s *Server) PutBackConflict(ctx context.Context, req api.PutBackConflictRequestObject) (api.PutBackConflictResponseObject, error) {
	return api.PutBackConflict204Response{}, s.change(ctx, lockConflict, req.ConflictId, proposal.putBack)
}
