package httpapi

import (
	"context"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// The real cases that agents cite are checked online by one more agent, between two of their turns, so that the
// sides can still answer what it finds. It runs outside too, in scripts/agents.py. The server keeps what it found with
// the page that it rests on, and how many more the debate can have. A check changes no computation.

const defaultChecks = 6 // in a debate

// checksOf reads those of each exchange of a debate. One about a claim that was hidden or withdrawn is left out: it
// says again what the claim said.
func checksOf(ctx context.Context, q *db.Queries, debate uuid.UUID, snap *snapshot.Snapshot) (map[uuid.UUID][]api.FactCheck, int, error) {
	rows, err := q.ListFactChecks(ctx, debate)
	if err != nil || len(rows) == 0 {
		return nil, 0, err
	}
	answers, err := q.ListFactCheckAnswers(ctx, debate)
	out := map[uuid.UUID][]api.FactCheck{}
	for _, c := range rows {
		claim := claimRef(snap.StatementByID(), claimNow(pg.UUID(c.StatementID), snap))
		if claim == nil || claim.Text == hiddenText(ctx) {
			continue
		}
		v := api.FactCheck{Id: c.ID, Claim: *claim, Turn: int(c.Turn), Fact: c.Fact, Verdict: api.FactVerdict(c.Verdict), Finding: c.Finding,
			Url: pg.StrPtr(c.SourceUrl), Source: pg.StrPtr(c.SourceTitle), Answers: []api.FactCheckAnswer{}, CreatedAt: ts(c.CreatedAt)}
		if c.Said != claim.Text {
			v.Said = &c.Said
		}
		for _, a := range answers {
			if a.FactCheckAnswer.CheckID == c.ID {
				w := api.FactCheckAnswer{Side: pg.StrPtr(a.FactCheckAnswer.Side), Accepts: a.FactCheckAnswer.Accepts, Text: a.FactCheckAnswer.Text}
				if !a.AuthorDeletedAt.Valid {
					w.By = pg.StrPtr(a.Handle)
				}
				v.Answers = append(v.Answers, w)
			}
		}
		out[c.ExchangeID] = append(out[c.ExchangeID], v)
	}
	return out, len(rows), err
}

// mayCheck tells how many more facts a debate can have checked, once some were. None in a private one: what is looked up
// online leaves the group.
func mayCheck(d db.Debate, checked int) int {
	if d.Visibility != "PUBLIC" {
		return 0
	}
	return max(0, *debateSettings(d).FactChecks-checked)
}

// pageURL accepts the address of a public page only: a reader follows it.
func pageURL(text string) bool {
	u, err := url.Parse(text)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil && strings.Contains(u.Hostname(), ".") && net.ParseIP(u.Hostname()) == nil
}

func (s *Server) AddFactChecks(ctx context.Context, req api.AddFactChecksRequestObject) (api.AddFactChecksResponseObject, error) {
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
		if req.Body.Before != t.next.Number {
			return errConflict("turn_over", "this is not the turn in progress")
		}
		if n, err := q.SetCheckedBefore(ctx, db.SetCheckedBeforeParams{ID: t.exchange.ID, CheckedBefore: int32(t.next.Number)}); err != nil {
			return err
		} else if n == 0 {
			return errConflict("already_checked", "the claims were already read before this turn")
		}
		if len(req.Body.Checks) == 0 {
			return nil
		}
		snap, err := store.LoadSnapshot(ctx, q, d.ID)
		if err != nil {
			return err
		}
		before, err := q.ListFactChecks(ctx, d.ID)
		if err != nil {
			return err
		}
		issues, err := issuesOf(ctx, q, d.ID)
		if err != nil {
			return err
		}
		if len(req.Body.Checks) > mayCheck(d, len(before)+lookedUp(issues)) {
			return errConflict("enough_checks", "the settings of the debate let no more facts be checked")
		}
		known := []uuid.UUID{}
		for _, c := range before {
			if c.ExchangeID == t.exchange.ID {
				known = append(known, c.StatementID)
			}
		}
		for _, c := range req.Body.Checks {
			st, ok := snap.StatementByID()[c.Claim.String()]
			if !ok {
				return errBadRequest("not_a_claim", "a check is about a claim of the debate")
			}
			first := uuid.MustParse(st.CanonicalID)
			if slices.Contains(known, first) {
				return errConflict("already_checked", "this claim was already checked")
			}
			known = append(known, first)
			p := db.AddFactCheckParams{ID: uuid.New(), DebateID: d.ID, ExchangeID: t.exchange.ID, StatementID: first, CheckedAs: c.Claim, Turn: int32(t.next.Number),
				Fact: strings.TrimSpace(c.Fact), Verdict: string(c.Verdict), Finding: strings.TrimSpace(c.Finding)}
			if c.Url != nil && *c.Url != "" {
				if !pageURL(*c.Url) {
					return errBadRequest("not_a_page", "a check gives the address of a public page")
				}
				p.SourceUrl, p.SourceTitle = pg.Text(*c.Url), pg.TextPtr(c.Source)
			} else if c.Verdict != api.FactNotFound {
				return errBadRequest("source_needed", "only what was not found comes without a page")
			}
			if err := q.AddFactCheck(ctx, p); err != nil {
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
	return api.AddFactChecks200JSONResponse(x), nil
}

// answerChecks keeps what a side makes of some checks of its exchange, in its turn.
func answerChecks(ctx context.Context, q *db.Queries, d db.Debate, t *turn, replies []api.FactCheckReply, by uuid.NullUUID) error {
	checks, err := q.ListFactChecks(ctx, d.ID)
	if err != nil {
		return err
	}
	who := sideNow(t)
	for _, r := range replies {
		if !slices.ContainsFunc(checks, func(c db.ListFactChecksRow) bool { return c.ID == r.Check && c.ExchangeID == t.exchange.ID }) {
			return errBadRequest("not_a_check", "answer a check of the exchange")
		}
		if _, err := q.AnswerFactCheck(ctx, db.AnswerFactCheckParams{ID: uuid.New(), CheckID: r.Check, DebateID: d.ID, Side: who, Accepts: r.Accepts, Text: strings.TrimSpace(r.Text), AuthorID: by}); err != nil {
			return err
		}
	}
	return nil
}

// sideNow names the side whose turn it is: FOR, AGAINST or a camp.
func sideNow(t *turn) pgtype.Text {
	if who := t.camp(); who.Valid {
		return who
	}
	return pg.Text(string(t.next.Role))
}

func (s *Server) ContestFactCheck(ctx context.Context, req api.ContestFactCheckRequestObject) (api.ContestFactCheckResponseObject, error) {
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
		return nil, errBadRequest("invalid_text", "say why the check is wrong")
	}
	all, err := s.exchangesOf(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(all, func(x api.LLMExchange) bool {
		return slices.ContainsFunc(x.Checks, func(c api.FactCheck) bool { return c.Id == req.CheckId })
	})
	if at < 0 {
		return nil, errNotFound("check")
	}
	if !all[at].CanContest {
		return nil, errForbidden("cannot_contest", "only whoever started this exchange or runs the debate can contest a check")
	}
	if err := s.Store.Q.ContestFactCheck(ctx, db.ContestFactCheckParams{ID: uuid.New(), CheckID: req.CheckId, DebateID: d.ID, UserID: pg.UUID(u.ID), Text: text}); err != nil {
		return nil, err
	}
	return api.ContestFactCheck204Response{}, nil
}
