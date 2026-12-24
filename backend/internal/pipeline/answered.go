package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"elenchi/internal/db"
	"elenchi/internal/extraction"
	"elenchi/internal/pg"
	"elenchi/internal/store"
)

// answeredClaim is the claim a post answers, empty when nothing tells which.
type answeredClaim struct {
	Text string
	Origin
}

// Origin is where the claim a post answers comes from. Its proposal keeps it.
type Origin struct {
	Statement uuid.NullUUID `json:"statement_id"`     // when it is published
	Source    *Source       `json:"source,omitempty"` // or else what it was read as in the post of its author
}

// Source is a claim proposed in another post.
type Source struct {
	ContributionID uuid.UUID `json:"contribution_id"`
	SuggestionID   uuid.UUID `json:"suggestion_id"`
}

// candidate is a claim a post may answer.
type candidate struct {
	answeredClaim
	kind    string
	premise bool // it supports another claim of its post
	denied  bool // its own post disputes it
}

// answered finds the claim a post answers: the one its author picked, one of the post it
// replies to, or one of the possible answers of the debate.
func (e *Extractor) answered(ctx context.Context, c db.Contribution, r debateReader) (answeredClaim, error) {
	q := e.Store.Q
	if c.EditedAt.Valid { // its author said it, whatever the new words tell
		st, err := q.ClaimPostIsAbout(ctx, c.ID)
		if err == nil {
			return answeredClaim{Text: st.Text, Origin: Origin{Statement: pg.UUID(st.ID)}}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return answeredClaim{}, err
		}
	}
	if c.ReplyToStatementID.Valid {
		st, err := q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: c.ReplyToStatementID.UUID, DebateID: c.DebateID})
		if err == nil && st.Status != db.EditorialStatusRETRACTED {
			return answeredClaim{Text: st.Text, Origin: Origin{Statement: pg.UUID(st.ID)}}, nil
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return answeredClaim{}, err
		}
	}
	if !c.ReplyToID.Valid {
		answers, err := visibleAnswers(ctx, q, c.DebateID)
		if err != nil || len(answers) == 0 {
			return answeredClaim{}, err
		}
		if len(answers) > 1 { // which one, only its words tell
			i := r.answered(c, answers)
			if i < 0 {
				return answeredClaim{}, nil
			}
			return answers[i].answeredClaim, nil
		}
		return answers[0].answeredClaim, nil
	}
	claims, err := publishedClaims(ctx, q, c.DebateID, c.ReplyToID.UUID)
	if err == nil && len(claims) == 0 {
		claims, err = proposedClaims(ctx, q, c.ReplyToID.UUID)
	}
	if err != nil || len(claims) == 0 {
		return answeredClaim{}, err
	}
	i := r.answered(c, claims)
	if i < 0 {
		i = mainClaim(claims)
	}
	return claims[i].answeredClaim, nil
}

// mainClaim is what a post argues for: a claim that supports no other and that the post does
// not dispute, what must be done before what is.
func mainClaim(claims []candidate) int {
	thesis := func(c candidate) bool { return !c.premise && !c.denied }
	if i := slices.IndexFunc(claims, func(c candidate) bool { return thesis(c) && c.kind == "NORM" }); i >= 0 {
		return i
	}
	return max(0, slices.IndexFunc(claims, thesis))
}

func visibleAnswers(ctx context.Context, q *db.Queries, debate uuid.UUID) ([]candidate, error) {
	rows, err := q.ListDebateAnswers(ctx, debate)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, a := range rows {
		ids[i] = a.CurrentID
	}
	hidden, err := q.ListHidden(ctx, db.ListHiddenParams{TargetType: "statement", Ids: ids})
	if err != nil {
		return nil, err
	}
	var out []candidate
	for _, a := range rows {
		if !slices.Contains(hidden, a.CurrentID) {
			out = append(out, candidate{answeredClaim: answeredClaim{Text: a.Text, Origin: Origin{Statement: pg.UUID(a.CurrentID)}}})
		}
	}
	return out, nil
}

// publishedClaims are those of a post, with what the debate says links them.
func publishedClaims(ctx context.Context, q *db.Queries, debate, post uuid.UUID) ([]candidate, error) {
	rows, err := q.ListContributionClaims(ctx, []uuid.UUID{post})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	out, at := make([]candidate, len(rows)), map[string]int{}
	for i, r := range rows {
		out[i] = candidate{answeredClaim: answeredClaim{Text: r.Text, Origin: Origin{Statement: pg.UUID(r.StatementID)}}, kind: string(r.Kind)}
		at[r.StatementID.String()] = i
	}
	snap, err := store.LoadSnapshot(ctx, q, debate)
	if err != nil {
		return nil, err
	}
	for _, inf := range snap.Inferences {
		if _, ok := at[inf.ConclusionID]; !ok {
			continue
		}
		for _, p := range inf.Premises {
			if i, ok := at[p]; ok {
				out[i].premise = true
			}
		}
	}
	for _, cf := range snap.Conflicts {
		if _, ok := at[cf.SourceStatementID]; !ok {
			continue
		}
		if i, ok := at[cf.TargetStatementID]; ok {
			out[i].denied = true
		}
	}
	return out, nil
}

// proposedClaims are those read in a post whose author has not decided on them yet.
func proposedClaims(ctx context.Context, q *db.Queries, post uuid.UUID) ([]candidate, error) {
	c, err := q.GetContribution(ctx, post)
	if err != nil || c.RedactedAt.Valid || c.WithdrawnAt.Valid {
		return nil, err
	}
	if hidden, err := q.ListHidden(ctx, db.ListHiddenParams{TargetType: "contribution", Ids: []uuid.UUID{post}}); err != nil || len(hidden) > 0 {
		return nil, err
	}
	rows, err := q.ListSuggestionsByContribution(ctx, post)
	if err != nil {
		return nil, err
	}
	var out []candidate
	at, denied := map[string]int{}, []string{}
	reasons := map[string][]string{} // by the claim they support
	for _, r := range rows {
		if r.Status != db.SuggestionStatusPENDING && r.Status != db.SuggestionStatusDEFERRED {
			continue
		}
		var p struct {
			extraction.Span
			Origin
			PremiseRefs   []string `json:"premise_refs"`
			ConclusionRef string   `json:"conclusion_ref"`
			ToRef         string   `json:"to_ref"`
		}
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			return nil, err
		}
		switch {
		case r.Kind == db.SuggestionKindSPAN && !p.Implicit:
			from := p.Origin // of the claim this post answers and says too
			if !p.Answered {
				from = Origin{Source: &Source{post, r.ID}}
			}
			at[r.Ref] = len(out)
			out = append(out, candidate{answeredClaim: answeredClaim{Text: p.CanonicalText, Origin: from}, kind: p.Kind, denied: p.Reported})
		case r.Kind == db.SuggestionKindINFERENCE:
			reasons[p.ConclusionRef] = append(reasons[p.ConclusionRef], p.PremiseRefs...)
		case r.Kind == db.SuggestionKindRELATION:
			denied = append(denied, p.ToRef)
		}
	}
	for conclusion, refs := range reasons {
		if _, ok := at[conclusion]; !ok { // the claim answered, which the post does not say
			continue
		}
		for _, ref := range refs {
			if i, ok := at[ref]; ok {
				out[i].premise = true
			}
		}
	}
	for _, ref := range denied {
		if i, ok := at[ref]; ok {
			out[i].denied = true
		}
	}
	return out, nil
}
