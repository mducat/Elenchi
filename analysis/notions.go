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

// minTold is how many words with a meaning a claim needs before what it leaves out means anything.
const minTold = 4

// Unlinked tells whether a claim shares no notion at all with the reasons given for it together: no word of the same
// family, no notion that is a kind or a part of another, no link in the definitions. Something may be left unsaid.
func (a *Analyzer) Unlinked(reasons []string, claim string) bool {
	from, to := a.told(strings.Join(reasons, "\n")), a.told(claim)
	if len(from) < minTold || len(to) < minTold {
		return false
	}
	for _, x := range from {
		for _, y := range to {
			if x.Term != "" && y.Term != "" {
				if slices.Contains(a.graph.Ancestors(x.Term), y.Term) || slices.Contains(a.graph.Ancestors(y.Term), x.Term) {
					return false
				}
				if _, linked := a.graph.Linked(x.Term, y.Term); linked {
					return false
				}
			}
			if sameWord(x, y) || slices.ContainsFunc(x.Lemmas, func(l string) bool {
				return slices.ContainsFunc(y.Lemmas, func(m string) bool { return family(l) == family(m) })
			}) {
				return false
			}
		}
	}
	return true
}

// told lists the words of a text that carry a meaning, with their base forms even when they name a notion.
func (a *Analyzer) told(text string) []frame.Word {
	words := a.parser.Words(text)
	runes := []rune(text)
	for i, w := range words {
		if w.Term != "" {
			for _, part := range strings.Fields(strings.ToLower(string(runes[w.Start:w.End]))) {
				for _, r := range a.lexicon.Lookup(part) {
					words[i].Lemmas = append(words[i].Lemmas, r.Lemma)
				}
			}
		}
	}
	return words
}

// family cuts a word to its start, a rough way to join "ferme", "fermer" and "fermeture".
func family(lemma string) string {
	r := []rune(lemma)
	return string(r[:min(5, len(r))])
}
