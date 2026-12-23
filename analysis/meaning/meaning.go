// Package meaning links the words of the definitions of the dictionary to one another. It
// finds the definitions that go round in circles, and how far each notion stands from the
// basic ones, those that are understood without a definition.
//
// Basic notions are axioms of meaning, not of truth: they say what words rest on, never
// what a debate should admit.
package meaning

import (
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"sync"

	"elenchi/analysis/concept"
	"elenchi/analysis/frame"
	"elenchi/analysis/lexicon"
)

// Entry is a definition with the entries its words lead to.
type Entry struct {
	// ID is that of a concept or an action, or "~" and a word that is only there for the
	// definitions to use. The analysis of texts does not know those words.
	ID         string
	Definition string
	Words      []Word
}

// Word is a word of a definition; offsets are Unicode code points.
type Word struct {
	Start, End int
	Target     string // the entry it leads to; "" when nothing defines it
	Name       bool   // a proper name or a number, which needs no definition
}

// Dictionary holds the definitions, each word linked to its own.
type Dictionary struct {
	entries map[string]*Entry
	order   []string
}

// Words that only definitions use, with their own definition, empty when they have none.
//
//go:embed data/words.fr.tsv
var words []byte

// Words that mean something else in a definition than in a debate: "partie" is a part, not
// a party.
//
//go:embed data/senses.fr.tsv
var senses []byte

// The basic notions, adopted by the project's owner: change the list only with their consent.
//
//go:embed data/basic.fr.txt
var basic string

// Basic lists the notions understood without a definition, on which all the others rest.
func Basic() []string { return strings.Fields(basic) }

// French links the embedded definitions.
var French = sync.OnceValues(func() (*Dictionary, error) {
	lex, err := lexicon.French()
	if err != nil {
		return nil, err
	}
	g, err := concept.French()
	if err != nil {
		return nil, err
	}
	extra, err := table(words)
	if err != nil {
		return nil, fmt.Errorf("definition words: %w", err)
	}
	meant, err := table(senses)
	if err != nil {
		return nil, fmt.Errorf("definition senses: %w", err)
	}
	return New(lex, g, extra, meant)
})

func table(raw []byte) (map[string]string, error) {
	m := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for n := 1; sc.Scan(); n++ {
		k, v, ok := strings.Cut(sc.Text(), "\t")
		if _, twice := m[k]; !ok || twice {
			return nil, fmt.Errorf("line %d: want a new word, a tab and a value", n)
		}
		m[k] = v
	}
	return m, sc.Err()
}

// New links the definitions of a graph and those of extra words. meant gives the entry of
// the forms that the graph would read in another sense.
func New(lex *lexicon.Lexicon, g *concept.Graph, extra, meant map[string]string) (*Dictionary, error) {
	d := &Dictionary{entries: map[string]*Entry{}}
	add := func(id, definition string) {
		d.entries[id] = &Entry{ID: id, Definition: definition}
		d.order = append(d.order, id)
	}
	dict := g.Dictionary()
	for _, c := range dict.Concepts {
		add(c.ID, c.Definition)
	}
	for _, a := range dict.Actions {
		add(a.ID, a.Definition)
	}
	for w, def := range extra {
		add("~"+w, def)
	}
	slices.Sort(d.order)
	for form, id := range meant {
		if d.entries[id] == nil {
			return nil, fmt.Errorf("%q: unknown entry %q", form, id)
		}
	}
	p := frame.NewParser(lex, g)
	for _, e := range d.entries {
		runes := []rune(e.Definition)
		for _, w := range p.Words(e.Definition) {
			x := Word{Start: w.Start, End: w.End, Target: w.Term, Name: w.Name}
			if id := meant[string(runes[w.Start:w.End])]; id != "" {
				x.Target, x.Name = id, false
			}
			for _, l := range w.Lemmas {
				if x.Target == "" && d.entries["~"+l] != nil {
					x.Target = "~" + l
				}
			}
			e.Words = append(e.Words, x)
		}
	}
	return d, nil
}

// Entry returns an entry by id, or nil.
func (d *Dictionary) Entry(id string) *Entry { return d.entries[id] }

// IDs lists the entries in alphabetical order.
func (d *Dictionary) IDs() []string { return slices.Clone(d.order) }

// Uses lists the entries that a definition rests on, each once.
func (d *Dictionary) Uses(id string) []string {
	var out []string
	for _, w := range d.entries[id].Words {
		if w.Target != "" && !slices.Contains(out, w.Target) {
			out = append(out, w.Target)
		}
	}
	return out
}

// Unknown lists the words of an entry that nothing defines.
func (d *Dictionary) Unknown(id string) []string {
	var out []string
	runes := []rune(d.entries[id].Definition)
	for _, w := range d.entries[id].Words {
		if w.Target == "" && !w.Name {
			out = append(out, string(runes[w.Start:w.End]))
		}
	}
	return out
}

// Circles groups the entries that are defined by one another, directly or not, once the
// basic notions are taken as understood. The largest group comes first.
func (d *Dictionary) Circles(basic []string) [][]string {
	// Tarjan's strongly connected components.
	index, low, on := map[string]int{}, map[string]int{}, map[string]bool{}
	var stack []string
	var out [][]string
	var visit func(id string)
	visit = func(id string) {
		index[id] = len(index) + 1
		low[id] = index[id]
		stack, on[id] = append(stack, id), true
		self := false
		for _, u := range d.Uses(id) {
			switch {
			case slices.Contains(basic, u):
			case u == id:
				self = true
			case index[u] == 0:
				visit(u)
				low[id] = min(low[id], low[u])
			case on[u]:
				low[id] = min(low[id], index[u])
			}
		}
		if low[id] != index[id] {
			return
		}
		at := slices.Index(stack, id)
		group := slices.Clone(stack[at:])
		stack = stack[:at]
		for _, x := range group {
			on[x] = false
		}
		if len(group) > 1 || self {
			slices.Sort(group)
			out = append(out, group)
		}
	}
	for _, id := range d.order {
		if index[id] == 0 && !slices.Contains(basic, id) {
			visit(id)
		}
	}
	slices.SortStableFunc(out, func(a, b []string) int { return len(b) - len(a) })
	return out
}

// Depths gives the number of steps from each entry down to the basic notions: 0 for these,
// 1 for a notion defined with them only. An entry caught in a circle, resting on one or
// on an unknown word is left out.
func (d *Dictionary) Depths(basic []string) map[string]int {
	depth := map[string]int{}
	for _, id := range basic {
		if d.entries[id] != nil {
			depth[id] = 0
		}
	}
	for changed := true; changed; {
		changed = false
	entries:
		for _, id := range d.order {
			if _, done := depth[id]; done || len(d.Unknown(id)) > 0 || d.entries[id].Definition == "" {
				continue
			}
			deepest := 0
			for _, u := range d.Uses(id) {
				n, ok := depth[u]
				if !ok {
					continue entries
				}
				deepest = max(deepest, n)
			}
			depth[id], changed = deepest+1, true
		}
	}
	return depth
}
