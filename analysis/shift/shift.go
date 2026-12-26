// Package shift tells how a claim moved when its author worded it again: it now depends on a condition,
// or admits a limit. It only follows the words that announce such a move, and says nothing when it cannot tell.
//
// Saying less ("prouve" -> "suggère", "peut", "souvent") or more is left out on purpose: read the same way, it was
// wrong most of the time on real debates, where the words around change too (docs/modules/analysis.md).
package shift

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"elenchi/analysis/lexicon"
)

// Kind is a way for a claim to move.
type Kind string

const (
	Condition  Kind = "condition"  // it holds under a condition, and named none
	Concession Kind = "concession" // it admits a limit, or something that goes against it, and admitted none
)

// Shift is one move, with the words that show it.
type Shift struct {
	Kind  Kind   `json:"kind"`
	Words string `json:"words"`
}

// Compare lists how a claim moved from one wording to the next, at most one move of each kind.
func Compare(lex *lexicon.Lexicon, before, after string) []Shift {
	a, b := read(lex, before), read(lex, after)
	if !a.about(b) {
		return nil // another claim: comparing their words would mean nothing
	}
	var out []Shift
	if now := b.conditions(); len(now) > 0 && len(a.conditions()) == 0 {
		out = append(out, Shift{Condition, b.quote(now[0])})
	}
	if now := b.concessions(); len(now) > 0 && len(a.concessions()) == 0 {
		out = append(out, Shift{Concession, b.quote(now[0])})
	}
	return out
}

type word struct {
	said       string // lower case, "l'" and the like without their apostrophe
	start, end int    // bytes
	lemmas     []string
	gerund     bool
	content    bool
	stop       bool // a punctuation mark that ends a clause
}

type text struct {
	raw   string
	words []word
}

func read(lex *lexicon.Lexicon, s string) *text {
	t := &text{raw: s}
	for i := 0; i < len(t.raw); {
		r, size := utf8.DecodeRuneInString(t.raw[i:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			if strings.ContainsRune(",;:.!?()", r) {
				t.words = append(t.words, word{said: string(r), start: i, end: i + size, stop: true})
			}
			i += size
			continue
		}
		end := i
		for j, c := range t.raw[i:] {
			if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '-' {
				break
			}
			end = i + j + utf8.RuneLen(c)
		}
		w := word{said: strings.ToLower(t.raw[i:end]), start: i, end: end}
		if n := apostrophe(t.raw[end:]); n > 0 {
			w.end = end + n
			if full := elided[w.said]; full != "" {
				w.said = full
			}
		}
		for _, x := range lex.Lookup(w.said) {
			if !slices.Contains(w.lemmas, x.Lemma) {
				w.lemmas = append(w.lemmas, x.Lemma)
			}
			w.gerund = w.gerund || x.Tag == lexicon.Gerund
		}
		if len(w.lemmas) == 0 {
			w.lemmas = []string{w.said}
		}
		w.content = len([]rune(w.said)) > 2 && !grammar[w.said]
		t.words = append(t.words, w)
		i = w.end
	}
	return t
}

// apostrophe gives the size in bytes of the one that starts a text, or 0.
func apostrophe(s string) int {
	for _, a := range []string{"'", "’"} {
		if strings.HasPrefix(s, a) {
			return len(a)
		}
	}
	return 0
}

var elided = map[string]string{"l": "le", "d": "de", "qu": "que", "n": "ne", "s": "se", "c": "ce", "j": "je", "m": "me", "t": "te", "jusqu": "jusque", "lorsqu": "lorsque", "puisqu": "puisque"}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	grammar = set("les des une aux par pour sur sous dans avec sans que qui quoi dont mais donc car comme est sont être était ont avait avoir fait faire faut plus moins très bien tout tous toute toutes son ses leur leurs cet cette ces celui celle ceux celles elle elles ils lui eux même aussi ainsi alors encore déjà pas peu surtout souvent parfois presque peut peuvent pourrait pourraient pouvoir entre vers chez lors quand tant ici non oui toujours jamais seul seule seuls seules")
	// What can come after "si" when it opens a condition: "si le taux", not "si rentable".
	opens = set("le la les un une des du de il elle ils elles on ce cet cette ces cela ça son sa ses leur leurs notre nos votre vos je tu nous vous chaque aucun aucune nul tout tous toute toutes rien personne plusieurs certains certaines celui celle ceux celles deux trois se")
	asks  = set("savoir demander ignorer vérifier dire examiner déterminer voir décider déduire montrer indiquer établir")
)

// is tells whether the words from i on are those of a phrase. "*" stands for one or two words, or none.
func (t *text) is(i int, phrase string) (int, bool) {
	at := i
	fields := strings.Fields(phrase)
	for k, p := range fields {
		if p == "*" {
			rest := strings.Join(fields[k+1:], " ")
			for skip := 0; skip < 3; skip++ {
				if end, ok := t.is(at+skip, rest); ok {
					return end, true
				}
			}
			return 0, false
		}
		if at >= len(t.words) {
			return 0, false
		}
		w := &t.words[at]
		if lemma, ok := strings.CutPrefix(p, "="); ok {
			if !slices.Contains(w.lemmas, lemma) {
				return 0, false
			}
		} else if !slices.Contains(strings.Split(p, "|"), w.said) {
			return 0, false
		}
		at++
	}
	return at, true
}

