package httpapi

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// An exchange between camps goes into the few issues that can move one of them, rather than answer everything. Each camp says at
// its first turn what would change its mind. The moderator speaks right after this first round: it chooses these issues and says
// what kind of disagreement each is. A fact is looked up online, a word is defined, a figure is predicted, and what is a matter of
// values is said to be a choice. How the agents do each is in scripts/dig.py.

// digTurn tells whether the moderator speaks after the first round in which the camps argued, `argued` turns so far with `since` of
// them after it last spoke. Not when the exchange is too short to go into anything then: a round, the last words and the summary.
func digTurn(argued, since, sides, left int) bool {
	return sides > 0 && argued >= sides && argued == since && left >= 2*sides+2
}

// digging tells whether the moderator chooses the issues to go into in the turn in progress: once, at the first turn that it has after
// the camps argued, and while they can still do. Its later turns are for what these issues became, even if it chose none.
func digging(x db.LlmExchange, turns []db.LlmTurn, next api.LLMNextTurn, sides int) bool {
	argued := slices.IndexFunc(turns, func(t db.LlmTurn) bool { return api.LLMRole(t.Role) == api.RoleCamp && !t.Defining })
	return x.Digs && argued >= 0 && next.Role == api.RoleModerator && !next.Last && next.Phase == api.PhaseArgue && !x.ClosedBy.Valid && !x.UpdatesAfter.Valid &&
		int(x.MaxTurns)-next.Number > 2*sides && !slices.ContainsFunc(turns[argued:], func(t db.LlmTurn) bool { return api.LLMRole(t.Role) == api.RoleModerator })
}

// withDug completes an issue with what the moderator and the agent that looks facts up said of it.
func withDug(v api.LLMIssue, i db.LlmIssue) api.LLMIssue {
	if i.Kind.Valid {
		kind := api.LLMIssueKind(i.Kind.String)
		v.Kind = &kind
	}
	if i.Verdict.Valid {
		verdict := api.FactVerdict(i.Verdict.String)
		v.Verdict = &verdict
	}
	if i.Outcome.Valid {
		outcome := api.LLMIssueOutcome(i.Outcome.String)
		v.Outcome = &outcome
	}
	v.Question, v.Word, v.LeftOut = pg.StrPtr(i.Question), pg.StrPtr(i.Word), pg.StrPtr(i.LeftOut)
	v.Finding, v.Url, v.Source = pg.StrPtr(i.Finding), pg.StrPtr(i.SourceUrl), pg.StrPtr(i.SourceTitle)
	v.OutcomeText, v.Missing = pg.StrPtr(i.OutcomeText), pg.StrPtr(i.Missing)
	return v
}

// lookedUp counts the issues of a debate that were looked up online, which count among the facts that it can have checked.
func lookedUp(issues map[uuid.UUID][]api.LLMIssue) int {
	n := 0
	for _, all := range issues {
		for _, i := range all {
			if i.Verdict != nil {
				n++
			}
		}
	}
	return n
}

func cruxesOf(ctx context.Context, q *db.Queries, debate uuid.UUID) (map[uuid.UUID][]api.LLMCrux, error) {
	rows, err := q.ListDebateCruxes(ctx, debate)
	out := map[uuid.UUID][]api.LLMCrux{}
	for _, c := range rows {
		v := api.LLMCrux{Camp: c.Camp, Turn: int(c.Turn), Shown: c.Shown, Then: c.ThenSays}
		if c.IssueID.Valid {
			v.Issue = &c.IssueID.UUID
		}
		out[c.ExchangeID] = append(out[c.ExchangeID], v)
	}
	return out, err
}

