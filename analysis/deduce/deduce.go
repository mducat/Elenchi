// Package deduce draws new statements from the stated ones, by rules. Each conclusion keeps
// the statements it rests on and the steps taken, so that it falls with any of them. Nothing
// is concluded from what the dictionary says a thing causes or is used for: only "is a kind
// of" and "is part of" are trusted.
package deduce

import (
	"fmt"
	"slices"
	"strings"

	"elenchi/analysis/concept"
	"elenchi/analysis/frame"
	"elenchi/analysis/match"
)

// maxSteps bounds how many rules follow one another: each may add an error.
const maxSteps = 3

// Fact is a clause of a statement, with its structure.
type Fact struct {
	ID    string
	Text  string
	Frame *frame.Frame
}

// Strength says how far a conclusion can be trusted when its facts are true.
type Strength string

const (
	Sure   Strength = "sure"   // follows from "is a kind of" or "is part of"
	Likely Strength = "likely" // chains causes stated in the debate, other things being equal
)

// Conclusion is a deduced statement.
type Conclusion struct {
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
}

// Contradiction is a stated claim that goes against another.
type Contradiction struct {
	ID      string        `json:"id"`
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
}

// Deduce returns what follows from the facts and is not already among them.
func Deduce(g *concept.Graph, facts []Fact) []*Conclusion {
	e := &engine{g: g, kinds: map[string][]string{}, parts: map[string][]string{}, facts: facts, seen: map[string]bool{}}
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
		if e.clear(f.Frame) {
			known = append(known, &Conclusion{Text: f.Text, Strength: Sure, From: []string{f.ID}, Frame: f.Frame})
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
	c.Text = e.sentence(c.Frame)
	slices.Sort(c.From)
	c.From = slices.Compact(c.From)
	e.out = append(e.out, c)
	return true
}

// clear reports whether a frame was fully understood: a word unknown to the dictionary or
// a complement without a role could change the meaning.
func (e *engine) clear(f *frame.Frame) bool {
	if f == nil || strings.HasPrefix(f.Process, "~") || f.Negated || f.Modality != "" && f.Modality != "norme" || len(f.Rest) > 0 || f.Holder != nil || f.Theme == nil && f.Place == nil {
		return false
	}
	return !slices.ContainsFunc(f.Roles(), func(r frame.Role) bool { return !e.plain(r.Arg) })
}

func (e *engine) plain(a *frame.Arg) bool {
	switch {
	case a == nil:
		return true
	case a.And != nil || a.Of != nil || len(a.Mods) > 0:
		return false
	case a.Frame != nil:
		return e.clear(a.Frame)
	}
	return e.g.Concept(a.Concept) != nil
}

func name(a *frame.Arg) string {
	if a == nil || a.Frame != nil {
		return ""
	}
	return a.Concept
}

func arg(id string) *frame.Arg { return &frame.Arg{Concept: id} }

// alone applies the rules that need one fact and the dictionary.
func (e *engine) alone(c *Conclusion) []*Conclusion {
	var out []*Conclusion
	derive := func(f frame.Frame, step string, a ...any) {
		out = append(out, &Conclusion{Strength: c.Strength, From: slices.Clone(c.From), Frame: &f,
			Steps: append(slices.Clone(c.Steps), fmt.Sprintf(step, a...))})
	}
	f := c.Frame
	switch {
	// A ban on a whole kind, or in a whole place, covers each of its kinds or parts. An
	// opening does not: "la musique ouvre la France au monde" says nothing of each town.
	case f.Process == "acces" && f.Direction < 0 && (f.Theme == nil || f.Theme.Quantity == nil):
		for _, k := range e.kinds[name(f.Theme)] {
			d := *f
			d.Theme = arg(k)
			derive(d, "« %s » est une sorte de « %s »", e.label(k), e.label(name(f.Theme)))
		}
		for _, p := range e.parts[name(f.Place)] {
			d := *f
			d.Place = arg(p)
			derive(d, "« %s » fait partie de « %s »", e.label(p), e.label(name(f.Place)))
		}
	// A source of one kind of thing is a source of that thing, no longer the main one.
	case f.Process == "origine" && f.Direction > 0 && f.Modality == "" && name(f.Theme) != "" && f.Cause != nil:
		for _, p := range e.g.Concept(f.Theme.Concept).Broader {
			d := *f
			d.Theme, d.Main, d.Extent = arg(p), false, nil
			derive(d, "« %s » est une sorte de « %s »", e.label(f.Theme.Concept), e.label(p))
		}
	}
	return out
}

// chain joins "x changes a thing" to "that thing causes y".
func (e *engine) chain(first, second *Conclusion) []*Conclusion {
	a, b := first.Frame, second.Frame
	if a.Process != "quantite" || a.Modality != "" || b.Modality != "" || a.Cause == nil || b.Cause == nil || name(a.Theme) == "" {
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
		if cause.Process != "quantite" || cause.Direction != a.Direction || name(cause.Theme) == "" ||
			!slices.Contains(e.kindOf(a.Theme.Concept), cause.Theme.Concept) || !e.samePlace(a.Place, cause.Place) {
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
		switch thing, source := a.Theme.Concept, b.Cause.Concept; {
		case thing == source:
		case slices.Contains(e.g.Concept(source).Broader, thing):
			assumes = fmt.Sprintf(" (en comprenant « %s » comme « %s »)", e.label(thing), e.label(source))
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
	return []*Conclusion{{Strength: Likely, From: append(slices.Clone(first.From), second.From...), Frame: &d,
		Steps: append(steps, fmt.Sprintf("la première cause agit sur la seconde : « %s »%s", e.label(a.Theme.Concept), assumes))}}
}

// kindOf lists a concept and all it is a kind of. Parts are left out.
func (e *engine) kindOf(id string) []string {
	out := []string{id}
	for i := 0; i < len(out); i++ {
		for _, p := range e.g.Concept(out[i]).Broader {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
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
				c.Disputed = append(c.Disputed, x)
			}
		}
	}
}

func (e *engine) contrary(a *frame.Frame, f Fact) (Contradiction, bool) {
	r := match.Compare(e.g, a, f.Frame)
	return Contradiction{f.ID, r.Verdict, r.Reasons}, r.Verdict == match.Opposite || r.Verdict == match.Quantity
}

func (e *engine) label(id string) string {
	if c := e.g.Concept(id); c != nil && len(c.Labels) > 0 {
		return c.Labels[0]
	}
	return id
}

// sentence writes a frame for people. Without articles, since the dictionary has no gender.
func (e *engine) sentence(f *frame.Frame) string {
	of := func(a *frame.Arg) string {
		if a == nil {
			return "tout"
		}
		if a.Frame != nil {
			return e.sentence(a.Frame)
		}
		return e.label(a.Concept)
	}
	pick := func(more, less string) string {
		if f.Direction > 0 {
			return more
		}
		return less
	}
	var s string
	switch thing := of(f.Theme); f.Process {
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
		s = strings.ReplaceAll(f.Process, "-", " ") + pick(" (+)", " (−)") + " : " + thing
	}
	if f.Place != nil {
		s += ", lieu : " + of(f.Place)
	}
	if f.Modality == "norme" {
		s = "il faut : " + s
	}
	if f.Cause != nil {
		s = "[" + of(f.Cause) + "] → " + s
	}
	return s
}
