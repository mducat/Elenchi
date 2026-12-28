package httpapi

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// Before the moderator of an exchange sums up, an agent says in plain words the claims that readers are asked about to find where
// they stand. Only what models wrote: people's words are shown as they are. The claims themselves do not change.

const maxPlainQuestions = 80 // at once, those that decide the most first

// plainQuestions gives the plain words of some claims, by claim, without those of a claim that is hidden now.
func plainQuestions(ctx context.Context, q *db.Queries, snap *snapshot.Snapshot) (map[string]string, error) {
	var ids []uuid.UUID
	for _, st := range snap.Statements {
		if st.Text != hiddenText(ctx) {
			ids = append(ids, uuid.MustParse(st.ID))
		}
	}
	rows, err := q.ListPlainQuestions(ctx, ids)
	out := map[string]string{}
	for _, r := range rows {
		out[r.StatementID.String()] = r.Text
	}
	return out, err
}

// toSayPlainly lists the claims that readers are asked about and that nobody said in plain words, with the exchange whose moderator is
// about to sum up. None at any other time.
func (s *Server) toSayPlainly(ctx context.Context, q *db.Queries, key db.LlmKey, d db.Debate) ([]api.ToSayPlainly, uuid.UUID, error) {
	out := []api.ToSayPlainly{}
	t, err := turnOf(ctx, q, key, d)
	if err != nil {
		return out, uuid.Nil, err
	}
	if t == nil {
		return out, uuid.Nil, errForbidden("not_an_exchange", "this key was not made for an exchange")
	}
	if t.next.Role != api.RoleModerator || !t.next.Last {
		return out, t.exchange.ID, nil
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return out, t.exchange.ID, err
	}
	s.maskSnapshot(ctx, q, snap)
	said, err := plainQuestions(ctx, q, snap)
	if err != nil {
		return out, t.exchange.ID, err
	}
	statements := snap.StatementByID()
	var asked []api.ToSayPlainly
	var roots []uuid.UUID
	for _, p := range argumentation.OwnPoints(snap, func(id string) bool { return statements[id].Text != "" && statements[id].Text != hiddenText(ctx) }) {
		if _, done := said[p.Claim]; done {
			continue
		}
		c := api.ToSayPlainly{Id: uuid.MustParse(p.Claim), Text: statements[p.Claim].Text}
		if p.Against {
			c.ObjectsTo = claimRef(statements, p.To)
		} else {
			c.Supports = claimRef(statements, p.To)
		}
		asked, roots = append(asked, c), append(roots, uuid.MustParse(statements[p.Claim].CanonicalID))
	}
	models, err := llmClaims(ctx, q, roots)
	for i, c := range asked {
		if _, wrote := models[roots[i]]; wrote && len(out) < maxPlainQuestions {
			out = append(out, c)
		}
	}
	return out, t.exchange.ID, err
}

func (s *Server) ListToSayPlainly(ctx context.Context, _ api.ListToSayPlainlyRequestObject) (api.ListToSayPlainlyResponseObject, error) {
	key, d, err := s.debateOfExchange(ctx)
	if err != nil {
		return nil, err
	}
	out, _, err := s.toSayPlainly(ctx, s.Store.Q, key, d)
	return api.ListToSayPlainly200JSONResponse(out), err
}

func (s *Server) SayPlainly(ctx context.Context, req api.SayPlainlyRequestObject) (api.SayPlainlyResponseObject, error) {
	key, d, err := s.debateOfExchange(ctx)
	if err != nil {
		return nil, err
	}
	return api.SayPlainly204Response{}, s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, d.ID)
		if err != nil {
			return err
		}
		waits, exchange, err := s.toSayPlainly(ctx, q, key, d)
		if err != nil {
			return err
		}
		for _, p := range *req.Body {
			text := strings.Join(strings.Fields(p.Text), " ")
			// One that was worded again or withdrawn meanwhile goes without.
			if len([]rune(text)) < minProposal || !slices.ContainsFunc(waits, func(c api.ToSayPlainly) bool { return c.Id == p.Claim }) {
				continue
			}
			if err := q.AddPlainQuestion(ctx, db.AddPlainQuestionParams{StatementID: p.Claim, Text: text, ExchangeID: exchange}); err != nil {
				return err
			}
		}
		return nil
	})
}

// debateOfExchange is the open debate of the exchange that the key was made for.
func (s *Server) debateOfExchange(ctx context.Context) (db.LlmKey, db.Debate, error) {
	key, _ := currentLLM(ctx)
	x, err := s.myExchange(ctx)
	if err != nil {
		return key, db.Debate{}, err
	}
	d, err := s.unconcluded(ctx, x.DebateId)
	return key, d, err
}
