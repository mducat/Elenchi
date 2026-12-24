package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/events"
	"elenchi/internal/i18n"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
)

type newInference struct {
	DebateID   uuid.UUID
	Scheme     string
	Premises   []uuid.UUID
	Conclusion uuid.UUID
	Warrant    *uuid.UUID
	Qualifier  json.RawMessage
	Values     []uuid.UUID
	Actor      uuid.UUID
	Trace      json.RawMessage // assistant provenance when machine-suggested (F-13)
}

// createInference publishes an inference as PROPOSED and attaches the approved
// critical questions of its scheme (§6.1 step 7). Must run in a tx.
func createInference(ctx context.Context, q *db.Queries, ni newInference) (db.Inference, []uuid.UUID, error) {
	sch, ok := domain.Catalog[ni.Scheme]
	if !ok {
		return db.Inference{}, nil, errUnprocessable("unknown_scheme", "scheme is not in catalog "+domain.CatalogVersion)
	}
	seen := map[uuid.UUID]bool{}
	var premises []uuid.UUID
	for _, p := range ni.Premises {
		if p == ni.Conclusion {
			return db.Inference{}, nil, errUnprocessable("circular_inference", "a premise cannot be the conclusion")
		}
		if !seen[p] {
			seen[p] = true
			premises = append(premises, p)
		}
	}
	if len(premises) == 0 {
		return db.Inference{}, nil, errUnprocessable("no_premise", "an inference needs at least one premise")
	}
	// Canonical statements may be reused across debates; attach them to this one.
	for _, id := range append(append([]uuid.UUID{}, premises...), ni.Conclusion) {
		if _, err := q.GetStatement(ctx, id); err != nil {
			return db.Inference{}, nil, err
		}
		if err := q.AddDebateStatement(ctx, db.AddDebateStatementParams{DebateID: ni.DebateID, StatementID: id}); err != nil {
			return db.Inference{}, nil, err
		}
	}
	if len(ni.Qualifier) == 0 {
		ni.Qualifier = json.RawMessage("{}")
	}
	inf, err := q.CreateInference(ctx, db.CreateInferenceParams{
		ID: uuid.New(), DebateID: ni.DebateID, Scheme: sch.ID, SchemeVersion: sch.Version, Qualifier: ni.Qualifier,
		WarrantID: pg.UUIDPtr(ni.Warrant), ConclusionID: ni.Conclusion, CreatedBy: pg.UUID(ni.Actor),
		AssistantTrace: ni.Trace, ReviewStatus: db.ReviewStatusPROPOSED,
	})
	if err != nil {
		return inf, nil, err
	}
	for i, p := range premises {
		if err := q.AddPremise(ctx, db.AddPremiseParams{InferenceID: inf.ID, StatementID: p, PremiseRole: "PREMISE", Ordinal: int32(i)}); err != nil {
			return inf, nil, err
		}
	}
	for _, v := range ni.Values {
		if err := q.SetInferenceValue(ctx, db.SetInferenceValueParams{InferenceID: inf.ID, ValueID: v, ConfirmedBy: pg.UUID(ni.Actor)}); err != nil {
			return inf, nil, err
		}
	}
	for _, t := range sch.Questions {
		if _, err := q.CreateCriticalQuestion(ctx, db.CreateCriticalQuestionParams{
			ID: uuid.New(), InferenceID: pg.UUID(inf.ID), Scheme: sch.ID, CatalogID: pg.Text(t.ID), Prompt: t.Prompt,
		}); err != nil {
			return inf, nil, err
		}
	}
	return inf, premises, events.Append(ctx, q, service, events.Event{Type: events.InferenceProposed, AggregateType: "inference",
		AggregateID: inf.ID, Actor: pg.UUID(ni.Actor), Payload: map[string]any{"scheme": sch.ID, "scheme_version": sch.Version,
			"premises": len(premises), "assisted": len(ni.Trace) > 0}})
}

