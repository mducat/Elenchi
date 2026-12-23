// Package pipeline contains the job handlers run by the worker process:
// LLM-assisted extraction (§6) and argumentation evaluation (§7).
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/domain"
	"elenchi/internal/events"
	"elenchi/internal/extraction"
	"elenchi/internal/metrics"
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
	Store    *store.Store
	Provider extraction.Provider
	Redact   bool
	Enabled  bool
	Log      *slog.Logger
	Metrics  *metrics.Worker // optional
}

type ExtractionSummary struct {
	ModelID             string   `json:"model_id"`
	PromptVersion       string   `json:"prompt_version"`
	Abstained           bool     `json:"abstained"`
	Spans               int      `json:"spans"`
	Inferences          int      `json:"inferences"`
	CustomQuestions     int      `json:"custom_questions"`
	Relations           int      `json:"relations"`
	DuplicateCandidates int      `json:"duplicate_candidates"`
	Warnings            []string `json:"warnings"`
	// Model usage, for cost and latency metrics (§12.9).
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
	ModelCalls   int64 `json:"model_calls"`
	ModelMillis  int64 `json:"model_ms"`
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
	var usage extraction.Usage
	started := time.Now()
	raw, err := e.Provider.Extract(extraction.WithUsage(ctx, &usage), extraction.Request{Text: text, Language: c.Language})
	modelTime := time.Since(started)
	if e.Metrics != nil {
		e.Metrics.ObserveModelCall(e.Provider.ModelID(), modelTime, err, usage.InputTokens.Load(), usage.OutputTokens.Load())
	}
	if err != nil {
		if errors.Is(err, extraction.ErrPermanent) {
			return nil, fmt.Errorf("%w: %v", queue.ErrPermanent, err)
		}
		return nil, err
	}
	out, err := extraction.ParseAndValidate(raw, text)
	if err != nil {
		// Contains user text: only logged when ELENCHI_LOG_LEVEL=debug.
		e.Log.Debug("rejected model output", "job_id", job.ID, "attempt", job.Attempts, "err", err.Error(), "raw", truncate(string(raw), 6000))
		// Invalid output is retried, then quarantined in the dead-letter state (§3.3).
		return nil, err
	}
	out.Warnings = append(out.Warnings, warnings...)

	prov, _ := json.Marshal(extraction.Provenance{
		ModelID: out.ModelID, Provider: e.Provider.Name(), PromptVersion: out.PromptVersion,
		SchemaVersion: out.SchemaVersion, GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	})
	sum := ExtractionSummary{ModelID: out.ModelID, PromptVersion: out.PromptVersion, Abstained: out.Abstained, Warnings: out.Warnings,
		InputTokens: usage.InputTokens.Load(), OutputTokens: usage.OutputTokens.Load(), ModelCalls: usage.Calls.Load(),
		ModelMillis: modelTime.Milliseconds()}
	if sum.Warnings == nil {
		sum.Warnings = []string{}
	}

	reader := e.reader(ctx, c)
	err = e.Store.InTx(ctx, func(q *db.Queries) error {
		add := func(kind db.SuggestionKind, ref string, payload any, conf *float64) error {
			b, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			_, err = q.CreateSuggestion(ctx, db.CreateSuggestionParams{
				ID: uuid.New(), ContributionID: c.ID, JobID: job.ID, Kind: kind, Ref: ref,
				Payload: b, Confidence: pg.Float(conf), Provenance: prov,
			})
			return err
		}
		for _, s := range out.Spans {
			conf := s.Confidence
			if err := add(db.SuggestionKindSPAN, s.Ref, s, &conf); err != nil {
				return err
			}
			sum.Spans++
			// Statements of this debate that make the same claim in other words, found by
			// rules and dictionary, with the reasons.
			seen := map[uuid.UUID]bool{}
			for i, l := range reader.same(s.CanonicalText) {
				id := uuid.MustParse(l.Statement.ID)
				seen[id] = true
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
			global, err := q.FindSimilarStatements(ctx, db.FindSimilarStatementsParams{Text: s.CanonicalText, ExcludeID: uuid.Nil, MaxResults: 3})
			if err != nil {
				return err
			}
			sims := make([]db.FindSimilarStatementsRow, 0, len(local)+len(global))
			for _, r := range local {
				if !seen[r.ID] {
					seen[r.ID] = true
					sims = append(sims, db.FindSimilarStatementsRow(r))
				}
			}
			for _, r := range global {
				if !seen[r.ID] {
					sims = append(sims, r)
				}
			}
			for i, sim := range sims {
				if sim.Score < DuplicateThreshold || reader.contradicts(s.CanonicalText, sim.Text) {
					continue
				}
				score := sim.Score
				payload := map[string]any{
					"span_ref": s.Ref, "candidate_statement_id": sim.ID, "candidate_text": sim.Text,
					"candidate_kind": sim.Kind, "score": sim.Score, "method": "lexical-trgm",
					"note": "lexical similarity only; check scope, period, quantifiers and negation",
				}
				if err := add(db.SuggestionKindDUPLICATE, fmt.Sprintf("d%s_%d", s.Ref, i), payload, &score); err != nil {
					return err
				}
				sum.DuplicateCandidates++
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
		// Local models can take minutes: tell the author when the breakdown awaits them.
		if err := notify.Send(ctx, q, notify.Notification{To: pg.UUID(c.AuthorID), Type: notify.BreakdownReady,
			DebateID: c.DebateID, SubjectType: "contribution", SubjectID: c.ID}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{
			Type: events.ExtractionProposalGenerated, AggregateType: "contribution", AggregateID: c.ID,
			Actor: job.CreatedBy, Payload: map[string]any{"job_id": job.ID, "model_id": out.ModelID,
				"prompt_version": out.PromptVersion, "spans": sum.Spans, "inferences": sum.Inferences, "abstained": out.Abstained},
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

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
