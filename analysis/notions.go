package analysis

import (
	"regexp"
	"slices"
	"strings"

	"elenchi/analysis/frame"
	"elenchi/analysis/lexicon"
)

// Notion is something that a text talks about, which people may not take in the same way.
type Notion struct {
	Name       string // in its base form
	Definition string // that of the dictionary, "" when it has none
}

// A noun comes after one of these. Without it, a word that could be a noun is more likely a verb.
var beforeNoun = regexp.MustCompile(`(?i)(^|[^\pL])(le|la|les|un|une|des|du|de|au|aux|ce|cet|cette|ces|son|sa|ses|leur|leurs|notre|nos|d['’]|l['’])\s*$`)

// Notions lists what a text talks about in its order, each once: its nouns, but for places and names.
func (a *Analyzer) Notions(text string) []Notion {
	var out []Notion
	runes := []rune(text)
	for _, w := range a.parser.Words(text) {
		said := strings.ToLower(string(runes[w.Start:w.End]))
		c := a.graph.Concept(w.Term)
		if w.Name || w.Term != "" && c == nil || c != nil && c.Kind == "place" {
			continue
		}
		readings := a.lexicon.Lookup(said)
		at := slices.IndexFunc(readings, func(r lexicon.Reading) bool { return r.Tag == lexicon.Noun })
		if c == nil && (at < 0 || !beforeNoun.MatchString(string(runes[:w.Start]))) {
			continue
		}
		n := Notion{Name: said}
		if at >= 0 {
			n.Name = readings[at].Lemma
		}
		// Another label may be a looser synonym, whose definition is not its own.
		if c != nil && strings.EqualFold(c.Labels[0], n.Name) {
			n.Definition = c.Definition
		}
		if !slices.ContainsFunc(out, func(x Notion) bool { return x.Name == n.Name }) {
			out = append(out, n)
		}
	}
	return out
}

// Mentions returns a function that tells whether a text uses a word or an expression, in any of its forms.
func (a *Analyzer) Mentions(text string) func(name string) bool {
	words := a.parser.Words(text)
	return func(name string) bool {
		wanted := a.parser.Words(name)
		return len(wanted) > 0 && !slices.ContainsFunc(wanted, func(x frame.Word) bool {
			return !slices.ContainsFunc(words, func(w frame.Word) bool { return sameWord(x, w) })
		})
	}
}

func sameWord(a, b frame.Word) bool {
	if a.Term != "" || b.Term != "" {
		return a.Term == b.Term
	}
	return slices.ContainsFunc(a.Lemmas, func(l string) bool { return slices.Contains(b.Lemmas, l) })
}
