package httpapi

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// An exchange between camps: each defends one possible answer, and none is for or against by itself. The
// moderator names them when it opens, then raises the issues that set them apart, on which each says where
// it stands and changes its mind. When nobody holds a position that the debate leaves open, the moderator
// proposes one more camp, which joins only if a person wants it to.

const (
	minCamps    = 2
	maxCamps    = 4 // from there, nobody follows who answers whom
	maxProposed = 3 // more, that wait for a person
	maxIssues   = 8
	mostTurns   = 80 // of an exchange that camps joined
	moreRounds  = 4  // turns of each camp, once one joined an exchange that was over
)

func campsOf(ctx context.Context, q *db.Queries, x db.LlmExchange) ([]db.LlmCamp, error) {
	all, err := q.ListDebateCamps(ctx, x.DebateID)
	return slices.DeleteFunc(all, func(c db.LlmCamp) bool { return c.ExchangeID != x.ID }), err
}

func toCamp(c db.LlmCamp, snap *snapshot.Snapshot) api.LLMCamp {
	v := api.LLMCamp{Number: int(c.Number), Name: c.Name, Text: c.Text, Why: pg.StrPtr(c.Why), Joined: c.JoinedAt.Valid, AfterTurn: int(c.AfterTurn), Reopens: c.Reopens}
	if v.Joined { // its words may have been changed, hidden or withdrawn since
		v.Text, v.Answer = "", claimRef(snap.StatementByID(), claimNow(c.StatementID, snap))
		if v.Answer != nil {
			v.Text = v.Answer.Text
		}
	}
	return v
}

// issuesOf reads what sets the camps of each exchange of a debate apart, and where they stand.
func issuesOf(ctx context.Context, q *db.Queries, debate uuid.UUID) (map[uuid.UUID][]api.LLMIssue, error) {
	issues, err := q.ListDebateIssues(ctx, debate)
	if err != nil || len(issues) == 0 {
		return nil, err
	}
	stances, err := q.ListDebateStances(ctx, debate)
	out := map[uuid.UUID][]api.LLMIssue{}
	for _, i := range issues {
		v := api.LLMIssue{Id: i.ID, Text: i.Text, Turn: int(i.Turn), Stances: []api.LLMStance{}, Claims: []uuid.UUID{}}
		for _, s := range stances {
			if s.IssueID == i.ID {
				v.Stances = append(v.Stances, api.LLMStance{Camp: s.Camp, Holds: s.Holds, Reason: pg.StrPtr(s.Reason), Proposes: pg.StrPtr(s.Proposes), Turn: int(s.Turn)})
			}
		}
		out[i.ExchangeID] = append(out[i.ExchangeID], withDug(v, i))
	}
	return out, err
}

// claimsOnIssues reads which claims of a debate bear on each issue, as they stand.
func claimsOnIssues(ctx context.Context, q *db.Queries, debate uuid.UUID, snap *snapshot.Snapshot) (map[uuid.UUID][]uuid.UUID, error) {
	rows, err := q.ListIssueClaims(ctx, debate)
	out := map[uuid.UUID][]uuid.UUID{}
	for _, r := range rows {
		if now := claimNow(pg.UUID(r.StatementID), snap); now != "" {
			if id := uuid.MustParse(now); !slices.Contains(out[r.IssueID], id) {
				out[r.IssueID] = append(out[r.IssueID], id)
			}
		}
	}
	return out, err
}

// checkIssues refuses to say that a claim bears on something else than the issues of an exchange. `t` is nil outside one.
func checkIssues(ctx context.Context, q *db.Queries, d db.Debate, t *turn, on []uuid.UUID) error {
	if len(on) == 0 {
		return nil
	}
	all, err := issuesOf(ctx, q, d.ID)
	if err != nil {
		return err
	}
	for _, id := range on {
		if t == nil || !slices.ContainsFunc(all[t.exchange.ID], func(i api.LLMIssue) bool { return i.Id == id }) {
			return errBadRequest("not_an_issue", "a claim bears on issues of its exchange")
		}
	}
	return nil
}

// campName is how a camp is called. It is read between brackets, after the name of the model.
func campName(name string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("(", " ", ")", " ").Replace(name)), " ")
}

