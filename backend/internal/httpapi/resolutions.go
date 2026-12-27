package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/notify"
	"elenchi/internal/pg"
)

// In an exchange every agent defends its side to the end and nobody looks for a way out. A resolution does, once the
// exchange is over: each side says what would change its mind, then its agent leaves the side to write a proposal that
// the others could accept, then the sides judge the proposals, and an agent that takes no side recommends one, or says
// which value decides. The agents run outside (scripts/resolve.py). The server gives the turns and holds them to what
// keeps a proposal from being a soft compromise: what each side loses, what would show it wrong, and the objections,
// that stand unless the conclusion answers them. Nothing changes in the debate, which a person concludes.

const resolutionRoute = llmRoutes + "resolution"

func errResolutionOver() error { return errConflict("resolution_over", "this search is over") }

func contentOf(s db.ResolutionStep) (c api.ResolutionContent, err error) {
	if len(s.Content) > 0 { // unless its author erased it
		err = json.Unmarshal(s.Content, &c)
	}
	return c, err
}

// resolutionSteps is what was said so far, with what the next turns go by.
type resolutionSteps struct {
	rows      []db.ResolutionStep
	said      []api.ResolutionContent
	count     map[api.ResolutionStepKind]int
	proposals map[int]api.ResolutionProposal // by the place of their side, from 1
}

func readResolution(r db.DebateResolution, rows []db.ResolutionStep) (resolutionSteps, error) {
	out := resolutionSteps{count: map[api.ResolutionStepKind]int{}, proposals: map[int]api.ResolutionProposal{}}
	for _, row := range rows {
		if row.ResolutionID != r.ID {
			continue
		}
		c, err := contentOf(row)
		if err != nil {
			return out, err
		}
		out.rows, out.said = append(out.rows, row), append(out.said, c)
		out.count[api.ResolutionStepKind(row.Kind)]++
		if c.Proposal != nil {
			out.proposals[slices.Index(r.Sides, row.Side.String)+1] = *c.Proposal
		}
	}
	return out, nil
}

// next tells whose turn it is, and nothing once it is over.
func (s resolutionSteps) next(r db.DebateResolution) *api.ResolutionNext {
	if r.EndedAt.Valid {
		return nil
	}
	n, sides := api.ResolutionNext{Number: len(s.rows) + 1, Kind: api.StepConclusion}, len(r.Sides)
	of := func(kind api.ResolutionStepKind) *api.ResolutionNext {
		n.Kind, n.Side = kind, &r.Sides[s.count[kind]]
		n.Person = r.HeldSide.Valid && r.HeldSide.String == *n.Side
		return &n
	}
	switch {
	case s.count[api.StepPivot] < sides:
		return of(api.StepPivot)
	case r.LooksUp && s.count[api.StepFacts] == 0 && s.count[api.StepProposal] == 0: // with where things stand, even if no fact would change a mind
		n.Kind = api.StepFacts
	case s.count[api.StepProposal] < sides:
		return of(api.StepProposal)
	case s.count[api.StepTrial] < sides:
		return of(api.StepTrial)
	}
	return &n
}

func resolutionTurns(sides int, looksUp bool) int {
	if looksUp {
		return 3*sides + 2
	}
	return 3*sides + 1
}

// turns is how many there are in all, as far as one can tell.
func (s resolutionSteps) turns(r db.DebateResolution) int {
	if r.EndedAt.Valid {
		return len(s.rows)
	}
	return resolutionTurns(len(r.Sides), r.LooksUp && (s.count[api.StepFacts] > 0 || s.count[api.StepProposal] == 0))
}

func errContent(what string) error { return errBadRequest("invalid_content", what) }