func (s *Server) CreateInference(ctx context.Context, req api.CreateInferenceRequestObject) (api.CreateInferenceResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	b := req.Body
	ni := newInference{DebateID: req.DebateId, Scheme: b.Scheme, Premises: b.PremiseIds, Conclusion: b.ConclusionId,
		Warrant: b.WarrantId, Qualifier: fromMap(b.Qualifier), Actor: u.ID}
	if b.ValueIds != nil {
		ni.Values = *b.ValueIds
	}
	var inf db.Inference
	var premises []uuid.UUID
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		inf, premises, err = createInference(ctx, q, ni)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.CreateInference201JSONResponse(toInference(inf, premises, ni.Values)), nil
}

func reviewOutcome(st db.ReviewStatus) string {
	if st == db.ReviewStatusVALIDATED {
		return notify.ProposalValidated
	}
	return notify.ProposalRejected
}

func reviewStatus(d api.ReviewDecisionDecision) db.ReviewStatus {
	if d == api.ReviewDecisionDecisionVALIDATE {
		return db.ReviewStatusVALIDATED
	}
	return db.ReviewStatusREJECTED
}

func (s *Server) ReviewInference(ctx context.Context, req api.ReviewInferenceRequestObject) (api.ReviewInferenceResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	var inf db.Inference
	var premises, values []uuid.UUID
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		cur, err := q.GetInference(ctx, req.InferenceId)
		if err != nil {
			return err
		}
		if err := s.checkReview(ctx, u, cur.CreatedBy); err != nil {
			return err
		}
		inf, err = q.ReviewInference(ctx, db.ReviewInferenceParams{ID: cur.ID, ReviewStatus: reviewStatus(req.Body.Decision), ReviewedBy: pg.UUID(u.ID)})
		if errors.Is(err, pgx.ErrNoRows) {
			return errConflict("already_reviewed", "this inference is no longer PROPOSED")
		} else if err != nil {
			return err
		}
		ps, err := q.ListDebatePremises(ctx, inf.DebateID)
		if err != nil {
			return err
		}
		for _, p := range ps {
			if p.InferenceID == inf.ID {
				premises = append(premises, p.StatementID)
			}
		}
		vs, err := q.ListDebateInferenceValues(ctx, inf.DebateID)
		if err != nil {
			return err
		}
		for _, v := range vs {
			if v.InferenceID == inf.ID {
				values = append(values, v.ValueID)
			}
		}
		if err := notify.Send(ctx, q, notify.Notification{To: inf.CreatedBy, Type: reviewOutcome(inf.ReviewStatus), DebateID: inf.DebateID,
			SubjectType: "inference", SubjectID: inf.ID, Actor: pg.UUID(u.ID)}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.InferenceReviewed, AggregateType: "inference",
			AggregateID: inf.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"decision": inf.ReviewStatus}})
	})
	if err != nil {
		return nil, err
	}
	return api.ReviewInference200JSONResponse(toInference(inf, premises, values)), nil
}

// SetPremiseScheme gives one premise its own type, or back the type of its argument. It changes
// how the premise is read and nothing that is computed, so it needs no review; but every reader
// sees it, so it is for the author of the argument and for those who may review.
func (s *Server) SetPremiseScheme(ctx context.Context, req api.SetPremiseSchemeRequestObject) (api.SetPremiseSchemeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	sch, ok := domain.Catalog[req.Body.Scheme]
	if !ok {
		return nil, errUnprocessable("unknown_scheme", "scheme is not in catalog "+domain.CatalogVersion)
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		inf, err := q.GetInference(ctx, req.InferenceId)
		if err != nil {
			return err
		}
		if inf.CreatedBy != pg.UUID(u.ID) {
			if ok, why, err := s.canReview(ctx, u); err != nil {
				return err
			} else if !ok {
				return errForbidden("review_not_allowed", why)
			}
		}
		own := sch.ID
		if own == inf.Scheme {
			own = "" // follows the argument
		}
		n, err := q.SetPremiseScheme(ctx, db.SetPremiseSchemeParams{InferenceID: inf.ID, StatementID: req.StatementId, Scheme: pg.Text(own)})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound("premise")
		}
		return events.Append(ctx, q, service, events.Event{Type: events.PremiseSchemeSet, AggregateType: "inference",
			AggregateID: inf.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"statement_id": req.StatementId, "scheme": sch.ID}})
	})
	if err != nil {
		return nil, err
	}
	return api.SetPremiseScheme204Response{}, nil
}

