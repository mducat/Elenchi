package httpapi

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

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

// The debate point by point. A point opposes views: an issue between camps has the one of each camp, the question of the debate has
// the possible answers, and a claim that somebody objects to can be held or not. Anybody can add a view of their own, a claim like
// any other. Nothing here is computed from what readers choose.

const (
	openPoints  = 3 // without a view of the reader, shown at once
	saidPerView = 3
	mostInOrder = 1000

	viewYes    = "YES"
	viewNo     = "NO"
	viewUnsure = "UNSURE"
)

// pointsOf is a debate read point by point.
type pointsOf struct {
	debate     db.Debate
	snap       *snapshot.Snapshot
	find       func(string) string
	statements map[string]snapshot.Statement
	written    map[string]db.ListDebateAuthorshipRow
	models     map[uuid.UUID]*string // the claims that agents wrote, by their first version
	camps      map[uuid.UUID]string  // for which camp
	plain      map[string]string
	accepted   map[uuid.UUID]bool
	hidden     string
	viewer     uuid.NullUUID

	exchange *db.LlmExchange // the last one between camps that raised issues
	sides    []db.LlmCamp
	issues   []api.LLMIssue
	ended    map[int]time.Time // each turn of it
	posts    []db.ListPointPostsRow

	open, settled []api.Point
}

func (s *Server) readPoints(ctx context.Context, q *db.Queries, d db.Debate) (*pointsOf, error) {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, q, snap)
	written, err := q.ListDebateAuthorship(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	oldestFirst(snap, written)
	p := &pointsOf{debate: d, snap: snap, find: argumentation.Finder(snap), statements: snap.StatementByID(), written: map[string]db.ListDebateAuthorshipRow{},
		camps: map[uuid.UUID]string{}, accepted: map[uuid.UUID]bool{}, hidden: hiddenText(ctx), viewer: viewerID(ctx), ended: map[int]time.Time{}}
	for _, w := range written {
		p.written[w.ID.String()] = w
	}
	var roots []uuid.UUID
	for _, st := range snap.Statements {
		roots = append(roots, uuid.MustParse(st.CanonicalID))
	}
	if p.models, err = llmClaims(ctx, q, roots); err != nil {
		return nil, err
	}
	of, err := q.ListLLMClaims(ctx, roots)
	if err != nil {
		return nil, err
	}
	for _, c := range of {
		if c.Camp.Valid {
			p.camps[c.CanonicalID] = c.Camp.String
		}
	}
	if p.plain, err = plainQuestions(ctx, q, snap); err != nil {
		return nil, err
	}
	choices := map[uuid.UUID]string{}
	if p.viewer.Valid {
		mine, err := q.ListAcceptedInDebate(ctx, db.ListAcceptedInDebateParams{UserID: p.viewer.UUID, DebateID: d.ID})
		if err != nil {
			return nil, err
		}
		for _, id := range mine {
			p.accepted[id] = true
		}
		chosen, err := q.ListPointChoices(ctx, db.ListPointChoicesParams{UserID: p.viewer.UUID, DebateID: d.ID})
		if err != nil {
			return nil, err
		}
		for _, c := range chosen {
			choices[c.PointID] = c.View
		}
	}
	if p.posts, err = q.ListPointPosts(ctx, d.ID); err != nil {
		return nil, err
	}
	added := map[uuid.UUID][]string{} // the claims added as views, as they are now
	rows, err := q.ListAddedViews(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if now := claimNow(pg.UUID(r.StatementID), snap); p.readable(now) && !slices.Contains(added[r.PointID], now) {
			added[r.PointID] = append(added[r.PointID], now)
		}
	}
	if err := p.readIssues(ctx, q); err != nil {
		return nil, err
	}
	on, err := claimsOnIssues(ctx, q, d.ID, snap)
	if err != nil {
		return nil, err
	}

	var points []api.Point
	for _, i := range p.issues {
		if v, ok := p.issue(i, on[i.Id]); ok {
			points = append(points, v)
		}
	}
	answers := argumentation.AnswerIDs(snap)
	// What the moderator chose to go into comes first. Once the camps agree on all of it, what is left is the question itself.
	chosen := func(v api.Point) bool {
		return slices.ContainsFunc(p.issues, func(i api.LLMIssue) bool { return i.Id == v.Id && i.Kind != nil })
	}
	dug := slices.ContainsFunc(points, chosen)
	if !slices.ContainsFunc(points, func(v api.Point) bool { return !v.Settled && (!dug || chosen(v)) }) {
		points = slices.Insert(points, 0, p.question(answers))
	}
	points = append(points, p.disputed(answers)...)
	for _, v := range points {
		if v.Kind != api.PointQUESTION { // where they are answers
			v.Views = append(v.Views, p.views(added[v.Id])...)
		}
		if c, ok := choices[v.Id]; ok && (c == viewUnsure || slices.ContainsFunc(v.Views, func(w api.PointView) bool { return w.Key == c })) {
			v.Choice = &c
		}
		v.Posts = p.postsOn(v.Id)
		if v.Settled {
			p.settled = append(p.settled, v)
		} else {
			p.open = append(p.open, v)
		}
	}
	return p, nil
}

