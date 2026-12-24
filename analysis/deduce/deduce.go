// Package deduce draws new statements from the stated ones, by rules. Each conclusion keeps
// the statements it rests on and the steps taken, so that it falls with any of them. Nothing
// is concluded from what the dictionary says a thing causes or is used for: only "is a kind
// of" and "is part of" are trusted.
package deduce

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"elenchi/analysis/concept"
	"elenchi/analysis/frame"
	"elenchi/analysis/match"
)

// maxSteps bounds how many rules follow one another: each may add an error.
const maxSteps = 3

// maxKinds bounds the kinds or parts listed for one ban. Beyond, only those the debate
// speaks of are kept: nobody needs every country of Europe.
const maxKinds = 3

// Fact is a clause of a statement, with its structure.
type Fact struct {
	ID    string
	Text  string
	Frame *frame.Frame
	// Unread are the words the frame does not account for. Nothing is drawn from such a fact.
	Unread []string
	// Subject and Predicate are the two halves of a plain clause, to word conclusions.
	Subject, Predicate string
}

// Strength says how far a conclusion can be trusted when its facts are true.
type Strength string

const (
	Sure   Strength = "sure"   // follows from "is a kind of" or "is part of"
	Likely Strength = "likely" // chains causes stated in the debate, other things being equal
)

// Conclusion is a deduced statement.
type Conclusion struct {
	// Key names the conclusion whatever its wording, to remember what people said of it.
	Key      string       `json:"key"`
	Text     string       `json:"text"`
	Strength Strength     `json:"strength"`
	From     []string     `json:"from"`  // ids of the statements it rests on
	Steps    []string     `json:"steps"` // the reasoning, in French
	Frame    *frame.Frame `json:"frame"`
	// Proposals lists the stated demands that would bring this about.
	Proposals []string `json:"proposals,omitempty"`
	// Against lists the statements it contradicts.
	Against []Contradiction `json:"against,omitempty"`
	// Disputed lists the statements that contradict what it rests on.
	Disputed []Contradiction `json:"disputed,omitempty"`

	subject, predicate string // the words of the facts it comes from
	whole              string // the ban it narrows
	added              []string
}

// Contradiction is a stated claim that goes against another.
type Contradiction struct {
	ID      string        `json:"id"`
	Of      string        `json:"of,omitempty"` // the statement it disputes
	Verdict match.Verdict `json:"verdict"`
	Reasons []string      `json:"reasons"`
}

type engine struct {
	g     *concept.Graph
	kinds map[string][]string // direct kinds of a concept
	parts map[string][]string // direct parts of a place
	facts []Fact
	out   []*Conclusion
	seen  map[string]bool
	named map[string]bool // concepts the facts speak of
}

// Deduce returns what follows from the facts and is not already among them.
func Deduce(g *concept.Graph, facts []Fact) []*Conclusion {
	e := &engine{g: g, kinds: map[string][]string{}, parts: map[string][]string{}, facts: facts, seen: map[string]bool{}, named: map[string]bool{}}
	for _, f := range facts {
		for _, id := range f.Frame.Concepts() {
			e.named[id] = true
		}
	}
	for _, c := range g.Dictionary().Concepts {
		for _, p := range c.Broader {
			e.kinds[p] = append(e.kinds[p], c.ID)
		}
		for _, p := range c.PartOf {
			e.parts[p] = append(e.parts[p], c.ID)
		}
	}
	known := []*Conclusion{} // stated facts first, then what they give
	for _, f := range facts {
		if len(f.Unread) == 0 && clear(f.Frame) {
			known = append(known, &Conclusion{Text: f.Text, Strength: Sure, From: []string{f.ID}, Frame: f.Frame,
				subject: f.Subject, predicate: f.Predicate, whole: f.Text})
		}
	}
	for from := 0; from < len(known); {
		to := len(known)
		for i := from; i < to; i++ {
			if len(known[i].Steps) >= maxSteps {
				continue
			}
			next := e.alone(known[i])
			for j := 0; j < to; j++ {
				if j == i {
					continue
				}
				next = append(next, e.chain(known[i], known[j])...)
				if j < from { // later pairs come up again with i and j exchanged
					next = append(next, e.chain(known[j], known[i])...)
				}
			}
			for _, c := range next {
				if len(c.Steps) <= maxSteps && e.add(c) {
					known = append(known, c)
				}
			}
		}
		from = to
	}
	for _, c := range e.out {
		e.proposals(c)
		e.contradictions(c)
	}
	return e.out
}