// check refuses what the turn in progress does not call for, or what is missing in it. Nothing at all passes the turn,
// but for the conclusion, and for the last proposal when there is none.
func (s resolutionSteps) check(r db.DebateResolution, n api.ResolutionNext, c api.ResolutionContent) error {
	given := map[api.ResolutionStepKind]bool{api.StepPivot: c.Pivots != nil, api.StepFacts: c.Findings != nil || c.Situation != nil,
		api.StepProposal: c.Proposal != nil, api.StepTrial: c.Judgements != nil, api.StepConclusion: c.Conclusion != nil}
	for kind, is := range given {
		if is && kind != n.Kind {
			return errContent("this turn is a " + string(n.Kind))
		}
	}
	if c.Situation != nil && !pages(*c.Situation) || c.Conclusion != nil && c.Conclusion.Sources != nil && !pages(*c.Conclusion.Sources) {
		return errBadRequest("not_a_page", "what a page says comes with the address of a public page")
	}
	switch {
	case c.Findings != nil:
		seen := map[string]bool{}
		for _, f := range *c.Findings {
			at := slices.IndexFunc(s.rows, func(row db.ResolutionStep) bool {
				return row.Kind == string(api.StepPivot) && row.Side.String == f.Side
			})
			if at < 0 || s.said[at].Pivots == nil || f.Pivot > len(*s.said[at].Pivots) || (*s.said[at].Pivots)[f.Pivot-1].Kind != api.PivotFact {
				return errContent("a finding is about a fact that would change the mind of a side")
			}
			key := f.Side + "\x00" + string(rune(f.Pivot))
			if seen[key] {
				return errContent("each fact is looked up once")
			}
			seen[key] = true
			if page := f.Url != nil && *f.Url != ""; page && !pageURL(*f.Url) {
				return errBadRequest("not_a_page", "a finding gives the address of a public page")
			} else if !page && f.Verdict != api.FindingNotFound {
				return errBadRequest("source_needed", "only what was not found comes without a page")
			}
		}
	case c.Proposal != nil:
		lost := map[string]bool{}
		for _, l := range c.Proposal.Losses {
			if !slices.Contains(r.Sides, l.Side) || lost[l.Side] {
				return errContent("what is lost is told once for each side")
			}
			lost[l.Side] = true
		}
		if len(lost) < len(r.Sides) {
			return errBadRequest("losses_missing", "say what each side gives up: a proposal that costs nobody anything decides nothing")
		}
	case c.Judgements != nil:
		seen := map[int]bool{}
		for _, j := range *c.Judgements {
			if _, ok := s.proposals[j.Proposal]; !ok || seen[j.Proposal] {
				return errContent("a side judges each proposal once")
			}
			seen[j.Proposal] = true
			if j.Verdict != api.VerdictAccept && (j.Text == nil || strings.TrimSpace(*j.Text) == "") {
				return errBadRequest("reason_needed", "say under which condition, or why not")
			}
		}
	case c.Conclusion != nil:
		return s.checkConclusion(*c.Conclusion)
	case n.Kind == api.StepConclusion:
		return errContent("the conclusion is needed")
	case n.Kind == api.StepProposal && len(s.proposals) == 0 && s.count[api.StepProposal] == len(r.Sides)-1:
		return errConflict("no_proposal", "nobody proposed anything yet: a proposal is needed to go on")
	}
	return nil
}

func pages(facts []api.SourcedFact) bool {
	return !slices.ContainsFunc(facts, func(f api.SourcedFact) bool { return !pageURL(f.Url) })
}

func (s resolutionSteps) checkConclusion(c api.ResolutionConclusion) error {
	if (c.Proposal == nil) == (c.Choices == nil) {
		return errContent("recommend one proposal, or tell which value decides between several")
	}
	chosen := []int{}
	if c.Proposal != nil {
		chosen = append(chosen, *c.Proposal)
	} else {
		for _, o := range *c.Choices {
			if slices.Contains(chosen, o.Proposal) {
				return errContent("each choice leads to another proposal")
			}
			chosen = append(chosen, o.Proposal)
		}
	}
	for _, p := range chosen {
		if _, ok := s.proposals[p]; !ok {
			return errContent("only a proposal that was made can be recommended")
		}
		if c.Confidence == api.ConfidenceHigh && s.objects(p, "", true) {
			return errBadRequest("too_sure", "a proposal that a side refuses is not recommended with high confidence")
		}
	}
	for _, a := range c.Answered {
		if !s.objects(a.Proposal, a.Side, false) {
			return errContent("what is answered is an objection or a condition that a side gave")
		}
	}
	if c.Weighed != nil {
		seen := map[string]bool{}
		for _, w := range *c.Weighed {
			key := w.Side + "\x00" + strconv.Itoa(w.Pivot)
			if !s.found(w.Side, w.Pivot) || seen[key] {
				return errContent("each finding is weighed once, among those that were made")
			}
			seen[key] = true
		}
	}
	if c.LeftOut != nil {
		seen := map[[2]int]bool{}
		for _, l := range *c.LeftOut {
			key := [2]int{l.Proposal, l.Measure}
			if !slices.Contains(chosen, l.Proposal) || l.Measure > len(s.proposals[l.Proposal].Measures) || seen[key] {
				return errContent("what is left out is a measure of what is recommended")
			}
			seen[key] = true
		}
	}
	return nil
}

