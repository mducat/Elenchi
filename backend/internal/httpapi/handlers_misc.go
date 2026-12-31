package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/events"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/pipeline"
	"elenchi/internal/queue"
)

// ---- Evaluations (§7, §8) ----------------------------------------------------

func (s *Server) CreateEvaluation(ctx context.Context, req api.CreateEvaluationRequestObject) (api.CreateEvaluationResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if _, err := s.readableDebate(ctx, b.DebateId); err != nil {
		return nil, err
	}
	if b.ValueProfileId != nil {
		vp, err := s.Store.Q.GetValueProfile(ctx, *b.ValueProfileId)
		if err != nil {
			return nil, err
		}
		if !vp.IsPublic && (!vp.OwnerID.Valid || vp.OwnerID.UUID != u.ID) {
			return nil, errNotFound("value profile")
		}
	}
	params, _ := json.Marshal(map[string]any{"budget": argumentation.DefaultBudget()})
	var ev db.Evaluation
	var job db.Job
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		ev, err = q.CreateEvaluation(ctx, db.CreateEvaluationParams{ID: uuid.New(), DebateID: b.DebateId, Semantics: string(b.Semantics),
			ValueProfileID: pg.UUIDPtr(b.ValueProfileId), Parameters: params, EngineVersion: argumentation.EngineVersion, RequestedBy: pg.UUID(u.ID)})
		if err != nil {
			return err
		}
		job, err = queue.Enqueue(ctx, q, queue.KindEvaluation, pipeline.EvaluationPayload{EvaluationID: ev.ID}, 2, pg.UUID(u.ID))
		if err != nil {
			return err
		}
		if err := q.SetEvaluationJob(ctx, db.SetEvaluationJobParams{ID: ev.ID, JobID: pg.UUID(job.ID)}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.EvaluationRequested, AggregateType: "evaluation",
			AggregateID: ev.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"semantics": b.Semantics, "job_id": job.ID}})
	})
	if err != nil {
		return nil, err
	}
	return api.CreateEvaluation202JSONResponse(api.EvaluationAccepted{EvaluationId: ev.ID, JobId: job.ID, Status: "PENDING"}), nil
}

func (s *Server) GetEvaluation(ctx context.Context, req api.GetEvaluationRequestObject) (api.GetEvaluationResponseObject, error) {
	ev, err := s.Store.Q.GetEvaluation(ctx, req.EvaluationId)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, ev.DebateID); err != nil {
		return nil, err
	}
	if ev.ValueProfileID.Valid {
		vp, err := s.Store.Q.GetValueProfile(ctx, ev.ValueProfileID.UUID)
		if err != nil {
			return nil, err
		}
		u, _ := currentUser(ctx)
		if !vp.IsPublic && (!vp.OwnerID.Valid || vp.OwnerID.UUID != u.ID) {
			// Private value profiles stay private (§12.8: no political profiling).
			return nil, errNotFound("evaluation")
		}
	}
	status := ev.Status
	if status == "PENDING" && ev.JobID.Valid {
		if j, err := s.Store.Q.GetJob(ctx, ev.JobID.UUID); err == nil && j.Status == db.JobStatusDEAD {
			status = "FAILED"
		}
	}
	out := api.Evaluation{Id: ev.ID, DebateId: ev.DebateID, SnapshotId: pg.UUIDOrNil(ev.SnapshotID), JobId: pg.UUIDOrNil(ev.JobID),
		Semantics: ev.Semantics, ValueProfileId: pg.UUIDOrNil(ev.ValueProfileID), Status: api.EvaluationStatus(status),
		EngineVersion: ev.EngineVersion, Parameters: toMap(ev.Parameters), Result: toMapPtr(ev.Result),
		CreatedAt: ts(ev.CreatedAt), CompletedAt: pg.TimePtr(ev.CompletedAt)}
	return api.GetEvaluation200JSONResponse(out), nil
}

// ---- Jobs ----------------------------------------------------------------------

func (s *Server) readableJob(ctx context.Context, id uuid.UUID) (db.Job, error) {
	j, err := s.Store.Q.GetJob(ctx, id)
	if err != nil {
		return j, err
	}
	u, ok := currentUser(ctx)
	if !ok || !j.CreatedBy.Valid || (j.CreatedBy.UUID != u.ID && !isReviewer(u)) {
		return j, errNotFound("job") // 404, not 403: do not reveal existence (IDOR)
	}
	return j, nil
}