// add keeps a conclusion unless it is stated, or was reached in fewer steps.
func (e *engine) add(c *Conclusion) bool {
	key := c.Frame.String()
	if e.seen[key] {
		return false
	}
	e.seen[key] = true
	for _, f := range e.facts {
		if match.Compare(e.g, c.Frame, f.Frame).Verdict == match.Same {
			return false
		}
	}
	c.Key, c.Text = key, e.wording(c)
	slices.Sort(c.From)
	c.From = slices.Compact(c.From)
	e.out = append(e.out, c)
	return true
}

// limits are the complements that only say when, where or how much. A conclusion keeps them.
// Any other may change what is claimed: "sans", "plus … que", "qui …".
var limits = []string{"dans", "en", "depuis", "pendant", "après", "avant", "quand"}

// clear reports whether a frame can be reasoned with. Words unknown to the dictionary are
// fine: they only equal themselves.
func clear(f *frame.Frame) bool {
	if f == nil || f.Negated || f.Modality != "" && f.Modality != "norme" || f.Theme == nil && f.Place == nil {
		return false
	}
	for k := range f.Rest {
		if !slices.Contains(limits, k) {
			return false
		}
	}
	return !slices.ContainsFunc(f.Roles(), func(r frame.Role) bool {
		return r.Arg != nil && r.Arg.Frame != nil && !clear(r.Arg.Frame) && !bare(r.Arg.Frame)
	})
}

// bare is an action without complements: "fumer".
func bare(f *frame.Frame) bool {
	return !f.Negated && f.Modality == "" && len(f.Rest) == 0 && !slices.ContainsFunc(f.Roles(), func(r frame.Role) bool { return r.Arg != nil })
}

// name is the concept of a participant that nothing specifies, or "".
func name(a *frame.Arg) string {
	if a == nil || a.Frame != nil || a.And != nil || a.Of != nil || len(a.Mods) > 0 {
		return ""
	}
	return a.Concept
}

// thing names a participant with all that specifies it, amounts aside, or is "" for an action.
func thing(a *frame.Arg) string {
	if a == nil || a.Frame != nil || a.And != nil {
		return ""
	}
	b := *a
	b.Quantity = nil
	return b.String()
}

func arg(id string) *frame.Arg { return &frame.Arg{Concept: id} }

// alone applies the rules that need one fact and the dictionary.
func (e *engine) alone(c *Conclusion) []*Conclusion {
	var out []*Conclusion
	derive := func(f frame.Frame, added, step string, a ...any) {
		out = append(out, &Conclusion{Strength: c.Strength, From: slices.Clone(c.From), Frame: &f, subject: c.subject, whole: c.whole,
			added: append(slices.Clone(c.added), added), Steps: append(slices.Clone(c.Steps), fmt.Sprintf(step, a...))})
	}
	f := c.Frame
	switch {
	// A ban on a whole kind, or in a whole place, covers each of its kinds or parts. An
	// opening does not: "la musique ouvre la France au monde" says nothing of each town.
	case f.Process == "acces" && f.Direction < 0 && (f.Theme == nil || f.Theme.Quantity == nil):
		for _, k := range e.notable(e.kinds[name(f.Theme)]) {
			d := *f
			d.Theme = arg(k)
			derive(d, k, "« %s » est une sorte de « %s »", e.label(k), e.label(name(f.Theme)))
		}
		for _, p := range e.notable(e.parts[name(f.Place)]) {
			d := *f
			d.Place = arg(p)
			derive(d, p, "« %s » fait partie de « %s »", e.label(p), e.label(name(f.Place)))
		}
	// A source of one kind of thing is a source of that thing, no longer the main one.
	case f.Process == "origine" && f.Direction > 0 && f.Modality == "" && name(f.Theme) != "" && f.Cause != nil:
		for _, p := range e.broader(name(f.Theme)) {
			d := *f
			d.Theme, d.Main, d.Extent = arg(p), false, nil
			derive(d, p, "« %s » est une sorte de « %s »", e.label(f.Theme.Concept), e.label(p))
		}
	}
	return out
}

// notable leaves out the kinds or parts nobody mentions when there are many.
func (e *engine) notable(ids []string) []string {
	if len(ids) <= maxKinds {
		return ids
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !e.named[id] })
}

