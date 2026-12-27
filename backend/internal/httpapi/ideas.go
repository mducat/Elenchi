package httpapi

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"elenchi/analysis"
	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// What the debates say of an idea is found again each time in the claims that the reader can see, by the rules of
// the analysis. A private debate thus counts, and shows, for its members only: in the numbers, in the expressions
// that are proposed, and in the names of the ideas themselves, that may come from it.

const (
	maxIdeaClaims  = 20000 // the latest ones are read
	maxReadTexts   = 20000 // texts whose words are kept
	maxIdeaDebates = 20    // debates whose exchanges are read for a page
	maxExpressions = 40
	maxNeighbours  = 5
	maxExamples    = 3
	recurs         = 2 // debates that an expression has to come back in
	maxIdeaNames   = 20
	maxIdeas       = 200
)

// ideaText is what the rules read in a claim.
type ideaText struct {
	*analysis.Reading
	expressions []analysis.Expression
	places      []string
}

// ideaTexts keeps the texts that were read. They never change: a claim that is worded again is another text.
type ideaTexts struct {
	mu   sync.Mutex
	read map[string]*ideaText
}

func (t *ideaTexts) of(a *analysis.Analyzer, text string) *ideaText {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.read[text]
	if r == nil {
		if t.read == nil || len(t.read) >= maxReadTexts {
			t.read = map[string]*ideaText{}
		}
		words := a.ReadWords(text)
		r = &ideaText{words, words.Expressions(), analysis.Places(text)}
		t.read[text] = r
	}
	return r
}

// ideaClaim is a claim that the reader can see, with the debates that have it.
type ideaClaim struct {
	*ideaText
	id, canonical uuid.UUID
	text          string
	debates       []uuid.UUID
}

func (c *ideaClaim) view(debate uuid.UUID) api.IdeaClaim {
	return api.IdeaClaim{Id: c.id, DebateId: debate, Text: c.text}
}

type ideaName struct {
	db.IdeaName
	words analysis.Name
}

// idea is one that the reader finds in the debates.
type idea struct {
	db.Idea
	names  []ideaName // that they can read there, the first one being its title
	titled bool       // by the name that it was opened with
	claims []*ideaClaim
	starts map[*ideaClaim][]int
}

func (i *idea) ref() api.IdeaRef { return api.IdeaRef{Id: i.ID, Name: i.names[0].Name} }

// discussed is what the reader can see of the debates, read for its ideas.
type discussed struct {
	a      *analysis.Analyzer
	claims []*ideaClaim
	ideas  []*idea    // the most discussed first
	taken  []ideaName // every name, also of ideas that the reader does not see
}

