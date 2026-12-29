// Package concept holds the dictionary of notions as a graph: things and places linked by
// "is a kind of" and "is part of", and actions defined by the process they act on and the
// direction in which they move it. "Fermer" and "interdire" are two actions on the same
// process (access), in the same direction; they only name their object and place differently.
package concept

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Concept is a thing, a person or a place.
type Concept struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind,omitempty"` // "place" or empty
	Labels  []string `json:"labels"`         // synonyms, abbreviations, common expressions
	Broader []string `json:"broader,omitempty"`
	PartOf  []string `json:"part_of,omitempty"`
	// Measures names the process this concept is a scale of: improving someone's
	// health is acting on the process "etat-de-sante" of that person.
	Measures   string `json:"measures,omitempty"`
	Definition string `json:"definition,omitempty"` // for people
	// Links state what the definition says, to concepts or actions.
	Links map[Link][]string `json:"links,omitempty"`
}

// Link is a relation taken from a definition, read "source link target".
type Link string

const (
	UsedFor Link = "USED_FOR" // a hospital is used for treating
	Does    Link = "DOES"     // a teacher teaches
	Causes  Link = "CAUSES"   // a car causes pollution
	MadeOf  Link = "MADE_OF"  // a forest is made of trees
	Has     Link = "HAS"      // a car has an engine
	Lacks   Link = "LACKS"    // an unemployed person has no job
	About   Link = "ABOUT"    // inflation concerns prices; too loose to recognise a description
)

// Links lists the kinds of links of definitions.
var Links = []Link{UsedFor, Does, Causes, MadeOf, Has, Lacks, About}

// Action is a verb, a noun or an adjective defined by its effect.
type Action struct {
	ID         string   `json:"id"`
	Labels     []string `json:"labels"`
	Process    string   `json:"process"`
	Direction  int      `json:"direction"` // +1 or -1
	Definition string   `json:"definition,omitempty"`
	// Binary processes have no middle: not allowing is forbidding. For the others,
	// not reducing is not the same as increasing.
	Binary bool `json:"binary,omitempty"`
	// Scalar actions apply to their subject when they have no object ("le trafic baisse").
	Scalar bool `json:"scalar,omitempty"`
	// Roles maps "subject", "object" or a preposition to theme, place, cause or holder.
	Roles map[string]string `json:"roles,omitempty"`
	// Needs is a preposition without which the action does not apply.
	Needs string `json:"needs,omitempty"`
	// Phrase actions name a verb with its object, "louer un logement", for definitions to
	// point to. Elsewhere the verb and its object are read separately.
	Phrase bool `json:"phrase,omitempty"`
}

// Dictionary is the exchange format of a concept graph.
type Dictionary struct {
	Concepts []Concept `json:"concepts"`
	Actions  []Action  `json:"actions"`
}

// Graph is a validated dictionary.
type Graph struct {
	concepts map[string]*Concept
	actions  map[string]*Action
	order    []string // concept and action ids, in declaration order
}

// Relation says how a first concept relates to a second one.
type Relation int

const (
	Unrelated Relation = iota
	Equal
	Narrower // the first is a kind or a part of the second
	Broader  // the second is a kind or a part of the first
)

// Load reads and validates a dictionary.
func Load(r io.Reader) (*Graph, error) { return new(Graph).Extend(r) }

// New validates a dictionary already in memory.
func New(d Dictionary) (*Graph, error) { return new(Graph).With(d) }

// Dictionary returns the entries of the graph, in declaration order.
func (g *Graph) Dictionary() Dictionary {
	var d Dictionary
	for _, id := range g.order {
		if c := g.concepts[id]; c != nil {
			d.Concepts = append(d.Concepts, *c)
		} else {
			d.Actions = append(d.Actions, *g.actions[id])
		}
	}
	return d
}

// Extend returns a new graph with the entries of r added, for instance the vocabulary of
// one debate. An entry whose id already exists adds its labels and links to that entry.
func (g *Graph) Extend(r io.Reader) (*Graph, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var d Dictionary
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("concept dictionary: %w", err)
	}
	return g.With(d)
}

// With is Extend for a dictionary already in memory.
func (g *Graph) With(d Dictionary) (*Graph, error) {
	n := &Graph{concepts: map[string]*Concept{}, actions: map[string]*Action{}, order: slices.Clone(g.order)}
	for id, c := range g.concepts {
		cp := *c
		n.concepts[id] = &cp
	}
	for id, a := range g.actions {
		n.actions[id] = a
	}
	for _, c := range d.Concepts {
		if c.ID == "" {
			return nil, fmt.Errorf("concept without id (labels %q)", c.Labels)
		}
		if n.actions[c.ID] != nil {
			return nil, fmt.Errorf("concept %q: id already used by an action", c.ID)
		}
		if old := n.concepts[c.ID]; old != nil {
			old.Labels = union(old.Labels, c.Labels)
			old.Broader = union(old.Broader, c.Broader)
			old.PartOf = union(old.PartOf, c.PartOf)
			if len(c.Links) > 0 {
				links := maps.Clone(old.Links)
				if links == nil {
					links = map[Link][]string{}
				}
				for k, targets := range c.Links {
					links[k] = union(links[k], targets)
				}
				old.Links = links
			}
			n.last(c.ID)
			continue
		}
		cp := c
		n.concepts[c.ID] = &cp
		n.order = append(n.order, c.ID)
	}
	for _, a := range d.Actions {
		if a.ID == "" {
			return nil, fmt.Errorf("action without id (labels %q)", a.Labels)
		}
		if n.concepts[a.ID] != nil {
			return nil, fmt.Errorf("action %q: id already used by a concept", a.ID)
		}
		if old := n.actions[a.ID]; old != nil {
			if a.Process != "" && (a.Process != old.Process || a.Direction != old.Direction) {
				return nil, fmt.Errorf("action %q: redefined with another process or direction", a.ID)
			}
			cp := *old
			cp.Labels = union(old.Labels, a.Labels)
			n.actions[a.ID] = &cp
			n.last(a.ID)
			continue
		}
		if a.Process == "" || (a.Direction != 1 && a.Direction != -1) {
			return nil, fmt.Errorf("action %q: needs a process and a direction of 1 or -1", a.ID)
		}
		for k, role := range a.Roles {
			if !slices.Contains([]string{"theme", "place", "cause", "holder"}, role) {
				return nil, fmt.Errorf("action %q: unknown role %q for %q", a.ID, role, k)
			}
		}
		cp := a
		n.actions[a.ID] = &cp
		n.order = append(n.order, a.ID)
	}
	return n, n.validate()
}

