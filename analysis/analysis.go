// Package analysis reads French and English sentences with dictionaries and rules, compares them, and
// finds which statements of a graph a new text talks about. No language model, no machine
// learning, no network, no database.
package analysis

import (
	"regexp"
	"slices"
	"strings"

	"elenchi/analysis/argument"
	"elenchi/analysis/concept"
	"elenchi/analysis/deduce"
	"elenchi/analysis/frame"
	"elenchi/analysis/lexicon"
	"elenchi/analysis/match"
	"elenchi/analysis/question"
	"elenchi/analysis/shift"
)

// Analyzer is safe for concurrent use.
type Analyzer struct {
	lexicon   *lexicon.Lexicon
	graph     *concept.Graph
	parser    parser
	questions *question.Reader
	posts     *argument.Reader // breaks posts down
}

// parser is the grammar of one language. The frames it gives do not depend on the language.
type parser interface {
	Parse(text string) []frame.Clause
	HasVerb(text string) bool
	Resolve(before, claim string) string
	Words(text string) []frame.Word
}

// New builds an analyzer from a word lexicon and a concept graph.
func New(lex *lexicon.Lexicon, g *concept.Graph) *Analyzer {
	p := frame.NewParser(lex, g)
	return &Analyzer{lexicon: lex, graph: g, parser: p, questions: question.French(lex, p.HasVerb), posts: argument.French(p.HasVerb)}
}

// French uses the embedded dictionaries, plus optional extra vocabulary such as that of a debate.
func French(extra ...concept.Dictionary) (*Analyzer, error) {
	lex, err := lexicon.French()
	if err != nil {
		return nil, err
	}
	g, err := concept.French()
	if err != nil {
		return nil, err
	}
	for _, d := range extra {
		if g, err = g.With(d); err != nil {
			return nil, err
		}
	}
	return New(lex, g), nil
}

// English reads English. Only Repeats is good enough to be shown: Find is wrong too often, and the
// reasons are still given in French.
func English(extra ...concept.Dictionary) (*Analyzer, error) {
	lex, err := lexicon.English()
	if err != nil {
		return nil, err
	}
	g, err := concept.English()
	if err != nil {
		return nil, err
	}
	for _, d := range extra {
		if g, err = g.With(d); err != nil {
			return nil, err
		}
	}
	return &Analyzer{lexicon: lex, graph: g, parser: frame.NewEnglish(lex, g), posts: argument.English()}, nil
}

// Parse splits a text into clauses and gives the structure of each.
func (a *Analyzer) Parse(text string) []frame.Clause { return a.parser.Parse(text) }

// Read breaks a post down into claims, with their reasons and objections.
func (a *Analyzer) Read(text string) argument.Breakdown {
	return a.settle(a.posts.Read(text))
}

// Reply breaks down a text that answers a claim, which comes first in the result.
func (a *Analyzer) Reply(text, answered string) argument.Breakdown {
	r := *a.posts
	r.Echo = func(said, claim string) (same, contrary bool) {
		v := a.Compare(said, claim).Verdict
		return v == match.Same, v == match.Opposite
	}
	return a.settle(r.Reply(text, answered))
}

// Answered tells which of several claims a text answers: the one it quotes or reports, one that
// it repeats or contradicts, or else the one that shares most words with it. It is -1 when
// nothing tells.
func (a *Analyzer) Answered(text string, claims []string) int {
	return a.posts.Answered(text, claims, func(said, claim string) bool {
		v := a.Compare(said, claim).Verdict
		return v == match.Same || v == match.Opposite
	})
}