// found tells whether a fact that a side asked for was looked up, whatever came of it.
func (s resolutionSteps) found(side string, pivot int) bool {
	return slices.ContainsFunc(s.said, func(c api.ResolutionContent) bool {
		return c.Findings != nil && slices.ContainsFunc(*c.Findings, func(f api.ResolutionFinding) bool { return f.Side == side && f.Pivot == pivot })
	})
}

// objects tells whether a side, or any for "", refuses a proposal, or only accepts it under a condition unless `outright`.
func (s resolutionSteps) objects(proposal int, side string, outright bool) bool {
	for i, row := range s.rows {
		if s.said[i].Judgements == nil || side != "" && row.Side.String != side {
			continue
		}
		for _, j := range *s.said[i].Judgements {
			if j.Proposal == proposal && (j.Verdict == api.VerdictRefuse || j.Verdict == api.VerdictCondition && !outright) {
				return true
			}
		}
	}
	return false
}

// resolvable gives the latest exchange of a debate if one can start from it, and its sides.
func resolvable(d db.Debate, all []api.LLMExchange) (*api.LLMExchange, []string) {
	if len(all) == 0 || all[0].EndedAt == nil || *all[0].EndReason == api.ExchangeStopped || d.ConcludedAt.Valid || !modelsOnly(d) {
		return nil, nil
	}
	sides := []string{string(api.RoleFor), string(api.RoleAgainst)}
	if all[0].BetweenCamps {
		sides = []string{}
		for _, c := range campAnswers(all[0]) {
			sides = append(sides, c.Name)
		}
	} else if all[0].Answer == nil {
		return nil, nil
	}
	if len(sides) < minCamps {
		return nil, nil
	}
	return &all[0], sides
}

// looksUp tells whether facts are looked up online for a debate: its settings say so, and nothing of a private one leaves.
func looksUp(d db.Debate) bool { return d.Visibility == "PUBLIC" && *debateSettings(d).FactChecks > 0 }

// resolutionsOf reads those of a debate, the latest first.
func resolutionsOf(ctx context.Context, q *db.Queries, d db.Debate, all []api.LLMExchange) ([]api.Resolution, []db.ListResolutionsRow, error) {
	rows, err := q.ListResolutions(ctx, d.ID)
	if err != nil || len(rows) == 0 {
		return nil, nil, err
	}
	steps, err := q.ListResolutionSteps(ctx, d.ID)
	if err != nil {
		return nil, nil, err
	}
	u, signedIn := currentUser(ctx)
	out := []api.Resolution{}
	for _, row := range rows {
		r := row.DebateResolution
		s, err := readResolution(r, steps)
		if err != nil {
			return nil, nil, err
		}
		v := api.Resolution{Id: r.ID, ExchangeId: r.ExchangeID, Model: row.Model, Sides: r.Sides, HeldSide: pg.StrPtr(r.HeldSide), MaxTurns: s.turns(r),
			Steps: []api.ResolutionStep{}, Next: s.next(r), Mine: signedIn && r.HolderID.Valid && r.HolderID.UUID == u.ID, CreatedAt: ts(r.CreatedAt), EndedAt: pg.TimePtr(r.EndedAt)}
		v.Outdated = len(all) == 0 || all[0].Id != r.ExchangeID || all[0].EndedAt == nil || all[0].EndedAt.After(r.CreatedAt.Time)
		if !row.OwnerDeletedAt.Valid {
			v.By = &row.Handle
		}
		for i, step := range s.rows {
			v.Steps = append(v.Steps, api.ResolutionStep{Number: int(step.Number), Kind: api.ResolutionStepKind(step.Kind), Side: pg.StrPtr(step.Side), Person: step.AuthorID.Valid, Content: s.said[i]})
		}
		if signedIn && !r.EndedAt.Valid {
			v.CanStop = row.UserID == u.ID || d.CreatedBy == u.ID || isReviewer(u)
			if row.UserID == u.ID {
				v.Run, v.CanRun = runOf(r.RunState, r.Halted, row.Connector, row.ConnectorOpen)
			}
		}
		out = append(out, v)
	}
	return out, rows, nil
}