func (s *Server) GetJob(ctx context.Context, req api.GetJobRequestObject) (api.GetJobResponseObject, error) {
	j, err := s.readableJob(ctx, req.JobId)
	if err != nil {
		return nil, err
	}
	return api.GetJob200JSONResponse(toJob(j)), nil
}

// jobEvents streams job state changes as Server-Sent Events until a terminal state.
func (s *Server) jobEvents(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "jobId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "jobId must be a UUID")
		return
	}
	if _, err := s.readableJob(r.Context(), id); err != nil {
		mapError(s.Log, w, r, err)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "no_streaming", "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	last := ""
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		j, err := s.Store.Q.GetJob(ctx, id)
		if err != nil {
			return
		}
		b, _ := json.Marshal(toJob(j))
		if string(b) != last {
			last = string(b)
			fmt.Fprintf(w, "event: job\ndata: %s\n\n", b)
			fl.Flush()
		}
		switch j.Status {
		case db.JobStatusSUCCEEDED, db.JobStatusDEAD:
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// ---- Catalog --------------------------------------------------------------------

func (s *Server) ListSchemes(ctx context.Context, _ api.ListSchemesRequestObject) (api.ListSchemesResponseObject, error) {
	out := api.SchemeCatalog{Version: domain.CatalogVersion, Schemes: []api.Scheme{}}
	for _, id := range domain.SchemeIDs() {
		sc := domain.LocalizedScheme(domain.Catalog[id], i18n.FromContext(ctx))
		qs := make([]api.CriticalQuestionTemplate, 0, len(sc.Questions))
		for _, t := range sc.Questions {
			qs = append(qs, api.CriticalQuestionTemplate{Id: t.ID, Prompt: t.Prompt, Target: t.Target})
		}
		out.Schemes = append(out.Schemes, api.Scheme{Id: sc.ID, Version: sc.Version, Name: sc.Name, Description: sc.Description,
			PremiseRoles: sc.Premises, CriticalQuestions: qs})
	}
	return api.ListSchemes200JSONResponse(out), nil
}

func (s *Server) ListValues(ctx context.Context, _ api.ListValuesRequestObject) (api.ListValuesResponseObject, error) {
	rows, err := s.Store.Q.ListValues(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]api.Value, 0, len(rows))
	for _, v := range rows {
		out = append(out, api.Value{Id: v.ID, Name: v.Name, Domain: v.Domain, Definition: v.Definition, Version: int(v.Version)})
	}
	return api.ListValues200JSONResponse(out), nil
}

func (s *Server) ListValueProfiles(ctx context.Context, _ api.ListValueProfilesRequestObject) (api.ListValueProfilesResponseObject, error) {
	owner := uuid.NullUUID{}
	if u, ok := currentUser(ctx); ok {
		owner = pg.UUID(u.ID)
	}
	rows, err := s.Store.Q.ListVisibleValueProfiles(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]api.ValueProfile, 0, len(rows))
	for _, v := range rows {
		out = append(out, toValueProfile(v))
	}
	return api.ListValueProfiles200JSONResponse(out), nil
}

