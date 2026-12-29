package httpapi

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// A person can hold a side of an exchange instead of an agent: they have a seat. The turns come in the same order.
// When theirs does, the agents write nothing, and none is woken, until the person has said what they had to, passed or
// given the side back. They can take a side at any time, for one turn or for all.

const enoughSteps = 5 // of a thesis, from where nobody objects to it any more, as in scripts/agents.py

func errTurnOver() error { return errConflict("turn_over", "this is not the turn in progress") }
func errHeld() error {
	return errConflict("held_by_person", "a person speaks for this side: wait for the next turn")
}

func aPerson(ctx context.Context) string {
	return i18n.Words{i18n.EN: "a person", i18n.FR: "une personne", i18n.ES: "una persona", i18n.DE: "ein Mensch", i18n.IT: "una persona", i18n.PT: "uma pessoa"}.For(ctx)
}

func seatsOf(ctx context.Context, q *db.Queries, x db.LlmExchange) ([]db.ListDebateSeatsRow, error) {
	all, err := q.ListDebateSeats(ctx, x.DebateID)
	return slices.DeleteFunc(all, func(h db.ListDebateSeatsRow) bool { return h.ExchangeID != x.ID }), err
}

// holder finds the person that the turn in progress waits for, once some turns are over: who has yet to choose a camp
// among those just named, or who holds the side that speaks.
func holder(next api.LLMNextTurn, over int, seats []db.ListDebateSeatsRow) *db.ListDebateSeatsRow {
	if next.Role == api.RoleModerator {
		return nil
	}
	for i, h := range seats {
		if !h.Side.Valid && over > 0 {
			return &seats[i]
		}
	}
	for i, h := range seats {
		if h.Side.Valid && h.Side.String == sideName(next) {
			return &seats[i]
		}
	}
	return nil
}

// waitedFor is the holder of the turn in progress, or nobody while the exchange waits for a sub-question.
func waitedFor(ctx context.Context, q *db.Queries, x db.LlmExchange, next api.LLMNextTurn, over int, seats []db.ListDebateSeatsRow) (*db.ListDebateSeatsRow, error) {
	h := holder(next, over, seats)
	if h == nil {
		return nil, nil
	}
	if _, err := q.AsideOf(ctx, x.DebateID); !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return h, nil
}

func sideName(next api.LLMNextTurn) string {
	if next.Camp != nil {
		return *next.Camp
	}
	return string(next.Role)
}

// settleRun has the exchange in progress in a debate leave the connector that runs it while it waits for a person, and
// go back to it afterwards. It gives who it waits for, if anybody.
func settleRun(ctx context.Context, q *db.Queries, d db.Debate) (*db.ListDebateSeatsRow, error) {
	x, to, err := waiting(ctx, q, d)
	if err != nil || x == uuid.Nil {
		return nil, err
	}
	if to != nil {
		return to, q.PauseRun(ctx, x)
	}
	return nil, q.ResumeRun(ctx, x)
}

// waiting gives the exchange in progress in a debate, if any, and the person that it waits for.
func waiting(ctx context.Context, q *db.Queries, d db.Debate) (uuid.UUID, *db.ListDebateSeatsRow, error) {
	rows, err := q.ListExchanges(ctx, d.ID)
	if err != nil || len(rows) == 0 || rows[0].LlmExchange.EndedAt.Valid {
		return uuid.Nil, nil, err
	}
	if d, err = q.GetDebate(ctx, d.ID); err != nil { // its first step may just be over
		return uuid.Nil, nil, err
	}
	x := rows[0].LlmExchange
	turns, err := turnsOf(ctx, q, x)
	if err != nil {
		return uuid.Nil, nil, err
	}
	camps, err := campsOf(ctx, q, x)
	if err != nil {
		return uuid.Nil, nil, err
	}
	seats, err := seatsOf(ctx, q, x)
	if err != nil {
		return uuid.Nil, nil, err
	}
	to, err := waitedFor(ctx, q, x, turnAfter(x, turns, sidesOf(x, camps), debateSettings(d).Defining), len(turns), seats)
	return x.ID, to, err
}