func (s *Server) GetResolution(ctx context.Context, req api.GetResolutionRequestObject) (api.GetResolutionResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	all, err := s.exchangesOf(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	found, _, err := resolutionsOf(ctx, s.Store.Q, d, all)
	if err != nil {
		return nil, err
	}
	out := api.GetResolution200JSONResponse{}
	for i, r := range found {
		switch {
		case r.EndedAt == nil:
			out.Waiting = &found[i]
		case out.Found == nil && len(r.Steps) > 0 && r.Steps[len(r.Steps)-1].Kind == api.StepConclusion:
			out.Found = &found[i]
		}
	}
	if x, sides := resolvable(d, all); x != nil {
		out.Turns = resolutionTurns(len(sides), looksUp(d))
		out.CanStart = x.CanContest && (out.Waiting == nil || out.Waiting.Outdated) && d.Visibility == "PUBLIC"
	}
	return out, nil
}

func (s *Server) StartResolution(ctx context.Context, req api.StartResolutionRequestObject) (api.StartResolutionResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(req.Body.Model)
	if model == "" {
		return nil, errBadRequest("name_required", "name the model")
	}
	if d.Visibility != "PUBLIC" { // an agent reads what anybody can
		return nil, errForbidden("debate_private", "agents only read public debates")
	}
	out := api.StartResolution201JSONResponse{Id: uuid.New(), Secret: llmKeyPrefix + auth.RandomToken()}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		x, sides := resolvable(d, all)
		if x == nil {
			return errConflict("not_resolvable", "agents have to debate there, to the end, before they look for a way out")
		}
		if !x.CanContest {
			return errForbidden("cannot_resolve", "whoever started the latest exchange, or runs the debate, has its agents look for a way out")
		}
		before, _, err := resolutionsOf(ctx, q, d, all)
		if err != nil {
			return err
		}
		for _, r := range before {
			if r.EndedAt != nil {
				continue
			}
			if !r.Outdated {
				return errConflict("resolution_running", "agents already look for a way out here: stop them first")
			}
			if err := q.EndResolution(ctx, db.EndResolutionParams{ID: r.Id, EndReason: pg.Text("STOPPED")}); err != nil {
				return err
			}
		}
		p := db.CreateResolutionParams{ID: out.Id, DebateID: d.ID, ExchangeID: x.Id, Sides: sides, LooksUp: looksUp(d)}
		if req.Body.Defend != nil && *req.Body.Defend != "" {
			if !slices.Contains(sides, *req.Body.Defend) {
				return errBadRequest("not_a_side", "choose a side that debated")
			}
			p.HeldSide, p.HolderID = pg.Text(*req.Body.Defend), pg.UUID(u.ID)
		}
		k, err := q.CreateLLMKey(ctx, db.CreateLLMKeyParams{ID: uuid.New(), UserID: u.ID, Model: model, KeyHash: auth.HashToken(out.Secret)})
		if err != nil {
			return err
		}
		p.KeyID = k.ID
		_, err = q.CreateResolution(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// settleResolution has the resolution in progress in a debate leave its connector while it waits for a person, and go
// back to it afterwards. The person is told, unless they caused it.
func settleResolution(ctx context.Context, q *db.Queries, debate uuid.UUID, by uuid.NullUUID) error {
	rows, err := q.ListResolutions(ctx, debate)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(rows, func(r db.ListResolutionsRow) bool { return !r.DebateResolution.EndedAt.Valid })
	if at < 0 {
		return nil
	}
	steps, err := q.ListResolutionSteps(ctx, debate)
	if err != nil {
		return err
	}
	r := rows[at].DebateResolution
	s, err := readResolution(r, steps)
	if err != nil {
		return err
	}
	if !s.next(r).Person {
		return q.ResumeResolution(ctx, r.ID)
	}
	if err := q.PauseResolution(ctx, r.ID); err != nil {
		return err
	}
	return notify.Send(ctx, q, notify.Notification{To: r.HolderID, Type: notify.YourTurn, DebateID: debate, SubjectType: "debate", SubjectID: debate, Actor: by})
}

// onResolution does something to a resolution in progress, for a person, while nothing else changes it.
func (s *Server) onResolution(ctx context.Context, debate, id uuid.UUID, do func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListResolutionsRow, v api.Resolution) error) error {
	u, err := requireUser(ctx)
	if err != nil {
		return err
	}
	if _, err := s.unconcluded(ctx, debate); err != nil {
		return err
	}
	return s.whileLocked(ctx, debate, id, func(q *db.Queries, d db.Debate, r db.ListResolutionsRow, v api.Resolution) error {
		return do(q, d, u, r, v)
	})
}

func (s *Server) whileLocked(ctx context.Context, debate, id uuid.UUID, do func(q *db.Queries, d db.Debate, r db.ListResolutionsRow, v api.Resolution) error) error {
	return s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, debate)
		if err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		all, err := s.exchangesOf(ctx, q, d)
		if err != nil {
			return err
		}
		found, rows, err := resolutionsOf(ctx, q, d, all)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(found, func(r api.Resolution) bool { return r.Id == id })
		if at < 0 {
			return errNotFound("resolution")
		}
		return do(q, d, rows[at], found[at])
	})
}

