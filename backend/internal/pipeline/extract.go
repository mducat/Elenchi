// Package pipeline contains the job handlers run by the worker process:
// rule-based extraction (§6) and argumentation evaluation (§7).
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/events"
	"elenchi/internal/extraction"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
	"elenchi/internal/queue"
	"elenchi/internal/store"
)

const service = "worker"

// ExtractionPayload is the job payload for queue.KindExtraction.
type ExtractionPayload struct {
	ContributionID uuid.UUID `json:"contribution_id"`
}

// DuplicateThreshold is the minimum lexical similarity for a duplicate *candidate*.
// It must be calibrated per language and type before production (§6.4).
const DuplicateThreshold = 0.45

type Extractor struct {
	Store   *store.Store
	Redact  bool
	Enabled bool
	Log     *slog.Logger
}

type ExtractionSummary struct {
	Extractor           string   `json:"extractor"`
	Abstained           bool     `json:"abstained"`
	Spans               int      `json:"spans"`
	Inferences          int      `json:"inferences"`
	CustomQuestions     int      `json:"custom_questions"`
	Relations           int      `json:"relations"`
	DuplicateCandidates int      `json:"duplicate_candidates"`
	Warnings            []string `json:"warnings"`
}

func (e *Extractor) Handle(ctx context.Context, job db.Job) (any, error) {
	if !e.Enabled {
		return nil, fmt.Errorf("%w: automated extraction is disabled (kill switch)", queue.ErrPermanent)
	}
	var p ExtractionPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return nil, fmt.Errorf("%w: bad payload: %v", queue.ErrPermanent, err)
	}
	c, err := e.Store.Q.GetContribution(ctx, p.ContributionID)
	if err != nil {
		return nil, err
	}
	if !c.ExtractionConsent || c.RedactedAt.Valid {
		return nil, fmt.Errorf("%w: no extraction consent or contribution redacted", queue.ErrPermanent)
	}
	text, warnings, err := extraction.Preprocess(c.Text, e.Redact)
	if err != nil {
		return nil, fmt.Errorf("%w: preprocess: %v", queue.ErrPermanent, err)
	}
	reader := e.reader(ctx, c)
	answered, err := e.answered(ctx, c, reader)
	if err != nil {
		return nil, err
	}
	raw, err := extraction.Heuristic{Reader: reader.rules()}.Extract(extraction.Request{Text: text, Language: c.Language, Answered: answered.Text})
	if err != nil {
		return nil, err
	}
	out, err := extraction.ParseAndValidate(raw, text)
	if err != nil {
		// The rules are deterministic: trying again would fail the same way.
		return nil, fmt.Errorf("%w: %v", queue.ErrPermanent, err)
	}
	out.Warnings = append(out.Warnings, warnings...)

	prov, _ := json.Marshal(extraction.Provenance{
		Extractor: out.Extractor, SchemaVersion: out.SchemaVersion, GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	})
	sum := ExtractionSummary{Extractor: out.Extractor, Abstained: out.Abstained, Warnings: out.Warnings}
	if sum.Warnings == nil {
		sum.Warnings = []string{}
	}

	answers := map[string]string{} // claim → the claim of the post it objects to
	disputed := map[string]bool{}
	for _, r := range out.Relations {
		answers[r.FromRef] = r.ToRef
		disputed[r.ToRef] = true
	}
	bearing := map[string]bool{} // claims already linked to the one answered
	for _, r := range out.Relations {
		bearing[r.FromRef] = bearing[r.FromRef] || r.ToRef == extraction.AnsweredRef
	}
	for _, inf := range out.Inferences {
		if inf.ConclusionRef == extraction.AnsweredRef {
			for _, p := range inf.PremiseRefs {
				bearing[p] = true
			}
		}
	}
	// Disputed claims first: what they duplicate cannot be a duplicate of their objection.
	spans := slices.Clone(out.Spans)
	slices.SortStableFunc(spans, func(a, b extraction.Span) int {
		switch {
		case disputed[a.Ref] == disputed[b.Ref]:
			return 0
		case disputed[a.Ref]:
			return -1
		}
		return 1
	})
	candidates := map[string]map[uuid.UUID]bool{extraction.AnsweredRef: {answered.Statement.UUID: true}}
	err = e.Store.InTx(ctx, func(q *db.Queries) error {
		insert := func(kind db.SuggestionKind, ref string, payload any, conf *float64) (db.Suggestion, error) {
			b, err := json.Marshal(payload)
			if err != nil {
				return db.Suggestion{}, err
			}
			return q.CreateSuggestion(ctx, db.CreateSuggestionParams{
				ID: uuid.New(), ContributionID: c.ID, JobID: job.ID, Kind: kind, Ref: ref,
				Payload: b, Confidence: pg.Float(conf), Provenance: prov,
			})
		}
		add := func(kind db.SuggestionKind, ref string, payload any, conf *float64) error {
			_, err := insert(kind, ref, payload, conf)
			return err
		}
		for _, s := range spans {
			if s.Answered {
				sg, err := insert(db.SuggestionKindSPAN, s.Ref, struct {
					extraction.Span
					Origin
				}{s, answered.Origin}, nil)
				if err != nil {
					return err
				}
				// Nothing to decide on it, unless the post says it too.
				if answered.Statement.Valid && s.Implicit && sg.Status == db.SuggestionStatusPENDING {
					if _, err := q.ReviewSuggestion(ctx, db.ReviewSuggestionParams{ID: sg.ID, Status: db.SuggestionStatusACCEPTED,
						ResultID: answered.Statement, ReviewNote: pg.Text("the claim the post answers")}); err != nil {
						return err
					}
				}
				continue
			}
			conf := s.Confidence
			if err := add(db.SuggestionKindSPAN, s.Ref, s, &conf); err != nil {
				return err
			}
			sum.Spans++
			// Statements of this debate that make the same claim in other words, found by
			// rules and dictionary, with the reasons.
			seen, proposed := map[uuid.UUID]bool{answered.Statement.UUID: true}, map[uuid.UUID]bool{}
			candidates[s.Ref] = proposed
			for id := range candidates[answers[s.Ref]] {
				seen[id] = true
			}
			for i, l := range reader.same(s.CanonicalText) {
				id := uuid.MustParse(l.Statement.ID)
				if seen[id] {
					continue
				}
				seen[id], proposed[id] = true, true
				payload := map[string]any{
					"span_ref": s.Ref, "candidate_statement_id": id, "candidate_text": l.Statement.Text,
					"candidate_kind": reader.kinds[l.Statement.ID], "method": "analysis",
					"verdict": l.Verdict, "reasons": l.Reasons,
				}
				if err := add(db.SuggestionKindDUPLICATE, fmt.Sprintf("a%s_%d", s.Ref, i), payload, nil); err != nil {
					return err
				}
				sum.DuplicateCandidates++
			}
			// Hybrid dedup step 1 (recall): lexical candidates. Never an identity decision.
			// Candidates from this debate come first — a reply usually restates a claim made
			// here — then the best matches elsewhere (P2: statements are shared across debates).
			local, err := q.FindSimilarStatementsInDebate(ctx, db.FindSimilarStatementsInDebateParams{DebateID: c.DebateID, Text: s.CanonicalText, MaxResults: 3})
			if err != nil {
				return err
			}
			// The proposals of a post are read by all who read it: nothing from a private debate.
			global, err := q.FindSimilarStatements(ctx, db.FindSimilarStatementsParams{Text: s.CanonicalText, ExcludeID: uuid.Nil, MaxResults: 3})
			if err != nil {
				return err
			}
			sims := make([]db.FindSimilarStatementsRow, 0, len(local)+len(global))
			here, worded := map[uuid.UUID]bool{}, map[string]bool{}
			for _, r := range local {
				here[r.ID], worded[strings.ToLower(r.Text)] = true, true
				if !seen[r.ID] {
					sims = append(sims, db.FindSimilarStatementsRow(r))
				}
			}
			for _, r := range global { // a sentence found in several debates is proposed once
				if words := strings.ToLower(r.Text); !seen[r.ID] && !here[r.ID] && !worded[words] {
					worded[words] = true
					sims = append(sims, r)
				}
			}
			for i, sim := range sims {
				if sim.Score < DuplicateThreshold || reader.contradicts(s.CanonicalText, sim.Text) {
					continue
				}
				proposed[sim.ID] = true
				score := sim.Score
				payload := map[string]any{
					"span_ref": s.Ref, "candidate_statement_id": sim.ID, "candidate_text": sim.Text,
					"candidate_kind": sim.Kind, "score": sim.Score, "method": "lexical-trgm", "elsewhere": !here[sim.ID],
					"note": "lexical similarity only; check scope, period, quantifiers and negation",
				}
				if err := add(db.SuggestionKindDUPLICATE, fmt.Sprintf("d%s_%d", s.Ref, i), payload, &score); err != nil {
					return err
				}
				sum.DuplicateCandidates++
			}
		}
		// A claim that contradicts a statement of the debate is a possible objection to it,
		// even when the post does not mention that statement.
		for _, s := range out.Spans {
			if s.Reported || s.Answered || answers[s.Ref] != "" && answers[s.Ref] != extraction.AnsweredRef {
				continue
			}
			for i, l := range reader.contrary(s.CanonicalText) {
				payload := map[string]any{
					"ref": fmt.Sprintf("o%s_%d", s.Ref, i), "from_ref": s.Ref, "kind": "REBUT", "method": "analysis",
					"to_statement_id": l.Statement.ID, "to_text": l.Statement.Text,
					"verdict": l.Verdict, "reasons": l.Reasons, "rationale": strings.Join(l.Reasons, " ; "),
				}
				if answered.Statement.Valid && l.Statement.ID == answered.Statement.UUID.String() {
					if bearing[s.Ref] { // its words already say how it answers
						continue
					}
					payload["to_ref"] = extraction.AnsweredRef
					delete(payload, "to_statement_id")
					delete(payload, "to_text")
				}
				if err := add(db.SuggestionKindRELATION, payload["ref"].(string), payload, nil); err != nil {
					return err
				}
				sum.Relations++
			}
		}
		for _, inf := range out.Inferences {
			conf := inf.Confidence
			if err := add(db.SuggestionKindINFERENCE, inf.Ref, inf, &conf); err != nil {
				return err
			}
			sum.Inferences++
		}
		// Catalog questions are attached automatically when an inference is published;
		// only custom (non-catalog) questions need separate review.
		for _, cq := range out.CriticalQuestions {
			if isCatalogQuestion(out, cq) {
				continue
			}
			if err := add(db.SuggestionKindCRITICALQUESTION, cq.Ref, cq, nil); err != nil {
				return err
			}
			sum.CustomQuestions++
		}
		for _, r := range out.Relations {
			conf := r.Confidence
			if err := add(db.SuggestionKindRELATION, r.Ref, r, &conf); err != nil {
				return err
			}
			sum.Relations++
		}
		// The queue can take a while: tell the author when the breakdown awaits them.
		if err := notify.Send(ctx, q, notify.Notification{To: pg.UUID(c.AuthorID), Type: notify.BreakdownReady,
			DebateID: c.DebateID, SubjectType: "contribution", SubjectID: c.ID}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{
			Type: events.ExtractionProposalGenerated, AggregateType: "contribution", AggregateID: c.ID,
			Actor: job.CreatedBy, Payload: map[string]any{"job_id": job.ID, "extractor": out.Extractor,
				"spans": sum.Spans, "inferences": sum.Inferences, "abstained": out.Abstained},
		})
	})
	if err != nil {
		return nil, err
	}
	return sum, nil
}

func isCatalogQuestion(out *extraction.Output, cq extraction.CQ) bool {
	if cq.CatalogID == "" {
		return false
	}
	for _, inf := range out.Inferences {
		if inf.Ref != cq.InferenceRef {
			continue
		}
		for _, t := range domain.Catalog[inf.Scheme].Questions {
			if t.ID == cq.CatalogID {
				return true
			}
		}
	}
	return false
}
