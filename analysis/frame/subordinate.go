package frame

import (
	"slices"
	"strings"

	"elenchi/analysis/lexicon"
)

var (
	// wishes and duties give their modality to the clause they introduce.
	wishes = set("souhaiter vouloir aimer espérer désirer demander proposer")
	duties = set("important nécessaire essentiel fondamental indispensable primordial urgent impératif crucial obligatoire")
	// subjects are the clitics that can only be a subject.
	subjects = set("je tu il elle on ils elles")
	quotes   = set("\" « »")
	thirds   = set("il elle ils elles ce ça cela")
)

// concession sets aside "bien que …, " in front of the claim, kept as an opaque remark.
func (p *Parser) concession(us []unit) (*Frame, bool) {
	from := 0
	switch {
	case us[0].norm == "bien" && len(us) > 1 && us[1].norm == "que":
		from = 2
	case us[0].norm == "quoique", us[0].norm == "malgré":
		from = 1
	default:
		return nil, false
	}
	for i := from; i < len(us); i++ {
		if us[i].norm == "," && findFinite(us[i+1:]) >= 0 {
			f := p.clause(us[i+1:])
			if f != nil {
				f.rest("malgré", opaque(us[from:i]))
			}
			return f, true
		}
	}
	return nil, false
}

func opaque(us []unit) *Arg {
	var words []string
	for i := range us {
		words = append(words, us[i].key())
	}
	return &Arg{Concept: strings.Join(words, " ")}
}

// completive reads "X que S". A duty or a wish passes its modality to S; for any other
// verb or adjective, S is what it is about: "il est aberrant que …".
func (p *Parser) completive(us []unit) (*Frame, bool) {
	v := findFinite(us)
	if first := nextFinite(us, 0); first >= 0 && first < v {
		v = first
	}
	if v < 0 {
		return nil, false
	}
	q := v + 1
	governor, duty := us[v].lemma(lexicon.Finite), false
	for ; q < len(us) && us[q].norm != "que"; q++ {
		u := &us[q]
		switch {
		case u.is(lexicon.Infinitive), u.is(lexicon.Participle) && !u.is(lexicon.Noun):
			governor = u.lemma(lexicon.Infinitive, lexicon.Participle)
		case u.is(lexicon.Adjective):
			governor = u.lemma(lexicon.Adjective)
			duty = duties[governor]
		case comparatives[u.norm] && !negations[u.norm], u.punct:
			return nil, false
		case u.is(lexicon.Adverb), negations[u.norm], clitics[u.norm], u.norm == "de":
		default:
			return nil, false
		}
	}
	if q >= len(us)-1 || findFinite(us[q+1:]) < 0 {
		return nil, false
	}
	negated := hasNegation(us[max(0, v-3):v])
	about := us[q+1:]
	if governor == "craindre" || governor == "éviter" || governor == "empêcher" {
		about = expletive(about)
	}
	inner := p.clause(about)
	if inner == nil {
		return nil, false
	}
	if governor == "falloir" || duty || wishes[governor] {
		if inner.Modality == "" || inner.Modality == "possible" {
			inner.Modality = "norme"
			if wishes[governor] && us[0].norm != "je" && us[0].norm != "nous" { // one's own wish is a proposal
				inner.Modality = "souhait"
			}
		}
		if negated {
			inner.Negated = !inner.Negated
			p.settle(inner)
		}
		return inner, true
	}
	f := p.finite(us[:q], v)
	if f == nil {
		return nil, false
	}
	if s := (&Arg{Frame: inner}); f.Theme == nil {
		f.Theme = s
	} else {
		f.rest("que", s)
	}
	return f, true
}

// expletive drops the "ne" of "je crains qu'il ne pleuve", which denies nothing.
func expletive(us []unit) []unit {
	for i := range us {
		if negations[us[i].norm] {
			return us
		}
	}
	return slices.DeleteFunc(slices.Clone(us), func(u unit) bool { return u.norm == "ne" })
}

// pending reports whether a clause opened by "que" still waits for its verb.
func pending(us []unit) bool {
	v := nextFinite(us, 0)
	for i := v + 1; v >= 0 && i < len(us); i++ {
		if us[i].norm == "que" {
			return i > v && i <= v+3 && i+1 < len(us) && findFinite(us[i+1:]) < 0
		}
	}
	return false
}