func (s *Server) RunResolution(ctx context.Context, req api.RunResolutionRequestObject) (api.RunResolutionResponseObject, error) {
	err := s.onResolution(ctx, req.DebateId, req.ResolutionId, func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListResolutionsRow, v api.Resolution) error {
		switch {
		case r.UserID != u.ID:
			return errForbidden("not_yours", "only whoever started this search can run it")
		case v.EndedAt != nil:
			return errResolutionOver()
		case !*v.CanRun:
			return errConflict("resolution_running", "this search runs already")
		}
		on, err := openConnector(ctx, q, u.ID)
		if err != nil {
			return err
		}
		if err := q.AskResolution(ctx, db.AskResolutionParams{ID: v.Id, ConnectorID: on}); err != nil {
			return err
		}
		return settleResolution(ctx, q, d.ID, pg.UUID(u.ID))
	})
	if err != nil {
		return nil, err
	}
	return api.RunResolution204Response{}, nil
}

func (s *Server) StopResolution(ctx context.Context, req api.StopResolutionRequestObject) (api.StopResolutionResponseObject, error) {
	err := s.onResolution(ctx, req.DebateId, req.ResolutionId, func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListResolutionsRow, v api.Resolution) error {
		if v.EndedAt != nil {
			return nil
		}
		if !v.CanStop {
			return errForbidden("cannot_stop", "only whoever started this search or runs the debate can stop it")
		}
		return q.EndResolution(ctx, db.EndResolutionParams{ID: v.Id, EndReason: pg.Text("STOPPED")})
	})
	if err != nil {
		return nil, err
	}
	return api.StopResolution204Response{}, nil
}

func (s *Server) LeaveResolution(ctx context.Context, req api.LeaveResolutionRequestObject) (api.LeaveResolutionResponseObject, error) {
	err := s.onResolution(ctx, req.DebateId, req.ResolutionId, func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListResolutionsRow, v api.Resolution) error {
		switch {
		case v.EndedAt != nil:
			return errResolutionOver()
		case v.HeldSide == nil:
			return errConflict("no_seat", "nobody holds this side any more")
		case !v.Mine && !v.CanStop:
			return errForbidden("cannot_defend", "whoever started this search, or runs the debate, can give back the side of somebody else")
		}
		if err := q.LeaveResolution(ctx, v.Id); err != nil {
			return err
		}
		return settleResolution(ctx, q, d.ID, pg.UUID(u.ID))
	})
	if err != nil {
		return nil, err
	}
	return api.LeaveResolution204Response{}, nil
}

