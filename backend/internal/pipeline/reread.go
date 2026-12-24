package pipeline

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/extraction"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/words"
)

// A post is read again when its author edits it. What did not change in it keeps the decisions
// made before, and what did is told apart: other words for a claim of the debate, a claim that the
// post no longer makes, or a new one. Only that awaits its author.

// Former is the claim of the debate that a claim read in an edited post comes from.
type Former struct {
	Text     string `json:"text"`     // what it says there
	Change   string `json:"change"`   // Reworded, Gone or Back
	Approved bool   `json:"approved"` // by its author, or else somebody answered it before
}

const (
	Reworded = "REWORDED" // the post says it in other words
	Gone     = "GONE"     // the post does not say it any more
	Back     = "BACK"     // the post says it again
)

// Passage is a claim read in a post, as its proposal keeps it.
type Passage struct {
	extraction.Span
	Read   string  `json:"read,omitempty"` // what the rules read, when the claim says it in other words
	Former *Former `json:"former,omitempty"`
}

// said gives the claim as the rules read it.
func (p Passage) said() string {
	if p.Read != "" {
		return p.Read
	}
	return p.CanonicalText
}

// claim is one that a post made before it was edited.
type claim struct {
	db.ListClaimsForPostRow             // as it is now
	places                  []uuid.UUID // where the post says it
	said                    []Passage   // how, when it was last read
	job                     uuid.UUID   // the one that read it
	approved                bool        // by its author
	now                     []extraction.Span
	reworded                bool
}

func (c *claim) withdrawn() bool { return c.Statement.Status == db.EditorialStatusRETRACTED }

// says reports whether the claim has these words, in the post or in the debate.
func (c *claim) says(key string) bool {
	return words.Key(c.Statement.Text) == key || slices.ContainsFunc(c.said, func(p Passage) bool { return words.Key(p.said()) == key })
}

// bond is a link between claims read in a post, whatever its kind.
type bond struct {
	From []string `json:"premise_refs"`
	To   string   `json:"conclusion_ref"`
}

func bondOf(g db.Suggestion) (b bond, err error) {
	if g.Kind == db.SuggestionKindINFERENCE {
		err = json.Unmarshal(g.Payload, &b)
		return b, err
	}
	var r extraction.Relation
	err = json.Unmarshal(g.Payload, &r)
	return bond{[]string{r.FromRef}, r.ToRef}, err
}

// key names a link by the words of its claims.
func (b bond) key(kind db.SuggestionKind, read map[string]string) string {
	from := make([]string, len(b.From))
	for i, ref := range b.From {
		from[i] = read[ref]
	}
	slices.Sort(from)
	return string(kind) + "\n" + strings.Join(from, "\n") + "\n→" + read[b.To]
}

// history is what became of what was read in a post before.
type history struct {
	author  uuid.UUID
	claims  []*claim          // those it makes, or that await its author since it does not
	decided map[string]*claim // by words, whenever it was: nil when its author left them out
	leftOut map[string]bool   // links
}

