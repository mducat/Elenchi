package httpapi

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/store"
)

// Two debates of models can be read side by side: what comes back in both, and what only one has. What was granted
// and what is at stake is known; that two of them say the same in other words is for an agent to tell, which runs
// outside like those of an exchange (scripts/compare.py). It only gives the ids of what it matched, so that the
// texts shown are always those of the debates. Nothing changes in the debates, which can be concluded.

const (
	comparisonRoute = llmRoutes + "comparison"
	closeQuestion   = 0.6 // how alike two questions are, from where they are nearly the same
)

// comparable gives a debate with its latest exchange, which has to be over.
func (s *Server) comparable(ctx context.Context, q *db.Queries, id uuid.UUID) (db.Debate, *api.LLMExchange, error) {
	d, err := s.readableDebate(ctx, id)
	if err != nil {
		return d, nil, err
	}
	all, err := s.exchangesOf(ctx, q, d)
	if err != nil {
		return d, nil, err
	}
	if len(all) == 0 || all[0].EndedAt == nil || *all[0].EndReason == api.ExchangeStopped {
		return d, nil, errConflict("not_comparable", "agents have to debate there, to the end, before it is compared")
	}
	return d, &all[0], nil
}

// compared is a debate as it is read in a comparison. `first` gives the points as they stand, by the first version of
// their claim, and `since` when one of them was last worded, or the exchange ended.
type compared struct {
	view  api.ComparedDebate
	first map[uuid.UUID]uuid.UUID
	words map[uuid.UUID]pgtype.Timestamptz
	ended pgtype.Timestamptz
}

func (s *Server) comparedDebate(ctx context.Context, q *db.Queries, id uuid.UUID) (compared, error) {
	c := compared{first: map[uuid.UUID]uuid.UUID{}, words: map[uuid.UUID]pgtype.Timestamptz{}}
	d, x, err := s.comparable(ctx, q, id)
	if err != nil {
		return c, err
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return c, err
	}
	s.maskSnapshot(ctx, q, snap)
	c.ended = tsAt(*x.EndedAt)
	c.view = api.ComparedDebate{Id: d.ID, Title: d.Title, Question: d.Question, Language: d.Language, Model: x.Model, CreatedAt: ts(d.CreatedAt), Camps: []string{}, Points: []api.ComparedPoint{}}
	answers := map[uuid.UUID]string{} // who defends each
	for _, o := range x.Camps {
		if o.Joined {
			c.view.Camps = append(c.view.Camps, o.Name)
			if o.Answer != nil {
				answers[o.Answer.Id] = o.Name
			}
		}
	}
	if !x.BetweenCamps {
		c.view.Camps = []string{string(api.RoleFor), string(api.RoleAgainst)}
		if x.Answer != nil {
			answers[x.Answer.Id] = string(api.RoleFor)
		}
	}
	granted := map[uuid.UUID][]string{}
	for _, t := range x.Turns {
		for _, g := range t.Granted {
			if by := speaker(t); !slices.Contains(granted[g.Id], by) {
				granted[g.Id] = append(granted[g.Id], by)
			}
		}
	}
	for _, i := range x.Issues {
		c.first[i.Id] = i.Id
		last := []api.LLMStance{}
		for _, camp := range c.view.Camps {
			for k := len(i.Stances) - 1; k >= 0; k-- {
				if i.Stances[k].Camp == camp {
					last = append(last, i.Stances[k])
					break
				}
			}
		}
		c.view.Points = append(c.view.Points, api.ComparedPoint{Id: i.Id, Kind: api.PointIssue, Text: i.Text, Stances: &last})
	}

	find, claims, ids := argumentation.Finder(snap), []uuid.UUID{}, []uuid.UUID{}
	for _, st := range snap.Statements {
		claims, ids = append(claims, uuid.MustParse(st.CanonicalID)), append(ids, uuid.MustParse(st.ID))
	}
	dates, err := q.ListClaimDates(ctx, ids)
	if err != nil {
		return c, err
	}
	for _, v := range dates {
		c.words[v.ID] = v.CreatedAt
	}
	wrote, err := q.ListLLMClaims(ctx, claims)
	if err != nil {
		return c, err
	}
	by := map[uuid.UUID]string{}
	for _, w := range wrote {
		by[w.CanonicalID] = cmp.Or(w.Camp.String, w.Role.String)
	}
	for i, st := range snap.Statements {
		now := find(st.ID)
		if now != "" {
			c.first[claims[i]] = uuid.MustParse(now)
		}
		if now != st.ID || st.Text == hiddenText(ctx) {
			continue
		}
		v := api.ComparedPoint{Id: ids[i], Kind: api.PointClaim, Text: st.Text}
		if who := by[claims[i]]; who != "" && who != string(api.RoleModerator) {
			v.By = &who
		}
		if who, ok := answers[v.Id]; ok {
			v.Kind, v.By = api.PointAnswer, &who
		} else if g, ok := granted[v.Id]; ok {
			v.Kind, v.GrantedBy = api.PointGranted, &g
		}
		c.view.Points = append(c.view.Points, v)
	}
	return c, nil
}