// createConflict publishes an objection as PROPOSED and tells the author of what it targets.
// Must run in a tx.
func createConflict(ctx context.Context, q *db.Queries, p db.CreateConflictParams) (db.Conflict, error) {
	c, err := q.CreateConflict(ctx, p)
	if err != nil {
		return c, err
	}
	if err := notifyObjection(ctx, q, c, p.CreatedBy.UUID); err != nil {
		return c, err
	}
	return c, events.Append(ctx, q, service, events.Event{Type: events.ConflictProposed, AggregateType: "conflict",
		AggregateID: c.ID, Actor: p.CreatedBy, Payload: map[string]any{"kind": c.Kind, "debate_id": c.DebateID}})
}

func (s *Server) CreateConflict(ctx context.Context, req api.CreateConflictRequestObject) (api.CreateConflictResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if _, err := s.readableDebate(ctx, b.DebateId); err != nil {
		return nil, err
	}
	switch b.Kind {
	case api.ConflictKindUNDERCUT:
		if b.TargetInferenceId == nil || b.TargetStatementId != nil {
			return nil, errUnprocessable("invalid_target", "an UNDERCUT targets an inference (target_inference_id only)")
		}
	default:
		if b.TargetStatementId == nil || b.TargetInferenceId != nil {
			return nil, errUnprocessable("invalid_target", "REBUT and UNDERMINE target a statement (target_statement_id only)")
		}
	}
	if (b.SourceInferenceId == nil) == (b.SourceStatementId == nil) {
		return nil, errUnprocessable("invalid_source", "give exactly one of source_inference_id or source_statement_id")
	}
	// Burden of proof (§10.2): "I disagree" is not a structured objection.
	rationale := ""
	if b.Rationale != nil {
		rationale = strings.TrimSpace(*b.Rationale)
	}
	if len([]rune(rationale)) < 10 && b.CriticalQuestionId == nil {
		return nil, errUnprocessable("rationale_required", "explain the objection (≥ 10 characters) or reference a critical question")
	}
	var c db.Conflict
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		for _, id := range []*uuid.UUID{b.SourceInferenceId, b.TargetInferenceId} {
			if id == nil {
				continue
			}
			inf, err := q.GetInference(ctx, *id)
			if err != nil {
				return err
			}
			if inf.DebateID != b.DebateId {
				return errUnprocessable("debate_mismatch", "inference belongs to another debate")
			}
		}
		for _, id := range []*uuid.UUID{b.SourceStatementId, b.TargetStatementId} {
			if id == nil {
				continue
			}
			if _, err := q.GetStatement(ctx, *id); err != nil {
				return err
			}
			if err := q.AddDebateStatement(ctx, db.AddDebateStatementParams{DebateID: b.DebateId, StatementID: *id}); err != nil {
				return err
			}
		}
		if b.CriticalQuestionId != nil {
			if _, err := q.GetCriticalQuestion(ctx, *b.CriticalQuestionId); err != nil {
				return err
			}
		}
		var err error
		c, err = createConflict(ctx, q, db.CreateConflictParams{
			ID: uuid.New(), DebateID: b.DebateId, Kind: db.ConflictKind(b.Kind),
			SourceInferenceID: pg.UUIDPtr(b.SourceInferenceId), SourceStatementID: pg.UUIDPtr(b.SourceStatementId),
			TargetStatementID: pg.UUIDPtr(b.TargetStatementId), TargetInferenceID: pg.UUIDPtr(b.TargetInferenceId),
			Rationale: pg.Text(rationale), CriticalQuestionID: pg.UUIDPtr(b.CriticalQuestionId), CreatedBy: pg.UUID(u.ID),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.CreateConflict201JSONResponse(toConflict(c)), nil
}

func (s *Server) ReviewConflict(ctx context.Context, req api.ReviewConflictRequestObject) (api.ReviewConflictResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	var c db.Conflict
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		cur, err := q.GetConflict(ctx, req.ConflictId)
		if err != nil {
			return err
		}
		if err := s.checkReview(ctx, u, cur.CreatedBy); err != nil {
			return err
		}
		c, err = q.ReviewConflict(ctx, db.ReviewConflictParams{ID: cur.ID, ReviewStatus: reviewStatus(req.Body.Decision), ReviewedBy: pg.UUID(u.ID)})
		if errors.Is(err, pgx.ErrNoRows) {
			return errConflict("already_reviewed", "this conflict is no longer PROPOSED")
		} else if err != nil {
			return err
		}
		if err := notify.Send(ctx, q, notify.Notification{To: c.CreatedBy, Type: reviewOutcome(c.ReviewStatus), DebateID: c.DebateID,
			SubjectType: "conflict", SubjectID: c.ID, Actor: pg.UUID(u.ID)}); err != nil {
			return err
		}
		typ := events.ConflictRejected
		if c.ReviewStatus == db.ReviewStatusVALIDATED {
			typ = events.ConflictValidated
		}
		return events.Append(ctx, q, service, events.Event{Type: typ, AggregateType: "conflict", AggregateID: c.ID, Actor: pg.UUID(u.ID)})
	})
	if err != nil {
		return nil, err
	}
	return api.ReviewConflict200JSONResponse(toConflict(c)), nil
}

