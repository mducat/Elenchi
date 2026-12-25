package httpapi

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"elenchi/analysis"
	"elenchi/analysis/match"
	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/vocabulary"
)

// How debates lead to each other: by the claims they share, and by their questions.

const (
	maxElsewhere     = 500 // claims of other debates that are listed
	maxDebatesRead   = 20  // other debates whose arguments are read
	maxAsked         = 500 // questions compared with a new one
	maxSimilar       = 3
	similarQuestions = 0.6 // likeness of the letters from which two questions are close
)

// ListDebateLinks tells which claims of a debate are discussed in others, and what is made of them.
func (s *Server) ListDebateLinks(ctx context.Context, req api.ListDebateLinksRequestObject) (api.ListDebateLinksResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListClaimsElsewhere(ctx, db.ListClaimsElsewhereParams{DebateID: d.ID, Viewer: viewerID(ctx), MaxResults: maxElsewhere})
	if err != nil {
		return nil, err
	}
	var debates []uuid.UUID // in the order they are listed
	claims := map[uuid.UUID][]string{}
	for _, r := range rows {
		if claims[r.DebateID] == nil {
			debates = append(debates, r.DebateID)
		}
		claims[r.DebateID] = append(claims[r.DebateID], r.OtherClaim.UUID.String())
	}
	said := map[uuid.UUID]map[string]argumentation.Answer{}
	for _, id := range debates[:min(len(debates), maxDebatesRead)] {
		snap, err := s.lastWord(ctx, id)
		if err != nil {
			return nil, err
		}
		said[id] = saidOf(snap, claims[id])
	}

	u, signedIn := currentUser(ctx)
	out := api.ListDebateLinks200JSONResponse{}
	for _, r := range rows {
		x := api.ClaimElsewhere{ClaimId: r.StatementID, CanonicalId: r.Claim, StatementId: r.OtherID, Text: r.Text,
			Debate:    api.LinkedDebate{Id: r.DebateID, Title: r.Title, Question: r.Question, ConcludedAt: pg.TimePtr(r.ConcludedAt)},
			Removable: r.LinkedBy.Valid && signedIn && (r.LinkedBy.UUID == u.ID || isReviewer(u))}
		if read, ok := said[r.DebateID]; ok {
			a, known := read[r.OtherClaim.UUID.String()]
			if !known || a.Standing == "" { // it came after the conclusion, or nothing is computed of it
				a.Standing = argumentation.Unargued
			}
			standing := api.ClaimElsewhereStanding(a.Standing)
			x.Standing, x.Reasons, x.Objections = &standing, len(a.Reasons), len(a.Objections)
		}
		out = append(out, x)
	}
	return out, nil
}

// lastWord is what a debate was concluded on or, as long as it is open, how it is now.
func (s *Server) lastWord(ctx context.Context, debate uuid.UUID) (*snapshot.Snapshot, error) {
	d, err := s.Store.Q.GetDebate(ctx, debate)
	if err != nil || !d.ConcludedAt.Valid {
		if err != nil {
			return nil, err
		}
		return store.LoadSnapshot(ctx, s.Store.Q, debate)
	}
	past, err := s.Store.Q.ListConclusions(ctx, debate)
	if err != nil {
		return nil, err
	}
	if len(past) == 0 { // reopened since it was read
		return store.LoadSnapshot(ctx, s.Store.Q, debate)
	}
	kept, err := s.keptSynthesis(ctx, debate, int(past[0].Number))
	return kept.from, err
}

// saidOf reads what a debate says of some claims, given by their first version: the one it has
// may have been reworded since.
func saidOf(snap *snapshot.Snapshot, claims []string) map[string]argumentation.Answer {
	first, ids := map[string]string{}, []string{}
	for _, st := range snap.Statements {
		if slices.Contains(claims, st.CanonicalID) {
			first[st.ID] = st.CanonicalID
			ids = append(ids, st.ID)
		}
	}
	out := map[string]argumentation.Answer{}
	for id, a := range argumentation.ReadClaims(snap, ids) {
		out[first[id]] = a
	}
	return out
}

// linkEnds gives the two claims of a link, as they are now, for someone who can see both.
func (s *Server) linkEnds(ctx context.Context, claim, other uuid.UUID) (a, b db.Statement, err error) {
	if ok, err := s.objectVisible(ctx, "statement", other); err != nil || !ok {
		if err == nil {
			err = errNotFound("statement")
		}
		return a, b, err
	}
	if a, err = s.Store.Q.GetCurrentStatement(ctx, claim); err == nil {
		b, err = s.Store.Q.GetCurrentStatement(ctx, other)
	}
	return a, b, err
}

