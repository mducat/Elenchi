package httpapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	"elenchi/analysis"
	"elenchi/analysis/deduce"
	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/vocabulary"
)

// maxDeducible bounds how many statements of a debate are reasoned with.
const maxDeducible = 500

// deductions works out what follows from the statements of a debate.
func deductions(ctx context.Context, q *db.Queries, debate db.Debate) ([]*deduce.Conclusion, map[string]db.Statement, error) {
	if !vocabulary.Supports(debate.Language) {
		return nil, nil, nil
	}
	rows, err := q.ListDeducibleStatements(ctx, db.ListDeducibleStatementsParams{DebateID: debate.ID, Limit: maxDeducible})
	if err != nil {
		return nil, nil, err
	}
	a, err := vocabulary.Analyzer(ctx, q, debate.ID)
	if err != nil {
		return nil, nil, err
	}
	byID := map[string]db.Statement{}
	var statements []analysis.Statement
	for _, s := range rows {
		if vocabulary.Supports(s.Language) {
			byID[s.ID.String()] = s
			statements = append(statements, analysis.Statement{ID: s.ID.String(), Text: s.Text})
		}
	}
	return a.Deduce(statements), byID, nil
}

func (s *Server) ListDeductions(ctx context.Context, req api.ListDeductionsRequestObject) (api.ListDeductionsResponseObject, error) {
	debate, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	found, byID, err := deductions(ctx, s.Store.Q, debate)
	if err != nil {
		return nil, err
	}
	var who uuid.NullUUID
	if u, ok := currentUser(ctx); ok {
		who = pg.UUID(u.ID)
	}
	keys, err := s.Store.Q.ListDecidedDeductions(ctx, db.ListDecidedDeductionsParams{DebateID: debate.ID, UserID: who})
	if err != nil {
		return nil, err
	}
	decided := map[string]bool{}
	for _, k := range keys {
		decided[k] = true
	}
	conflicts, err := s.Store.Q.ListDebateConflicts(ctx, db.ListDebateConflictsParams{DebateID: debate.ID, Limit: maxGraphRows})
	if err != nil {
		return nil, err
	}
	disputed := map[string]bool{}
	for _, c := range conflicts {
		if c.TargetStatementID.Valid && (c.ReviewStatus == db.ReviewStatusPROPOSED || c.ReviewStatus == db.ReviewStatusVALIDATED) {
			disputed[c.TargetStatementID.UUID.String()] = true
		}
	}
	for _, c := range found {
		for _, x := range c.Disputed {
			disputed[x.Of] = true
		}
	}
	sources := func(ids []string) []api.DeductionSource {
		out := []api.DeductionSource{}
		for _, id := range ids {
			out = append(out, api.DeductionSource{Id: byID[id].ID, Text: byID[id].Text, Disputed: disputed[id]})
		}
		return out
	}
	// Those that join several statements first: they say the most that is new.
	slices.SortStableFunc(found, func(a, b *deduce.Conclusion) int { return len(b.From) - len(a.From) })
	out := api.ListDeductions200JSONResponse{}
	for _, c := range found {
		if decided[c.Key] {
			continue
		}
		var against []string
		for _, x := range c.Against {
			against = append(against, x.ID)
		}
		out = append(out, api.Deduction{Key: c.Key, Text: c.Text, Kind: api.StatementKind(deductionKind(c)),
			Strength: api.DeductionStrength(strings.ToUpper(string(c.Strength))), Steps: c.Steps,
			From: sources(c.From), Proposals: sources(c.Proposals), Against: sources(against)})
	}
	return out, nil
}

func deductionKind(c *deduce.Conclusion) string {
	if c.Frame.Modality == "norme" {
		return "NORM"
	}
	return "FACT"
}

// ReviewDeduction publishes a deduction someone accepts, as a statement and an argument that
// others review like any other, or remembers that this person does not want it.
func (s *Server) ReviewDeduction(ctx context.Context, req api.ReviewDeductionRequestObject) (api.ReviewDeductionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	debate, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var res api.DeductionReviewResult
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		found, _, err := deductions(ctx, q, debate)
		if err != nil {
			return err
		}
		var c *deduce.Conclusion
		for _, x := range found {
			if x.Key == req.Body.Key {
				c = x
			}
		}
		if c == nil { // a statement it rests on changed meanwhile
			return errNotFound("deduction")
		}
		review := db.SaveDeductionReviewParams{DebateID: debate.ID, Key: c.Key, UserID: u.ID}
		if req.Body.Accept {
			text := c.Text
			if req.Body.Text != nil {
				text = *req.Body.Text
			}
			st, err := createStatement(ctx, q, newStatement{DebateID: debate.ID, Text: text, Kind: deductionKind(c), Language: debate.Language,
				Actor: u.ID, Trace: map[string]any{"deduction": c.Key}})
			if err != nil {
				return err
			}
			var premises []uuid.UUID
			for _, id := range c.From {
				premises = append(premises, uuid.MustParse(id))
			}
			scheme := "causal_reasoning"
			if c.Strength == deduce.Sure {
				scheme = "sign" // the closest of the catalog
			}
			trace, err := json.Marshal(map[string]any{"method": "deduction", "steps": c.Steps, "strength": c.Strength})
			if err != nil {
				return err
			}
			inf, _, err := createInference(ctx, q, newInference{DebateID: debate.ID, Scheme: scheme, Premises: premises, Conclusion: st.ID, Actor: u.ID, Trace: trace})
			if err != nil {
				return err
			}
			review.Accepted, review.StatementID = true, pg.UUID(st.ID)
			res = api.DeductionReviewResult{StatementId: &st.ID, InferenceId: &inf.ID}
		}
		n, err := q.SaveDeductionReview(ctx, review)
		if err == nil && n == 0 {
			return errConflict("already_reviewed", "this deduction was already accepted or rejected")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.ReviewDeduction200JSONResponse(res), nil
}
