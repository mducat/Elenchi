package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// Before agents debate, one that takes no side looks up online where things stand on the question, in scripts/agents.py:
// how big it is, what is done already, what was tried, what it costs. Every side reads the same facts, so that none
// argues from memory about them. The server keeps them with their page, once for a debate.

// situated gives the debate whose facts a debate starts from: the larger one, for a sub-question.
func situated(d db.Debate) uuid.UUID {
	if d.ParentID.Valid {
		return d.ParentID.UUID
	}
	return d.ID
}

// looksAhead tells whether this can be looked up for a debate. Never for a private one: what is looked up online leaves the group.
func looksAhead(d db.Debate) bool {
	return d.Visibility == "PUBLIC" && !d.ParentID.Valid && modelsOnly(d) && *debateSettings(d).StartingFacts
}

// situationOf reads the facts that a debate starts from, and what was not found then: nil if nothing was looked up.
func situationOf(ctx context.Context, q *db.Queries, d db.Debate) ([]api.StartingFact, *[]string, error) {
	out := []api.StartingFact{}
	was, err := q.GetSituation(ctx, situated(d))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	facts, err := q.ListStartingFacts(ctx, was.DebateID)
	if err != nil {
		return nil, nil, err
	}
	disputes, err := q.ListStartingFactDisputes(ctx, was.DebateID)
	for _, f := range facts {
		v := api.StartingFact{Id: f.ID, Kind: api.StartingFactKind(f.Kind), Text: f.Text, Caveat: pg.StrPtr(f.Caveat), Url: f.SourceUrl, Source: f.SourceTitle, Disputes: []api.StartingFactDispute{}}
		for _, a := range disputes {
			if a.StartingFactDispute.FactID == f.ID {
				w := api.StartingFactDispute{Side: pg.StrPtr(a.StartingFactDispute.Side), Text: a.StartingFactDispute.Text}
				if !a.AuthorDeletedAt.Valid {
					w.By = pg.StrPtr(a.Handle)
				}
				v.Disputes = append(v.Disputes, w)
			}
		}
		out = append(out, v)
	}
	missing := append([]string{}, was.Missing...) // a list, even when empty: it was looked up
	return out, &missing, err
}

func (s *Server) AddSituation(ctx context.Context, req api.AddSituationRequestObject) (api.AddSituationResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	key, _ := currentLLM(ctx)
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, x.DebateId)
		if err != nil {
			return err
		}
		t, err := turnOf(ctx, q, key, d)
		if err != nil {
			return err
		}
		if !looksAhead(d) || t.next.Number != 1 {
			return errConflict("not_looked_up", "this is looked up before the first turn of a public debate, if its settings say so")
		}
		if n, err := q.AddSituation(ctx, db.AddSituationParams{DebateID: d.ID, ExchangeID: t.exchange.ID, Missing: trimmed(req.Body.Missing)}); err != nil {
			return err
		} else if n == 0 {
			return errConflict("already_looked_up", "the debate has its starting facts already")
		}
		for i, f := range req.Body.Facts {
			if !pageURL(f.Url) {
				return errBadRequest("not_a_page", "a fact gives the address of a public page")
			}
			if err := q.AddStartingFact(ctx, db.AddStartingFactParams{ID: uuid.New(), DebateID: d.ID, Position: int32(i + 1), Kind: string(f.Kind),
				Text: strings.TrimSpace(f.Text), Caveat: pg.TextPtr(f.Caveat), SourceUrl: f.Url, SourceTitle: strings.TrimSpace(f.Source)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if x, err = s.myExchange(ctx); err != nil {
		return nil, err
	}
	return api.AddSituation200JSONResponse(x), nil
}

func trimmed(texts []string) []string {
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = strings.TrimSpace(t)
	}
	return out
}

func (s *Server) ContestStartingFact(ctx context.Context, req api.ContestStartingFactRequestObject) (api.ContestStartingFactResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(req.Body.Text)
	if len([]rune(text)) < 3 {
		return nil, errBadRequest("invalid_text", "say why the fact is wrong")
	}
	all, err := s.exchangesOf(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 || !slices.ContainsFunc(all[0].Situation, func(f api.StartingFact) bool { return f.Id == req.FactId }) {
		return nil, errNotFound("fact")
	}
	if !slices.ContainsFunc(all, func(x api.LLMExchange) bool { return x.CanContest }) {
		return nil, errForbidden("cannot_contest", "only whoever started the exchange or runs the debate can contest a fact")
	}
	if err := s.Store.Q.ContestStartingFact(ctx, db.ContestStartingFactParams{ID: uuid.New(), FactID: req.FactId, DebateID: situated(d), UserID: pg.UUID(u.ID), Text: text}); err != nil {
		return nil, err
	}
	return api.ContestStartingFact204Response{}, nil
}