func (s *Server) LinkClaims(ctx context.Context, req api.LinkClaimsRequestObject) (api.LinkClaimsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	a, b, err := s.linkEnds(ctx, req.StatementId, req.OtherId)
	if err != nil {
		return nil, err
	}
	if a.Status == db.EditorialStatusRETRACTED || b.Status == db.EditorialStatusRETRACTED {
		return nil, errClaimWithdrawn()
	}
	if err := notHidden(ctx, s.Store.Q, "statement", b.ID); err != nil {
		return nil, err
	}
	here, err := s.Store.Q.ListStatementDebates(ctx, []uuid.UUID{a.ID})
	if err != nil {
		return nil, err
	}
	there, err := s.Store.Q.ListStatementDebates(ctx, []uuid.UUID{b.ID})
	if err != nil {
		return nil, err
	}
	if a.CanonicalID == b.CanonicalID || !slices.ContainsFunc(there, func(d uuid.UUID) bool { return !slices.Contains(here, d) }) {
		return nil, errUnprocessable("same_debate", "choose a claim that another debate has")
	}
	return api.LinkClaims204Response{}, s.Store.InTx(ctx, func(q *db.Queries) error {
		if err := q.LinkClaims(ctx, db.LinkClaimsParams{Claim: a.CanonicalID.UUID, Other: b.CanonicalID.UUID, CreatedBy: u.ID}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.StatementLinked, AggregateType: "statement", AggregateID: a.CanonicalID.UUID,
			Actor: pg.UUID(u.ID), Payload: map[string]any{"other": b.CanonicalID.UUID}})
	})
}

func (s *Server) UnlinkClaims(ctx context.Context, req api.UnlinkClaimsRequestObject) (api.UnlinkClaimsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	a, b, err := s.linkEnds(ctx, req.StatementId, req.OtherId)
	if err != nil {
		return nil, err
	}
	return api.UnlinkClaims204Response{}, s.Store.InTx(ctx, func(q *db.Queries) error {
		l, err := q.GetClaimLink(ctx, db.GetClaimLinkParams{Claim: a.CanonicalID.UUID, Other: b.CanonicalID.UUID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if l.CreatedBy != u.ID && !isReviewer(u) {
			return errForbidden("not_author", "only who linked these claims or a reviewer can undo it")
		}
		if err := q.UnlinkClaims(ctx, db.UnlinkClaimsParams{Claim: a.CanonicalID.UUID, Other: b.CanonicalID.UUID}); err != nil {
			return err
		}
		return events.Append(ctx, q, service, events.Event{Type: events.StatementUnlinked, AggregateType: "statement", AggregateID: a.CanonicalID.UUID,
			Actor: pg.UUID(u.ID), Payload: map[string]any{"other": b.CanonicalID.UUID}})
	})
}

// FindSimilarDebates looks for a question being written among those already asked.
func (s *Server) FindSimilarDebates(ctx context.Context, req api.FindSimilarDebatesRequestObject) (api.FindSimilarDebatesResponseObject, error) {
	language := "fr"
	if req.Body.Language != nil {
		language = *req.Body.Language
	}
	asked, err := s.Store.Q.ListAskedQuestions(ctx, db.ListAskedQuestionsParams{Question: req.Body.Question, Viewer: viewerID(ctx), MaxResults: maxAsked})
	if err != nil {
		return nil, err
	}
	close, err := closeQuestions(req.Body.Question, language, asked)
	if err != nil {
		return nil, err
	}
	out := api.FindSimilarDebates200JSONResponse{}
	for _, d := range close {
		out = append(out, api.LinkedDebate{Id: d.ID, Title: d.Title, Question: d.Question, ConcludedAt: pg.TimePtr(d.ConcludedAt)})
	}
	return out, nil
}

// closeQuestions keeps the questions with the same letters, or nearly, and those that name an
// answer that the new one names too, or its contrary.
func closeQuestions(question, language string, asked []db.ListAskedQuestionsRow) ([]db.ListAskedQuestionsRow, error) {
	likeness := make([]float64, len(asked))
	for i, d := range asked {
		if d.Score >= similarQuestions {
			likeness[i] = d.Score
		}
	}
	if vocabulary.Supports(language) {
		a, err := frenchAnalyzer()
		if err != nil {
			return nil, err
		}
		if named := a.Answers(question); len(named) > 0 {
			var answers []analysis.Statement
			from := map[string]int{}
			for i, d := range asked {
				if !vocabulary.Supports(d.Language) {
					continue
				}
				for _, text := range append(a.Answers(d.Question), d.Answers...) {
					id := uuid.NewString()
					from[id] = i
					answers = append(answers, analysis.Statement{ID: id, Text: text})
				}
			}
			index := a.Index(answers)
			for _, n := range named {
				for _, l := range index.Find(n) {
					if l.Verdict == match.Same || l.Verdict == match.Opposite {
						likeness[from[l.Statement.ID]] = 1
					} else if i := from[l.Statement.ID]; l.Verdict == match.Refines {
						likeness[i] = max(likeness[i], similarQuestions)
					}
				}
			}
		}
	}
	var order []int
	for i := range asked {
		if likeness[i] > 0 {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(likeness[j], likeness[i]) })
	var out []db.ListAskedQuestionsRow
	for _, i := range order[:min(len(order), maxSimilar)] {
		out = append(out, asked[i])
	}
	return out, nil
}
