package vocabulary

import (
	"strings"
	"sync"

	"elenchi/analysis/concept"
	"elenchi/analysis/meaning"
)

// KindWord is a word that only definitions use; it is not stored.
const KindWord = "WORD"

// Definition is an entry met on the way down from a notion to the basic ones.
type Definition struct {
	*meaning.Entry
	Name, Kind string
	Basic      bool
	Distance   int  // from the notion asked for
	Steps      *int // down to the basic notions, by the longest way; nil if a circle prevents it
}

type definitions struct {
	*meaning.Dictionary
	names, kinds map[string]string
	basic        map[string]bool
	steps        map[string]int
}

// Loaded on first use: linking the definitions needs the word lexicon.
var shared = sync.OnceValues(func() (*definitions, error) {
	m, err := meaning.French()
	if err != nil {
		return nil, err
	}
	g, err := concept.French()
	if err != nil {
		return nil, err
	}
	d := &definitions{Dictionary: m, names: map[string]string{}, kinds: map[string]string{}, basic: map[string]bool{}}
	dict := g.Dictionary()
	for _, c := range dict.Concepts {
		d.names[c.ID], d.kinds[c.ID] = c.Labels[0], KindConcept
	}
	for _, a := range dict.Actions {
		d.names[a.ID], d.kinds[a.ID] = a.Labels[0], KindAction
	}
	// Basic: what has no definition, and what only a circle would define.
	basic := m.Open()
	for _, circle := range m.Circles(basic) {
		basic = append(basic, circle...)
	}
	for _, id := range basic {
		d.basic[id] = true
	}
	d.steps = m.Depths(basic)
	return d, nil
})

// Origin lists a notion of the common dictionary and all that its definition rests on, the
// nearest first, stopping at the basic notions. It is nil when the notion does not exist.
func Origin(id string) ([]Definition, error) {
	d, err := shared()
	if err != nil || d.Entry(id) == nil {
		return nil, err
	}
	distance := map[string]int{id: 0}
	queue := []string{id}
	var out []Definition
	for i := 0; i < len(queue); i++ {
		at := queue[i]
		e := Definition{Entry: d.Entry(at), Name: d.names[at], Kind: d.kinds[at], Basic: d.basic[at], Distance: distance[at]}
		if e.Kind == "" {
			e.Name, e.Kind = strings.TrimPrefix(at, "~"), KindWord
		}
		if n, ok := d.steps[at]; ok {
			e.Steps = &n
		}
		out = append(out, e)
		if e.Basic {
			continue
		}
		for _, u := range d.Uses(at) {
			if _, seen := distance[u]; !seen {
				distance[u] = distance[at] + 1
				queue = append(queue, u)
			}
		}
	}
	return out, nil
}