func (s *Server) ListDebateCriticalQuestions(ctx context.Context, req api.ListDebateCriticalQuestionsRequestObject) (api.ListDebateCriticalQuestionsResponseObject, error) {
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListDebateCriticalQuestions(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out := make([]api.CriticalQuestion, 0, len(rows))
	for _, r := range rows {
		out = append(out, toCQ(i18n.FromContext(ctx), r))
	}
	ptrs := make([]*api.CriticalQuestion, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	if err := s.decorateDebateCQs(ctx, req.DebateId, ptrs); err != nil {
		return nil, err
	}
	return api.ListDebateCriticalQuestions200JSONResponse(out), nil
}

func (s *Server) AnswerCriticalQuestion(ctx context.Context, req api.AnswerCriticalQuestionRequestObject) (api.AnswerCriticalQuestionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	var out db.CriticalQuestion
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		cq, err := q.GetCriticalQuestion(ctx, req.CqId)
		if err != nil {
			return err
		}
		if !cq.InferenceID.Valid {
			return errUnprocessable("unattached_question", "question is not attached to an inference")
		}
		inf, err := q.GetInference(ctx, cq.InferenceID.UUID)
		if err != nil {
			return err
		}
		if cq.Status != db.QcStatusOPEN {
			return errConflict("not_open", "this critical question is already "+string(cq.Status))
		}
		if b.Mode == api.CONCEDE {
			if (!inf.CreatedBy.Valid || inf.CreatedBy.UUID != u.ID) && !isReviewer(u) {
				return errForbidden("not_author", "only the inference author can concede a critical question")
			}
			out, err = q.AnswerCriticalQuestion(ctx, db.AnswerCriticalQuestionParams{ID: cq.ID, Status: db.QcStatusCONCEDED, AnsweredBy: pg.UUID(u.ID)})
		} else {
			var answerID uuid.UUID
			switch {
			case b.AnswerStatementId != nil:
				if _, err := q.GetStatement(ctx, *b.AnswerStatementId); err != nil {
					return err
				}
				answerID = *b.AnswerStatementId
				if err := q.AddDebateStatement(ctx, db.AddDebateStatementParams{DebateID: inf.DebateID, StatementID: answerID}); err != nil {
					return err
				}
			case b.Answer != nil:
				st, err := createStatement(ctx, q, statementFromCreate(inf.DebateID, u.ID, *b.Answer))
				if err != nil {
					return err
				}
				answerID = st.ID
			default:
				return errUnprocessable("answer_required", "ANSWER needs answer_statement_id or answer")
			}
			// ANSWERED means a response exists; its assessment is separate (§4.1).
			out, err = q.AnswerCriticalQuestion(ctx, db.AnswerCriticalQuestionParams{ID: cq.ID, Status: db.QcStatusANSWERED,
				AnswerStatementID: pg.UUID(answerID), AnsweredBy: pg.UUID(u.ID)})
		}
		if err != nil {
			return err
		}
		if out.Status == db.QcStatusANSWERED {
			if err := notify.Send(ctx, q, notify.Notification{To: inf.CreatedBy, Type: notify.QuestionAnswered, DebateID: inf.DebateID,
				SubjectType: "critical_question", SubjectID: cq.ID, Actor: pg.UUID(u.ID)}); err != nil {
				return err
			}
		}
		return events.Append(ctx, q, service, events.Event{Type: events.CriticalQuestionAnswered, AggregateType: "critical_question",
			AggregateID: cq.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"status": out.Status}})
	})
	if err != nil {
		return nil, err
	}
	return api.AnswerCriticalQuestion200JSONResponse(toCQ(i18n.FromContext(ctx), out)), nil
}