func (p *pointsOf) readable(claim string) bool {
	return claim != "" && p.statements[claim].Text != "" && p.statements[claim].Text != p.hidden
}

func (p *pointsOf) root(claim string) uuid.UUID {
	return uuid.MustParse(p.statements[claim].CanonicalID)
}

func (p *pointsOf) author(id string) *string {
	if w, ok := p.written[id]; ok {
		return authorsOf([]db.ListDebateAuthorshipRow{w})[id]
	}
	return nil
}

func (p *pointsOf) saying(claim string) api.PointSaying {
	root := p.root(claim)
	v := api.PointSaying{Id: uuid.MustParse(claim), Text: p.statements[claim].Text, Accepted: p.accepted[root], Llm: p.models[root]}
	if v.Llm == nil {
		v.Author = p.author(claim)
	} else if camp := p.camps[root]; camp != "" {
		v.Camp = &camp
	}
	if plain, ok := p.plain[claim]; ok {
		v.Plain = &plain
	}
	return v
}

func (p *pointsOf) sayings(claims []string) []api.PointSaying {
	out := []api.PointSaying{}
	seen := map[string]bool{}
	for _, c := range claims {
		if len(out) < saidPerView && p.readable(c) && !seen[c] {
			seen[c] = true
			out = append(out, p.saying(c))
		}
	}
	return out
}

// said gives the claims of moves that were not answered, the strongest first.
func said(moves []argumentation.Move) []string {
	var out []string
	for _, m := range moves {
		if m.State != argumentation.Defeated && len(m.Claims) > 0 {
			out = append(out, m.Claims[0])
		}
	}
	return out
}

func (p *pointsOf) views(claims []string) []api.PointView {
	read := argumentation.ReadClaims(p.snap, claims)
	var out []api.PointView
	for _, id := range claims {
		if !p.readable(id) {
			continue
		}
		text := p.statements[id].Text
		v := api.PointView{Key: p.root(id).String(), Text: &text, Camps: []string{}, For: p.sayings(said(read[id].Reasons)), Against: p.sayings(said(read[id].Objections))}
		for _, c := range p.sides {
			if c.JoinedAt.Valid && claimNow(c.StatementID, p.snap) == id {
				v.Camps = append(v.Camps, c.Name)
			}
		}
		if p.models[p.root(id)] == nil {
			v.Author = p.author(id)
		}
		out = append(out, v)
	}
	return out
}

// ---- issues between camps ------------------------------------------------------------------

