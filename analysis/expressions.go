package analysis

import (
	"regexp"
	"slices"
	"strings"

	"elenchi/analysis/frame"
	"elenchi/analysis/lexicon"
	"elenchi/analysis/match"
)

// Expression is a noun with what it comes with, such as "fonds public" or "droit de vote".
type Expression struct {
	Key  string // the same for all its forms
	Text string // as it is written there
}

// joins is what can stand between the two words of an expression.
var joins = regexp.MustCompile(`(?i)^\s*(?:(de|du|des|d['’]|sur|à|au|aux|en|par)\s*(?:la\s|le\s|les\s|l['’])?)?\s*$`)

// vague words tell which one, how many or how much: with a noun, they do not name something else than the noun does.
var vague = words(`grand petit gros autre seul même propre nouveau ancien premier second dernier deuxième troisième prochain
	vrai simple certain divers différent tel plus moins mieux pire tout plusieurs quelque chaque beaucoup trop peu assez entier
	principal important réel actuel possible nécessaire bon mauvais fort faible haut bas élevé long court meilleur suivant
	précédent présent modeste double moyen part partie cas fois type sorte forme manière façon fait point exemple nombre ensemble
	niveau an année jour mois siècle moment temps suite fin début effet raison cause chose somme montant total reste milieu lieu
	être avoir né reçu ouvert créé existant capable distinct
	place côté question réponse argument objection thèse camp débat affirmation idée problème sens mot preuve`)

func words(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}

// Expressions lists the nouns of a text that come with an adjective or with another noun, each once.
func (r *Reading) Expressions() []Expression {
	var out []Expression
	a, runes, ws := r.a, r.text, r.words
	said := func(w frame.Word) string { return strings.ToLower(string(runes[w.Start:w.End])) }
	as := func(w frame.Word, tag lexicon.Tag) string {
		for _, r := range a.lexicon.Lookup(said(w)) {
			if r.Tag == tag {
				return r.Lemma
			}
		}
		return ""
	}
	noun := func(w frame.Word) string {
		if w.Name || a.graph.Action(w.Term) != nil {
			return ""
		}
		n := as(w, lexicon.Noun)
		if n == "" && w.Term != "" && a.graph.Concept(w.Term).Kind != "place" {
			n = said(w)
		}
		if vague[n] || len([]rune(n)) < 3 {
			return ""
		}
		return n
	}
	add := func(e Expression) {
		if !slices.ContainsFunc(out, func(x Expression) bool { return x.Key == e.Key }) {
			out = append(out, e)
		}
	}
	for i, w := range ws { // the dictionary has some whole
		if c := a.graph.Concept(w.Term); c != nil && c.Kind != "place" && strings.Contains(c.Labels[0], " ") && strings.Contains(said(w), " ") {
			add(Expression{Key: "=" + c.ID, Text: c.Labels[0]})
		}
		if i+1 == len(ws) {
			break
		}
		head, next := ws[i], ws[i+1]
		between := joins.FindStringSubmatch(string(runes[head.End:next.Start]))
		first := noun(head)
		if between == nil || first == "" || head.Term == "" && !beforeNoun.MatchString(string(runes[:head.Start])) {
			continue
		}
		join, second := strings.ToLower(between[1]), ""
		if join != "" {
			join = strings.NewReplacer("du", "de", "des", "de", "d'", "de", "d’", "de", "aux", "à", "au", "à").Replace(join)
			second = noun(next)
		} else if !next.Name && as(next, lexicon.Finite) == "" { // "le fonds verse": a verb
			if second = as(next, lexicon.Adjective); vague[second] {
				second = ""
			}
		}
		if second == "" || second == first {
			continue
		}
		add(Expression{Key: strings.Join(strings.Fields(first+" "+join+" "+second), " "), Text: strings.ToLower(string(runes[head.Start:next.End]))})
	}
	return out
}

// mostBetween is how many words can come between those of a name, as in "impôt annuel sur les très grandes fortunes".
const mostBetween = 2

// parts keeps two words from belonging together: "un avis d'impôt et une preuve annuelle".
var parts = regexp.MustCompile(`(?i)[,.;:!?()\n]|(?:^|\s)(?:et|ou|ni|mais|que|qui)\s`)

// Reading is a text whose words were read, to look for several names in it.
type Reading struct {
	a     *Analyzer
	text  []rune
	words []frame.Word
}

// ReadWords reads the words of a text once.
func (a *Analyzer) ReadWords(text string) *Reading {
	return &Reading{a: a, text: []rune(text), words: a.parser.Words(text)}
}

// Name is a name to look for in texts.
type Name []frame.Word

// Name reads one. It is empty when nothing in it has a meaning.
func (a *Analyzer) Name(name string) Name { return a.parser.Words(name) }