func (s *Server) CreateTask(ctx context.Context, req api.CreateTaskRequestObject) (api.CreateTaskResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if _, err := s.readableDebate(ctx, b.DebateId); err != nil {
		return nil, err
	}
	desc := ""
	if b.Description != nil {
		desc = *b.Description
	}
	var t db.ResearchTask
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		t, err = q.CreateResearchTask(ctx, db.CreateResearchTaskParams{
			ID: uuid.New(), DebateID: b.DebateId, Title: strings.TrimSpace(b.Title), Description: desc,
			ClosureCriteria: strings.TrimSpace(b.ClosureCriteria), OwnerID: pg.UUIDPtr(b.OwnerId), DueAt: pg.Time(b.DueAt), CreatedBy: u.ID,
		})
		if err != nil {
			return err
		}
		if b.CriticalQuestionId != nil {
			cq, err := q.GetCriticalQuestion(ctx, *b.CriticalQuestionId)
			if err != nil {
				return err
			}
			if cq.InferenceID.Valid {
				inf, err := q.GetInference(ctx, cq.InferenceID.UUID)
				if err != nil {
					return err
				}
				if inf.DebateID != b.DebateId {
					return errUnprocessable("debate_mismatch", "critical question belongs to another debate")
				}
			}
			if err := q.LinkCriticalQuestionTask(ctx, db.LinkCriticalQuestionTaskParams{ID: cq.ID, TaskID: pg.UUID(t.ID)}); err != nil {
				return err
			}
		}
		return events.Append(ctx, q, service, events.Event{Type: events.ResearchTaskCreated, AggregateType: "research_task",
			AggregateID: t.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"critical_question_id": b.CriticalQuestionId}})
	})
	if err != nil {
		return nil, err
	}
	return api.CreateTask201JSONResponse(toTask(t)), nil
}