// addCamp has a camp take part, or only proposes it. `by` is the key of the moderator, if the words are its own.
func (s *Server) addCamp(ctx context.Context, q *db.Queries, d db.Debate, x db.LlmExchange, camps []db.LlmCamp, turns int, c api.LLMCampCreate, joins bool, actor uuid.UUID, by *db.LlmKey) ([]db.LlmCamp, error) {
	name, text, why := campName(c.Name), strings.Join(strings.Fields(c.Text), " "), ""
	if c.Why != nil {
		why = strings.TrimSpace(*c.Why)
	}
	if len([]rune(name)) < 2 || len([]rune(text)) < minProposal {
		return nil, errBadRequest("invalid_text", "a camp has a name and defends an answer")
	}
	number := 1
	for _, o := range camps {
		if strings.EqualFold(o.Name, name) {
			return nil, errConflict("camp_there", "a camp already has this name")
		}
		number = max(number, int(o.Number)+1)
	}
	p := db.AddCampParams{ExchangeID: x.ID, DebateID: d.ID, Number: int32(number), Name: name, Text: text, Why: pg.Text(why), AfterTurn: int32(turns), Reopens: joins && x.EndedAt.Valid}
	made := db.LlmCamp{ExchangeID: x.ID, Number: p.Number, Name: name}
	if joins {
		if len(sidesOf(x, camps)) >= maxCamps {
			return nil, errConflict("enough_camps", "an exchange has four camps at most")
		}
		answer, err := s.campAnswer(ctx, q, d, text, actor, by)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(camps, func(o db.LlmCamp) bool { return o.StatementID == answer }) {
			return nil, errConflict("answer_taken", "another camp already defends this answer")
		}
		p.StatementID, made.StatementID, made.JoinedAt = answer, answer, pgtype.Timestamptz{Valid: true}
	}
	return append(slices.Clone(camps), made), q.AddCamp(ctx, p)
}

// campAnswer finds the possible answer with some words, or adds it to the debate. It gives its first version.
func (s *Server) campAnswer(ctx context.Context, q *db.Queries, d db.Debate, text string, actor uuid.UUID, by *db.LlmKey) (uuid.NullUUID, error) {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	claim, err := claimWorded(ctx, q, snap, d, text)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	if slices.Contains(argumentation.AnswerIDs(snap), claim) {
		return pg.UUID(uuid.MustParse(snap.StatementByID()[claim].CanonicalID)), nil
	}
	u, err := q.GetUser(ctx, actor)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	if by == nil {
		st, _, err := s.addProposal(ctx, q, d, u, db.LlmProposal{Gap: string(api.LLMGapKindANSWER), Text: text})
		return st.CanonicalID, err
	}
	p, err := q.CreateLLMProposal(ctx, db.CreateLLMProposalParams{ID: uuid.New(), DebateID: d.ID, KeyID: by.ID,
		Gap: string(api.LLMGapKindANSWER), Text: text, Role: pg.Text(string(api.RoleModerator))})
	if err != nil {
		return uuid.NullUUID{}, err
	}
	_, st, _, err := s.publish(ctx, q, d, u, p)
	return st.CanonicalID, err
}

// dropProposed takes a camp out of those that wait for a person, if it is one of them: it joins, or its words change.
func dropProposed(ctx context.Context, q *db.Queries, camps []db.LlmCamp, name string) ([]db.LlmCamp, error) {
	at := slices.IndexFunc(camps, func(c db.LlmCamp) bool { return !c.JoinedAt.Valid && strings.EqualFold(c.Name, campName(name)) })
	if at < 0 {
		return camps, nil
	}
	return slices.Delete(slices.Clone(camps), at, at+1), q.DropProposedCamp(ctx, db.DropProposedCampParams{ExchangeID: camps[at].ExchangeID, Number: camps[at].Number})
}

// nameCamps is for the moderator: who debates when it opens, then who is missing.
func (s *Server) nameCamps(ctx context.Context, q *db.Queries, d db.Debate, key db.LlmKey, t *turn, named []api.LLMCampCreate) error {
	opens := len(t.turns) == 0
	switch {
	case len(named) == 0:
		return nil
	case !opens && (len(named) > 1 || len(t.sides) >= maxCamps):
		return errConflict("enough_camps", "one camp at a time is proposed, and an exchange has four at most")
	case opens && len(named) < minCamps:
		return errBadRequest("too_few_camps", "two camps at least debate")
	}
	camps := t.camps
	for _, c := range named {
		var err error
		if camps, err = dropProposed(ctx, q, camps, c.Name); err != nil {
			return err
		}
		if !opens && len(camps)-len(t.sides) >= maxProposed {
			return errConflict("enough_camps", "three camps already wait for a person")
		}
		if camps, err = s.addCamp(ctx, q, d, t.exchange, camps, len(t.turns)+1, c, opens, key.UserID, &key); err != nil {
			return err
		}
	}
	return nil
}