// takeSeat has a person hold a side, unless somebody does or they hold another one.
func takeSeat(ctx context.Context, q *db.Queries, x db.LlmExchange, user uuid.UUID, side string) error {
	seats, err := seatsOf(ctx, q, x)
	if err != nil {
		return err
	}
	for _, h := range seats {
		switch {
		case h.Side.String == side && h.UserID == user:
			return nil
		case h.Side.String == side:
			return errConflict("seat_taken", "somebody already holds this side")
		case h.UserID == user && h.Side.Valid:
			return errConflict("one_seat", "give back the side that you hold first")
		}
	}
	return q.TakeSeat(ctx, db.TakeSeatParams{ExchangeID: x.ID, DebateID: x.DebateID, UserID: user, Side: pg.Text(side)})
}

// onExchange does something to an exchange that is not over, for a person who takes part in it, and gives it as it is then.
func (s *Server) onExchange(ctx context.Context, debate, exchange uuid.UUID, do func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListExchangesRow, v api.LLMExchange) error) (out api.LLMExchange, err error) {
	u, err := requireUser(ctx)
	if err != nil {
		return out, err
	}
	d, err := s.unconcluded(ctx, debate)
	if err != nil {
		return out, err
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(all, func(x api.LLMExchange) bool { return x.Id == exchange })
		if at < 0 {
			return errNotFound("exchange")
		}
		if all[at].EndedAt != nil {
			return errConflict("exchange_over", "this exchange is over")
		}
		rows, err := q.ListExchanges(ctx, d.ID)
		if err != nil {
			return err
		}
		if err := do(q, d, u, rows[at], all[at]); err != nil {
			return err
		}
		if all, err = s.exchangesOf(ctx, q, d); err != nil {
			return err
		}
		out = all[at]
		return nil
	})
	return out, err
}

func (s *Server) TakeSeat(ctx context.Context, req api.TakeSeatRequestObject) (api.TakeSeatResponseObject, error) {
	x, err := s.onExchange(ctx, req.DebateId, req.ExchangeId, func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListExchangesRow, v api.LLMExchange) error {
		if !v.CanDefend {
			return errForbidden("cannot_defend", "whoever started this exchange, or runs the debate, can hold a side of it")
		}
		_, before, err := waiting(ctx, q, d)
		if err != nil {
			return err
		}
		camps, err := campsOf(ctx, q, r.LlmExchange)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(sidesOf(r.LlmExchange, camps), func(o side) bool { return req.Body.Side == cmp.Or(o.camp, string(o.role)) }) {
			return errBadRequest("not_a_side", "choose a side that debates")
		}
		if err := takeSeat(ctx, q, r.LlmExchange, u.ID, req.Body.Side); err != nil {
			return err
		}
		return passOn(ctx, q, d, pg.UUID(u.ID), before)
	})
	if err != nil {
		return nil, err
	}
	return api.TakeSeat200JSONResponse(x), nil
}

func (s *Server) LeaveSeat(ctx context.Context, req api.LeaveSeatRequestObject) (api.LeaveSeatResponseObject, error) {
	x, err := s.onExchange(ctx, req.DebateId, req.ExchangeId, func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListExchangesRow, v api.LLMExchange) error {
		_, before, err := waiting(ctx, q, d)
		if err != nil {
			return err
		}
		seats, err := seatsOf(ctx, q, r.LlmExchange)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(seats, func(h db.ListDebateSeatsRow) bool {
			if req.Params.Side != nil {
				return h.Side.String == *req.Params.Side
			}
			return h.UserID == u.ID
		})
		if at < 0 {
			return errConflict("no_seat", "nobody holds this side any more")
		}
		if seats[at].UserID != u.ID && !v.CanStop {
			return errForbidden("cannot_defend", "whoever started this exchange, or runs the debate, can give back the side of somebody else")
		}
		if err := q.LeaveSeat(ctx, db.LeaveSeatParams{ExchangeID: v.Id, UserID: seats[at].UserID}); err != nil {
			return err
		}
		return passOn(ctx, q, d, pg.UUID(u.ID), before)
	})
	if err != nil {
		return nil, err
	}
	return api.LeaveSeat200JSONResponse(x), nil
}

// myTurn refuses whoever does not hold the side whose turn it is.
func myTurn(ctx context.Context, q *db.Queries, x db.LlmExchange, next api.LLMNextTurn, over int, user uuid.UUID) error {
	seats, err := seatsOf(ctx, q, x)
	if err != nil {
		return err
	}
	h, err := waitedFor(ctx, q, x, next, over, seats)
	if err != nil {
		return err
	}
	if h == nil || h.UserID != user || !h.Side.Valid {
		return errConflict("not_your_turn", "it is not the turn of a side that you hold")
	}
	return nil
}