// settle names what pronouns stand for and joins the claims made twice in other words.
func (a *Analyzer) settle(b argument.Breakdown) argument.Breakdown {
	for i := 1; i < len(b.Claims); i++ {
		if b.Claims[i].Reported == b.Claims[i-1].Reported || b.Claims[i-1].Answered {
			c := &b.Claims[i]
			text := a.parser.Resolve(b.Claims[i-1].Text, c.Text)
			c.Text, c.Resolved = text, text != c.Text
		}
	}
	frames := make([]*frame.Frame, len(b.Claims))
	for i, c := range b.Claims {
		if cs := a.Parse(c.Text); len(cs) == 1 { // several clauses: the same first one is not enough
			frames[i] = cs[0].Frame
		}
	}
	return b.Merge(func(i, j int) bool { return match.Compare(a.graph, frames[i], frames[j]).Verdict == match.Same })
}

// Answers lists the answers a question names: "Faut-il fermer le centre ?" gives "Il faut
// fermer le centre".
func (a *Analyzer) Answers(q string) []string {
	if a.questions == nil {
		return question.English(q)
	}
	return a.questions.Answers(q)
}

// Compare links two sentences. With several clauses, the strongest link wins.
func (a *Analyzer) Compare(s, t string) match.Result {
	best := match.Result{Verdict: match.None}
	cs, ct := a.Parse(s), a.Parse(t)
	for _, x := range cs {
		for _, y := range ct {
			if r := match.Compare(a.graph, x.Frame, y.Frame); rank(r.Verdict) < rank(best.Verdict) || len(best.Reasons) == 0 && r.Verdict == best.Verdict {
				best = r
			}
		}
	}
	return partly(best, len(cs) != len(ct))
}

// partly turns "the same" into "more specific" when one side also says something else.
func partly(r match.Result, more bool) match.Result {
	if more && r.Verdict == match.Same {
		return match.Result{Verdict: match.Refines, Reasons: append(r.Reasons, "l'une dit aussi autre chose")}
	}
	return r
}

// Keys returns the index keys of a text, for a candidate search in a database.
func (a *Analyzer) Keys(text string) []string { return a.keys(a.Parse(text)) }

func (a *Analyzer) keys(clauses []frame.Clause) []string {
	var ks []string
	for _, c := range clauses {
		ks = append(ks, match.Keys(a.graph, c.Frame)...)
	}
	slices.Sort(ks)
	return slices.Compact(ks)
}

// Statement is a node of the graph to search.
type Statement struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Link ties a passage of a text to a statement.
type Link struct {
	Passage   frame.Clause `json:"passage"`
	Statement Statement    `json:"statement"`
	match.Result
}

// Find returns the statements a text restates, refines or contradicts, passage by passage.
func (a *Analyzer) Find(text string, statements []Statement) []Link {
	return a.Index(statements).Find(text)
}

// Index holds statements already analysed, to search them for several texts.
type Index struct {
	a          *Analyzer
	statements []Statement
	parsed     [][]frame.Clause
}

// Index analyses statements once.
func (a *Analyzer) Index(statements []Statement) *Index {
	ix := &Index{a, statements, make([][]frame.Clause, len(statements))}
	for i, s := range statements {
		ix.parsed[i] = a.Parse(s.Text)
	}
	return ix
}

// Find is Analyzer.Find on these statements.
func (ix *Index) Find(text string) []Link {
	links := []Link{}
	for _, passage := range ix.a.Parse(text) {
		from := len(links)
		for i, s := range ix.statements {
			best := match.Result{Verdict: match.None}
			for _, c := range ix.parsed[i] {
				if r := match.Compare(ix.a.graph, passage.Frame, c.Frame); rank(r.Verdict) < rank(best.Verdict) {
					best = r
				}
			}
			best = partly(best, len(ix.parsed[i]) > 1)
			if best.Verdict.Linked() {
				links = append(links, Link{passage, s, best})
			}
		}
		slices.SortStableFunc(links[from:], func(x, y Link) int { return rank(x.Verdict) - rank(y.Verdict) })
	}
	return links
}

// Repeat is a statement that says the same thing as an earlier one.
type Repeat struct {
	Of, By  Statement
	Reasons []string
}