// relative takes the first relative clause out of us and returns it with its pronoun first.
// In a subject it stops before the verb of the main clause: "les pays qui ont légalisé le
// cannabis | connaissent …".
func relative(us []unit) (main, rel []unit) {
	for r := 1; r < len(us)-1; r++ {
		if !relatives[us[r].norm] && !(us[r].norm == "que" && nominal(us, r)) {
			continue
		}
		v := findFinite(us[r+1:])
		if v < 0 {
			continue
		}
		if findFinite(us[:r]) >= 0 {
			return us[:r], us[r:]
		}
		v += r + 1
		// findFinite prefers the likeliest verb, which may be the main one.
		if first := firstFinite(us[r+1 : v]); first >= 0 {
			v = r + 1 + first
		}
		next := nextFinite(us, v+1)
		if next < 0 {
			return slices.Concat(us[:r], us[v+1:]), us[r : v+1]
		}
		for next > v+1 && (clitics[us[next-1].norm] || us[next-1].punct) {
			next--
		}
		return slices.Concat(us[:r], us[next:]), us[r:next]
	}
	return us, nil
}

// nominal reports whether "que" at i follows a noun, not a verb or a comparison.
func nominal(us []unit, i int) bool {
	u := &us[i-1]
	if !u.is(lexicon.Noun) && (u.id == "" || u.act != nil) || u.is(lexicon.Adverb) || u.act != nil && u.viaV {
		return false
	}
	for j := range us[:i] {
		if comparatives[us[j].norm] || us[j].norm == "ne" || us[j].norm == "tel" || us[j].norm == "même" {
			return false
		}
	}
	return true
}

// sure is a verb that cannot be read otherwise where it stands.
func sure(us []unit, i int) bool {
	u := &us[i]
	if !u.is(lexicon.Finite) || u.id != "" && u.act == nil || notVerb(us, i) {
		return false
	}
	if i > 0 && (determiners[us[i-1].norm] || prepositions[us[i-1].norm]) && !clitics[us[i-1].norm] && !onlyVerb(&u.token) {
		return false
	}
	l := u.lemma(lexicon.Finite)
	return onlyVerb(&u.token) || modals[l] != "" || copulas[l] || l == "avoir" || i > 0 && clitics[us[i-1].norm]
}

func firstFinite(us []unit) int { return nextFinite(us, 0) }

func nextFinite(us []unit, from int) int {
	for i := from; i < len(us); i++ {
		if sure(us, i) {
			return i
		}
	}
	return -1
}

// front separates what precedes a subject pronoun: "en 2020, nous …", or the noun the
// pronoun repeats: "les éoliennes, elles …".
func front(us []unit, v int) (before []unit, rest []unit, at int) {
	if us[0].norm == causal { // "grâce au vélo, le bruit baisse"
		for i := 1; i < v; i++ {
			if us[i].norm == "," {
				return us[:i], us[i+1:], v - i - 1
			}
		}
	}
	i := v
	for i > 0 && (clitics[us[i-1].norm] || (us[i-1].norm == "le" || us[i-1].norm == "la" || us[i-1].norm == "les")) {
		i--
	}
	for ; i < v; i++ {
		n := us[i].norm
		if subjects[n] || n == "nous" && strings.HasSuffix(us[v].norm, "ons") || n == "vous" && strings.HasSuffix(us[v].norm, "ez") {
			break
		}
	}
	if i == 0 || i >= v {
		return nil, us, v
	}
	if thirds[us[i].norm] && us[i-1].norm == "," && !prepositions[us[0].norm] {
		return nil, slices.Concat(us[:i-1], us[i+1:]), v - 2
	}
	return us[:i], us[i:], v - i
}

// asides removes what stands in brackets inside a sentence, unless it holds a figure.
func asides(us []unit) []unit {
	// Quotation marks around a few words are no break: 'une "valeur commune" à tous'.
	for i := 0; i < len(us); i++ {
		if !quotes[us[i].norm] {
			continue
		}
		for j := i + 1; j < len(us) && j <= i+6; j++ {
			if quotes[us[j].norm] {
				if i > 0 && findFinite(us[i+1:j]) < 0 {
					us = slices.Concat(us[:i], us[i+1:j], us[j+1:])
				}
				break
			}
		}
	}
	for i := 1; i < len(us); i++ {
		if us[i].norm != "(" {
			continue
		}
		for j := i + 1; j < len(us) && us[j].norm != "(" && (!isNumber(&us[j]) || len(us[j].norm) == 4); j++ {
			if us[j].norm == ")" {
				us = slices.Concat(us[:i], us[j+1:])
				i--
				break
			}
		}
	}
	return us
}