// Same tells whether two names have the same words, in any form.
func (n Name) Same(o Name) bool { return slices.EqualFunc(n, o, sameWord) }

// Names tells whether the text uses a name: its words in their order and in any form, close to each other.
func (r *Reading) Names(n Name) bool { return len(r.Starts(n)) > 0 }

// Starts tells where the text uses a name, by the rank of its first word. Two names that start at the same place
// call the same thing: "impôt annuel" and "impôt sur la fortune" in "un impôt annuel sur la fortune".
func (r *Reading) Starts(n Name) (out []int) {
	for i := range r.words {
		if len(n) > 0 && r.follows(n, i) {
			out = append(out, i)
		}
	}
	return out
}

func (r *Reading) follows(n Name, at int) bool {
	if !sameWord(n[0], r.words[at]) {
		return false
	}
	if len(n) == 1 {
		return true
	}
	for i := at + 1; i < len(r.words) && i <= at+1+mostBetween; i++ {
		if parts.MatchString(string(r.text[r.words[i-1].End:r.words[i].Start])) {
			return false
		}
		if r.follows(n[1:], i) {
			return true
		}
		if r.verb(r.words[i]) { // "un impôt freine la fortune"
			return false
		}
	}
	return false
}

// verb tells whether a word is likely one.
func (r *Reading) verb(w frame.Word) bool {
	finite, infinitive, noun := false, false, false
	for _, l := range r.a.lexicon.Lookup(strings.ToLower(string(r.text[w.Start:w.End]))) {
		finite = finite || l.Tag == lexicon.Finite
		infinitive = infinitive || l.Tag == lexicon.Infinitive
		noun = noun || l.Tag == lexicon.Noun
	}
	return finite || infinitive && !noun || r.a.graph.Action(w.Term) != nil
}

// denies are the words that turn a sentence round, "pas" being left out: it comes with "ne".
var denies = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:ne|n['’]|sans|aucune?|non)(?:$|[^\pL])`)

// minAsked is how many words with a meaning a question needs before one of them makes little difference.
const minAsked = 4

// SameQuestion tells whether two texts ask about the same point: only one word can differ, and it can be neither a
// verb, a name nor a number. Whoever agrees with one agrees with the other.
func (r *Reading) SameQuestion(o *Reading) bool {
	x, y := r.weighty(), o.weighty()
	if len(x) < minAsked || len(y) < minAsked || len(denies.FindAllString(string(r.text), -1)) != len(denies.FindAllString(string(o.text), -1)) {
		return false
	}
	return r.close(x, y) && o.close(y, x) && r.a.Compare(string(r.text), string(o.text)).Verdict != match.Opposite
}

// close tells whether at most one word is not among the others.
func (r *Reading) close(words, others []frame.Word) bool {
	missing := 0
	for _, w := range words {
		if slices.ContainsFunc(others, func(o frame.Word) bool { return sameWord(w, o) }) {
			continue
		}
		missing++
		if missing > 1 || w.Name || r.verb(w) {
			return false
		}
	}
	return true
}

// weighty lists the words of the text once each, without the vague ones.
func (r *Reading) weighty() []frame.Word {
	var out []frame.Word
	for _, w := range r.words {
		if len(w.Lemmas) > 0 && vague[w.Lemmas[0]] || slices.ContainsFunc(out, func(o frame.Word) bool { return sameWord(w, o) }) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// Broader names the more general notion of the dictionary that a name is a kind of, "" when there is none: "impôt"
// for "impôt sur la fortune".
func (a *Analyzer) Broader(name string) string {
	ws := a.parser.Words(name)
	if len(ws) == 0 {
		return ""
	}
	c := a.graph.Concept(ws[0].Term)
	if c == nil {
		return ""
	}
	if len(ws) > 1 {
		first := strings.ToLower(string([]rune(name)[ws[0].Start:ws[0].End]))
		if first == strings.ToLower(c.Labels[0]) || slices.ContainsFunc(a.lexicon.Lookup(first), func(r lexicon.Reading) bool { return r.Lemma == c.Labels[0] }) {
			return c.Labels[0]
		}
		return "" // another label may be a looser synonym
	}
	if len(c.Broader) > 0 {
		if b := a.graph.Concept(c.Broader[0]); b != nil {
			return b.Labels[0]
		}
	}
	return ""
}

// Known gives what the dictionary says of a name that it has: its definition, and its other names.
func (a *Analyzer) Known(name string) (definition string, others []string) {
	ws := a.parser.Words(name)
	if len(ws) != 1 {
		return "", nil
	}
	c := a.graph.Concept(ws[0].Term)
	if c == nil || c.Kind == "place" || !strings.EqualFold(c.Labels[0], name) { // the same
		return "", nil
	}
	return c.Definition, c.Labels[1:]
}