// chain joins "x changes a thing" to "that thing causes y".
func (e *engine) chain(first, second *Conclusion) []*Conclusion {
	a, b := first.Frame, second.Frame
	if a.Process != "quantite" || a.Modality != "" || b.Modality != "" || a.Cause == nil || b.Cause == nil || thing(a.Theme) == "" || len(a.Rest) > 0 {
		return nil
	}
	d := *b
	d.Cause, d.Main, d.Extent = a.Cause, false, nil
	if d.Theme != nil && d.Theme.Quantity != nil {
		t := *d.Theme
		t.Quantity = nil
		d.Theme = &t
	}
	var assumes string
	if cause := b.Cause.Frame; cause != nil { // "moins de NO2 améliore la santé"
		if cause.Process != "quantite" || cause.Direction != a.Direction || cause.Cause != nil || !e.covers(a.Theme, cause.Theme) || !e.samePlace(a.Place, cause.Place) {
			return nil
		}
	} else { // "le trafic est une source de NO2"
		switch {
		case b.Process == "origine" && b.Direction > 0:
			d.Process, d.Direction = "quantite", a.Direction
		case b.Process == "quantite":
			d.Direction = a.Direction * b.Direction
		default:
			return nil
		}
		x, source := name(a.Theme), name(b.Cause)
		switch {
		case thing(a.Theme) == thing(b.Cause):
		case x != "" && source != "" && slices.Contains(e.broader(source), x):
			assumes = fmt.Sprintf(" (en comprenant « %s » comme « %s »)", e.label(x), e.label(source))
		default:
			return nil
		}
		if !e.samePlace(a.Place, b.Place) {
			return nil
		}
	}
	if d.Place == nil {
		d.Place = a.Place
	}
	if d.Theme == nil || a.Cause.String() == d.Theme.String() { // back where it started
		return nil
	}
	steps := append(slices.Clone(first.Steps), second.Steps...)
	predicate := ""
	if b.Cause.Frame != nil && singular(first.subject) && singular(second.subject) {
		predicate = second.predicate
	}
	return []*Conclusion{{Strength: Likely, subject: first.subject, predicate: predicate, From: append(slices.Clone(first.From), second.From...), Frame: &d,
		Steps: append(steps, fmt.Sprintf("la première cause agit sur la seconde : « %s »%s", e.noun(a.Theme), assumes))}}
}

// covers reports whether a is b, or a kind of b. Parts are left out.
func (e *engine) covers(a, b *frame.Arg) bool {
	if thing(a) != "" && thing(a) == thing(b) {
		return true
	}
	x, y := name(a), name(b)
	kinds := []string{x}
	for i := 0; i < len(kinds); i++ {
		kinds = append(kinds, e.broader(kinds[i])...) // the graph has no circles
	}
	return x != "" && slices.Contains(kinds, y)
}

func (e *engine) broader(id string) []string {
	if c := e.g.Concept(id); c != nil {
		return c.Broader
	}
	return nil
}

func (e *engine) samePlace(a, b *frame.Arg) bool {
	return a == nil || b == nil || name(a) != "" && name(a) == name(b)
}

// proposals finds the demands for the very action a conclusion gives as a cause.
func (e *engine) proposals(c *Conclusion) {
	if c.Frame.Cause == nil {
		return
	}
	for _, f := range e.facts {
		if f.Frame == nil || f.Frame.Modality != "norme" || slices.Contains(c.Proposals, f.ID) {
			continue
		}
		action := *f.Frame
		action.Modality = ""
		cause := c.Frame.Cause
		wanted := action.Process == "quantite" && action.Direction > 0 && !action.Negated && action.Theme != nil &&
			cause.Frame == nil && name(action.Theme) == cause.Concept // "il faut un péage", "le péage réduit …"
		if wanted || cause.Frame != nil && match.Compare(e.g, &action, cause.Frame).Verdict == match.Same {
			c.Proposals = append(c.Proposals, f.ID)
		}
	}
}

func (e *engine) contradictions(c *Conclusion) {
	for _, f := range e.facts {
		if slices.Contains(c.From, f.ID) {
			continue
		}
		if x, ok := e.contrary(c.Frame, f); ok {
			c.Against = append(c.Against, x)
		}
		for _, from := range e.facts {
			if x, ok := e.contrary(from.Frame, f); ok && slices.Contains(c.From, from.ID) {
				x.Of = from.ID
				c.Disputed = append(c.Disputed, x)
			}
		}
	}
}

func (e *engine) contrary(a *frame.Frame, f Fact) (Contradiction, bool) {
	r := match.Compare(e.g, a, f.Frame)
	return Contradiction{ID: f.ID, Verdict: r.Verdict, Reasons: r.Reasons}, r.Verdict == match.Opposite || r.Verdict == match.Quantity
}

func (e *engine) label(id string) string {
	if c := e.g.Concept(id); c != nil && len(c.Labels) > 0 {
		return c.Labels[0]
	}
	return strings.TrimPrefix(id, "~")
}

// noun writes a participant that is not an action.
func (e *engine) noun(a *frame.Arg) string {
	if a.And != nil {
		var parts []string
		for _, b := range a.And {
			parts = append(parts, e.noun(b))
		}
		if a.Or {
			return strings.Join(parts, " ou ")
		}
		return strings.Join(parts, " et ")
	}
	s := e.label(a.Concept)
	for _, m := range a.Mods {
		if prep, of, ok := strings.Cut(m, ":"); ok {
			s += " " + prep + " " + e.label(of)
		} else {
			s += " " + e.label(m)
		}
	}
	if a.Of != nil && a.Of.Frame == nil {
		s += " de " + e.noun(a.Of)
	} else if a.Of != nil {
		s += " de " + e.sentence(a.Of.Frame)
	}
	return s
}