func (p *pointsOf) readIssues(ctx context.Context, q *db.Queries) error {
	all, err := issuesOf(ctx, q, p.debate.ID)
	if err != nil || len(all) == 0 {
		return err
	}
	exchanges, err := q.ListExchanges(ctx, p.debate.ID)
	if err != nil {
		return err
	}
	for _, x := range exchanges {
		if len(all[x.LlmExchange.ID]) > 0 && (p.exchange == nil || x.LlmExchange.CreatedAt.Time.After(p.exchange.CreatedAt.Time)) {
			p.exchange = &x.LlmExchange
		}
	}
	if p.exchange == nil {
		return nil
	}
	p.issues = all[p.exchange.ID]
	size := func(i api.LLMIssue) int { // those that the exchange goes into, then the others, then those that it leaves out
		switch {
		case i.Kind != nil:
			return 0
		case i.LeftOut == nil:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(p.issues, func(a, b api.LLMIssue) int { return cmp.Compare(size(a), size(b)) })
	if p.sides, err = campsOf(ctx, q, *p.exchange); err != nil {
		return err
	}
	turns, err := turnsOf(ctx, q, *p.exchange)
	for _, t := range turns {
		p.ended[int(t.Number)] = ts(t.CreatedAt)
	}
	return err
}

func campKey(c db.LlmCamp) string { return "CAMP-" + string(rune('0'+c.Number)) }

// proposed is what a camp said that it would do about an issue, in words that stand alone. None in the debates that did not ask it.
func proposed(s api.LLMStance) string {
	if s.Proposes == nil {
		return ""
	}
	return *s.Proposes
}

// latest gives where a camp stands on an issue, as it was at some time if one is given.
func (p *pointsOf) latest(i api.LLMIssue, camp string, at *time.Time) *api.LLMStance {
	var out *api.LLMStance
	for _, s := range i.Stances {
		if s.Camp == camp && (at == nil || !p.ended[s.Turn].After(*at)) {
			out = &s
		}
	}
	return out
}

// agreed tells whether every camp that spoke of an issue says the same, two at least.
func (p *pointsOf) agreed(i api.LLMIssue, at *time.Time) bool {
	n, holds := 0, false
	for _, c := range p.sides {
		if s := p.latest(i, c.Name, at); s != nil {
			if n > 0 && s.Holds != holds {
				return false
			}
			n, holds = n+1, s.Holds
		}
	}
	return n > 1
}

// isSettled tells whether there is nothing left to choose on an issue: the camps say the same of it, though they may lack a proof, or
// the moderator says that they came together. Where they put different things first, what each proposes stays to be chosen.
func isSettled(i api.LLMIssue, agreed bool) bool {
	if i.Outcome != nil && *i.Outcome != api.IssueNarrowed && *i.Outcome != api.IssueOpen {
		return *i.Outcome == api.IssueSettled
	}
	return agreed
}

// worded finds the claim of the debate that says a text, if any.
func (p *pointsOf) worded(text string) string {
	for _, st := range p.snap.Statements {
		if words.Same(st.Text, text) {
			return p.find(st.ID)
		}
	}
	return ""
}

func (p *pointsOf) issue(i api.LLMIssue, claims []uuid.UUID) (api.Point, bool) {
	v := api.Point{Id: i.Id, Kind: api.PointISSUE, Text: i.Text, Settled: isSettled(i, p.agreed(i, nil)), Result: i.OutcomeText, Views: []api.PointView{}}
	if i.Question != nil && !words.Same(*i.Question, i.Text) {
		v.Text, v.Claim = *i.Question, &i.Text
	}
	itself := p.worded(i.Text) // once somebody argued about it
	about := argumentation.ReadClaims(p.snap, slices.DeleteFunc([]string{itself}, func(c string) bool { return c == "" }))[itself]
	for _, c := range p.sides {
		s := p.latest(i, c.Name, nil)
		if !c.JoinedAt.Valid || s == nil {
			continue
		}
		w := api.PointView{Key: campKey(c), Stand: &s.Holds, Reason: s.Reason, Camps: []string{c.Name}}
		for _, id := range claims {
			if p.camps[p.root(id.String())] == c.Name {
				w.For = append(w.For, p.saying(id.String()))
			}
		}
		if text := proposed(*s); text != "" {
			w.Text = &text
			if id := p.worded(text); id != "" {
				read := argumentation.ReadClaims(p.snap, []string{id})[id]
				w.For, w.Against = append(p.sayings(said(read.Reasons)), w.For...), p.sayings(said(read.Objections))
			}
		} else {
			if now := claimNow(c.StatementID, p.snap); p.readable(now) {
				text := p.statements[now].Text
				w.Answer = &text
			}
			moves := about.Reasons
			if !s.Holds {
				moves = about.Objections
			}
			w.For = append(p.sayings(said(moves)), w.For...)
		}
		v.Views = append(v.Views, w)
	}
	holds := map[string]bool{}
	for _, w := range v.Views {
		holds[w.Key] = p.latest(i, w.Camps[0], nil).Holds
	}
	for n := range v.Views { // what the camps that see it otherwise say
		w := &v.Views[n]
		for _, o := range v.Views {
			if holds[o.Key] != holds[w.Key] {
				w.Against = append(w.Against, o.For[:min(len(o.For), saidPerView)]...)
			}
		}
	}
	for n := range v.Views {
		w := &v.Views[n]
		w.For, w.Against = few(w.For), few(w.Against)
	}
	return v, len(v.Views) > 1 || i.Kind != nil && len(v.Views) > 0
}

func few(all []api.PointSaying) []api.PointSaying {
	out := []api.PointSaying{}
	for _, x := range all {
		if len(out) < saidPerView && !slices.ContainsFunc(out, func(o api.PointSaying) bool { return o.Id == x.Id }) {
			out = append(out, x)
		}
	}
	return out
}

// ---- the question, and the claims disputed -------------------------------------------------

func (p *pointsOf) question(answers []string) api.Point {
	v := api.Point{Id: p.debate.ID, Kind: api.PointQUESTION, Text: p.debate.Question, Views: p.views(answers)}
	if v.Views == nil {
		v.Views = []api.PointView{}
	}
	return v
}

// disputed gives the claims that somebody objects to, those with the most to read first. In a debate whose camps have issues,
// these are what it turns on.
func (p *pointsOf) disputed(answers []string) []api.Point {
	if len(p.issues) > 0 {
		return nil
	}
	var ids []string
	for _, c := range p.snap.Conflicts {
		id := p.find(c.TargetStatementID)
		if kept(c.Status) && p.readable(id) && !slices.Contains(ids, id) && !(len(answers) > 1 && slices.Contains(answers, id)) {
			ids = append(ids, id)
		}
	}
	read := argumentation.ReadClaims(p.snap, ids)
	var out []api.Point
	size := map[uuid.UUID]int{}
	for _, id := range ids {
		about := read[id]
		// A limit does not dispute what it limits.
		if !slices.ContainsFunc(about.Objections, func(m argumentation.Move) bool { return m.Type != string(api.ObjectionLIMIT) }) {
			continue
		}
		open := slices.ContainsFunc(about.Objections, func(m argumentation.Move) bool {
			return m.State != argumentation.Defeated && m.Type != string(api.ObjectionLIMIT)
		})
		yes, no := true, false
		pro, con := p.sayings(said(about.Reasons)), p.sayings(said(about.Objections))
		v := api.Point{Id: p.root(id), Kind: api.PointCLAIM, Text: p.statements[id].Text, Settled: !open, Views: []api.PointView{
			{Key: viewYes, Stand: &yes, Camps: []string{}, For: pro, Against: con},
			{Key: viewNo, Stand: &no, Camps: []string{}, For: con, Against: pro},
		}}
		for n := range v.Views {
			if len(v.Views[n].For) > 0 {
				v.Views[n].Reason = &v.Views[n].For[0].Text
			}
		}
		size[v.Id] = len(about.Reasons) + 2*len(about.Objections)
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b api.Point) int { return size[b.Id] - size[a.Id] })
	return out
}

func (p *pointsOf) postsOn(point uuid.UUID) []api.PointPost {
	out := []api.PointPost{}
	for _, r := range p.posts {
		if r.PointPost.PointID != point {
			continue
		}
		v := api.PointPost{Id: r.PointPost.ContributionID, Author: r.Handle, Mine: p.viewer == pg.UUID(r.AuthorID), Text: r.Text, CreatedAt: ts(r.CreatedAt),
			Adds: r.PointPost.Adds, Place: api.PointPlace{View: pg.StrPtr(r.PointPost.View), Limits: onlyTrue(r.PointPost.Limits)}}
		if now := claimNow(r.PointPost.StatementID, p.snap); p.readable(now) {
			claim := p.saying(now)
			v.Claim = &claim
		}
		if now := claimNow(r.PointPost.Answers, p.snap); now != "" {
			v.Answered = claimRef(p.statements, now)
			v.Place.Answers = &v.Answered.Id
		}
		out = append(out, v)
	}
	return out
}

func (p *pointsOf) all() []api.Point { return append(slices.Clone(p.open), p.settled...) }

// ---- reading -------------------------------------------------------------------------------

func (s *Server) GetPoints(ctx context.Context, req api.GetPointsRequestObject) (api.GetPointsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	p, err := s.readPoints(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	out := api.DebatePoints{Points: []api.Point{}}
	waiting := 0 // for a view of the reader: each one taken makes room for another point
	for _, v := range p.open {
		if v.Choice == nil {
			waiting++
		}
		if v.Choice != nil || waiting <= openPoints || slices.ContainsFunc(v.Posts, func(x api.PointPost) bool { return x.Mine }) {
			out.Points = append(out.Points, v)
		} else {
			out.More++
		}
	}
	out.Points = append(out.Points, p.settled...)
	if u, ok := currentUser(ctx); ok {
		since, err := s.Store.Q.LastVisit(ctx, db.LastVisitParams{UserID: u.ID, DebateID: d.ID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if since.Valid {
			if out.News, err = p.news(ctx, s.Store.Q, u, since.Time); err != nil {
				return nil, err
			}
		}
	}
	return api.GetPoints200JSONResponse(out), nil
}

func (s *Server) VisitDebate(ctx context.Context, req api.VisitDebateRequestObject) (api.VisitDebateResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	return api.VisitDebate204Response{}, s.Store.Q.Visit(ctx, db.VisitParams{UserID: u.ID, DebateID: d.ID, Read: req.Body.Read != nil && *req.Body.Read})
}

// news tells what others did since some time. None when nobody did anything.
func (p *pointsOf) news(ctx context.Context, q *db.Queries, u db.AppUser, since time.Time) (*api.PointNews, error) {
	out := api.PointNews{Since: since, Replies: []api.PointReply{}, Moved: []api.PointMoved{}, Settled: []api.ClaimRef{}, Views: []api.PointViewAdded{}}
	all, err := q.ListInOrder(ctx, p.debate.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		if ts(x.CreatedAt).After(since) && !x.WithdrawnAt.Valid && (x.Kind == "CLAIM" || x.AuthorID != u.ID) {
			out.Others++
		}
	}

	points := p.all()
	mine := func(claim string) bool {
		return p.readable(claim) && p.models[p.root(claim)] == nil && p.written[claim].Handle == u.Handle
	}
	reply := func(id, from, to string, objects bool) {
		from, to = p.find(from), p.find(to)
		if at := p.written[id].CreatedAt.Time; !at.After(since) || !mine(to) || !p.readable(from) || mine(from) {
			return
		}
		r := api.PointReply{To: *claimRef(p.statements, to), Saying: p.saying(from), Objects: objects}
		for _, v := range points {
			if slices.ContainsFunc(v.Posts, func(x api.PointPost) bool { return x.Claim != nil && x.Claim.Id == r.To.Id }) || v.Id == p.root(to) {
				r.Point = &v.Id
				break
			}
		}
		out.Replies = append(out.Replies, r)
	}
	for _, c := range p.snap.Conflicts {
		if kept(c.Status) {
			reply(c.ID, c.SourceStatementID, c.TargetStatementID, true)
		}
	}
	for _, i := range p.snap.Inferences {
		if from := i.Given(); kept(i.Status) && len(from) > 0 {
			reply(i.ID, from[0], i.ConclusionID, false)
		}
	}
	slices.Reverse(out.Replies)

	for _, i := range p.issues {
		v := slices.IndexFunc(points, func(v api.Point) bool { return v.Id == i.Id })
		if v < 0 {
			continue
		}
		for _, c := range p.sides {
			was, now := p.latest(i, c.Name, &since), p.latest(i, c.Name, nil)
			if was == nil || now == nil || was.Turn == now.Turn {
				continue
			}
			before, after := wordsOf(*was), wordsOf(*now)
			if after != "" && (was.Holds != now.Holds || before != after) {
				m := api.PointMoved{Camp: c.Name, Point: i.Id, Text: points[v].Text, After: after}
				if before != "" {
					m.Before = &before
				}
				out.Moved = append(out.Moved, m)
			}
		}
		late := p.exchange.EndedAt.Valid && p.exchange.EndedAt.Time.After(since) // when the moderator says what each came to
		if points[v].Settled && !p.agreed(i, &since) && (i.Outcome == nil || late) {
			out.Settled = append(out.Settled, api.ClaimRef{Id: i.Id, Text: points[v].Text})
		}
	}

	added, err := q.ListAddedViews(ctx, p.debate.ID)
	if err != nil {
		return nil, err
	}
	answers, err := q.ListAnswerDates(ctx, p.debate.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range answers {
		if !slices.ContainsFunc(added, func(r db.ListAddedViewsRow) bool { return r.StatementID == a.StatementID }) {
			added = append(added, db.ListAddedViewsRow{PointID: p.debate.ID, StatementID: a.StatementID, AuthorID: a.CreatedBy.UUID, CreatedAt: a.CreatedAt})
		}
	}
	for _, r := range added {
		if now := claimNow(pg.UUID(r.StatementID), p.snap); ts(r.CreatedAt).After(since) && r.AuthorID != u.ID && p.readable(now) &&
			slices.ContainsFunc(points, func(v api.Point) bool { return v.Id == r.PointID }) {
			out.Views = append(out.Views, api.PointViewAdded{Point: r.PointID, Text: p.statements[now].Text, Author: p.author(now)})
		}
	}
	if out.Others == 0 && len(out.Replies)+len(out.Moved)+len(out.Settled)+len(out.Views) == 0 {
		return nil, nil
	}
	return &out, nil
}

func wordsOf(s api.LLMStance) string {
	if text := proposed(s); text != "" || s.Reason == nil {
		return text
	}
	return *s.Reason
}

// GetInOrder gives what was written as a conversation reads.
func (s *Server) GetInOrder(ctx context.Context, req api.GetInOrderRequestObject) (api.GetInOrderResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	p, err := s.readPoints(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListInOrder(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	rows = rows[max(0, len(rows)-mostInOrder):]
	var posts []uuid.UUID
	for _, r := range rows {
		if r.Kind == "POST" {
			posts = append(posts, r.ID)
		}
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "contribution", posts)
	replies, err := s.repliedTo(ctx, posts)
	if err != nil {
		return nil, err
	}
	about := map[string]string{} // what a claim answers, by the claim
	for _, i := range p.snap.Inferences {
		if from := i.Given(); kept(i.Status) && len(from) > 0 {
			about[p.find(from[0])] = p.find(i.ConclusionID)
		}
	}
	for _, c := range p.snap.Conflicts {
		if kept(c.Status) && c.TargetStatementID != "" {
			about[p.find(c.SourceStatementID)] = p.find(c.TargetStatementID)
		}
	}
	out := api.GetInOrder200JSONResponse{}
	for _, r := range rows {
		v := api.InOrder{Id: r.ID, Kind: api.InOrderKind(r.Kind), Text: r.Text, CreatedAt: ts(r.CreatedAt)}
		answers := ""
		if r.Kind == "POST" {
			v.Author, v.Mine = &r.Handle, p.viewer == pg.UUID(r.AuthorID)
			v.Text = postText(ctx, r.Text, hidden[r.ID], r.WithdrawnAt, r.RedactedAt)
			if to := replies[r.ID]; to != nil && to.Claim != nil {
				answers = to.Claim.Text
			} else if to != nil && to.Text != nil {
				answers = *to.Text
			}
		} else {
			if !p.readable(r.ID.String()) {
				continue
			}
			c := p.saying(r.ID.String())
			v.Llm, v.Camp = c.Llm, c.Camp
			if to := about[r.ID.String()]; p.readable(to) {
				answers = p.statements[to].Text
			}
		}
		if answers = truncate(answers, 160); answers != "" {
			v.Answers = &answers
		}
		out = append(out, v)
	}
	return out, nil
}

// pointsKept gives what somebody chose and when they came, for their export.
func (s *Server) pointsKept(ctx context.Context, u db.AppUser) ([]api.PointChoiceExport, []api.VisitExport, error) {
	choices, visits := []api.PointChoiceExport{}, []api.VisitExport{}
	rows, err := s.Store.Q.ListPointChoicesByUser(ctx, u.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		choices = append(choices, api.PointChoiceExport{DebateId: r.DebateID, PointId: r.PointID, View: r.View, ChosenAt: ts(r.ChosenAt)})
	}
	seen, err := s.Store.Q.ListVisitsByUser(ctx, u.ID)
	for _, r := range seen {
		visits = append(visits, api.VisitExport{DebateId: r.DebateID, SeenAt: ts(r.SeenAt)})
	}
	return choices, visits, err
}