func readHistory(ctx context.Context, q *db.Queries, c db.Contribution) (*history, error) {
	h := &history{author: c.AuthorID, decided: map[string]*claim{}, leftOut: map[string]bool{}}
	places, err := q.ListOccurrencesOfPost(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListFormerSuggestions(ctx, db.ListFormerSuggestionsParams{ContributionID: c.ID, JobID: c.ExtractionJobID.UUID})
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, o := range places {
		ids = append(ids, o.StatementID)
	}
	for _, g := range rows {
		if g.Kind == db.SuggestionKindSPAN && g.ResultID.Valid {
			ids = append(ids, g.ResultID.UUID)
		}
	}
	claims, err := q.ListClaimsForPost(ctx, db.ListClaimsForPostParams{Post: c.ID, Ids: ids})
	if err != nil {
		return nil, err
	}
	known, current := map[uuid.UUID]*claim{}, map[uuid.UUID]*claim{}
	for _, r := range claims {
		if current[r.Statement.ID] == nil {
			current[r.Statement.ID] = &claim{ListClaimsForPostRow: r, approved: true}
		}
		known[r.VersionID] = current[r.Statement.ID]
	}
	for _, o := range places {
		x := known[o.StatementID]
		x.places = append(x.places, o.ID)
		x.said = append(x.said, Passage{Span: extraction.Span{CanonicalText: o.Quote, Quote: o.Quote}})
		h.follow(x)
	}
	read := map[uuid.UUID]map[string]string{} // the words of each ref, by job
	for _, g := range rows {
		if g.Kind != db.SuggestionKindSPAN {
			continue
		}
		var p Passage
		if err := json.Unmarshal(g.Payload, &p); err != nil {
			return nil, err
		}
		if read[g.JobID] == nil {
			read[g.JobID] = map[string]string{}
		}
		key := words.Key(p.said())
		read[g.JobID][g.Ref] = key
		x := known[g.ResultID.UUID]
		waiting := g.Status == db.SuggestionStatusPENDING || g.Status == db.SuggestionStatusDEFERRED
		switch {
		case p.Answered && p.Implicit: // the post does not say it
		case p.Former != nil && (waiting || p.Former.Change == Gone):
			if x != nil && waiting && p.Former.Change != Back && g.JobID == rows[len(rows)-1].JobID {
				h.follow(x) // its author has not said yet what becomes of it
			}
		case x != nil:
			if x.job != g.JobID {
				x.job, x.said = g.JobID, nil
			}
			x.said, x.approved = append(x.said, p), !waiting
			if !waiting {
				h.decided[key] = x
			}
		case g.Status == db.SuggestionStatusREJECTED:
			h.decided[key] = nil
		}
	}
	for _, g := range rows {
		if g.Kind != db.SuggestionKindINFERENCE && g.Kind != db.SuggestionKindRELATION {
			continue
		}
		b, err := bondOf(g)
		if err != nil {
			return nil, err
		}
		if b.To == "" { // with a claim that the post does not mention
			continue
		}
		h.leftOut[b.key(g.Kind, read[g.JobID])] = g.Status == db.SuggestionStatusREJECTED
	}
	return h, nil
}

func (h *history) follow(x *claim) {
	if !slices.Contains(h.claims, x) {
		h.claims = append(h.claims, x)
	}
}

// fate is what the past of a post says of a claim read in its new text. It is empty for a new one.
type fate struct {
	status db.SuggestionStatus // PENDING when its author has to decide
	claim  *claim              // the one of the debate it is
	former *Former
}

// open reports whether the words are new to the post: they can say what the debate says already.
func (f fate) open() bool { return f.status == "" || f.former != nil && f.former.Change == Reworded }

// passage is the proposal of a claim, with what is known of it.
func (f fate) passage(s extraction.Span) (Passage, decision) {
	p, d := Passage{Span: s, Former: f.former}, decision{status: f.status}
	if f.claim == nil {
		return p, d
	}
	st := f.claim.Statement
	d.result = pg.UUID(st.ID)
	switch {
	case f.open():
		if extraction.Classify(f.claim.said[0].said()) == s.Kind { // or else as its author corrected it
			p.Kind = string(st.Kind)
		}
	case !words.Same(st.Text, s.CanonicalText): // its author worded it otherwise
		p.Read, p.CanonicalText, p.Kind = s.CanonicalText, st.Text, string(st.Kind)
	}
	return p, d
}

// compare tells what became of the claims of a post in its new text. Those it does not name are
// new to the post.
func (h *history) compare(spans []extraction.Span, answered uuid.NullUUID, r debateReader) map[string]fate {
	out := map[string]fate{}
	var fresh []extraction.Span
	for _, s := range spans {
		if s.Answered && s.Implicit {
			continue // the post does not say it
		}
		key := words.Key(s.CanonicalText)
		same := func(x *claim) bool { return x.says(key) || s.Answered && x.Statement.ID == answered.UUID }
		x, seen := h.decided[key]
		if i := slices.IndexFunc(h.claims, same); i >= 0 {
			x = h.claims[i]
		} else if seen && x == nil {
			out[s.Ref] = fate{status: db.SuggestionStatusREJECTED}
			continue
		} else if !seen || !same(x) || x.withdrawn() && (!x.Own || x.Statement.CreatedBy != pg.UUID(h.author)) {
			fresh = append(fresh, s)
			continue
		} else if x.withdrawn() {
			out[s.Ref] = fate{db.SuggestionStatusPENDING, x, &Former{x.Statement.Text, Back, true}}
			continue
		}
		h.follow(x)
		x.now = append(x.now, s)
		f := fate{status: db.SuggestionStatusACCEPTED, claim: x}
		if !x.approved {
			f.status = db.SuggestionStatusPENDING
		}
		out[s.Ref] = f
	}

	type pair struct {
		claim *claim
		span  extraction.Span
		alike float64
	}
	var pairs []pair
	for _, x := range h.claims {
		if len(x.now) > 0 || !x.Own || x.Repeated || x.withdrawn() {
			continue
		}
		for _, s := range fresh {
			best := 0.0
			for _, p := range x.said {
				best = max(best, r.alike(p.said(), p.Quote, s), r.alike(x.Statement.Text, p.Quote, s))
			}
			if best > 0.5 {
				pairs = append(pairs, pair{x, s, best})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		switch {
		case a.alike > b.alike:
			return -1
		case a.alike < b.alike:
			return 1
		}
		return 0
	})
	for _, p := range pairs {
		if _, taken := out[p.span.Ref]; taken || p.claim.reworded || p.span.Answered {
			continue
		}
		p.claim.reworded = true
		out[p.span.Ref] = fate{db.SuggestionStatusPENDING, p.claim, &Former{p.claim.Statement.Text, Reworded, p.claim.approved}}
	}
	return out
}

// stays reports whether a claim stays in the debate when its post does not say it any more, without
// asking its author: something else holds it.
func (c *claim) stays() bool { return c.approved && c.Held }

// farewell is the proposal to withdraw a claim that its post does not say any more.
func (c *claim) farewell(ref string) (Passage, decision) {
	d := decision{result: pg.UUID(c.Statement.ID)}
	if c.stays() {
		d.status = db.SuggestionStatusACCEPTED
	}
	return Passage{Span: extraction.Span{Ref: ref, Implicit: true, Kind: string(c.Statement.Kind), Confidence: 1, CanonicalText: c.Statement.Text},
		Former: &Former{c.Statement.Text, Gone, c.approved}}, d
}

// leaving are the claims that the debate has in other words soon, or not at all: nothing in the new
// text is the same as them, or against them.
func (h *history) leaving() map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, x := range h.claims {
		out[x.Statement.ID] = x.reworded || x.Own && len(x.now) == 0 && !x.stays()
	}
	return out
}

// gone lists the claims made in a post that its new text does not say any more.
func (h *history) gone() []*claim {
	var out []*claim
	for _, x := range h.claims {
		if len(x.now) == 0 && !x.reworded && x.Own && !x.withdrawn() {
			out = append(out, x)
		}
	}
	return out
}

// move puts the passages of the claims of a post where its new text says them, and takes off
// those that it does not say.
func (h *history) move(ctx context.Context, q *db.Queries, c db.Contribution) error {
	text := []rune(c.Text)
	for _, x := range h.claims {
		for i, s := range x.now {
			var err error
			start, end, quote := int32(*s.Start), int32(*s.End), string(text[*s.Start:*s.End])
			if i < len(x.places) {
				err = q.MoveOccurrence(ctx, db.MoveOccurrenceParams{ID: x.places[i], SpanStart: start, SpanEnd: end, Quote: quote})
			} else {
				err = q.CreateOccurrence(ctx, db.CreateOccurrenceParams{ID: uuid.New(), ContributionID: c.ID, StatementID: x.Statement.ID,
					SpanStart: start, SpanEnd: end, Quote: quote, CreatedBy: pg.UUID(c.AuthorID)})
			}
			if err != nil {
				return err
			}
		}
		for i := len(x.now); i < len(x.places); i++ {
			if err := q.DeleteOccurrence(ctx, x.places[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

// links are those of a post that was edited: in the debate, where its claims are now, and in its
// new text.
type links struct {
	past   *history
	debate *snapshot.Snapshot // nil when the post made nothing before
	same   func(a, b string) bool
	made   map[string]bool // by the post
	refs   []string
	fates  map[string]fate
	claims map[string]string // of the debate, by ref
	words  map[string]string // of each ref
	read   []bond
	found  map[string]bool // in the new text too
}

func (h *history) links(ctx context.Context, q *db.Queries, c db.Contribution, spans []extraction.Span, answered uuid.NullUUID, fates map[string]fate) (*links, error) {
	l := &links{past: h, fates: fates, made: map[string]bool{}, claims: map[string]string{}, words: map[string]string{}, found: map[string]bool{}}
	if len(h.claims) == 0 && len(fates) == 0 {
		return l, nil
	}
	rows, err := q.ListLinksOfPost(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		l.made[r.ID.String()] = true
	}
	if l.debate, err = store.LoadSnapshot(ctx, q, c.DebateID); err != nil {
		return nil, err
	}
	find := argumentation.Finder(l.debate)
	l.same = func(a, b string) bool { return a == b || find(a) != "" && find(a) == find(b) }
	for _, s := range spans {
		l.refs, l.words[s.Ref] = append(l.refs, s.Ref), words.Key(s.CanonicalText)
		if f := fates[s.Ref]; f.claim != nil {
			l.claims[s.Ref] = f.claim.Statement.ID.String()
		} else if s.Answered && answered.Valid {
			l.claims[s.Ref] = answered.UUID.String()
		}
	}
	return l, nil
}

func standing(status string) bool { return status != "REJECTED" && status != "RETRACTED" }

// decide tells what the past of the post says of a link read in its new text, without the claims
// its author left out.
func (l *links) decide(kind db.SuggestionKind, b bond) (bond, decision) {
	if l.debate == nil {
		return b, decision{}
	}
	left := func(ref string) bool { // the one answered is there even when the post does not say it
		return ref != extraction.AnsweredRef && l.fates[ref].status == db.SuggestionStatusREJECTED
	}
	from := slices.DeleteFunc(slices.Clone(b.From), left)
	if len(from) == 0 || left(b.To) {
		return b, decision{status: db.SuggestionStatusREJECTED}
	}
	b.From = from
	l.read = append(l.read, b)
	for _, ref := range append([]string{b.To}, from...) {
		if l.claims[ref] == "" || l.fates[ref].status == db.SuggestionStatusPENDING {
			return b, decision{}
		}
	}
	if id := l.find(kind, b); id != "" {
		l.found[id] = true
		return b, decision{status: db.SuggestionStatusACCEPTED, result: pg.UUID(uuid.MustParse(id))}
	}
	if l.past.leftOut[b.key(kind, l.words)] {
		return b, decision{status: db.SuggestionStatusREJECTED}
	}
	return b, decision{}
}

// find gives the link of the debate between the same claims. One that the post made is known even
// if it was refused or withdrawn since.
func (l *links) find(kind db.SuggestionKind, b bond) string {
	is := func(id string, ref string) bool { return l.same(id, l.claims[ref]) }
	if kind == db.SuggestionKindINFERENCE {
		for _, x := range l.debate.Inferences {
			if (standing(x.Status) || l.made[x.ID]) && is(x.ConclusionID, b.To) && len(x.Premises) == len(b.From) &&
				!slices.ContainsFunc(b.From, func(ref string) bool {
					return !slices.ContainsFunc(x.Premises, func(p string) bool { return is(p, ref) })
				}) {
				return x.ID
			}
		}
		return ""
	}
	for _, x := range l.debate.Conflicts {
		if (standing(x.Status) || l.made[x.ID]) && x.SourceStatementID != "" && x.TargetStatementID != "" && is(x.SourceStatementID, b.From[0]) && is(x.TargetStatementID, b.To) {
			return x.ID
		}
	}
	return ""
}

// madeLink is a link that a post keeps though its new text does not tell it.
type madeLink struct {
	bond
	id, scheme string // no scheme: an objection
}

func (m madeLink) proposal(ref string) (db.SuggestionKind, any) {
	if m.scheme == "" {
		return db.SuggestionKindRELATION, extraction.Relation{Ref: ref, FromRef: m.From[0], ToRef: m.To, Kind: "REBUT", Confidence: 1}
	}
	return db.SuggestionKindINFERENCE, extraction.Inference{Ref: ref, Scheme: m.scheme, PremiseRefs: m.From, ConclusionRef: m.To, Confidence: 1}
}

// kept lists the links between claims that the new text still says, or with the one it answers,
// when it says nothing else of them: their author chose them.
func (l *links) kept() []madeLink {
	if l.debate == nil {
		return nil
	}
	var out []madeLink
	add := func(id, status, scheme, to string, from ...string) {
		if !l.made[id] || !standing(status) || l.found[id] {
			return
		}
		m := madeLink{id: id, scheme: scheme}
		ends := make([]string, 0, len(from)+1)
		for _, end := range append([]string{to}, from...) {
			i := slices.IndexFunc(l.refs, func(ref string) bool { return l.claims[ref] != "" && l.same(l.claims[ref], end) })
			if i < 0 {
				return
			}
			ends = append(ends, l.refs[i])
		}
		m.To, m.From = ends[0], ends[1:]
		for _, r := range l.read {
			for _, f := range m.From {
				if r.To == m.To && slices.Contains(r.From, f) || r.To == f && slices.Contains(r.From, m.To) {
					return
				}
			}
		}
		out = append(out, m)
	}
	for _, x := range l.debate.Inferences {
		add(x.ID, x.Status, x.Scheme, x.ConclusionID, x.Premises...)
	}
	for _, x := range l.debate.Conflicts {
		if x.SourceStatementID != "" && x.TargetStatementID != "" {
			add(x.ID, x.Status, "", x.TargetStatementID, x.SourceStatementID)
		}
	}
	return out
}