func debatesOf(claims []*ideaClaim) (out []uuid.UUID) {
	seen := map[uuid.UUID]bool{}
	for _, c := range claims {
		for _, d := range c.debates {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}

// using lists the claims that use a name.
func (r *discussed) using(n analysis.Name) (out []*ideaClaim) {
	for _, c := range r.claims {
		if c.Names(n) {
			out = append(out, c)
		}
	}
	return out
}

func (r *discussed) idea(id uuid.UUID) *idea {
	if at := slices.IndexFunc(r.ideas, func(i *idea) bool { return i.ID == id }); at >= 0 {
		return r.ideas[at]
	}
	return nil
}

func (s *Server) discussed(ctx context.Context, q *db.Queries) (*discussed, error) {
	a, err := frenchAnalyzer()
	if err != nil {
		return nil, err
	}
	rows, err := q.ListReadableClaims(ctx, db.ListReadableClaimsParams{Viewer: viewerID(ctx), MaxResults: maxIdeaClaims})
	if err != nil {
		return nil, err
	}
	out := &discussed{a: a}
	for _, r := range rows {
		if n := len(out.claims); n > 0 && out.claims[n-1].id == r.ID {
			out.claims[n-1].debates = append(out.claims[n-1].debates, r.DebateID)
			continue
		}
		out.claims = append(out.claims, &ideaClaim{ideaText: s.ideas.of(a, r.Text), id: r.ID, canonical: r.CanonicalID, text: r.Text, debates: []uuid.UUID{r.DebateID}})
	}
	ideas, err := q.ListIdeas(ctx)
	if err != nil {
		return nil, err
	}
	names, err := q.ListIdeaNames(ctx)
	if err != nil {
		return nil, err
	}
	of := map[uuid.UUID][]ideaName{}
	for _, n := range names {
		x := ideaName{n, a.Name(n.Name)}
		out.taken = append(out.taken, x)
		of[n.IdeaID] = append(of[n.IdeaID], x)
	}
	for _, i := range ideas {
		x := &idea{Idea: i, starts: map[*ideaClaim][]int{}}
		for at, n := range of[i.ID] {
			found := out.using(n.words)
			if len(found) == 0 {
				continue
			}
			x.titled = x.titled || at == 0
			x.names = append(x.names, n)
			for _, c := range found {
				x.starts[c] = append(x.starts[c], c.Starts(n.words)...)
			}
		}
		if len(x.names) == 0 {
			continue
		}
		for _, c := range out.claims {
			if x.starts[c] != nil {
				x.claims = append(x.claims, c)
			}
		}
		out.ideas = append(out.ideas, x)
	}
	slices.SortStableFunc(out.ideas, func(x, y *idea) int { return cmp.Compare(len(y.claims), len(x.claims)) })
	return out, nil
}

// named finds the idea with a name, in any of its forms.
func (r *discussed) named(n analysis.Name) (ideaName, bool) {
	at := slices.IndexFunc(r.taken, func(t ideaName) bool { return t.words.Same(n) })
	if at < 0 {
		return ideaName{}, false
	}
	return r.taken[at], true
}

// recurring lists the expressions that come back in several debates and have no page, and the concepts that
// people define in one and that others talk about.
func (r *discussed) recurring(concepts, dismissed []string) []api.IdeaExpression {
	type found struct {
		words  analysis.Name
		claims []*ideaClaim
		forms  map[string]int
		text   string
	}
	var order []string
	by := map[string]*found{}
	for _, c := range r.claims {
		for _, e := range c.expressions {
			f := by[e.Key]
			if f == nil {
				f = &found{forms: map[string]int{}}
				by[e.Key], order = f, append(order, e.Key)
			}
			f.claims = append(f.claims, c)
			f.forms[e.Text]++
		}
	}
	var out []*found
	for _, key := range order {
		f := by[key]
		if len(debatesOf(f.claims)) < recurs {
			continue
		}
		for text, n := range f.forms { // the form that is used most, and rather the singular
			if best := f.forms[f.text]; n > best || n == best && (len(text) < len(f.text) || len(text) == len(f.text) && text < f.text) {
				f.text = text
			}
		}
		f.words = r.a.Name(f.text)
		out = append(out, f)
	}
	for _, name := range concepts {
		f := &found{text: name, words: r.a.Name(name)}
		if f.claims = r.using(f.words); len(debatesOf(f.claims)) >= recurs {
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(x, y *found) int {
		return cmp.Or(cmp.Compare(len(y.claims), len(x.claims)), cmp.Compare(len(debatesOf(y.claims)), len(debatesOf(x.claims))))
	})
	var gone []analysis.Name
	for _, d := range dismissed {
		gone = append(gone, r.a.Name(d))
	}
	list := []api.IdeaExpression{}
	for _, f := range out {
		if _, taken := r.named(f.words); taken || slices.ContainsFunc(gone, f.words.Same) {
			continue
		}
		gone = append(gone, f.words) // a concept can be one of the expressions
		list = append(list, api.IdeaExpression{Name: f.text, Claims: len(f.claims), Debates: len(debatesOf(f.claims)), Like: r.like(f.words, f.claims)})
		if len(list) == maxExpressions {
			break
		}
	}
	return list
}

// like finds the idea that some claims call by its name and by an expression at once, with the same first word.
func (r *discussed) like(words analysis.Name, claims []*ideaClaim) *api.IdeaRef {
	var best *idea
	most := 0
	for _, i := range r.ideas {
		n := 0
		for _, c := range claims {
			if slices.ContainsFunc(c.Starts(words), func(at int) bool { return slices.Contains(i.starts[c], at) }) {
				n++
			}
		}
		if n > most {
			best, most = i, n
		}
	}
	if best == nil {
		return nil
	}
	ref := best.ref()
	return &ref
}

func shared(x, y *idea) (out []*ideaClaim) {
	for _, c := range x.claims {
		if y.starts[c] != nil {
			out = append(out, c)
		}
	}
	return out
}

func (s *Server) ListIdeas(ctx context.Context, _ api.ListIdeasRequestObject) (api.ListIdeasResponseObject, error) {
	r, err := s.discussed(ctx, s.Store.Q)
	if err != nil {
		return nil, err
	}
	concepts, err := s.Store.Q.ListReadableConceptNames(ctx, viewerID(ctx))
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListDismissedExpressions(ctx)
	if err != nil {
		return nil, err
	}
	var dismissed []string
	for _, d := range rows {
		dismissed = append(dismissed, d.Name)
	}
	out := api.IdeaMap{Ideas: []api.IdeaCount{}, Links: []api.IdeaLink{}, Expressions: r.recurring(concepts, dismissed)}
	for at, i := range r.ideas {
		out.Ideas = append(out.Ideas, api.IdeaCount{Id: i.ID, Name: i.names[0].Name, Claims: len(i.claims), Debates: len(debatesOf(i.claims))})
		for _, o := range r.ideas[:at] {
			if n := len(shared(i, o)); n > 0 {
				out.Links = append(out.Links, api.IdeaLink{A: o.ID, B: i.ID, Claims: n})
			}
		}
	}
	return api.ListIdeas200JSONResponse(out), nil
}

func (s *Server) GetIdea(ctx context.Context, req api.GetIdeaRequestObject) (api.GetIdeaResponseObject, error) {
	r, err := s.discussed(ctx, s.Store.Q)
	if err != nil {
		return nil, err
	}
	i := r.idea(req.IdeaId)
	if i == nil {
		return nil, errNotFound("idea")
	}
	u, signedIn := currentUser(ctx)
	mine := func(by uuid.UUID) bool { return signedIn && (by == u.ID || isReviewer(u)) }
	title := i.names[0].Name
	out := api.IdeaPage{Id: i.ID, Name: title, OtherNames: []api.IdeaName{}, Claims: len(i.claims), Broader: orNil(r.a.Broader(title)),
		CanDefine: signedIn && i.titled && (!i.DefinedBy.Valid || mine(i.DefinedBy.UUID)), CanClose: mine(i.CreatedBy)}
	definition, others := r.a.Known(title)
	if i.titled && i.Definition != "" { // it says what the first name means
		definition = i.Definition
	}
	out.Definition = orNil(definition)
	for _, n := range i.names[1:] {
		out.OtherNames = append(out.OtherNames, api.IdeaName{Id: &n.ID, Name: n.Name, Removable: mine(n.CreatedBy)})
	}
	for _, o := range others {
		if !slices.ContainsFunc(i.names, func(n ideaName) bool { return strings.EqualFold(n.Name, o) }) {
			out.OtherNames = append(out.OtherNames, api.IdeaName{Name: o})
		}
	}
	p := &ideaPage{Server: s, r: r, i: i, out: &out}
	if err := p.debates(ctx); err != nil {
		return nil, err
	}
	p.neighbours()
	p.cases()
	return api.GetIdea200JSONResponse(out), p.sign(ctx)
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ideaPage gathers what a page shows.
type ideaPage struct {
	*Server
	r      *discussed
	i      *idea
	out    *api.IdeaPage
	about  map[uuid.UUID]bool // the debates whose question is about the idea: all they dispute is too
	checks map[uuid.UUID]api.IdeaCheck
}

func (p *ideaPage) says(text string) bool {
	read := p.r.a.ReadWords(text)
	return slices.ContainsFunc(p.i.names, func(n ideaName) bool { return read.Names(n.words) })
}

// debates reads those that talk about the idea, and what their camps make of it.
func (p *ideaPage) debates(ctx context.Context) error {
	p.about, p.checks = map[uuid.UUID]bool{}, map[uuid.UUID]api.IdeaCheck{}
	p.out.Debates, p.out.Issues, p.out.Agreed = []api.IdeaDebate{}, []api.IdeaIssue{}, []api.IdeaAgreement{}
	counts := map[uuid.UUID]int{}
	for _, c := range p.i.claims {
		for _, d := range c.debates {
			counts[d]++
		}
	}
	ids := debatesOf(p.i.claims)
	slices.SortStableFunc(ids, func(x, y uuid.UUID) int { return cmp.Compare(counts[y], counts[x]) })
	larger := map[uuid.UUID]string{}
	rows, err := p.Store.Q.ListLargerQuestions(ctx, db.ListLargerQuestionsParams{Ids: ids, Viewer: viewerID(ctx)})
	if err != nil {
		return err
	}
	for _, r := range rows {
		larger[r.ID] = r.Question
	}
	claims := map[uuid.UUID]*ideaClaim{}
	for _, c := range p.r.claims {
		claims[c.id] = c
	}
	var asked, granted []*analysis.Reading // those of the issues and of the agreements
	var first, second []bool               // whether each names the idea itself
	for at, id := range ids {
		d, err := p.Store.Q.GetDebate(ctx, id)
		if err != nil {
			return err
		}
		p.about[id] = p.says(d.Question)
		v := api.IdeaDebate{Id: id, Title: d.Title, Question: d.Question, Larger: orNil(larger[id]), CreatedAt: ts(d.CreatedAt), State: api.IdeaDebateOpen, Claims: counts[id]}
		var exchanges []api.LLMExchange
		if at < maxIdeaDebates {
			if exchanges, err = p.exchangesOf(ctx, p.Store.Q, d); err != nil {
				return err
			}
		}
		for _, x := range exchanges {
			if x.EndedAt == nil {
				v.State = api.IdeaDebateRunning
			} else if v.State == api.IdeaDebateOpen {
				v.State = api.IdeaDebateOver
			}
			for _, c := range x.Checks {
				p.checks[c.Claim.Id] = api.IdeaCheck{Id: c.Id, Verdict: c.Verdict}
			}
			for _, issue := range x.Issues {
				named := p.says(issue.Text)
				stances := lastStances(id, issue)
				if !named && !p.about[id] || !disputed(stances) {
					continue
				}
				read := p.r.a.ReadWords(issue.Text)
				if same := slices.IndexFunc(asked, read.SameQuestion); same >= 0 {
					o := &p.out.Issues[same]
					o.Stances = append(o.Stances, stances...)
					if !slices.Contains(o.Debates, id) {
						o.Debates = append(o.Debates, id)
					}
					continue
				}
				asked, first = append(asked, read), append(first, named)
				p.out.Issues = append(p.out.Issues, api.IdeaIssue{Text: issue.Text, Debates: []uuid.UUID{id}, Stances: stances})
			}
			for _, t := range x.Turns {
				for _, g := range t.Granted {
					c := claims[g.Id]
					if c == nil || p.i.starts[c] == nil && !p.about[id] {
						continue
					}
					by := api.IdeaGrant{DebateId: id, Camp: t.Camp}
					if t.Camp == nil {
						by.Role = &t.Role
					}
					same := slices.IndexFunc(granted, func(o *analysis.Reading) bool { return o == c.Reading || o.SameQuestion(c.Reading) })
					if same < 0 {
						granted, second = append(granted, c.Reading), append(second, p.i.starts[c] != nil)
						p.out.Agreed = append(p.out.Agreed, api.IdeaAgreement{Claim: c.view(id), Debates: []uuid.UUID{id}, By: []api.IdeaGrant{by}})
						continue
					}
					o := &p.out.Agreed[same]
					if !slices.Contains(o.Debates, id) {
						o.Debates = append(o.Debates, id)
					}
					if !slices.ContainsFunc(o.By, func(b api.IdeaGrant) bool {
						return b.DebateId == id && pg.TextPtr(b.Camp) == pg.TextPtr(by.Camp) && (b.Role == nil || by.Role == nil || *b.Role == *by.Role)
					}) {
						o.By = append(o.By, by)
					}
				}
			}
		}
		if d.ConcludedAt.Valid {
			v.State = api.IdeaDebateConcluded
		}
		p.out.Debates = append(p.out.Debates, v)
	}
	p.out.Issues = namedFirst(p.out.Issues, first, func(i api.IdeaIssue) int { return len(i.Debates) })
	p.out.Agreed = namedFirst(p.out.Agreed, second, func(a api.IdeaAgreement) int { return len(a.By) })
	return nil
}

// namedFirst puts forward what names the idea itself, then what the most have in common.
func namedFirst[T any](list []T, named []bool, weight func(T) int) []T {
	order := make([]int, len(list))
	for i := range list {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		if named[i] != named[j] {
			if named[i] {
				return -1
			}
			return 1
		}
		return cmp.Compare(weight(list[j]), weight(list[i]))
	})
	out := make([]T, 0, len(list))
	for _, i := range order {
		out = append(out, list[i])
	}
	return out
}

// lastStances tells where each camp stands on an issue in the end.
func lastStances(debate uuid.UUID, issue api.LLMIssue) (out []api.IdeaStance) {
	for _, s := range issue.Stances {
		v := api.IdeaStance{DebateId: debate, Camp: s.Camp, Holds: s.Holds, Reason: s.Reason}
		if at := slices.IndexFunc(out, func(o api.IdeaStance) bool { return o.Camp == s.Camp }); at >= 0 {
			out[at] = v
		} else {
			out = append(out, v)
		}
	}
	return out
}

func disputed(stances []api.IdeaStance) bool {
	holds := func(s api.IdeaStance) bool { return s.Holds }
	return slices.ContainsFunc(stances, holds) && slices.ContainsFunc(stances, func(s api.IdeaStance) bool { return !holds(s) })
}

func (p *ideaPage) neighbours() {
	p.out.Neighbours = []api.IdeaNeighbour{}
	for _, o := range p.r.ideas {
		if o == p.i {
			continue
		}
		if both := shared(p.i, o); len(both) > 0 {
			p.out.Neighbours = append(p.out.Neighbours, api.IdeaNeighbour{Id: o.ID, Name: o.names[0].Name, Claims: len(both), Examples: p.examples(both)})
		}
	}
	slices.SortStableFunc(p.out.Neighbours, func(x, y api.IdeaNeighbour) int { return cmp.Compare(y.Claims, x.Claims) })
	p.out.Neighbours = p.out.Neighbours[:min(len(p.out.Neighbours), maxNeighbours)]
}

// examples picks the shortest claims, from as many debates as it can.
func (p *ideaPage) examples(claims []*ideaClaim) []api.IdeaClaim {
	claims = slices.Clone(claims)
	slices.SortStableFunc(claims, func(x, y *ideaClaim) int { return cmp.Compare(len(x.text), len(y.text)) })
	out := []api.IdeaClaim{}
	seen := map[uuid.UUID]bool{}
	for _, again := range []bool{false, true} {
		for _, c := range claims {
			taken := slices.ContainsFunc(out, func(o api.IdeaClaim) bool { return o.Id == c.id })
			if len(out) < maxExamples && !taken && (again || !seen[c.debates[0]]) {
				seen[c.debates[0]] = true
				out = append(out, c.view(c.debates[0]))
			}
		}
	}
	return out
}

// cases gathers the claims by the place that they cite.
func (p *ideaPage) cases() {
	p.out.Cases = []api.IdeaCase{}
	for _, c := range p.r.claims {
		if len(c.places) == 0 {
			continue
		}
		at := 0
		if p.i.starts[c] == nil { // it may name the place only, in a debate about the idea
			if at = slices.IndexFunc(c.debates, func(d uuid.UUID) bool { return p.about[d] }); at < 0 {
				continue
			}
		}
		for _, place := range c.places {
			i := slices.IndexFunc(p.out.Cases, func(o api.IdeaCase) bool { return o.Place == place })
			if i < 0 {
				i = len(p.out.Cases)
				p.out.Cases = append(p.out.Cases, api.IdeaCase{Place: place})
			}
			p.out.Cases[i].Claims = append(p.out.Cases[i].Claims, c.view(c.debates[at]))
		}
	}
	slices.SortStableFunc(p.out.Cases, func(x, y api.IdeaCase) int { return cmp.Compare(len(y.Claims), len(x.Claims)) })
}

// sign tells the camp that wrote each claim shown, and what the fact checker found of it.
func (p *ideaPage) sign(ctx context.Context) error {
	var shown []*api.IdeaClaim
	for i := range p.out.Neighbours {
		for j := range p.out.Neighbours[i].Examples {
			shown = append(shown, &p.out.Neighbours[i].Examples[j])
		}
	}
	for i := range p.out.Cases {
		for j := range p.out.Cases[i].Claims {
			shown = append(shown, &p.out.Cases[i].Claims[j])
		}
	}
	for i := range p.out.Agreed {
		shown = append(shown, &p.out.Agreed[i].Claim)
	}
	first := map[uuid.UUID]uuid.UUID{}
	for _, c := range p.r.claims {
		first[c.id] = c.canonical
	}
	var ids []uuid.UUID
	for _, c := range shown {
		ids = append(ids, first[c.Id])
	}
	rows, err := p.Store.Q.ListLLMClaims(ctx, ids)
	if err != nil {
		return err
	}
	by := map[uuid.UUID]db.ListLLMClaimsRow{}
	for _, r := range rows {
		by[r.CanonicalID] = r
	}
	for _, c := range shown {
		if r, ok := by[first[c.Id]]; ok {
			if c.Camp = pg.StrPtr(r.Camp); c.Camp == nil && r.Role.Valid {
				role := api.LLMRole(r.Role.String)
				c.Role = &role
			}
		}
		if check, ok := p.checks[c.Id]; ok {
			c.Check = &check
		}
	}
	return nil
}
