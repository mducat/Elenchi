package httpapi

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/extraction"
	"elenchi/internal/pg"
)

func (s *Server) ListSuggestions(ctx context.Context, req api.ListSuggestionsRequestObject) (api.ListSuggestionsResponseObject, error) {
	c, err := s.Store.Q.GetContribution(ctx, req.ContributionId)
	if err != nil {
		return nil, err
	}
	if _, err := s.readableDebate(ctx, c.DebateID); err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListSuggestionsByContribution(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	out := make([]api.Suggestion, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSuggestion(r))
	}
	return api.ListSuggestions200JSONResponse(out), nil
}

// ReviewSuggestion records a human decision on a machine proposal and, when accepted,
// publishes the corresponding graph objects in the same transaction (§6.1 steps 11–12).
func (s *Server) ReviewSuggestion(ctx context.Context, req api.ReviewSuggestionRequestObject) (api.ReviewSuggestionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	var res api.SuggestionReviewResult
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		sg, err := q.GetSuggestion(ctx, req.SuggestionId)
		if err != nil {
			return err
		}
		c, err := q.GetContribution(ctx, sg.ContributionID)
		if err != nil {
			return err
		}
		// The author consented to extraction and decides how their words are atomized;
		// reviewers may also act (§5.5).
		if c.AuthorID != u.ID && !isReviewer(u) {
			return errForbidden("not_author", "only the contribution author or a reviewer can review its suggestions")
		}
		if sg.Status != db.SuggestionStatusPENDING && sg.Status != db.SuggestionStatusDEFERRED {
			return errConflict("already_reviewed", "suggestion already "+string(sg.Status))
		}
		note := pg.TextPtr(b.Note)
		status := map[api.SuggestionReviewDecision]db.SuggestionStatus{
			api.SuggestionReviewDecisionACCEPT: db.SuggestionStatusACCEPTED,
			api.SuggestionReviewDecisionEDIT:   db.SuggestionStatusEDITED,
			api.SuggestionReviewDecisionREJECT: db.SuggestionStatusREJECTED,
			api.SuggestionReviewDecisionDEFER:  db.SuggestionStatusDEFERRED,
		}[b.Decision]

		var resultID uuid.NullUUID
		var createdType *api.SuggestionReviewResultCreatedType
		if status == db.SuggestionStatusACCEPTED || status == db.SuggestionStatusEDITED {
			id, typ, err := s.applySuggestion(ctx, q, u, c, sg, b)
			if err != nil {
				return err
			}
			if id != uuid.Nil {
				resultID = pg.UUID(id)
				createdType = &typ
			}
		}
		updated, err := q.ReviewSuggestion(ctx, db.ReviewSuggestionParams{ID: sg.ID, Status: status, ResultID: resultID, ReviewedBy: pg.UUID(u.ID), ReviewNote: note})
		if err != nil {
			return err
		}
		res = api.SuggestionReviewResult{Suggestion: toSuggestion(updated), CreatedType: createdType, CreatedId: pg.UUIDOrNil(resultID)}
		return events.Append(ctx, q, service, events.Event{Type: events.ExtractionProposalReviewed, AggregateType: "suggestion",
			AggregateID: sg.ID, Actor: pg.UUID(u.ID), Payload: map[string]any{"decision": status, "kind": sg.Kind, "result_id": pg.UUIDOrNil(resultID)}})
	})
	if err != nil {
		return nil, err
	}
	return api.ReviewSuggestion200JSONResponse(res), nil
}

// resolveRef returns the statement or inference published for a sibling suggestion.
func resolveRef(ctx context.Context, q *db.Queries, jobID uuid.UUID, kind db.SuggestionKind, ref string) (uuid.UUID, error) {
	sib, err := q.GetSuggestionByRef(ctx, db.GetSuggestionByRefParams{JobID: jobID, Kind: kind, Ref: ref})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errUnprocessable("unknown_ref", "referenced proposal "+ref+" does not exist")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if !sib.ResultID.Valid {
		return uuid.Nil, errConflict("dependency_not_accepted", "accept proposal "+ref+" first")
	}
	return sib.ResultID.UUID, nil
}