func (s *Server) EndPersonTurn(ctx context.Context, req api.EndPersonTurnRequestObject) (api.EndPersonTurnResponseObject, error) {
	b := req.Body
	x, err := s.onExchange(ctx, req.DebateId, req.ExchangeId, func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListExchangesRow, v api.LLMExchange) error {
		if b.Number != v.Next.Number {
			return errTurnOver()
		}
		if err := myTurn(ctx, q, r.LlmExchange, *v.Next, len(v.Turns), u.ID); err != nil {
			return err
		}
		if !modelsOnly(d) {
			return errConflict("not_among_models", "agents take turns in a debate of language models only")
		}
		key, err := q.GetLLMKey(ctx, r.LlmExchange.KeyID)
		if err != nil {
			return err
		}
		if b.Messages != nil {
			for i, m := range *b.Messages {
				if _, err := s.propose(inItsLanguage(ctx, d), q, d, key, m, &u); err != nil {
					if ae := (*apiError)(nil); errors.As(err, &ae) {
						err = &itemError{ae, i}
					}
					return err
				}
			}
		}
		t, err := turnOf(ctx, q, key, d)
		if err != nil {
			return err
		}
		if b.Leave != nil && *b.Leave { // before the next turn is known: it may be its own
			if err := q.LeaveSeat(ctx, db.LeaveSeatParams{ExchangeID: v.Id, UserID: u.ID}); err != nil {
				return err
			}
		}
		return s.endTurn(ctx, q, d, key, v, t, api.EndTurnJSONRequestBody{Number: b.Number, Granted: b.Granted, Stances: b.Stances, Note: b.Note, Facts: b.Facts}, pg.UUID(u.ID))
	})
	if err != nil {
		return nil, err
	}
	return api.EndPersonTurn200JSONResponse(x), nil
}