// digInTurn keeps what the agent whose turn ends says of what the exchange goes into. The issues that it raises are there already.
func digInTurn(ctx context.Context, q *db.Queries, d db.Debate, x api.LLMExchange, t *turn, b api.EndTurnJSONRequestBody) error {
	if t.next.Role == api.RoleCamp {
		if b.Crux == nil || !t.exchange.Digs {
			return nil
		}
		return q.AddCrux(ctx, db.AddCruxParams{ExchangeID: t.exchange.ID, DebateID: d.ID, Camp: *t.next.Camp, Turn: int32(t.next.Number),
			Shown: strings.TrimSpace(b.Crux.Shown), ThenSays: strings.TrimSpace(b.Crux.Then)})
	}
	if t.next.Role != api.RoleModerator || b.Digs == nil && b.LeftOut == nil && b.Outcomes == nil {
		return nil
	}
	all, err := issuesOf(ctx, q, d.ID)
	if err != nil {
		return err
	}
	issues := all[t.exchange.ID]
	worded := func(text string) (uuid.UUID, error) {
		at := slices.IndexFunc(issues, func(i api.LLMIssue) bool { return strings.EqualFold(i.Text, strings.Join(strings.Fields(text), " ")) })
		if at < 0 {
			return uuid.UUID{}, errBadRequest("not_an_issue", "an exchange goes into its own issues")
		}
		return issues[at].Id, nil
	}
	if x.Digging != nil && *x.Digging {
		dug, tied := []uuid.UUID{}, []string{}
		if b.Digs != nil {
			for _, g := range *b.Digs {
				id, err := worded(g.Issue)
				if err != nil {
					return err
				}
				if slices.Contains(dug, id) {
					return errBadRequest("dug_twice", "go into an issue once")
				}
				if g.Kind == api.IssueWord && (g.Word == nil || strings.TrimSpace(*g.Word) == "") {
					return errBadRequest("word_needed", "say which word they take in different senses")
				}
				dug = append(dug, id)
				word := pg.TextPtr(nil)
				if g.Kind == api.IssueWord {
					word = pg.Text(strings.TrimSpace(*g.Word))
				}
				if err := q.DigIssue(ctx, db.DigIssueParams{ID: id, Kind: pg.Text(string(g.Kind)), Question: pg.Text(strings.TrimSpace(g.Question)), Word: word}); err != nil {
					return err
				}
				for _, camp := range g.Camps {
					if slices.Contains(tied, camp) { // what would change its mind is one thing
						continue
					}
					tied = append(tied, camp)
					if err := q.TieCrux(ctx, db.TieCruxParams{ExchangeID: t.exchange.ID, Camp: camp, IssueID: pg.UUID(id)}); err != nil {
						return err
					}
				}
			}
		}
		if b.LeftOut != nil {
			for _, o := range *b.LeftOut {
				id, err := worded(o.Issue)
				if err != nil {
					return err
				}
				if slices.Contains(dug, id) {
					return errBadRequest("dug_twice", "an issue is either gone into or left out")
				}
				if err := q.LeaveIssueOut(ctx, db.LeaveIssueOutParams{ID: id, LeftOut: pg.Text(strings.TrimSpace(o.Why))}); err != nil {
					return err
				}
			}
		}
	}
	if t.next.Last && b.Outcomes != nil {
		for _, o := range *b.Outcomes {
			if !slices.ContainsFunc(issues, func(i api.LLMIssue) bool { return i.Id == o.Issue && i.Kind != nil }) {
				return errBadRequest("not_dug", "say what came of the issues that the exchange went into")
			}
			missing := ""
			if o.Missing != nil {
				missing = strings.TrimSpace(*o.Missing)
			}
			if err := q.SetIssueOutcome(ctx, db.SetIssueOutcomeParams{ID: o.Issue, Outcome: pg.Text(string(o.Outcome)), OutcomeText: pg.Text(strings.TrimSpace(o.Text)), Missing: pg.Text(missing)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) AddFindings(ctx context.Context, req api.AddFindingsRequestObject) (api.AddFindingsResponseObject, error) {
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
			return errTurnOver()
		}
		all, err := issuesOf(ctx, q, d.ID)
		if err != nil {
			return err
		}
		checked, err := q.ListFactChecks(ctx, d.ID)
		if err != nil {
			return err
		}
		if len(req.Body.Findings) > mayCheck(d, len(checked)+lookedUp(all)) {
			return errConflict("enough_checks", "the settings of the debate let no more facts be checked")
		}
		issues, done := all[t.exchange.ID], []uuid.UUID{}
		for _, f := range req.Body.Findings {
			at := slices.IndexFunc(issues, func(i api.LLMIssue) bool { return i.Id == f.Issue && i.Kind != nil && *i.Kind == api.IssueFact })
			if at < 0 {
				return errBadRequest("not_dug", "only the facts that the exchange goes into are looked up")
			}
			if issues[at].Verdict != nil || slices.Contains(done, f.Issue) {
				return errConflict("already_checked", "this issue was already looked up")
			}
			done = append(done, f.Issue)
			p := db.SetIssueFindingParams{ID: f.Issue, Verdict: pg.Text(string(f.Verdict)), Finding: pg.Text(strings.TrimSpace(f.Finding))}
			if f.Url != nil && *f.Url != "" {
				if !pageURL(*f.Url) {
					return errBadRequest("not_a_page", "a finding gives the address of a public page")
				}
				p.SourceUrl, p.SourceTitle = pg.Text(*f.Url), pg.TextPtr(f.Source)
			} else if f.Verdict != api.FactNotFound {
				return errBadRequest("source_needed", "only what was not found comes without a page")
			}
			if err := q.SetIssueFinding(ctx, p); err != nil {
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
	return api.AddFindings200JSONResponse(x), nil
}