func (s *Server) EndPersonResolutionTurn(ctx context.Context, req api.EndPersonResolutionTurnRequestObject) (api.EndPersonResolutionTurnResponseObject, error) {
	err := s.onResolution(ctx, req.DebateId, req.ResolutionId, func(q *db.Queries, d db.Debate, u db.AppUser, r db.ListResolutionsRow, v api.Resolution) error {
		switch {
		case v.EndedAt != nil:
			return errResolutionOver()
		case !v.Next.Person || !v.Mine:
			return errConflict("not_your_turn", "it is not the turn of a side that you hold")
		}
		return recordStep(ctx, q, d, r.DebateResolution, v.Outdated, *req.Body, pg.UUID(u.ID))
	})
	if err != nil {
		return nil, err
	}
	return api.EndPersonResolutionTurn204Response{}, nil
}

// recordStep ends the turn in progress with what was said in it.
func recordStep(ctx context.Context, q *db.Queries, d db.Debate, r db.DebateResolution, outdated bool, b api.ResolutionTurn, by uuid.NullUUID) error {
	steps, err := q.ListResolutionSteps(ctx, d.ID)
	if err != nil {
		return err
	}
	s, err := readResolution(r, steps)
	if err != nil {
		return err
	}
	n := s.next(r)
	switch {
	case n == nil:
		return errResolutionOver()
	case b.Number != n.Number:
		return errTurnOver()
	case outdated:
		return errConflict("debate_goes_on", "the agents debated again since: start another search once they are done")
	}
	if err := s.check(r, *n, b.Content); err != nil {
		return err
	}
	content, err := json.Marshal(b.Content)
	if err != nil {
		return err
	}
	if err := q.AddResolutionStep(ctx, db.AddResolutionStepParams{ResolutionID: r.ID, DebateID: d.ID, Number: int32(n.Number), Kind: string(n.Kind), Side: pg.TextPtr(n.Side), Content: content, AuthorID: by}); err != nil {
		return err
	}
	if n.Kind == api.StepConclusion {
		return q.EndResolution(ctx, db.EndResolutionParams{ID: r.ID, EndReason: pg.Text("DONE")})
	}
	return settleResolution(ctx, q, d.ID, by)
}

// ---- routes of the agents ------------------------------------------------------------------

// myResolution reads the resolution that a key was made for, over or not, with its exchange.
func (s *Server) myResolution(ctx context.Context) (v api.LLMResolution, err error) {
	key, ok := currentLLM(ctx)
	if !ok {
		return v, errUnauthenticated()
	}
	q := s.Store.Q
	r, err := q.ResolutionOfKey(ctx, key.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, errNotFound("resolution")
	}
	if err != nil {
		return v, err
	}
	d, err := s.unconcluded(ctx, r.DebateID)
	if err != nil {
		return v, err
	}
	all, err := s.exchangesOf(ctx, q, d)
	if err != nil {
		return v, err
	}
	found, _, err := resolutionsOf(ctx, q, d, all)
	if err != nil {
		return v, err
	}
	v.Resolution = found[slices.IndexFunc(found, func(x api.Resolution) bool { return x.Id == r.ID })]
	v.Exchange = all[slices.IndexFunc(all, func(x api.LLMExchange) bool { return x.Id == r.ExchangeID })]
	return v, s.withSubQuestions(ctx, d, &v.Exchange)
}

func (s *Server) GetMyResolution(ctx context.Context, _ api.GetMyResolutionRequestObject) (api.GetMyResolutionResponseObject, error) {
	v, err := s.myResolution(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetMyResolution200JSONResponse(v), nil
}

func (s *Server) EndResolutionTurn(ctx context.Context, req api.EndResolutionTurnRequestObject) (api.EndResolutionTurnResponseObject, error) {
	v, err := s.myResolution(ctx)
	if err != nil {
		return nil, err
	}
	err = s.whileLocked(ctx, v.Exchange.DebateId, v.Resolution.Id, func(q *db.Queries, d db.Debate, r db.ListResolutionsRow, v api.Resolution) error {
		if v.Next != nil && v.Next.Person {
			return errHeld()
		}
		return recordStep(ctx, q, d, r.DebateResolution, v.Outdated, *req.Body, uuid.NullUUID{})
	})
	if err != nil {
		return nil, err
	}
	if v, err = s.myResolution(ctx); err != nil {
		return nil, err
	}
	return api.EndResolutionTurn200JSONResponse(v), nil
}