// GetPersonTurn gathers what a person has to answer, from the threads of the debate: what an agent finds in its outline.
func (s *Server) GetPersonTurn(ctx context.Context, req api.GetPersonTurnRequestObject) (api.GetPersonTurnResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	q := s.Store.Q
	all, err := s.exchangesOf(ctx, q, d)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListExchanges(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(all, func(x api.LLMExchange) bool { return x.Id == req.ExchangeId })
	if at < 0 || at >= len(rows) || rows[at].LlmExchange.ID != req.ExchangeId {
		return nil, errNotFound("exchange")
	}
	v, x := all[at], rows[at].LlmExchange
	if v.Next == nil {
		return nil, errConflict("exchange_over", "this exchange is over")
	}
	if err := myTurn(ctx, q, x, *v.Next, len(v.Turns), u.ID); err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, q, snap)
	threads, err := s.thesesOf(ctx, d)
	if err != nil {
		return nil, err
	}
	wrote, err := q.ListSidesOfClaims(ctx, x.KeyID)
	if err != nil {
		return nil, err
	}
	sides := map[string]string{} // first version of a claim -> who wrote it
	for _, w := range wrote {
		if name := cmp.Or(w.Camp.String, w.Role.String); name != string(api.RoleModerator) {
			sides[w.StatementID.UUID.String()] = name
		}
	}
	find := argumentation.Finder(snap)
	by := func(claim uuid.UUID) string { return sides[snap.StatementByID()[find(claim.String())].CanonicalID] }

	me := sideName(*v.Next)
	out := api.GetPersonTurn200JSONResponse{Number: v.Next.Number, Side: me, Answer: v.Answer, Asks: []api.LLMAsk{},
		Objections: []api.PersonObjection{}, Others: []api.PersonThesis{}, Mine: []api.ClaimRef{}, Checks: []api.FactCheck{}}
	for _, c := range v.Checks {
		if c.Verdict == api.FactContradicted && by(c.Claim.Id) == me && !slices.ContainsFunc(c.Answers, func(a api.FactCheckAnswer) bool { return a.Side != nil && *a.Side == me }) {
			out.Checks = append(out.Checks, c)
		}
	}
	for _, c := range v.Camps {
		if c.Joined && c.Name == me {
			out.Answer = c.Answer
		}
	}
	granted := map[uuid.UUID]bool{} // by this side, as they are worded
	for _, t := range v.Turns {
		if t.Role == api.RoleModerator {
			out.Asks = []api.LLMAsk{}
			for _, a := range t.Asks {
				if a.To == me && !v.Next.Closing {
					out.Asks = append(out.Asks, a)
				}
			}
		} else if speaker(t) == me {
			for _, g := range t.Granted {
				granted[g.Id] = g.Said == nil
			}
		}
	}
	concepts, err := conceptsOf(ctx, q, d.ID, snap)
	if err != nil {
		return nil, err
	}
	out.Objections = againstWords(snap, concepts, me, by)
	if v.Next.Phase == api.PhaseDefine {
		for _, c := range concepts {
			for _, m := range c.meanings {
				if who := sides[m.first.String()]; who != "" && who != me {
					out.Others = append(out.Others, api.PersonThesis{Claim: *claimRef(snap.StatementByID(), m.claim), By: who, Concept: &c.Name})
				}
			}
		}
		return out, nil
	}
	mine := map[uuid.UUID]bool{}
	if out.Answer != nil {
		mine[out.Answer.Id] = me != string(api.RoleAgainst)
	}
	for _, x := range threads {
		if by(x.Id) == me {
			mine[x.Id] = true
			ref := api.ClaimRef{Id: x.Id, Text: x.Text}
			out.Mine = append(out.Mine, ref)
			for _, o := range x.Objections {
				if who := by(o.Claim.Id); who != me {
					out.Objections = append(out.Objections, api.PersonObjection{Id: o.Id, Claim: o.Claim, By: who, Thesis: ref, ObjectionType: o.ObjectionType})
				}
			}
		}
	}
	ranks := map[uuid.UUID]int{}
	for _, x := range threads {
		who := by(x.Id)
		waits := slices.ContainsFunc(x.Objections, func(o api.ThesisObjection) bool { return by(o.Claim.Id) == me })
		// One that this side was told of already, as an objection to a thesis of its own.
		told := slices.ContainsFunc(out.Objections, func(o api.PersonObjection) bool { return o.Claim.Id == x.Id })
		if who == "" || who == me || granted[x.Id] || waits || told {
			continue
		}
		t := api.PersonThesis{Claim: api.ClaimRef{Id: x.Id, Text: x.Text}, By: who, Worn: len(x.Steps) >= enoughSteps}
		for _, st := range x.Steps {
			if by(st.Objection.Claim.Id) == me {
				t.Reply = &st.Words
			}
		}
		switch {
		case t.Reply != nil:
		case slices.ContainsFunc(x.About, func(a api.ThesisAbout) bool { return a.Side == api.AGAINST && mine[a.Claim.Id] }):
			ranks[x.Id] = 1
		case len(x.Steps)+len(x.Objections) == 0: // nobody contested it yet
			ranks[x.Id] = 2
		default:
			ranks[x.Id] = 3
		}
		out.Others = append(out.Others, t)
	}
	slices.SortStableFunc(out.Others, func(a, b api.PersonThesis) int { return ranks[a.Claim.Id] - ranks[b.Claim.Id] })
	return out, nil
}

// againstWords lists the objections to the definitions of a side that it did not answer.
func againstWords(snap *snapshot.Snapshot, concepts []debateConcept, me string, by func(uuid.UUID) string) []api.PersonObjection {
	find, statements := argumentation.Finder(snap), snap.StatementByID()
	out := []api.PersonObjection{}
	for _, c := range concepts {
		for _, m := range c.meanings {
			if by(uuid.MustParse(m.claim)) != me {
				continue
			}
			for _, k := range snap.Conflicts {
				from := find(k.SourceStatementID)
				if !kept(k.Status) || from == "" || find(k.TargetStatementID) != m.claim || by(uuid.MustParse(from)) == me {
					continue
				}
				if slices.ContainsFunc(snap.Conflicts, func(r snapshot.Conflict) bool {
					said := find(r.SourceStatementID)
					return kept(r.Status) && said != "" && find(r.TargetStatementID) == from && by(uuid.MustParse(said)) == me
				}) {
					continue
				}
				out = append(out, api.PersonObjection{Id: uuid.MustParse(k.ID), Claim: *claimRef(statements, from), By: by(uuid.MustParse(from)), Thesis: *claimRef(statements, m.claim), Concept: &c.Name, ObjectionType: typeOrNil(k.Type)})
			}
		}
	}
	return out
}

// personClaims tells which claims a person wrote for a side of an exchange, by the first version of each.
func personClaims(ctx context.Context, q *db.Queries, claims []uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := q.ListLLMClaims(ctx, claims)
	out := map[uuid.UUID]bool{}
	for _, r := range rows {
		out[r.CanonicalID] = r.Person
	}
	return out, err
}