// singular reports whether a subject takes a verb in the singular.
func singular(subject string) bool {
	first, _, _ := strings.Cut(strings.ToLower(subject), " ")
	if strings.Contains(subject, " et ") {
		return false
	}
	return strings.HasPrefix(first, "l'") || strings.HasPrefix(first, "l’") || strings.HasSuffix(first, "er") || strings.HasSuffix(first, "ir") || strings.HasSuffix(first, "re") ||
		slices.Contains([]string{"le", "la", "un", "une", "ce", "cet", "cette", "notre"}, first)
}

// wording puts a conclusion in the words of its facts where it can: "fermer le centre aux
// voitures" and "améliore la santé des habitants". People edit it before publishing it.
func (e *engine) wording(c *Conclusion) string {
	f := c.Frame
	switch {
	case f.Process == "acces" && c.whole != "" && len(c.added) > 0:
		var names []string
		for _, id := range c.added {
			names = append(names, e.label(id))
		}
		return c.whole + ", y compris : " + strings.Join(names, ", ")
	case c.subject == "":
	case c.predicate != "":
		return c.subject + " " + c.predicate
	case f.Process == "origine" && f.Theme != nil:
		is := " est une source "
		if !singular(c.subject) {
			is = " sont une source "
		}
		return c.subject + is + of(e.noun(f.Theme)) + e.where(f)
	case (f.Process == "quantite" || f.Process == "etat-de-sante") && f.Theme != nil && f.Theme.Frame == nil:
		does := " entraîne "
		if !singular(c.subject) {
			does = " entraînent "
		}
		switch {
		case f.Process == "etat-de-sante" && f.Direction > 0:
			does += "une meilleure santé (" + e.noun(f.Theme) + ")"
		case f.Process == "etat-de-sante":
			does += "une moins bonne santé (" + e.noun(f.Theme) + ")"
		case f.Direction > 0:
			does += "plus " + of(e.noun(f.Theme))
		default:
			does += "moins " + of(e.noun(f.Theme))
		}
		return c.subject + does + e.where(f)
	}
	return e.sentence(f)
}

// where adds a place that the wording does not give yet.
func (e *engine) where(f *frame.Frame) string {
	if f.Place == nil || f.Place.Frame != nil || f.Cause != nil && f.Cause.Frame != nil && e.samePlace(f.Cause.Frame.Place, f.Place) && f.Cause.Frame.Place != nil {
		return ""
	}
	return " (" + e.noun(f.Place) + ")"
}

// of elides "de" before a vowel: "d'asthme".
func of(noun string) string {
	if strings.ContainsRune("aàâeéèêiîoôuûhy", []rune(strings.ToLower(noun))[0]) {
		return "d'" + noun
	}
	return "de " + noun
}

// sentence writes a frame for people. Without articles, since the dictionary has no gender.
func (e *engine) sentence(f *frame.Frame) string {
	part := func(a *frame.Arg) string {
		if a == nil {
			return "tout"
		}
		if a.Frame != nil {
			return e.sentence(a.Frame)
		}
		return e.noun(a)
	}
	pick := func(more, less string) string {
		if f.Direction > 0 {
			return more
		}
		return less
	}
	var s string
	switch thing := part(f.Theme); f.Process {
	case "acces":
		s = "accès " + pick("ouvert", "interdit") + " : " + thing
	case "quantite":
		s = pick("plus", "moins") + " de : " + thing
	case "etat-de-sante":
		s = pick("meilleure", "moins bonne") + " santé : " + thing
	case "qualite":
		s = pick("amélioration", "dégradation") + " : " + thing
	case "origine":
		s = "source de : " + thing
	default:
		s = strings.ReplaceAll(strings.TrimPrefix(f.Process, "~"), "-", " ") + pick("", " (−)")
		if f.Theme != nil {
			s += " : " + thing
		}
	}
	if f.Holder != nil {
		s += ", pour : " + part(f.Holder)
	}
	for _, k := range slices.Sorted(maps.Keys(f.Rest)) {
		s += ", " + k + " : " + part(f.Rest[k])
	}
	if f.Place != nil {
		s += ", lieu : " + part(f.Place)
	}
	if f.Modality == "norme" {
		s = "il faut : " + s
	}
	if f.Cause != nil {
		s = "[" + part(f.Cause) + "] → " + s
	}
	return s
}