func (s *Server) CreateValueProfile(ctx context.Context, req api.CreateValueProfileRequestObject) (api.CreateValueProfileResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	vals, err := s.Store.Q.ListValues(ctx)
	if err != nil {
		return nil, err
	}
	known := map[uuid.UUID]bool{}
	for _, v := range vals {
		known[v.ID] = true
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range b.Priorities {
		if !known[id] || seen[id] {
			return nil, errUnprocessable("invalid_priorities", "priorities must be distinct known value ids")
		}
		seen[id] = true
	}
	pr, _ := json.Marshal(b.Priorities)
	public := b.IsPublic != nil && *b.IsPublic
	vp, err := s.Store.Q.CreateValueProfile(ctx, db.CreateValueProfileParams{ID: uuid.New(), Name: b.Name, Context: fromMap(b.Context),
		Priorities: pr, OwnerID: pg.UUID(u.ID), IsPublic: public})
	if err != nil {
		return nil, err
	}
	return api.CreateValueProfile201JSONResponse(toValueProfile(vp)), nil
}

// ---- Moderation (F-11) ----------------------------------------------------------

func (s *Server) CreateReport(ctx context.Context, req api.CreateReportRequestObject) (api.CreateReportResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if ok, err := s.reportTargetVisible(ctx, string(b.TargetType), b.TargetId); err != nil {
		return nil, err
	} else if !ok {
		return nil, errNotFound(string(b.TargetType))
	}
	var rep db.ModerationReport
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		var err error
		rep, err = q.CreateReport(ctx, db.CreateReportParams{ID: uuid.New(), ReporterID: u.ID, TargetType: string(b.TargetType),
			TargetID: b.TargetId, Reason: string(b.Reason), Details: pg.TextPtr(b.Details)})
		if err != nil {
			return err
		}
		// Report counts never change computed status (§10.1).
		return events.Append(ctx, q, service, events.Event{Type: events.ModerationReportCreated, AggregateType: "moderation_report",
			AggregateID: rep.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"target_type": rep.TargetType, "reason": rep.Reason}})
	})
	if err != nil {
		return nil, err
	}
	return api.CreateReport201JSONResponse(api.Report{Id: rep.ID, TargetType: rep.TargetType, TargetId: rep.TargetID,
		Reason: rep.Reason, Status: string(rep.Status), CreatedAt: ts(rep.CreatedAt)}), nil
}

// ---- Users (F-12, §12.8) ------------------------------------------------------------

func (s *Server) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetMe200JSONResponse(s.userView(ctx, u)), nil
}