func (s *Server) ListDebateTasks(ctx context.Context, req api.ListDebateTasksRequestObject) (api.ListDebateTasksResponseObject, error) {
	if _, err := s.readableDebate(ctx, req.DebateId); err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListDebateTasks(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out := make([]api.ResearchTask, 0, len(rows))
	for _, r := range rows {
		out = append(out, toTask(r))
	}
	return api.ListDebateTasks200JSONResponse(out), nil
}

// AssessAnswer records one participant's verdict on the current answer of a critical
// question and recomputes the aggregate (agreement, not volume — see domain.AggregateVerdicts).
func (s *Server) AssessAnswer(ctx context.Context, req api.AssessAnswerRequestObject) (api.AssessAnswerResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	note := ""
	if b.Note != nil {
		note = strings.TrimSpace(*b.Note)
	}
	var out db.CriticalQuestion
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		cq, err := q.GetCriticalQuestion(ctx, req.CqId)
		if err != nil {
			return err
		}
		if !cq.AnswerStatementID.Valid || cq.Status == db.QcStatusCONCEDED {
			return errConflict("no_answer", "there is no answer to assess")
		}
		if cq.AnsweredBy.Valid && cq.AnsweredBy.UUID == u.ID {
			return errForbidden("self_assessment", "another participant must judge your answer")
		}
		if ok, why, err := s.canReview(ctx, u); err != nil {
			return err
		} else if !ok {
			return errForbidden("review_not_allowed", why)
		}
		if _, err := q.UpsertAssessment(ctx, db.UpsertAssessmentParams{
			ID: uuid.New(), CriticalQuestionID: cq.ID, AnswerStatementID: cq.AnswerStatementID.UUID,
			AssessorID: u.ID, Verdict: db.AnswerVerdict(b.Verdict), Note: pg.Text(note),
		}); err != nil {
			return err
		}
		verdicts, err := q.ListAnswerVerdicts(ctx, db.ListAnswerVerdictsParams{CriticalQuestionID: cq.ID, AnswerStatementID: cq.AnswerStatementID.UUID})
		if err != nil {
			return err
		}
		vs := make([]string, len(verdicts))
		for i, v := range verdicts {
			vs[i] = string(v)
		}
		agg := domain.AggregateVerdicts(vs)
		status := db.QcStatus(domain.StatusForAssessment(agg))
		out, err = q.SetCriticalQuestionAssessment(ctx, db.SetCriticalQuestionAssessmentParams{ID: cq.ID, AnswerAssessment: agg, Status: status})
		if err != nil {
			return err
		}
		if cq.InferenceID.Valid {
			inf, err := q.GetInference(ctx, cq.InferenceID.UUID)
			if err != nil {
				return err
			}
			if err := notify.Send(ctx, q, notify.Notification{To: cq.AnsweredBy, Type: notify.AnswerAssessed, DebateID: inf.DebateID,
				SubjectType: "critical_question", SubjectID: cq.ID, Actor: pg.UUID(u.ID)}); err != nil {
				return err
			}
		}
		payload := map[string]any{"verdict": b.Verdict, "assessment": agg, "answer_statement_id": cq.AnswerStatementID.UUID}
		if status != cq.Status {
			payload["status_change"] = string(cq.Status) + "→" + string(status)
		}
		return events.Append(ctx, q, service, events.Event{Type: events.CriticalQuestionAssessed, AggregateType: "critical_question",
			AggregateID: cq.ID, Actor: pg.UUID(u.ID), Payload: payload})
	})
	if err != nil {
		return nil, err
	}
	res := toCQ(i18n.FromContext(ctx), out)
	if err := s.decorateCQs(ctx, out.InferenceID, []*api.CriticalQuestion{&res}); err != nil {
		return nil, err
	}
	return api.AssessAnswer200JSONResponse(res), nil
}

// decorateCQs adds verdict counts and the caller's own verdict for the current answers.
func (s *Server) decorateCQs(ctx context.Context, inferenceID uuid.NullUUID, cqs []*api.CriticalQuestion) error {
	if !inferenceID.Valid || len(cqs) == 0 {
		return nil
	}
	inf, err := s.Store.Q.GetInference(ctx, inferenceID.UUID)
	if err != nil {
		return err
	}
	return s.decorateDebateCQs(ctx, inf.DebateID, cqs)
}

func (s *Server) decorateDebateCQs(ctx context.Context, debateID uuid.UUID, cqs []*api.CriticalQuestion) error {
	counts, err := s.Store.Q.ListDebateAssessmentCounts(ctx, debateID)
	if err != nil {
		return err
	}
	by := map[uuid.UUID]*api.VerdictCounts{}
	for _, c := range counts {
		vc := by[c.CriticalQuestionID]
		if vc == nil {
			vc = &api.VerdictCounts{}
			by[c.CriticalQuestionID] = vc
		}
		switch c.Verdict {
		case db.AnswerVerdictSETTLES:
			vc.Settles = int(c.N)
		case db.AnswerVerdictPARTLY:
			vc.Partly = int(c.N)
		case db.AnswerVerdictDOESNOTSETTLE:
			vc.DoesNotSettle = int(c.N)
		}
	}
	mine := map[uuid.UUID]api.Verdict{}
	if u, ok := currentUser(ctx); ok {
		rows, err := s.Store.Q.ListMyDebateVerdicts(ctx, db.ListMyDebateVerdictsParams{DebateID: debateID, AssessorID: u.ID})
		if err != nil {
			return err
		}
		for _, r := range rows {
			mine[r.CriticalQuestionID] = api.Verdict(r.Verdict)
		}
	}
	for _, q := range cqs {
		if q.AnswerStatementId == nil {
			continue
		}
		vc := by[q.Id]
		if vc == nil {
			vc = &api.VerdictCounts{}
		}
		q.Verdicts = vc
		if v, ok := mine[q.Id]; ok {
			v := v
			q.MyVerdict = &v
		}
	}
	return nil
}
