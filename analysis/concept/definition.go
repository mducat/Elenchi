package concept

import (
	"maps"
	"slices"
)

// Feature is one thing a description says of a concept: "sans moteur" is lacking an engine.
// Several links may fit one wording: "plantés d'arbres" is having trees or being made of them.
type Feature struct {
	Links  []Link
	Target string
}

// Described finds the only concept that is a kind of head and has all the features, such as
// "vélo" for a vehicle without an engine. It returns "" when none fits, or several do.
func (g *Graph) Described(head string, features []Feature) string {
	if g.concepts[head] == nil || len(features) == 0 || g.fits(head, features) {
		return "" // the features add nothing to the head
	}
	var found []string
	for _, id := range slices.Sorted(maps.Keys(g.concepts)) {
		if g.Relate(id, head) == Narrower && g.fits(id, features) {
			found = append(found, id)
		}
	}
	for _, id := range found { // the most general one covers its own kinds
		if !slices.ContainsFunc(found, func(x string) bool { return !slices.Contains(g.Ancestors(x), id) }) {
			return id
		}
	}
	return ""
}

func (g *Graph) fits(id string, features []Feature) bool {
	kinds := g.kinds(id)
	for _, f := range features {
		if !slices.ContainsFunc(kinds, func(c *Concept) bool {
			return slices.ContainsFunc(f.Links, func(k Link) bool { return slices.Contains(c.Links[k], f.Target) })
		}) {
			return false
		}
	}
	return true
}

// kinds lists a concept and what it is a kind of. What it is only a part of has other
// features: a district does not have the town's mayor.
func (g *Graph) kinds(id string) []*Concept {
	out := []*Concept{g.concepts[id]}
	for i := 0; i < len(out); i++ {
		for _, p := range out[i].Broader {
			if c := g.concepts[p]; c != nil && !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// Linked returns the link that the definition of a gives to b, if any.
func (g *Graph) Linked(a, b string) (Link, bool) {
	if g.concepts[a] == nil {
		return "", false
	}
	for _, c := range g.kinds(a) {
		for _, k := range Links {
			if slices.Contains(c.Links[k], b) {
				return k, true
			}
		}
	}
	return "", false
}