// maxAlike bounds how many statements about the same things one is compared with.
const maxAlike = 20

// Repeats lists the statements that say the same thing as an earlier one, whatever their words.
// Every clause must be fully understood and find its equal: one word left out may change
// everything. Statements without the same keys are not compared, since they cannot be the same.
// "I support this proposal" is left out: two texts that say so may point to two proposals.
func (a *Analyzer) Repeats(statements []Statement) []Repeat {
	type read struct {
		Statement
		clauses []frame.Clause
	}
	alike := map[string][]read{}
	repeats := []Repeat{}
	for _, s := range statements {
		r := read{s, a.Parse(s.Text)}
		if len(r.clauses) == 0 || slices.ContainsFunc(r.clauses, func(c frame.Clause) bool { return c.Frame == nil || len(c.Unread) > 0 }) {
			continue
		}
		if !slices.ContainsFunc(r.clauses, func(c frame.Clause) bool { return !points(c.Frame) }) {
			continue
		}
		key := strings.Join(append(a.keys(r.clauses), codes.FindAllString(strings.ToLower(s.Text), -1)...), " ")
		earlier := alike[key]
		for _, e := range earlier[:min(len(earlier), maxAlike)] {
			if reasons, ok := a.equal(e.clauses, r.clauses); ok {
				repeats = append(repeats, Repeat{Of: e.Statement, By: s, Reasons: reasons})
			}
		}
		alike[key] = append(earlier, r)
	}
	return repeats
}

// codes are the names that end with a signed figure, which the grammars read without it: "GMT+1".
var codes = regexp.MustCompile(`\pL+[-+−]\d+`)

// points tells whether a clause only takes a stance on an idea that it does not name.
func points(f *frame.Frame) bool {
	return f.Process == "soutien" && f.Theme != nil && f.Theme.Concept == "idee" && f.Theme.Of == nil && len(f.Theme.Mods) == 0 &&
		f.Cause == nil && len(f.Rest) == 0
}

// equal tells whether two texts say the same things, in any order, and why.
func (a *Analyzer) equal(s, t []frame.Clause) (reasons []string, ok bool) {
	if len(s) != len(t) {
		return nil, false
	}
	left := slices.Clone(t)
	for _, x := range s {
		i := slices.IndexFunc(left, func(y frame.Clause) bool {
			r := match.Compare(a.graph, x.Frame, y.Frame)
			if r.Verdict == match.Same {
				reasons = append(reasons, r.Reasons...)
			}
			return r.Verdict == match.Same
		})
		if i < 0 {
			return nil, false
		}
		left = slices.Delete(left, i, i+1)
	}
	return reasons, true
}

// Deduce returns what follows from statements and none of them says.
func (a *Analyzer) Deduce(statements []Statement) []*deduce.Conclusion {
	var facts []deduce.Fact
	for _, s := range statements {
		facts = append(facts, a.facts(s)...)
	}
	return deduce.Deduce(a.graph, facts)
}

// facts gives the clauses of a statement, or none when one was not understood: it may be a
// condition for the rest.
func (a *Analyzer) facts(s Statement) []deduce.Fact {
	var facts []deduce.Fact
	for _, c := range a.Parse(s.Text) {
		if c.Frame == nil {
			return nil
		}
		facts = append(facts, deduce.Fact{ID: s.ID, Text: c.Text, Frame: c.Frame, Unread: c.Unread, Subject: c.Subject, Predicate: c.Predicate})
	}
	return facts
}

func rank(v match.Verdict) int {
	return slices.Index([]match.Verdict{match.Same, match.Opposite, match.Quantity, match.Refines, match.Related, match.None}, v)
}

// Shifts tells how a claim moved from one wording to the next: a new condition, or a limit that it admits.
// It is empty when its words do not tell.
func (a *Analyzer) Shifts(before, after string) []shift.Shift {
	return shift.Compare(a.lexicon, before, after)
}