func raiseIssues(ctx context.Context, q *db.Queries, d db.Debate, t *turn, texts []string) error {
	all, err := issuesOf(ctx, q, d.ID)
	if err != nil {
		return err
	}
	said := []string{}
	for _, i := range all[t.exchange.ID] {
		said = append(said, strings.ToLower(i.Text))
	}
	for _, text := range texts {
		text = strings.Join(strings.Fields(text), " ")
		if slices.Contains(said, strings.ToLower(text)) {
			continue
		}
		if len(said) == maxIssues {
			return errConflict("enough_issues", "eight issues at most: go further into those")
		}
		said = append(said, strings.ToLower(text))
		if err := q.AddIssue(ctx, db.AddIssueParams{ID: uuid.New(), ExchangeID: t.exchange.ID, DebateID: d.ID, Number: int32(len(said)), Text: text, Turn: int32(t.next.Number)}); err != nil {
			return err
		}
	}
	return nil
}

// fillIssues records which claims of the debate bear on some issues, known by their words, for those that were
// written before the issue was raised. One that is not there any more is left out.
func fillIssues(ctx context.Context, q *db.Queries, d db.Debate, t *turn, on []api.LLMIssueClaims) error {
	if len(on) == 0 {
		return nil
	}
	all, err := issuesOf(ctx, q, d.ID)
	if err != nil {
		return err
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	for _, o := range on {
		at := slices.IndexFunc(all[t.exchange.ID], func(i api.LLMIssue) bool {
			return strings.EqualFold(i.Text, strings.Join(strings.Fields(o.Issue), " "))
		})
		if at < 0 {
			return errBadRequest("not_an_issue", "claims bear on issues of the exchange")
		}
		for _, id := range o.Claims {
			if st, ok := snap.StatementByID()[id.String()]; ok { // known by its first version
				id = uuid.MustParse(st.CanonicalID)
			} else if claimNow(pg.UUID(id), snap) == "" {
				continue
			}
			if err := q.AddIssueClaim(ctx, db.AddIssueClaimParams{IssueID: all[t.exchange.ID][at].Id, StatementID: id}); err != nil {
				return err
			}
		}
	}
	return nil
}

func takeStances(ctx context.Context, q *db.Queries, d db.Debate, t *turn, stances []api.LLMStanceCreate) error {
	all, err := issuesOf(ctx, q, d.ID)
	if err != nil {
		return err
	}
	for n, st := range stances {
		at := slices.IndexFunc(all[t.exchange.ID], func(i api.LLMIssue) bool { return i.Id == st.Issue })
		if at < 0 || slices.ContainsFunc(stances[:n], func(o api.LLMStanceCreate) bool { return o.Issue == st.Issue }) {
			return errBadRequest("not_an_issue", "say once where you stand on an issue of the exchange")
		}
		said := func(text *string) string {
			if text == nil {
				return ""
			}
			return strings.TrimSpace(*text)
		}
		reason, proposes := said(st.Reason), said(st.Proposes)
		same := false // but it can say what it proposes, and its last word how it holds what it still does
		for _, was := range all[t.exchange.ID][at].Stances {
			if was.Camp == *t.next.Camp {
				before, proposed := said(was.Reason), said(was.Proposes)
				more := t.next.Closing && reason != "" && reason != before || proposes != "" && proposes != proposed
				if same = was.Holds == st.Holds && !more; was.Holds == st.Holds {
					reason, proposes = cmp.Or(reason, before), cmp.Or(proposes, proposed)
				}
			}
		}
		if same {
			continue
		}
		if err := q.AddStance(ctx, db.AddStanceParams{IssueID: st.Issue, Camp: *t.next.Camp, Turn: int32(t.next.Number), Holds: st.Holds, Reason: pg.Text(reason), Proposes: pg.Text(proposes)}); err != nil {
			return err
		}
	}
	return nil
}

// longer tells how many turns an exchange has once a camp joined its n others, so that these speak as much as planned.
func longer(limit, over, n int, ended bool) int {
	if ended { // some rounds, what the moderator says between them, and its summary
		return over + moreRounds*(n+1) + (moreRounds+1)/roundsPerSummary
	}
	// At least a round in which it argues, then the last words, what the moderator says between them, and its summary.
	return max(limit+(limit-over+n)/(n+1), over+2*(n+1)+2)
}

func (s *Server) JoinExchange(ctx context.Context, req api.JoinExchangeRequestObject) (api.JoinExchangeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if (req.Body.Proposed == nil) == (req.Body.Camp == nil) {
		return nil, errBadRequest("which_camp", "choose the camp proposed, or name another")
	}
	var out api.JoinExchange200JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(all, func(v api.LLMExchange) bool { return v.Id == req.ExchangeId }) {
			return errNotFound("exchange")
		}
		if all[0].Id != req.ExchangeId || all[0].CanJoin == nil || !*all[0].CanJoin {
			return errForbidden("cannot_join", "whoever started the latest exchange, or runs the debate, can add a camp while it has fewer than four")
		}
		rows, err := q.ListExchanges(ctx, d.ID)
		if err != nil {
			return err
		}
		x := rows[0].LlmExchange
		led, err := q.WaitsFor(ctx, x.ID)
		if err != nil {
			return err
		}
		if led && req.Body.Defend != nil && *req.Body.Defend {
			return errConflict("cannot_defend", "agents alone debate the sub-question that a moderator opened, while the larger debate waits for it")
		}
		_, before, err := waiting(ctx, q, d)
		if err != nil {
			return err
		}
		camps, err := campsOf(ctx, q, x)
		if err != nil {
			return err
		}
		// Its words are the moderator's, unless a person wrote them.
		c, by := api.LLMCampCreate{}, (*db.LlmKey)(nil)
		if req.Body.Camp != nil {
			c = *req.Body.Camp
		} else {
			at := slices.IndexFunc(camps, func(c db.LlmCamp) bool { return !c.JoinedAt.Valid && int(c.Number) == *req.Body.Proposed })
			if at < 0 {
				return errConflict("camp_gone", "this camp is not proposed any more")
			}
			c = api.LLMCampCreate{Name: camps[at].Name, Text: camps[at].Text, Why: pg.StrPtr(camps[at].Why)}
			by = &db.LlmKey{ID: x.KeyID, UserID: rows[0].UserID}
		}
		actor := u.ID
		if by != nil {
			actor = by.UserID
		}
		if camps, err = dropProposed(ctx, q, camps, c.Name); err != nil {
			return err
		}
		turns, n := len(all[0].Turns), len(sidesOf(x, camps))
		limit := longer(int(x.MaxTurns), turns, n, x.EndedAt.Valid)
		if limit > mostTurns {
			return errConflict("exchange_full", "this exchange is long enough: start another one")
		}
		if _, err := s.addCamp(ctx, q, d, x, camps, turns, c, true, actor, by); err != nil {
			return err
		}
		extended := db.ExtendExchangeParams{ID: x.ID, MaxTurns: int32(limit)}
		if next := all[0].Next; next != nil {
			extended.KeptTurn, extended.KeptBy = pg.Int4(next.Number), pg.TextPtr(next.Camp)
		}
		if err := q.ExtendExchange(ctx, extended); err != nil {
			return err
		}
		if req.Body.Defend != nil && *req.Body.Defend {
			if x.EndedAt.Valid { // whoever spoke for another camp until then can change
				if err := q.LeaveSeat(ctx, db.LeaveSeatParams{ExchangeID: x.ID, UserID: u.ID}); err != nil {
					return err
				}
			}
			if err := takeSeat(ctx, q, x, u.ID, campName(c.Name)); err != nil {
				return err
			}
		}
		if err := passOn(ctx, q, d, pg.UUID(u.ID), before); err != nil {
			return err
		}
		if led { // the larger debate waits for this one, again if it was over
			if _, err := settleRun(ctx, q, db.Debate{ID: d.ParentID.UUID}); err != nil {
				return err
			}
		}
		if x.EndedAt.Valid { // the former secret may be lost
			secret := llmKeyPrefix + auth.RandomToken()
			if err := q.RenewLLMKey(ctx, db.RenewLLMKeyParams{ID: x.KeyID, KeyHash: auth.HashToken(secret)}); err != nil {
				return err
			}
			out.Secret = &secret
		}
		if all, err = s.exchangesOf(ctx, q, d); err != nil {
			return err
		}
		out.Exchange = all[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