func (t *text) any(i int, phrases []string) (int, bool) {
	for _, p := range phrases {
		if end, ok := t.is(i, p); ok {
			return end, true
		}
	}
	return 0, false
}

func (t *text) before(i int, said string) bool { return i > 0 && t.words[i-1].said == said }

var conditionWords = []string{"à condition que|de", "à la condition que|de", "à moins que|de", "sous réserve", "sous condition|conditions", "pourvu que", "sauf", "hormis"}

// conditions gives where each condition of a text starts.
func (t *text) conditions() []int {
	var out []int
	for i, w := range t.words {
		if w.said == "si" && i+1 < len(t.words) {
			next := t.words[i+1]
			first, _ := utf8.DecodeRuneInString(t.raw[next.start:])
			name := unicode.IsUpper(first)
			asked := false
			for _, x := range t.words[max(0, i-3):i] {
				asked = asked || slices.ContainsFunc(x.lemmas, func(l string) bool { return asks[l] })
			}
			if (opens[next.said] || name) && !asked && t.limits(i) {
				out = append(out, i)
			}
		} else if w.said == "se" && t.limits(i) && t.raw[w.start:w.end] != "se" && i+1 < len(t.words) && (t.words[i+1].said == "il" || t.words[i+1].said == "ils") {
			out = append(out, i) // "s'il"
		} else if _, ok := t.any(i, conditionWords); ok && !t.before(i, "en") {
			out = append(out, i)
		} else if w.said == "que" && i+2 < len(t.words) && t.words[i+1].said == "en" && t.words[i+2].gerund && t.negated(i, 8) {
			out = append(out, i+1) // "ne tiendra qu'en renégociant"
		}
	}
	return out
}

// limits tells whether the "si" at i limits what comes before it: "X si Y". In "si Y, X", Y is more often
// a case to reason about than a condition for the claim.
func (t *text) limits(i int) bool {
	if i > 0 && t.words[i-1].said == "," {
		i--
	}
	return i > 0 && !t.words[i-1].stop && !slices.Contains([]string{"même", "comme", "mais", "et", "or", "car", "que"}, t.words[i-1].said)
}

var concessionWords = []string{"même si|se", "bien que", "quoique", "certes", "sans * =garantir", "sans * =prouver", "sans * =suffire",
	"encore à", "reste à", "restent à"}

func (t *text) concessions() []int {
	var out []int
	for i := range t.words {
		if t.words[i].said == "même" && (t.before(i, "le") || t.before(i, "la") || t.before(i, "les") || t.before(i, "un") || t.before(i, "une")) {
			continue // "serait la même si"
		}
		if _, ok := t.any(i, concessionWords); ok && !(t.words[i].said == "bien" && t.before(i, "si")) || t.words[i].said == "mais" && !t.corrects(i) {
			out = append(out, i)
		}
	}
	return out
}

// corrects tells whether the "mais" at i only puts a thing in the place of another: "non le taux, mais l'assiette".
func (t *text) corrects(i int) bool {
	return slices.ContainsFunc(t.words[:i], func(w word) bool { return w.said == "non" || w.said == "pas" })
}

// negated tells whether one of the few words before the one at i is "ne", in the same clause.
func (t *text) negated(i, few int) bool {
	for j := i - 1; j >= 0 && j >= i-few && !t.words[j].stop; j-- {
		if t.words[j].said == "ne" {
			return true
		}
	}
	return false
}

func same(a, b word) bool {
	return slices.ContainsFunc(a.lemmas, func(l string) bool { return slices.Contains(b.lemmas, l) })
}

func (t *text) find(w word) int {
	return slices.IndexFunc(t.words, func(x word) bool { return x.content && same(x, w) })
}

// about tells whether two wordings share enough to be compared: a third of the words of the shorter one.
func (t *text) about(other *text) bool {
	n, all, others := 0, 0, 0
	for _, w := range t.words {
		if w.content {
			if all++; other.find(w) >= 0 {
				n++
			}
		}
	}
	for _, w := range other.words {
		if w.content {
			others++
		}
	}
	return n >= 3 && 3*n >= min(all, others)
}

func (t *text) elides(i int) bool {
	said := t.raw[:t.words[i].end]
	return strings.HasSuffix(said, "'") || strings.HasSuffix(said, "’")
}

// quote gives the words from i to the end of the clause, cut when they are many.
func (t *text) quote(i int) string {
	j := i
	for j < len(t.words) && (!t.words[j].stop || j-i < 4 && t.words[j].said == ",") && j-i < 9 {
		j++
	}
	cut := j < len(t.words) && !t.words[j].stop
	for cut && j > i+1 && (!t.words[j-1].content || t.elides(j-1)) { // not "… et de", nor "… quelqu'"
		j--
	}
	s := t.raw[t.words[i].start:t.words[j-1].end]
	if cut {
		s += " …"
	}
	return s
}