func (s *Server) ExportMe(ctx context.Context, _ api.ExportMeRequestObject) (api.ExportMeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	cs, err := s.Store.Q.ListContributionsByAuthor(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	replies, err := s.repliedTo(ctx, ids)
	if err != nil {
		return nil, err
	}
	texts, err := s.Store.Q.ListTextsByAuthor(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	evs, err := s.Store.Q.ListEventsByActor(ctx, pg.UUID(u.ID))
	if err != nil {
		return nil, err
	}
	accepted, err := s.acceptedBy(ctx, u)
	if err != nil {
		return nil, err
	}
	sets, err := s.claimSets(ctx, u)
	if err != nil {
		return nil, err
	}
	own, err := s.ownViews(ctx, u)
	if err != nil {
		return nil, err
	}
	sides, err := s.sidesShownBy(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	choices, visits, err := s.pointsKept(ctx, u)
	if err != nil {
		return nil, err
	}
	me, settings := toUser(u), userSettings(u)
	me.Settings = &settings
	out := api.UserExport{User: me, Accepted: accepted, ClaimSets: sets, OwnViews: own, ShownSides: sides, PointChoices: choices, Visits: visits, Contributions: []api.Contribution{}, Texts: []api.WrittenText{}, Events: []map[string]any{}, ExportedAt: time.Now().UTC()}
	for _, c := range cs {
		post := toContribution(c, u.Handle)
		post.ReplyTo = replies[c.ID]
		out.Contributions = append(out.Contributions, post)
	}
	for _, t := range texts {
		out.Texts = append(out.Texts, api.WrittenText{Kind: t.Kind, About: t.About, Text: t.Text, WrittenAt: ts(t.WrittenAt)})
	}
	for _, e := range evs {
		out.Events = append(out.Events, map[string]any{"type": e.Type, "aggregate_type": e.AggregateType,
			"aggregate_id": e.AggregateID, "occurred_at": ts(e.OccurredAt), "payload": toMap(e.Payload)})
	}
	_ = s.Store.InTx(ctx, func(q *db.Queries) error {
		return events.Append(ctx, q, service, events.Event{Type: events.UserExportRequested, AggregateType: "user", AggregateID: u.ID, Actor: pg.UUID(u.ID)})
	})
	return api.ExportMe200JSONResponse(out), nil
}

func (s *Server) DeleteMe(ctx context.Context, _ api.DeleteMeRequestObject) (api.DeleteMeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	n := 0
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		cs, err := q.ListContributionsByAuthor(ctx, u.ID)
		if err != nil {
			return err
		}
		for _, c := range cs {
			if !c.RedactedAt.Valid {
				n++
			}
		}
		for _, erase := range []func(context.Context, uuid.UUID) error{
			q.RedactContributionsByAuthor, q.DeleteFormerTextsByAuthor, q.RedactQuotesByAuthor, // what they wrote
			q.RedactAnsweredClaimsByAuthor, q.DeleteSuggestionsByAuthor, // and what was read in it
			q.DeleteAcceptancesByUser, q.DeleteReconciliationsByUser, q.DeleteClaimSetsByUser, q.DeleteOwnViewsByUser, q.DeleteShownSidesByUser, q.DeletePointChoicesByUser, q.DeleteVisitsByUser,
			q.DeleteLLMProposalsByUser, q.DeleteLLMRefusalsByUser, q.DeleteWordingProposalsByUser, q.StopExchangesByUser, q.StopComparisonsByUser, q.StopResolutionsByUser, q.EraseResolutionStepsByAuthor, q.EraseTurnNotesByAuthor, q.EraseStanceReasonsByAuthor, q.EraseLLMKeysByUser, q.EraseHaltsByUser, q.EraseConnectorsByUser, q.DeleteFactCheckAnswersByUser, q.DeleteStartingFactDisputesByUser, q.ErasePageFindingsByUser, q.EraseFactRulingNotesByUser, q.UnplanPagesByUser, q.ClosePredictionPagesByUser, q.EraseIdeaDefinitionsByUser,
			q.DeleteCalculationCritiquesByUser, q.DeleteCalculationVersionsByUser, q.EraseCalculationRepliesByUser, q.DeleteCalculationsByUser,
			q.DeletePredictionObjectionsByUser, q.ErasePredictionRepliesByUser, q.DeleteForecastsByUser, q.EraseForecastsByUser, q.ErasePredictionResultsByUser, q.DeletePredictionsByUser,
			q.AnonymizeUser, q.DeleteUserSessions,
		} {
			if err := erase(ctx, u.ID); err != nil {
				return err
			}
		}
		left, err := q.LeaveSeatsByUser(ctx, u.ID)
		if err != nil {
			return err
		}
		for _, id := range left { // the exchanges that waited for them go on
			if err := passOn(ctx, q, db.Debate{ID: id}, uuid.NullUUID{}, nil); err != nil {
				return err
			}
		}
		if left, err = q.LeaveResolutionsByUser(ctx, u.ID); err != nil {
			return err
		}
		for _, id := range left {
			if err := settleResolution(ctx, q, id, uuid.NullUUID{}); err != nil {
				return err
			}
		}
		return events.Append(ctx, q, service, events.Event{Type: events.UserDeletionRequested, AggregateType: "user", AggregateID: u.ID})
	})
	if err != nil {
		return nil, err
	}
	retained := []string{
		"canonical statements and their version history (anonymized authorship) to preserve citation integrity",
		"the reasons given for objections and reviews (anonymized authorship), which explain where the arguments stand",
		"what was looked for and what it came to (anonymized authorship)",
		"how the questions of debates were reworded, and why (anonymized authorship)",
		"why debates were reopened, and the synthesis of those that were concluded (anonymized authorship)",
		"the calculations that others changed or criticised (anonymized authorship)",
		"the predictions that were sealed or that others answered (anonymized authorship)",
		"append-only audit events (identifiers only, no free text)",
	}
	return api.DeleteMe202JSONResponse(api.DeletionResult{Status: "ANONYMIZED", RedactedContributions: n, Retained: &retained}), nil
}

// debateEvents streams a debate's changes as Server-Sent Events: `event: change` with the
// kinds of objects that changed, so the interface refreshes what it shows. A comment line
// every 25 s keeps proxies from closing the stream.
func (s *Server) debateEvents(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "debateId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "debateId must be a UUID")
		return
	}
	if _, err := s.readableDebate(r.Context(), id); err != nil {
		mapError(s.Log, w, r, err)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok || s.Live == nil {
		writeError(w, http.StatusNotImplemented, "no_streaming", "live updates are not available")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	changes, stop := s.Live.Subscribe(id)
	defer stop()
	fmt.Fprint(w, "retry: 3000\nevent: ready\ndata: {}\n\n")
	fl.Flush()
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			fl.Flush()
		case c, ok := <-changes:
			if !ok {
				return
			}
			b, _ := json.Marshal(c)
			fmt.Fprintf(w, "event: change\ndata: %s\n\n", b)
			fl.Flush()
		}
	}
}