// has tells whether a point is there to be read.
func (c compared) has(id uuid.UUID) bool {
	return slices.ContainsFunc(c.view.Points, func(p api.ComparedPoint) bool { return p.Id == id })
}

// now gives the points that were kept by their first version, as they stand, without those that are gone.
func (c compared) now(firsts []uuid.UUID) []uuid.UUID {
	out := []uuid.UUID{}
	for _, f := range firsts {
		if id, ok := c.first[f]; ok && c.has(id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// stored gives the first versions of some points, or refuses those that are not in the debate.
func (c compared) stored(ids []uuid.UUID) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for _, id := range ids {
		if !c.has(id) {
			return nil, errBadRequest("not_a_point", "what is matched is a point of each debate, on its side")
		}
		first := uuid.Nil
		for f, now := range c.first { // several when claims were said to be the same: any leads back to it
			if now == id && (first == uuid.Nil || f.String() < first.String()) {
				first = f
			}
		}
		if !slices.Contains(out, first) {
			out = append(out, first)
		}
	}
	return out, nil
}

// changedSince tells whether the agents debated again, or a point was worded again.
func (c compared) changedSince(at pgtype.Timestamptz, points []uuid.UUID) bool {
	return c.ended.Time.After(at.Time) || slices.ContainsFunc(points, func(id uuid.UUID) bool { return c.words[id].Time.After(at.Time) })
}

// inOrder reads two debates, the older one first.
func (s *Server) inOrder(ctx context.Context, q *db.Queries, a, b uuid.UUID) (first, second compared, err error) {
	if a == b {
		return first, second, errBadRequest("one_debate", "choose two debates")
	}
	if first, err = s.comparedDebate(ctx, q, a); err != nil {
		return first, second, err
	}
	if second, err = s.comparedDebate(ctx, q, b); err != nil {
		return first, second, err
	}
	if cmp.Or(first.view.CreatedAt.Compare(second.view.CreatedAt), strings.Compare(a.String(), b.String())) > 0 {
		first, second = second, first
	}
	return first, second, nil
}

func (s *Server) ListComparable(ctx context.Context, req api.ListComparableRequestObject) (api.ListComparableResponseObject, error) {
	out := api.ListComparable200JSONResponse{}
	d, _, err := s.comparable(ctx, s.Store.Q, req.DebateId)
	if e := (*apiError)(nil); errors.As(err, &e) && e.Code == "not_comparable" || err == nil && d.Visibility != "PUBLIC" {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListComparable(ctx, db.ListComparableParams{ID: d.ID, Question: d.Question})
	for _, r := range rows {
		out = append(out, api.ComparableDebate{Id: r.ID, Title: r.Title, Question: r.Question, CreatedAt: ts(r.CreatedAt), Close: r.Likeness >= closeQuestion, Compared: r.Compared})
	}
	return out, err
}

func (s *Server) GetComparison(ctx context.Context, req api.GetComparisonRequestObject) (api.GetComparisonResponseObject, error) {
	first, second, err := s.inOrder(ctx, s.Store.Q, req.DebateId, req.OtherId)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListComparisons(ctx, db.ListComparisonsParams{FirstID: first.view.Id, SecondID: second.view.Id})
	if err != nil {
		return nil, err
	}
	out := api.GetComparison200JSONResponse{Debates: []api.ComparedDebate{first.view, second.view}}
	u, signedIn := currentUser(ctx)
	for _, r := range rows {
		c := r.DebateComparison
		v := api.Comparison{Id: c.ID, Model: r.Model, CreatedAt: ts(c.CreatedAt), Mine: signedIn && r.UserID == u.ID, Matches: []api.ComparisonMatch{}}
		switch {
		case !c.EndedAt.Valid && v.Mine && out.Waiting == nil && out.Found == nil: // nothing is newer
			v.Run, v.CanRun = runOf(c.RunState, c.Halted, r.Connector, r.ConnectorOpen)
			out.Waiting = &v
		case c.EndReason.String == "DONE" && out.Found == nil:
			found, err := s.Store.Q.ListMatches(ctx, c.ID)
			if err != nil {
				return nil, err
			}
			outdated := first.changedSince(c.CreatedAt, nil) || second.changedSince(c.CreatedAt, nil)
			for _, m := range found {
				w := api.ComparisonMatch{Number: int(m.Number), Kind: api.MatchKind(m.Kind), Name: pg.StrPtr(m.Name), Note: pg.StrPtr(m.Note), First: first.now(m.InFirst), Second: second.now(m.InSecond)}
				outdated = outdated || len(w.First) < len(m.InFirst) || len(w.Second) < len(m.InSecond) ||
					first.changedSince(c.CreatedAt, w.First) || second.changedSince(c.CreatedAt, w.Second)
				if len(w.First) == 0 || len(w.Second) == 0 {
					if m.Kind == string(api.MatchPoint) || len(w.First)+len(w.Second) == 0 {
						continue
					}
				} else if m.Relation.Valid {
					relation := api.MatchRelation(m.Relation.String)
					w.Relation = &relation
					if m.Judged.Valid {
						w.Judged = &m.Judged.Bool
					}
				}
				v.Matches = append(v.Matches, w)
			}
			v.Outdated = &outdated
			out.Found = &v
		}
	}
	return out, nil
}

func (s *Server) StartComparison(ctx context.Context, req api.StartComparisonRequestObject) (api.StartComparisonResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(req.Body.Model)
	if model == "" {
		return nil, errBadRequest("name_required", "name the model")
	}
	first, second, err := s.inOrder(ctx, s.Store.Q, req.Body.Debates[0], req.Body.Debates[1])
	if err != nil {
		return nil, err
	}
	out := api.StartComparison201JSONResponse{Id: uuid.New(), Secret: llmKeyPrefix + auth.RandomToken()}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		for _, id := range []uuid.UUID{first.view.Id, second.view.Id} {
			d, err := q.GetDebate(ctx, id)
			if err != nil {
				return err
			}
			if d.Visibility != "PUBLIC" { // an agent reads what anybody can
				return errForbidden("debate_private", "agents only read public debates")
			}
		}
		if _, err := q.LockDebate(ctx, first.view.Id); err != nil { // one at a time
			return err
		}
		before, err := q.ListComparisons(ctx, db.ListComparisonsParams{FirstID: first.view.Id, SecondID: second.view.Id})
		if err != nil {
			return err
		}
		for _, r := range before {
			c := r.DebateComparison
			if c.EndedAt.Valid || r.UserID != u.ID {
				continue
			}
			if r.ConnectorOpen && c.RunState.String != string(api.RunHalted) {
				return errConflict("comparison_running", "this comparison runs already")
			}
			if _, err := q.EndComparison(ctx, db.EndComparisonParams{ID: c.ID, EndReason: pg.Text("STOPPED")}); err != nil {
				return err
			}
		}
		k, err := q.CreateLLMKey(ctx, db.CreateLLMKeyParams{ID: uuid.New(), UserID: u.ID, Model: model, KeyHash: auth.HashToken(out.Secret)})
		if err != nil {
			return err
		}
		_, err = q.CreateComparison(ctx, db.CreateComparisonParams{ID: out.Id, FirstID: first.view.Id, SecondID: second.view.Id, KeyID: k.ID})
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// myStarted finds a comparison that the caller started, and locks it.
func myStarted(ctx context.Context, q *db.Queries, id, user uuid.UUID) (db.GetComparisonRow, error) {
	r, err := q.GetComparison(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, errNotFound("comparison")
	}
	if err == nil && r.UserID != user {
		err = errForbidden("not_your_comparison", "only whoever started this comparison can do that")
	}
	return r, err
}

func (s *Server) RunComparison(ctx context.Context, req api.RunComparisonRequestObject) (api.RunComparisonResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		r, err := myStarted(ctx, q, req.ComparisonId, u.ID)
		if err != nil {
			return err
		}
		switch c := r.DebateComparison; {
		case c.EndedAt.Valid:
			return errConflict("comparison_over", "this comparison is over")
		case r.ConnectorOpen && c.RunState.String != string(api.RunHalted):
			return errConflict("comparison_running", "this comparison runs already")
		}
		on, err := openConnector(ctx, q, u.ID)
		if err != nil {
			return err
		}
		return q.AskComparison(ctx, db.AskComparisonParams{ID: req.ComparisonId, ConnectorID: on})
	})
	if err != nil {
		return nil, err
	}
	return api.RunComparison204Response{}, nil
}

func (s *Server) JudgeMatch(ctx context.Context, req api.JudgeMatchRequestObject) (api.JudgeMatchResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if req.Number > math.MaxInt32 {
		return nil, errNotFound("match")
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if _, err := myStarted(ctx, q, req.ComparisonId, u.ID); err != nil {
			return err
		}
		same := pgtype.Bool{}
		if req.Body.Same != nil {
			same = pgtype.Bool{Bool: *req.Body.Same, Valid: true}
		}
		n, err := q.JudgeMatch(ctx, db.JudgeMatchParams{ComparisonID: req.ComparisonId, Number: int32(req.Number), Same: same})
		if err == nil && n == 0 {
			err = errNotFound("match")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.JudgeMatch204Response{}, nil
}

// ---- routes of the agent -------------------------------------------------------------------

// myComparison reads the comparison that a key was made for, with its debates.
func (s *Server) myComparison(ctx context.Context) (c db.DebateComparison, first, second compared, err error) {
	key, ok := currentLLM(ctx)
	if !ok {
		return c, first, second, errUnauthenticated()
	}
	if c, err = s.Store.Q.ComparisonOfKey(ctx, key.ID); errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound("comparison")
	}
	if err == nil && c.EndedAt.Valid {
		err = errConflict("comparison_over", "this comparison is over, or another one took its place")
	}
	if err == nil {
		first, second, err = s.inOrder(ctx, s.Store.Q, c.FirstID, c.SecondID)
	}
	return c, first, second, err
}

func (s *Server) GetMyComparison(ctx context.Context, _ api.GetMyComparisonRequestObject) (api.GetMyComparisonResponseObject, error) {
	c, first, second, err := s.myComparison(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetMyComparison200JSONResponse{Id: c.ID, Debates: []api.ComparedDebate{first.view, second.view}}, nil
}

func (s *Server) EndComparison(ctx context.Context, req api.EndComparisonRequestObject) (api.EndComparisonResponseObject, error) {
	c, first, second, err := s.myComparison(ctx)
	if err != nil {
		return nil, err
	}
	var matches []db.AddMatchParams
	for i, m := range req.Body.Matches {
		v := db.AddMatchParams{ComparisonID: c.ID, Number: int32(i + 1), Kind: string(m.Kind)}
		if v.InFirst, err = first.stored(m.First); err != nil {
			return nil, err
		}
		if v.InSecond, err = second.stored(m.Second); err != nil {
			return nil, err
		}
		both, point := len(m.First) > 0 && len(m.Second) > 0, m.Kind == api.MatchPoint
		if m.Name != nil && !point {
			v.Name = pg.Text(strings.TrimSpace(*m.Name))
		}
		if m.Relation != nil {
			v.Relation = pg.Text(string(*m.Relation))
		}
		if m.Note != nil {
			v.Note = pg.Text(strings.TrimSpace(*m.Note))
		}
		if point && (len(m.First) != 1 || len(m.Second) != 1) || !point && !v.Name.Valid || both != v.Relation.Valid || len(m.First)+len(m.Second) == 0 {
			return nil, errBadRequest("invalid_match", "a point matches one of each debate; a case or a measure has a name and claims; the relation is for what both have")
		}
		matches = append(matches, v)
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		n, err := q.EndComparison(ctx, db.EndComparisonParams{ID: c.ID, EndReason: pg.Text("DONE")})
		if err == nil && n == 0 {
			err = errConflict("comparison_over", "this comparison is over, or another one took its place")
		}
		if err != nil {
			return err
		}
		for _, m := range matches {
			if err := q.AddMatch(ctx, m); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return api.EndComparison204Response{}, nil
}
