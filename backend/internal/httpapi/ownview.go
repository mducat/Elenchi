package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/words"
)

// Where somebody stands in a debate, from what they answered about its points. Like their
// acceptances, it is theirs alone, and changes nothing in the debate. An answer holds for the words
// it was given about: a claim worded again since is asked again.

func (s *Server) GetOwnView(ctx context.Context, req api.GetOwnViewRequestObject) (api.GetOwnViewResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var said api.OwnChoices
	kept, err := s.Store.Q.GetOwnView(ctx, db.GetOwnViewParams{UserID: u.ID, DebateID: d.ID})
	if err == nil {
		err = json.Unmarshal(kept, &said)
	} else if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	out, err := s.ownView(ctx, d.ID, said)
	if err != nil {
		return nil, err
	}
	return api.GetOwnView200JSONResponse(out), nil
}

func (s *Server) SetOwnView(ctx context.Context, req api.SetOwnViewRequestObject) (api.SetOwnViewResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.ownView(ctx, d.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	kept, err := json.Marshal(out.Choices)
	if err != nil {
		return nil, err
	}
	if err := s.Store.Q.SetOwnView(ctx, db.SetOwnViewParams{UserID: u.ID, DebateID: d.ID, Choices: kept}); err != nil {
		return nil, err
	}
	return api.SetOwnView200JSONResponse(out), nil
}

func (s *Server) DeleteOwnView(ctx context.Context, req api.DeleteOwnViewRequestObject) (api.DeleteOwnViewResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	return api.DeleteOwnView204Response{}, s.Store.Q.DeleteOwnView(ctx, db.DeleteOwnViewParams{UserID: u.ID, DebateID: req.DebateId})
}

// ownViews lists what somebody answered, debate by debate, for their export.
func (s *Server) ownViews(ctx context.Context, u db.AppUser) ([]api.OwnViewExport, error) {
	rows, err := s.Store.Q.ListOwnViews(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := make([]api.OwnViewExport, len(rows))
	for i, r := range rows {
		out[i].DebateId = r.DebateID
		if err := json.Unmarshal(r.Choices, &out[i].Choices); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ownView works out where these choices lead in a debate as it is now.
func (s *Server) ownView(ctx context.Context, debate uuid.UUID, said api.OwnChoices) (api.OwnView, error) {
	out := api.OwnView{Claims: []api.OwnClaim{}, Answers: []api.OwnAnswer{}, Hinges: []api.OwnHinge{}, Exclusive: []api.AnswerRelation{}, Checks: []api.FactCheck{}}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, debate)
	if err != nil {
		return out, err
	}
	var asked []uuid.UUID
	for _, c := range said.Claims {
		asked = append(asked, c.Id)
	}
	versions, err := s.Store.Q.ListClaimWords(ctx, asked) // before anything is masked, to compare the words
	if err != nil {
		return out, err
	}
	var again []string
	out.Choices, again = currentChoices(said, versions, snap)
	s.maskSnapshot(ctx, s.Store.Q, snap)
	statements := snap.StatementByID()
	readable := func(id string) bool { return statements[id].Text != "" && statements[id].Text != hiddenText(ctx) }

	in := argumentation.OwnChoices{Agrees: map[string]*bool{}, Effects: map[string]argumentation.Effect{}}
	if out.Choices.Lean != nil {
		in.Lean = out.Choices.Lean.String()
	}
	for _, c := range out.Choices.Claims {
		in.Agrees[c.Id.String()] = c.Agrees
	}
	for _, o := range out.Choices.Objections {
		in.Effects[o.Id.String()] = argumentation.Effect(o.Effect)
	}
	written, err := s.Store.Q.ListDebateAuthorship(ctx, debate)
	if err != nil {
		return out, err
	}
	oldestFirst(snap, written)
	v := argumentation.ReadOwnView(snap, in, readable)

	// ---- Who wrote a claim is told once they answered about it, not to sway them.
	var roots []uuid.UUID
	for id := range in.Agrees {
		roots = append(roots, uuid.MustParse(statements[id].CanonicalID))
	}
	models, err := llmClaims(ctx, s.Store.Q, roots)
	if err != nil {
		return out, err
	}
	author := authorsOf(written)
	plain, err := plainQuestions(ctx, s.Store.Q, snap)
	if err != nil {
		return out, err
	}
	named := map[string]bool{}
	name := func(id string) uuid.UUID {
		u := uuid.MustParse(id)
		if !named[id] {
			named[id] = true
			c := api.OwnClaim{Id: u, Text: statements[id].Text}
			if p, ok := plain[id]; ok {
				c.Plain = &p
			}
			if _, answered := in.Agrees[id]; answered {
				c.Author, c.Llm = author[id], models[uuid.MustParse(statements[id].CanonicalID)]
			}
			out.Claims = append(out.Claims, c)
		}
		return u
	}
	move := func(m argumentation.OwnMove) api.OwnMove {
		w := api.OwnMove{Id: uuid.MustParse(m.ID), Claims: []uuid.UUID{}, To: name(m.To), Reasoning: onlyTrue(m.Of != ""), State: api.OwnMoveState(m.State)}
		for _, c := range m.Claims {
			w.Claims = append(w.Claims, name(c))
		}
		if m.Effect != "" {
			e := api.OwnEffect(m.Effect)
			w.Effect = &e
		}
		return w
	}
	moves := func(ms []argumentation.OwnMove) []api.OwnMove {
		out := make([]api.OwnMove, len(ms))
		for i, m := range ms {
			out[i] = move(m)
		}
		return out
	}
	for _, a := range v.Answers {
		out.Answers = append(out.Answers, api.OwnAnswer{StatementId: name(a.ID), Fate: api.OwnFate(a.Fate), Reasons: moves(a.Reasons), Objections: moves(a.Objections)})
	}
	out.Replies = moves(v.Replies)
	if v.Weigh != nil {
		w := move(*v.Weigh)
		out.Weigh = &w
	}
	if v.Next != nil {
		out.Next = &api.OwnQuestion{Claim: name(v.Next.Claim)}
		if v.Next.ReplyTo != nil {
			to := name(v.Next.ReplyTo.To)
			out.Next.ReplyTo = &to
		}
	}
	for _, h := range v.Hinges {
		out.Hinges = append(out.Hinges, api.OwnHinge{Claim: name(h.Claim), Answer: name(h.Answer), Fate: api.OwnFate(h.Fate)})
	}
	out.AskedAgain = []api.ClaimRef{}
	for _, id := range again {
		if named[id] { // it still matters
			out.AskedAgain = append(out.AskedAgain, *claimRef(statements, id))
		}
	}

	relations, err := answerRelations(ctx, s.Store.Q, debate, snap)
	if err != nil {
		return out, err
	}
	for _, r := range relations {
		if r.Exclusive {
			out.Exclusive = append(out.Exclusive, r)
		}
	}
	checks, _, err := checksOf(ctx, s.Store.Q, debate, snap)
	if err != nil {
		return out, err
	}
	for _, found := range checks {
		for _, c := range found {
			if named[c.Claim.Id.String()] && c.Said == nil { // about what it says now
				out.Checks = append(out.Checks, c)
			}
		}
	}
	slices.SortStableFunc(out.Checks, func(a, b api.FactCheck) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out, nil
}

// currentChoices puts what somebody answered on the claims as they are now, and gives those that
// were worded again since, to be asked again. What is not in the debate any more is left out.
func currentChoices(said api.OwnChoices, versions []db.ListClaimWordsRow, snap *snapshot.Snapshot) (api.OwnChoices, []string) {
	out := api.OwnChoices{Claims: []api.OwnClaimChoice{}, Objections: []api.OwnObjectionChoice{}, Pairs: []api.OwnPairChoice{}}
	var again []string
	text, root := map[uuid.UUID]string{}, map[uuid.UUID]string{}
	for _, v := range versions {
		text[v.ID], root[v.ID] = v.Text, v.CanonicalID.String()
	}
	current := map[string]snapshot.Statement{} // by the first version
	for _, st := range snap.Statements {
		current[st.CanonicalID] = st
	}
	find, answers := argumentation.Finder(snap), argumentation.Positions(snap)
	seen, reworded := map[string]bool{}, map[string]bool{}
	for _, c := range said.Claims {
		st, there := current[root[c.Id]]
		id := find(st.ID)
		if !there || id == "" || seen[id] {
			continue
		}
		if !words.Same(text[c.Id], st.Text) {
			again, reworded[id] = append(again, id), true
			continue
		}
		seen[id] = true
		out.Claims = append(out.Claims, api.OwnClaimChoice{Id: uuid.MustParse(id), Agrees: c.Agrees})
	}
	// An effect goes with the words of the objection and of what it bears on.
	concludes := map[string]string{}
	about := map[string][]string{}
	for _, inf := range snap.Inferences {
		concludes[inf.ID] = inf.ConclusionID
		about[inf.ID] = append(append([]string{inf.ConclusionID}, inf.Premises...), inf.Assumed...)
	}
	conflicts := map[string]snapshot.Conflict{}
	for _, cf := range snap.Conflicts {
		conflicts[cf.ID] = cf
	}
	told := map[uuid.UUID]bool{}
	for _, o := range said.Objections {
		cf, there := conflicts[o.Id.String()]
		if !there || told[o.Id] {
			continue
		}
		bears := append([]string{cf.SourceStatementID, concludes[cf.SourceInferenceID], cf.TargetStatementID}, about[cf.TargetInferenceID]...)
		if slices.ContainsFunc(bears, func(c string) bool { return reworded[find(c)] }) {
			continue
		}
		told[o.Id] = true
		out.Objections = append(out.Objections, o)
	}
	answer := func(id uuid.UUID) (uuid.UUID, bool) {
		now := claimNow(pg.UUID(id), snap)
		if now == "" {
			now = find(id.String())
		}
		if !slices.Contains(answers, now) {
			return id, false
		}
		return uuid.MustParse(now), true
	}
	if said.Lean != nil {
		if id, ok := answer(*said.Lean); ok {
			out.Lean = &id
		}
	}
	for _, p := range said.Pairs {
		first, ok1 := answer(p.First)
		second, ok2 := answer(p.Second)
		if ok1 && ok2 && first != second {
			out.Pairs = append(out.Pairs, api.OwnPairChoice{First: first, Second: second, Together: p.Together})
		}
	}
	return out, again
}