// last moves an entry to the end of the order: of two entries sharing a label, the last
// one declared or extended owns it.
func (g *Graph) last(id string) {
	i := slices.Index(g.order, id)
	g.order = append(slices.Delete(g.order, i, i+1), id)
}

func (g *Graph) validate() error {
	for _, c := range g.concepts {
		for _, p := range g.parents(c.ID) {
			if g.concepts[p] == nil {
				return fmt.Errorf("concept %q: unknown parent %q", c.ID, p)
			}
			if slices.Contains(g.Ancestors(p), c.ID) {
				return fmt.Errorf("concept %q: cycle through %q", c.ID, p)
			}
		}
		for k, targets := range c.Links {
			if !slices.Contains(Links, k) {
				return fmt.Errorf("concept %q: unknown link %q", c.ID, k)
			}
			for _, t := range targets {
				if g.concepts[t] == nil && g.actions[t] == nil {
					return fmt.Errorf("concept %q: %s unknown term %q", c.ID, k, t)
				}
			}
		}
	}
	return nil
}

func (g *Graph) parents(id string) []string {
	c := g.concepts[id]
	if c == nil {
		return nil
	}
	return append(slices.Clone(c.Broader), c.PartOf...)
}

// Ancestors lists id and everything it is a kind or a part of.
func (g *Graph) Ancestors(id string) []string {
	out := []string{id}
	for i := 0; i < len(out); i++ {
		for _, p := range g.parents(out[i]) {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// Relate compares two concept ids. Ids that are not in the graph are only equal to themselves.
func (g *Graph) Relate(a, b string) Relation {
	switch {
	case a == b:
		return Equal
	case slices.Contains(g.Ancestors(a), b):
		return Narrower
	case slices.Contains(g.Ancestors(b), a):
		return Broader
	}
	return Unrelated
}

// Concept returns a concept by id, or nil.
func (g *Graph) Concept(id string) *Concept { return g.concepts[id] }

// Action returns an action by id, or nil.
func (g *Graph) Action(id string) *Action { return g.actions[id] }

// Labels calls f with every label of the graph and the id it belongs to.
func (g *Graph) Labels(f func(label, id string)) {
	for _, id := range g.order {
		var labels []string
		if c := g.concepts[id]; c != nil {
			labels = c.Labels
		} else {
			labels = g.actions[id].Labels
		}
		for _, l := range labels {
			f(l, id)
		}
	}
}

func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

//go:embed data/concepts.fr.json
var french []byte

//go:embed data/labels.en.tsv
var englishLabels string

var (
	// French returns the embedded dictionary.
	French = sync.OnceValues(func() (*Graph, error) { return Load(bytes.NewReader(french)) })
	// English returns the same notions and links, under their English names.
	English = sync.OnceValues(func() (*Graph, error) { return translated(englishLabels) })
)

// translated gives the notions of the French dictionary other labels, from lines "id, labels,
// roles" separated by tabs. A notion without a line keeps its links but no text names it.
func translated(labels string) (*Graph, error) {
	g, err := French()
	if err != nil {
		return nil, err
	}
	rows := map[string][]string{}
	for l := range strings.Lines(labels) {
		if l = strings.TrimRight(l, "\r\n"); l != "" && l[0] != '#' {
			f := strings.Split(l, "\t")
			if g.concepts[f[0]] == nil && g.actions[f[0]] == nil || len(f) < 2 || rows[f[0]] != nil {
				return nil, fmt.Errorf("labels: unknown or repeated line %q", l)
			}
			rows[f[0]] = f
		}
	}
	names := func(id string) []string {
		if rows[id] == nil {
			return nil
		}
		return strings.Split(rows[id][1], ", ")
	}
	d := g.Dictionary()
	for i := range d.Concepts {
		d.Concepts[i].Labels = names(d.Concepts[i].ID)
	}
	for i := range d.Actions {
		a := &d.Actions[i]
		a.Labels = names(a.ID)
		if f := rows[a.ID]; len(f) > 2 && f[2] != "" { // other prepositions: "responsible for"
			a.Roles, a.Needs = map[string]string{}, ""
			for _, r := range strings.Fields(f[2]) {
				k, v, _ := strings.Cut(r, "=")
				if k == "needs" {
					a.Needs = v
				} else {
					a.Roles[k] = v
				}
			}
		}
	}
	return New(d)
}

// Binary reports whether a process has only two states, such as allowed and forbidden, so
// that denying one is stating the other.
func (g *Graph) Binary(process string) bool {
	for _, a := range g.actions {
		if a.Process == process && a.Binary {
			return true
		}
	}
	return false
}