func (s *Server) applySuggestion(ctx context.Context, q *db.Queries, u db.AppUser, c db.Contribution, sg db.Suggestion, b *api.SuggestionReview) (uuid.UUID, api.SuggestionReviewResultCreatedType, error) {
	trace := map[string]any{"suggestion_id": sg.ID, "job_id": sg.JobID}
	switch sg.Kind {
	case db.SuggestionKindSPAN:
		var sp extraction.Span
		if err := json.Unmarshal(sg.Payload, &sp); err != nil {
			return uuid.Nil, "", err
		}
		text, kind := sp.CanonicalText, sp.Kind
		if b.Edits != nil {
			if b.Edits.CanonicalText != nil {
				text = *b.Edits.CanonicalText
			}
			if b.Edits.Kind != nil {
				kind = string(*b.Edits.Kind)
			}
		}
		ns := newStatement{DebateID: c.DebateID, Text: text, Kind: kind, Language: c.Language, Structured: sp.Structured, Actor: u.ID, Trace: trace}
		if kind != sp.Kind {
			ns.Structured = nil // structured payload was typed for the original kind
		}
		if !sp.Implicit && sp.Start != nil && sp.End != nil {
			ns.Occurrence = &occurrenceRef{ContributionID: c.ID, Start: *sp.Start, End: *sp.End}
		}
		st, err := createStatement(ctx, q, ns)
		return st.ID, api.SuggestionReviewResultCreatedTypeSTATEMENT, err

	case db.SuggestionKindINFERENCE:
		var inf extraction.Inference
		if err := json.Unmarshal(sg.Payload, &inf); err != nil {
			return uuid.Nil, "", err
		}
		scheme := inf.Scheme
		if b.Edits != nil && b.Edits.Scheme != nil {
			scheme = *b.Edits.Scheme
		}
		concl, err := resolveRef(ctx, q, sg.JobID, db.SuggestionKindSPAN, inf.ConclusionRef)
		if err != nil {
			return uuid.Nil, "", err
		}
		var prems []uuid.UUID
		for _, r := range inf.PremiseRefs {
			id, err := resolveRef(ctx, q, sg.JobID, db.SuggestionKindSPAN, r)
			if err != nil {
				return uuid.Nil, "", err
			}
			prems = append(prems, id)
		}
		var prov map[string]any
		_ = json.Unmarshal(sg.Provenance, &prov)
		if prov == nil {
			prov = map[string]any{}
		}
		prov["suggestion_id"] = sg.ID
		prov["warrant_reconstructed"] = inf.Warrant
		traceJSON, _ := json.Marshal(prov)
		created, _, err := createInference(ctx, q, newInference{DebateID: c.DebateID, Scheme: scheme, Premises: prems,
			Conclusion: concl, Actor: u.ID, Trace: traceJSON})
		return created.ID, api.SuggestionReviewResultCreatedTypeINFERENCE, err

	case db.SuggestionKindCRITICALQUESTION:
		var cq extraction.CQ
		if err := json.Unmarshal(sg.Payload, &cq); err != nil {
			return uuid.Nil, "", err
		}
		infID, err := resolveRef(ctx, q, sg.JobID, db.SuggestionKindINFERENCE, cq.InferenceRef)
		if err != nil {
			return uuid.Nil, "", err
		}
		inf, err := q.GetInference(ctx, infID)
		if err != nil {
			return uuid.Nil, "", err
		}
		row, err := q.CreateCriticalQuestion(ctx, db.CreateCriticalQuestionParams{ID: uuid.New(), InferenceID: pg.UUID(inf.ID),
			Scheme: inf.Scheme, CatalogID: pg.Text(cq.CatalogID), Prompt: cq.Text})
		return row.ID, api.SuggestionReviewResultCreatedTypeCRITICALQUESTION, err

	case db.SuggestionKindDUPLICATE:
		var d struct {
			SpanRef     string    `json:"span_ref"`
			CandidateID uuid.UUID `json:"candidate_statement_id"`
			Score       float64   `json:"score"`
			Method      string    `json:"method"`
		}
		if err := json.Unmarshal(sg.Payload, &d); err != nil {
			return uuid.Nil, "", err
		}
		span, err := q.GetSuggestionByRef(ctx, db.GetSuggestionByRefParams{JobID: sg.JobID, Kind: db.SuggestionKindSPAN, Ref: d.SpanRef})
		if err != nil {
			return uuid.Nil, "", err
		}
		if !span.ResultID.Valid {
			// Preferred path: reuse the existing canonical statement, keeping this
			// occurrence's own provenance (P2). The span is resolved to the candidate.
			var sp extraction.Span
			if err := json.Unmarshal(span.Payload, &sp); err != nil {
				return uuid.Nil, "", err
			}
			if err := q.AddDebateStatement(ctx, db.AddDebateStatementParams{DebateID: c.DebateID, StatementID: d.CandidateID}); err != nil {
				return uuid.Nil, "", err
			}
			if !sp.Implicit && sp.Start != nil && sp.End != nil {
				if err := linkOccurrence(ctx, q, c.DebateID, d.CandidateID, occurrenceRef{c.ID, *sp.Start, *sp.End}, u.ID); err != nil {
					return uuid.Nil, "", err
				}
			}
			if _, err := q.ReviewSuggestion(ctx, db.ReviewSuggestionParams{ID: span.ID, Status: db.SuggestionStatusACCEPTED,
				ResultID: pg.UUID(d.CandidateID), ReviewedBy: pg.UUID(u.ID), ReviewNote: pg.Text("resolved to existing statement via duplicate " + sg.Ref)}); err != nil {
				return uuid.Nil, "", err
			}
			return d.CandidateID, api.SuggestionReviewResultCreatedTypeSTATEMENT, nil
		}
		// Span already published as its own statement: record a reversible DUPLICATE_OF.
		ev, _ := json.Marshal(map[string]any{"score": d.Score, "method": d.Method, "suggestion_id": sg.ID})
		rel, err := q.CreateStatementRelation(ctx, db.CreateStatementRelationParams{ID: uuid.New(), Kind: db.StatementRelKindDUPLICATEOF,
			FromID: span.ResultID.UUID, ToID: d.CandidateID, ReviewStatus: db.ReviewStatusVALIDATED, Evidence: ev, CreatedBy: pg.UUID(u.ID)})
		if err != nil {
			return uuid.Nil, "", err
		}
		return rel.ID, api.SuggestionReviewResultCreatedTypeSTATEMENTRELATION, events.Append(ctx, q, service, events.Event{Type: events.StatementMerged,
			AggregateType: "statement", AggregateID: span.ResultID.UUID, Actor: pg.UUID(u.ID), Payload: map[string]any{"duplicate_of": d.CandidateID, "relation_id": rel.ID}})

	case db.SuggestionKindRELATION:
		var r struct {
			extraction.Relation
			ToStatementID uuid.UUID `json:"to_statement_id"` // a statement of the debate the post does not mention
		}
		if err := json.Unmarshal(sg.Payload, &r); err != nil {
			return uuid.Nil, "", err
		}
		switch r.Kind {
		case "REBUT", "UNDERMINE", "UNDERCUT":
			from, err := resolveRef(ctx, q, sg.JobID, db.SuggestionKindSPAN, r.FromRef)
			if err != nil {
				return uuid.Nil, "", err
			}
			p := db.CreateConflictParams{ID: uuid.New(), DebateID: c.DebateID, Kind: db.ConflictKind(r.Kind),
				SourceStatementID: pg.UUID(from), Rationale: pg.Text(r.Rationale), CreatedBy: pg.UUID(u.ID)}
			if r.Kind == "UNDERCUT" {
				to, err := resolveRef(ctx, q, sg.JobID, db.SuggestionKindINFERENCE, r.ToRef)
				if err != nil {
					return uuid.Nil, "", err
				}
				p.TargetInferenceID = pg.UUID(to)
			} else {
				to := r.ToStatementID
				if to == uuid.Nil {
					if to, err = resolveRef(ctx, q, sg.JobID, db.SuggestionKindSPAN, r.ToRef); err != nil {
						return uuid.Nil, "", err
					}
				}
				if to == from {
					return uuid.Nil, "", errUnprocessable("invalid_target", "a statement cannot object to itself")
				}
				p.TargetStatementID = pg.UUID(to)
			}
			cf, err := q.CreateConflict(ctx, p) // PROPOSED: still needs peer validation
			if err != nil {
				return uuid.Nil, "", err
			}
			return cf.ID, api.SuggestionReviewResultCreatedTypeSTATEMENTRELATION, notifyObjection(ctx, q, cf, u.ID)
		case "PARAPHRASE":
			from, err := resolveRef(ctx, q, sg.JobID, db.SuggestionKindSPAN, r.FromRef)
			if err != nil {
				return uuid.Nil, "", err
			}
			to, err := resolveRef(ctx, q, sg.JobID, db.SuggestionKindSPAN, r.ToRef)
			if err != nil {
				return uuid.Nil, "", err
			}
			ev, _ := json.Marshal(map[string]any{"suggestion_id": sg.ID, "source": "extraction"})
			rel, err := q.CreateStatementRelation(ctx, db.CreateStatementRelationParams{ID: uuid.New(), Kind: db.StatementRelKindDUPLICATEOF,
				FromID: from, ToID: to, ReviewStatus: db.ReviewStatusPROPOSED, Evidence: ev, CreatedBy: pg.UUID(u.ID)})
			return rel.ID, api.SuggestionReviewResultCreatedTypeSTATEMENTRELATION, err
		default:
			// SUPPORT / CAUSAL are expressed through inferences; acceptance is recorded only.
			return uuid.Nil, "", nil
		}
	}
	return uuid.Nil, "", errUnprocessable("unsupported_suggestion", "unknown suggestion kind")
}
