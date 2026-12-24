package frame

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"elenchi/analysis/concept"
	"elenchi/analysis/lexicon"
)

// Parser reads clauses with one lexicon and one concept graph. It is safe for concurrent use.
type Parser struct {
	lex    *lexicon.Lexicon
	graph  *concept.Graph
	labels map[string][]label // by first word
	plain  map[string]string  // label words without their accents → as written
	binary map[string]bool    // processes without a middle
}

type label struct {
	words   []string
	id      string
	action  bool
	phrase  bool
	acronym string // set when the label must be written in capitals ("CA", "PL")
}

// NewParser indexes the labels of the graph.
func NewParser(lex *lexicon.Lexicon, g *concept.Graph) *Parser {
	p := &Parser{lex: lex, graph: g, labels: map[string][]label{}, binary: map[string]bool{}, plain: map[string]string{}}
	g.Labels(func(text, id string) {
		l := label{id: id}
		if a := g.Action(id); a != nil {
			l.action, l.phrase = true, a.Phrase
			p.binary[a.Process] = p.binary[a.Process] || a.Binary
		}
		if len([]rune(text)) <= 3 && strings.ToUpper(text) == text && !strings.ContainsFunc(text, unicode.IsDigit) {
			l.acronym = text
		}
		for _, t := range p.tokenize(text) {
			if t.norm == "le" || t.norm == "la" || t.norm == "les" {
				continue
			}
			if l.action && len(l.words) > 0 && determiners[t.norm] { // "louer un logement" is also "louer leur logement"
				continue
			}
			l.words = append(l.words, citation(t))
		}
		if len(l.words) > 0 {
			p.labels[l.words[0]] = append(p.labels[l.words[0]], l)
		}
	})
	for w := range p.labels {
		if x := unaccented(w); x != w {
			p.plain[x] = w
		}
	}
	for _, ls := range p.labels { // longest expression first
		slices.SortStableFunc(ls, func(a, b label) int { return len(b.words) - len(a.words) })
	}
	return p
}

// citation is the base form of a label word: labels are written "voiture particulière".
func citation(t token) string {
	for _, r := range t.readings {
		if r.Lemma == t.norm {
			return t.norm
		}
	}
	if l := t.lemma(lexicon.Noun, lexicon.Adjective, lexicon.Infinitive, lexicon.Finite, lexicon.Participle, lexicon.Adverb); l != "" {
		return l
	}
	return t.norm
}

// unit is a word, or an expression of the concept graph spanning several words.
type unit struct {
	token        // of its first word
	last  int    // end offset
	id    string // concept or action id
	act   *concept.Action
	viaV  bool // the action was recognised through a verb form
	// nothing marks "ne servir à rien": its negation is part of the expression.
	nothing bool
}

// units groups the words of ts. Phrase actions are only looked for on demand.
func (p *Parser) units(ts []token, phrases bool) []unit {
	var out []unit
	for i := 0; i < len(ts); {
		n, l, viaV := p.match(ts, i, phrases)
		u := unit{token: ts[i], last: ts[i].end}
		if n > 0 {
			u.id, u.last, u.viaV = l.id, ts[i+n-1].end, viaV
			u.nothing = ts[i+n-1].norm == "rien"
			if l.action {
				u.act = p.graph.Action(l.id)
				if clitics[u.norm] && n > 1 { // "se porter mieux": the verb is the second word
					u.readings = ts[i+1].readings
				}
			}
			if !l.action && prepositions[u.norm] { // "sans-abri" is a noun
				u.norm = l.id
			}
			i += n
		} else {
			i++
		}
		out = append(out, u)
	}
	return out
}

func (p *Parser) match(ts []token, i int, phrases bool) (int, label, bool) {
	keys := []string{ts[i].norm}
	for _, r := range ts[i].readings {
		if !slices.Contains(keys, r.Lemma) {
			keys = append(keys, r.Lemma)
		}
	}
	best, bestN, bestV := label{}, 0, false
	for _, k := range keys {
		for _, l := range p.labels[k] {
			if len(l.words) < len(best.words) || l.phrase && !phrases || (l.acronym != "" && ts[i].text != l.acronym) {
				continue
			}
			n, viaV, ok := matchWords(ts[i:], l)
			if ok && viaV && bestN == n && !bestV && ts[i].norm == best.words[0] {
				continue // "étudiant" is the student before a form of "étudier"
			}
			if ok && len(l.words) >= len(best.words) { // on a tie the last declared wins: a debate redefines a word
				best, bestN, bestV = l, n, viaV
			}
		}
	}
	return bestN, best, bestV
}

func matchWords(ts []token, l label) (n int, viaV, ok bool) {
	for w, word := range l.words {
		if w > 0 && n < len(ts) && (ts[n].norm == "le" || ts[n].norm == "la" || ts[n].norm == "les") {
			n++
		}
		for w == 1 && viaV && len(l.words) > 2 && n < len(ts) && insists[ts[n].norm] && word != ts[n].norm {
			n++ // "n'a pas besoin de", "met donc fin à"
		}
		if n >= len(ts) {
			return 0, false, false
		}
		for w > 0 && l.action && n+1 < len(ts) && determiners[ts[n].norm] && ts[n].norm != word && word != "de" {
			n++ // "louer leur logement", "payer des impôts"
		}
		hit := (ts[n].norm == word || word == "de" && w > 0 && ts[n].norm == "des") && (l.action || !onlyVerb(&ts[n]))
		for _, r := range ts[n].readings {
			if r.Lemma != word || (r.Tag.IsVerb() && !l.action && len(l.words) == 1) {
				continue
			}
			hit = true
			if r.Tag.IsVerb() && w == 0 {
				viaV = true
			}
		}
		if !hit {
			return 0, false, false
		}
		n++
	}
	return n, viaV, true
}

func onlyVerb(t *token) bool {
	return len(t.readings) > 0 && !t.has(func(x lexicon.Tag) bool { return !x.IsVerb() })
}

// key names a unit in a frame: its concept, or its own word when the graph lacks it.
func (u *unit) key() string {
	if u.id != "" {
		return u.id
	}
	if u.proper {
		return "~" + u.norm
	}
	if l := u.lemma(lexicon.Noun, lexicon.Adjective, lexicon.Infinitive, lexicon.Finite, lexicon.Participle, lexicon.Gerund); l != "" {
		return "~" + l
	}
	return "~" + u.norm
}

// Clause is one analysed piece of a text; offsets are Unicode code points.
type Clause struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
	Frame *Frame `json:"frame,omitempty"`
	// Unread lists the words that the frame leaves out or did not understand.
	Unread []string `json:"unread,omitempty"`
	// Subject and Predicate are the words before the verb and from it, when the clause is
	// simply one after the other.
	Subject   string `json:"subject,omitempty"`
	Predicate string `json:"predicate,omitempty"`
}

// Parse splits a text into clauses and analyses each of them.
func (p *Parser) Parse(text string) []Clause {
	us := causes(p.scale(dropIdle(asides(p.described(p.tokenize(text))))))
	runes := []rune(text)
	var out []Clause
	var before []unit
	var last *Frame
	for _, c := range split(us) {
		full := c
		if before != nil && (connectors[c[0].norm] || us[slices.IndexFunc(us, func(u unit) bool { return u.start == c[0].start })-1].norm == ",") {
			full = share(before, c)
		}
		earlier := before
		before = full
		f := p.clause(full)
		if f == nil {
			f = p.wanted(full)
		}
		if f != nil && f.Modality == "" && demand(full) {
			f.Modality = "norme"
		}
		f = p.turn(f)
		unread := p.unread(full, f)
		if last != nil && f != nil {
			unread = p.refer(earlier, last, full, f, unread)
		}
		last = f
		s, e := c[0].start, c[len(c)-1].last
		k := Clause{Start: s, End: e, Text: string(runes[s:e]), Frame: f, Unread: unread}
		if at := halves(c); at > 0 {
			k.Subject, k.Predicate = strings.TrimSpace(string(runes[s:c[at].start])), string(runes[c[at].start:e])
		}
		out = append(out, k)
	}
	return out
}

// halves returns where the predicate of a plain clause starts, or 0.
func halves(us []unit) int {
	v := findFinite(us)
	if v < 1 || !determiners[us[0].norm] && !startsWithInfinitive(us) || us[0].norm == "ce" && us[1].lemma(lexicon.Finite) == "être" {
		return 0
	}
	for v > 1 && clitics[us[v-1].norm] {
		v--
	}
	if slices.ContainsFunc(us[:v], func(u unit) bool {
		return u.punct || relatives[u.norm] || u.norm == "que" || u.is(lexicon.Finite) && sure(us, slices.IndexFunc(us, func(x unit) bool { return x.start == u.start }))
	}) {
		return 0
	}
	return v
}

// scale reads "à l'échelle européenne" and "au niveau de l'Europe" as "en Europe".
func (p *Parser) scale(us []unit) []unit {
	for i := 1; i+1 < len(us); i++ {
		at := i - 1
		if us[at].norm == "le" && at > 0 {
			at--
		}
		if us[at].norm != "à" || us[i].norm != "échelle" && us[i].norm != "niveau" && us[i].id != "nombre" {
			continue
		}
		j := i + 1
		for j < len(us) && (us[j].norm == "de" || us[j].norm == "le" || us[j].norm == "la") {
			j++
		}
		if j < len(us) && p.isPlace(us[j].id) {
			in := us[at]
			in.norm = "en"
			us = slices.Concat(us[:at], []unit{in}, us[j:])
		}
	}
	return us
}

// wanted reads a title that only names a thing, "un réseau de trains de nuit", as a
// proposal to have it. A lone word or "le réseau" proposes nothing.
func (p *Parser) wanted(us []unit) *Frame {
	add := p.graph.Action("augmenter")
	if us[0].norm == "pas" || len(us) > 1 && connectors[us[0].norm] && us[1].norm == "pas" { // "…, pas des touristes" excludes
		return nil
	}
	for len(us) > 0 && (us[0].punct || connectors[us[0].norm] || us[0].norm == "aussi") {
		us = us[1:]
	}
	if len(us) > 2 && more[us[0].norm] != "" && (us[1].norm == "de" || us[1].norm == "des") { // "moins de voitures en ville"
		if add = p.graph.Action(more[us[0].norm]); add == nil {
			return nil
		}
		f := &Frame{Process: add.Process, Direction: add.Direction, Modality: "norme"}
		if a := p.complements(f, nil, us[2:], false); a != nil && !isNumber(&us[2]) {
			f.set("theme", a)
			return f
		}
		return nil
	}
	if add == nil || len(us) < 2 || determiners[us[0].norm] && us[0].norm != "un" && us[0].norm != "une" && us[0].norm != "des" || !us[0].is(lexicon.Noun) && !determiners[us[0].norm] {
		return nil
	}
	a := p.argument(us)
	if a == nil || a.Frame != nil || a.Concept == "" || strings.HasPrefix(a.Concept, "~") || len(a.Mods) == 0 && a.Of == nil && a.place == nil {
		return nil
	}
	f := &Frame{Process: add.Process, Direction: add.Direction, Modality: "norme"}
	f.set("theme", a)
	return f
}

// demand recognises a proposal without "il faut": "supprimer les péages", "suppression des
// péages", "supprimons les péages".
func demand(us []unit) bool {
	for len(us) > 0 && (us[0].punct || connectors[us[0].norm] || us[0].is(lexicon.Adverb) && us[0].id == "" && !us[0].is(lexicon.Noun)) {
		us = us[1:]
	}
	if len(us) < 2 {
		return false
	}
	u := &us[0]
	if u.norm == "ne" && us[1].is(lexicon.Infinitive) {
		return true
	}
	if u.norm == "que" { // "que les citoyens soient consultés"
		return findFinite(us[1:]) > 0
	}
	main, _ := relative(us)
	if findFinite(main[1:]) >= 0 { // "réduire la vitesse sauve des vies" states a fact
		return false
	}
	switch {
	case u.is(lexicon.Infinitive) && (u.act != nil || !u.is(lexicon.Noun)):
		return true
	case u.act != nil && !u.viaV && u.is(lexicon.Noun) && (us[1].norm == "de" || us[1].norm == "des" || u.act.Process == "lutte"):
		return true
	}
	return u.is(lexicon.Finite) && (strings.HasSuffix(u.norm, "ons") || strings.HasSuffix(u.norm, "ez")) && !u.is(lexicon.Noun)
}

// split cuts at strong punctuation, and before a connector or after a comma when both
// sides have their own verb. A condition stays with the clause it belongs to.
func split(us []unit) [][]unit {
	var out [][]unit
	start := 0
	flush := func(end int) {
		c := us[start:end]
		for len(c) > 0 && c[0].punct {
			c = c[1:]
		}
		for len(c) > 0 && c[len(c)-1].punct {
			c = c[:len(c)-1]
		}
		if len(c) > 1 {
			out = append(out, c)
		}
	}
	// reach is where the clause starting at i ends at the latest.
	reach := func(i int) int {
		for ; i < len(us); i++ {
			if us[i].punct && us[i].norm != "," || connectors[us[i].norm] && us[i].norm != "et" {
				return i
			}
		}
		return i
	}
	for i := range us {
		switch {
		case us[i].punct && us[i].norm != ",":
			flush(i)
			start = i + 1
		case i > start && (us[i].norm == "," || connectors[us[i].norm]):
			left, right := us[start:i], us[i+1:max(i+1, reach(i+1))]
			if conditions[left[0].norm] || len(left) > 1 && left[0].norm == "là" && left[1].norm == "où" || (len(right) > 0 && conditions[right[0].norm]) {
				continue
			}
			if pending(left) { // "je souhaite que le vote, dès 16 ans, soit …"
				continue
			}
			if len(left) > 2 && left[0].norm == "ce" && left[1].norm == "qui" {
				continue // "ce qui compte, c'est …"
			}
			if v := findFinite(left); v == len(left)-1 && us[i].norm != "," {
				continue // "il est donc faux": inside the clause
			} else if (v >= 0 || startsWithInfinitive(left) && us[i].norm != "," && us[i].norm != "et") && (findFinite(right) >= 0 || startsWithInfinitive(right) && lastInfinitive(left) > 0) {
				flush(i)
				start = i
			}
		}
	}
	flush(len(us))
	return out
}

// notVerb rejects a finite reading that the form allows but hardly ever has: "contre",
// "membre", or "politiques" without "tu".
func notVerb(us []unit, i int) bool {
	u := &us[i]
	if i > 0 && clitics[us[i-1].norm] {
		return false
	}
	if prepositions[u.norm] {
		return true
	}
	if i > 0 && pronounEn(us, i-1) {
		return false
	}
	if u.act != nil && u.viaV || !u.is(lexicon.Noun) && !u.is(lexicon.Adjective) {
		return false
	}
	l := u.lemma(lexicon.Finite)
	return rare[l] || strings.HasSuffix(u.norm, "es") && strings.HasSuffix(l, "er")
}

// pronounEn recognises "en" before a verb: "il en résulte", "n'en veut plus".
func pronounEn(us []unit, i int) bool {
	return us[i].norm == "en" && i > 0 && clitics[us[i-1].norm]
}

// findFinite returns the index of the main finite verb, or -1. Many French forms are both
// noun and verb ("baisse", "centre"); the neighbours decide.
func findFinite(us []unit) int {
	best, bestScore := -1, 0
	for i := range us {
		u := &us[i]
		if !u.is(lexicon.Finite) || (u.id != "" && u.act == nil) && !risks(us, i) || notVerb(us, i) {
			continue
		}
		score := 1
		if onlyVerb(&u.token) {
			score += 4
		}
		if u.act != nil {
			score += 2
		}
		l := u.lemma(lexicon.Finite)
		if modals[l] != "" || lights[l] || copulas[l] || l == "avoir" {
			score += 3
		}
		if i > 0 {
			prev := &us[i-1]
			switch {
			case clitics[prev.norm], relatives[prev.norm],
				i > 1 && clitics[us[i-2].norm] && (prev.norm == "le" || prev.norm == "la" || prev.norm == "les"), // "ne le réduit pas"
				prev.norm == "ce" && l == "être", // "c'est"
				prev.text == "l" && l == "avoir": // "une étude l'a mesuré"
				score += 4
			case determiners[prev.norm] && !((prev.norm == "le" || prev.norm == "la" || prev.norm == "les") && onlyVerb(&u.token)):
				score -= 9
			case prepositions[prev.norm] && !pronounEn(us, i-1):
				score -= 9
			case prev.is(lexicon.Adjective) && !prev.is(lexicon.Noun):
				score--
			}
		}
		if i+1 < len(us) {
			next := &us[i+1]
			if determiners[next.norm] || next.is(lexicon.Infinitive) || negations[next.norm] {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

// risks recognises the verb of "la crise risque de durer".
func risks(us []unit, i int) bool {
	return i > 0 && i+2 < len(us) && us[i].lemma(lexicon.Finite) == "risquer" && us[i+1].norm == "de" && us[i+2].is(lexicon.Infinitive) && !determiners[us[i-1].norm]
}

func (p *Parser) clause(us []unit) *Frame {
	for len(us) > 0 && (us[0].punct || connectors[us[0].norm] || (us[0].norm == "que" && len(us) > 1)) {
		us = us[1:]
	}
	if len(us) == 0 {
		return nil
	}
	if f := p.pseudocleft(us); f != nil {
		return f
	}
	if f := p.cleft(us); f != nil {
		return f
	}
	if f, ok := p.concession(us); ok {
		return f
	}
	if f, ok := p.conditional(us); ok {
		return f
	}
	// "Martin écrit que …", "il est faux que …": keep what is said.
	for i := 1; i < len(us)-1; i++ {
		if us[i].norm != "que" {
			continue
		}
		said, not, untrue := false, false, false
		for j := range us[:i] {
			u := &us[j]
			if reporting[u.lemma(lexicon.Finite)] || reporting[u.lemma(lexicon.Infinitive)] || reporting[u.lemma(lexicon.Participle)] {
				said, not = true, not || hasNegation(us[max(0, j-3):j])
			}
			not = not || u.norm == "ne" && us[min(i-1, j+1)].lemma(lexicon.Finite) == "être" // "il n'est pas vrai que"
			untrue = untrue || u.lemma(lexicon.Adjective) == "faux"
		}
		if !said && !untrue {
			break
		}
		if findFinite(us[i+1:]) < 0 {
			break
		}
		f := p.clause(us[i+1:])
		if f != nil && not != untrue {
			f.Negated = !f.Negated
			p.settle(f)
		}
		return f
	}
	if f, ok := p.completive(us); ok {
		return f
	}
	us, rel := relative(us)
	if rel != nil && rel[0].norm == "qui" && len(us) > 2 && us[0].norm == "ce" && us[1].lemma(lexicon.Finite) == "être" && !hasNegation(us) {
		return p.clause(slices.Concat(us[2:], rel[1:])) // "ce sont les voitures qui polluent"
	}
	var f *Frame
	if v := findFinite(us); v < 0 {
		f = p.verbless(us)
	} else {
		f = p.finite(us, v)
	}
	if f != nil && rel != nil {
		a := &Arg{Frame: p.clause(rel[1:])}
		if a.Frame == nil {
			a = opaque(rel[1:])
		}
		f.rest(rel[0].norm, a)
	}
	return f
}

func (p *Parser) conditional(us []unit) (*Frame, bool) {
	if len(us) > 3 && us[0].norm == "là" && us[1].norm == "où" { // "là où le bruit baisse, …"
		us = us[1:]
		us = append([]unit{{token: token{text: us[0].text, norm: "quand", start: us[0].start, end: us[0].end}, last: us[0].last}}, us[1:]...)
	}
	at, end := -1, len(us)
	for i := range us {
		if conditions[us[i].norm] && i+2 < len(us) {
			at = i
			break
		}
	}
	if at < 0 {
		return nil, false
	}
	var main []unit
	if at == 0 {
		for i := range us {
			if us[i].norm == "," {
				end = i
				break
			}
		}
		if end >= len(us)-1 {
			return nil, false
		}
		main = us[end+1:]
	} else {
		main = us[:at]
	}
	f, cond := p.clause(main), p.clause(us[at+1:end])
	if f != nil && cond != nil && f.Cause == nil {
		f.Cause = &Arg{Frame: cond}
	}
	return f, f != nil
}

// verbless reads "Fermer le centre aux voitures" and "La fermeture du centre".
func (p *Parser) verbless(us []unit) *Frame {
	if f := p.stance(us); f != nil {
		return f
	}
	for i := range us {
		if us[i].is(lexicon.Infinitive) && (i == 0 || !determiners[us[i-1].norm]) {
			return p.predicate(us[i:], 0, hasNegation(us[:i]))
		}
	}
	if a := p.argument(us); a != nil {
		return a.Frame
	}
	return nil
}

func hasNegation(us []unit) bool {
	for i := range us {
		if us[i].norm == "ne" {
			return true
		}
	}
	return false
}

type opts struct {
	negated, passive, causative, main bool
	modality                          string
}

// finite reads a clause around its verb. Comparisons and adverbs are set aside first and
// kept as restrictions: "plus cher que le bus" is not "cher".
func (p *Parser) finite(us []unit, v int) *Frame {
	before, us, v := front(us, v)
	negated := hasNegation(us[max(0, v-3):v])
	var compared *Arg
	var how string
	if !negated {
		us, compared, how = p.comparison(us, v)
	}
	var manner []string
	for i := v + 1; i < len(us); i++ {
		u := &us[i]
		if !u.punct && u.act == nil && !connectors[u.norm] && !fillers[u.norm] && !mainly[u.norm] && !(negations[u.norm] && negated) && !quantifier(us[i:]) &&
			(degrees[u.norm] || u.id == "" && u.is(lexicon.Adverb) && !u.is(lexicon.Adjective) && !u.is(lexicon.Noun) && !prepositions[u.norm] && !determiners[u.norm]) {
			if superlative(us, i) && i > 1 && !copulas[us[i-2].lemma(lexicon.Finite, lexicon.Infinitive)] {
				continue // "les plus riches": it belongs to the noun phrase
			}
			if s := synonyms[u.norm]; s != "" {
				manner = append(manner, s)
			} else {
				manner = append(manner, u.norm)
			}
		}
	}
	f := p.predicate(us, v, negated)
	if f == nil {
		return nil
	}
	if len(before) > 1 && prepositions[before[0].norm] {
		p.complements(f, nil, before, false)
	}
	if compared != nil {
		f.rest(how, compared)
	}
	if enough(us, v, f, manner) {
		manner = nil
	}
	if len(manner) == 1 && more[manner[0]] != "" && f.Process == "quantite" && v > 0 && us[v-1].norm == "y" {
		manner = nil // "il y a moins de bus"
	}
	if f.Process == "~avoir" && v > 0 && us[v-1].norm == "y" { // "il y a des trains" is "des trains existent"
		f.Process = "~exister"
	}
	if manner != nil {
		slices.Sort(manner)
		f.rest("manière", &Arg{Concept: "~" + strings.Join(slices.Compact(manner), " ")})
	}
	if f.Modality == "" && v > 0 && (us[v].norm == "soient" || us[v].norm == "soit") {
		f.Modality = "norme" // "que des lignes soient créées"
	}
	if f.Modality == "" && isFuture(&us[v]) {
		f.Modality = "futur"
	}
	return f
}

// superlative recognises "plus" and "moins" in "les plus riches".
func superlative(us []unit, i int) bool {
	return i > 0 && i+1 < len(us) && (us[i].norm == "plus" || us[i].norm == "moins") &&
		(us[i-1].norm == "le" || us[i-1].norm == "la" || us[i-1].norm == "les") && us[i+1].is(lexicon.Adjective)
}

// enough reads "il y a trop de bus", "les bus sont trop rares" and "il n'y a pas assez de
// bus" as one process, being too many or too few.
func enough(us []unit, v int, f *Frame, manner []string) bool {
	if len(manner) != 1 || f.Theme == nil {
		return false
	}
	direction := 0
	switch there := f.Process == "~avoir" && v > 0 && us[v-1].norm == "y"; {
	case manner[0] == "trop" && !f.Negated && (there || f.Process == "~nombreux"):
		direction = 1
	case manner[0] == "trop" && !f.Negated && f.Process == "~rare":
		direction = -1
	case manner[0] == "assez" && f.Negated && (there || f.Process == "~nombreux"):
		direction = -1
	default:
		return false
	}
	f.Process, f.Direction, f.Negated = "suffisance", direction, false
	return true
}

// comparison removes "que …" after "plus", "moins" or "aussi" and returns what it compares to.
func (p *Parser) comparison(us []unit, v int) ([]unit, *Arg, string) {
	for i := v + 1; i < len(us); i++ {
		if !comparatives[us[i].norm] {
			continue
		}
		for j := i + 1; j < len(us) && !us[j].punct; j++ {
			if us[j].norm == "que" {
				if a := p.argument(us[j+1:]); a != nil {
					return slices.Concat(us[:i], us[i+1:j]), a, us[i].norm + " que"
				}
			}
		}
		break
	}
	return us, nil, ""
}

// isFuture recognises "baissera", "va baisser" being read by its auxiliary.
func isFuture(u *unit) bool {
	for _, r := range u.readings {
		if r.Tag != lexicon.Finite {
			continue
		}
		stem, irregular := futureStems[r.Lemma]
		if !irregular {
			stem = strings.TrimSuffix(r.Lemma, "e")
		}
		if end, ok := strings.CutPrefix(u.norm, stem); ok && futureEndings[end] {
			return true
		}
	}
	return false
}

func (p *Parser) predicate(us []unit, v int, negated bool) *Frame {
	subject := us[:v]
	for len(subject) > 0 && clitics[subject[len(subject)-1].norm] {
		subject = subject[:len(subject)-1]
	}
	o := opts{negated: negated}
	for i := v + 1; i < len(us); i++ {
		if us[i].norm == "que" && o.negated && (!us[i-1].is(lexicon.Infinitive) || findFinite(us[i+1:]) < 0) { // "ne … que" restricts, it does not deny
			o.negated = false
		}
		if mainly[us[i].norm] {
			o.main = true
		}
	}
	// next skips what may stand between an auxiliary and the verb it introduces.
	next := func(i int) int {
		if i+1 < len(us) && us[i].norm == "avant" && us[i+1].norm == "tout" {
			i += 2
		}
		for j := i; j < len(us) && (clitics[us[j].norm] || negations[us[j].norm] || us[j].norm == "en" || negated && us[j].norm == "que" || // "ne peut que l'affaiblir"
			us[j].norm == "le" || us[j].norm == "la" || us[j].norm == "les" ||
			us[j].is(lexicon.Adverb) && !us[j].is(lexicon.Adjective)); j++ {
			if j+1 < len(us) && us[j+1].is(lexicon.Infinitive) { // "doit nous amener", "devrait pas s'appuyer"
				return j + 1
			}
		}
		for i < len(us) && (negations[us[i].norm] && !us[i].is(lexicon.Participle) || us[i].norm == "de" || us[i].norm == "à" || us[i].norm == "que" || us[i].norm == "même" ||
			(us[i].is(lexicon.Adverb) && !us[i].is(lexicon.Adjective) && !prepositions[us[i].norm] && us[i].act == nil)) {
			i++
		}
		return i
	}
	for i := v; i < len(us); {
		u := &us[i]
		l := u.lemma(lexicon.Finite, lexicon.Infinitive, lexicon.Participle)
		n := next(i + 1)
		ahead := func(t lexicon.Tag) bool { return n < len(us) && us[n].is(t) }
		if modals[l] != "" && n < len(us) && (prepositions[us[n].norm] || prepositions[us[n-1].norm]) {
			// "ne peut pas au 21e siècle traiter …": the complement goes after the verb.
			for j := n + 1; j < len(us) && !us[j].punct; j++ {
				if us[j].is(lexicon.Infinitive) && !us[j].is(lexicon.Noun) && !prepositions[us[j-1].norm] {
					us = slices.Concat(us[:n], us[j:], us[n:j])
					break
				}
			}
			u = &us[i]
		}
		switch {
		case modals[l] != "" && ahead(lexicon.Infinitive):
			o.modality = modals[l]
			i = n
			continue
		case attempts[l] && ahead(lexicon.Infinitive): // "essayer de réduire" aims at "réduire"
			i = n
			continue
		case stops[l] && ahead(lexicon.Infinitive) && us[n-1].norm == "de":
			o.negated = !o.negated
			i = n
			continue
		case l == "falloir" && i+1 < len(us) && p.graph.Action("augmenter") != nil:
			// "il faut des trains": there should be some, or more of them.
			rest, act := us[n:], p.graph.Action("augmenter")
			if len(rest) > 2 && (rest[0].norm == "plus" || rest[0].norm == "moins" || rest[0].norm == "davantage") && (rest[1].norm == "de" || rest[1].norm == "des") {
				if rest[0].norm == "moins" {
					act = p.graph.Action("diminuer")
				}
				rest = rest[2:]
			}
			if act != nil && len(rest) > 0 && rest[0].norm != "que" {
				f := &Frame{Process: act.Process, Direction: act.Direction, Modality: "norme", Negated: o.negated}
				if object := p.complements(f, nil, rest, false); object != nil {
					f.set("theme", object)
				}
				p.settle(f)
				return f
			}
		case l == "aller" && ahead(lexicon.Infinitive):
			o.modality = "futur"
			i = n
			continue
		case lights[l] && ahead(lexicon.Infinitive):
			o.causative = true
			i = n
			continue
		case l == "avoir" && p.purpose(us, n, subject, o) != nil:
			return p.purpose(us, n, subject, o)
		case l == "avoir" && !o.negated && v > 0 && us[v-1].norm == "y" && i+3 < len(us) && more[us[i+1].norm] != "" && (us[i+2].norm == "de" || us[i+2].norm == "des") && p.graph.Action(more[us[i+1].norm]) != nil:
			act := p.graph.Action(more[us[i+1].norm]) // "il y a moins de bus"
			f := &Frame{Process: act.Process, Direction: act.Direction, Modality: o.modality}
			if object := p.complements(f, nil, us[i+3:], false); object != nil {
				f.set("theme", object)
			}
			p.settle(f)
			return f
		case copulas[l] && n+2 < len(us) && us[n].act != nil && us[n].act.Process == "capacite-de" && us[n+1].norm == "de" && us[n+2].is(lexicon.Infinitive):
			o.negated = o.negated != (us[n].act.Direction < 0) // "être incapable de" is "ne pas pouvoir"
			o.modality = "possible"
			i = n + 2
			continue
		case l == "avoir" && ahead(lexicon.Participle) && us[n-1].norm != "de":
			i = n
			continue
		case l == "voir" && !u.is(lexicon.Participle): // "voir ses ventes chuter"
			for j := i + 2; j < len(us); j++ {
				if us[j].is(lexicon.Infinitive) {
					f := p.build(&us[j], us[i+1:j], us[j+1:], o)
					if f.Holder == nil {
						f.Holder = p.argument(subject)
					}
					return f
				}
			}
		case l == "rendre" && u.act == nil:
			// "rendre le vote obligatoire": what follows is said of the object.
			for j := i + 2; j < len(us) && !us[j].punct && (!prepositions[us[j].norm] || us[j].norm == "de"); j++ {
				if us[j].is(lexicon.Adjective) && (!us[j].is(lexicon.Noun) || role(us[j].act, "subject", "") == "theme") && (j+1 == len(us) || us[j+1].punct || prepositions[us[j+1].norm]) {
					f := p.copula(us, j, us[i+1:j], o)
					if f.Cause == nil {
						f.Cause = p.argument(subject)
					}
					return f
				}
			}
		case l == "faire" && u.act == nil && i+3 < len(us) && us[i+1].norm == "de":
			// "faire de l'Europe une fédération"
			for j := i + 3; j < len(us)-1; j++ {
				if us[j].norm == "un" || us[j].norm == "une" {
					f := p.copula(us, j, us[i+2:j], o)
					if f != nil && f.Cause == nil {
						f.Cause = p.argument(subject)
					}
					return f
				}
			}
		case copulas[l] && ahead(lexicon.Infinitive) && us[n-1].norm == "à" && !us[n].is(lexicon.Noun): // "est à valoriser"
			o.modality, o.passive = "norme", true
			return p.build(&us[n], subject, us[n+1:], o)
		case copulas[l] && n < len(us):
			return p.copula(us, n, subject, o)
		}
		return p.build(u, subject, us[i+1:], o)
	}
	return nil
}

// copula reads what follows "être": a participle, an adjective or a noun.
func (p *Parser) copula(us []unit, i int, subject []unit, o opts) *Frame {
	// "Le loyer est de 700 euros": the figure is the claim.
	if q, n := p.quantity(us[i:]); q != nil && us[i-1].norm == "de" {
		f := &Frame{Process: "valeur", Direction: 1, Negated: o.negated, Modality: o.modality, Theme: p.argument(subject), Extent: q}
		if unit := p.complements(f, nil, us[i+n:], false); unit != nil {
			f.rest("unité", unit)
		}
		return f
	}
	// "Je suis pour la taxe" is "je soutiens la taxe".
	if us[i].norm == "accord" && i+2 < len(us) && us[i+1].norm == "avec" { // "d'accord avec"
		us, i = slices.Clone(us), i+1
		us[i].norm = "pour"
	}
	if side := map[string]string{"pour": "soutenir", "contre": "rejeter"}[us[i].norm]; side != "" && i+1 < len(us) && p.graph.Action(side) != nil {
		act := p.graph.Action(side)
		f := &Frame{Process: act.Process, Direction: act.Direction, Negated: o.negated, Modality: o.modality, Theme: p.argument(us[i+1:]), Cause: p.argument(subject)}
		p.settle(f)
		return f
	}
	if f := p.goal(us, subject, i, o); f != nil {
		return f
	}
	if f := p.swapped(us, i, subject, o); f != nil {
		return f
	}
	if us[i].viaV && us[i].is(lexicon.Adjective) && !us[i].is(lexicon.Participle) { // "sont inquiètes" is not "inquiéter"
		us = slices.Clone(us)
		us[i].act, us[i].id, us[i].viaV = nil, "", false
	}
	noun := false
	var ahead []string // "une belle langue"
	for i < len(us)-1 && us[i].act == nil && (determiners[us[i].norm] || preposed[us[i].lemma(lexicon.Adjective)] || noun && (us[i].norm == "de" || coordinator(&us[i]))) {
		noun = noun || determiners[us[i].norm]
		switch l := us[i].lemma(lexicon.Adjective); {
		case l == "principal":
			o.main = true
		case !determiners[us[i].norm] && preposed[l]:
			ahead = append(ahead, "~"+l)
		}
		i++
	}
	if results[us[i].norm] && noun && i+2 < len(us) && us[i+1].norm == "de" && p.graph.Action("provenir") != nil { // "est le fruit de"
		u := us[i]
		u.act = p.graph.Action("provenir")
		return p.build(&u, subject, us[i+1:], o)
	}
	u := &us[i]
	o.passive = u.is(lexicon.Participle) && (u.viaV || u.act == nil) && !(noun && u.is(lexicon.Noun)) // "est une entreprise"
	if u.act == nil && !o.passive {
		f := &Frame{Process: u.key(), Direction: 1, Negated: o.negated, Modality: o.modality, Main: o.main, Theme: p.argument(subject)}
		// "une langue neutre" is more than "une langue".
		if more := p.complements(f, nil, us[i+1:], false); more != nil {
			f.rest("attribut", more)
		}
		if ahead != nil {
			f.rest("qualité", &Arg{Concept: strings.Join(ahead, " ")})
		}
		p.settle(f)
		return f
	}
	return p.build(u, subject, us[i+1:], o)
}

// build assembles the frame of one predicate.
func (p *Parser) build(u *unit, subject, rest []unit, o opts) *Frame {
	act := u.act
	if act != nil && act.Needs != "" && !slices.ContainsFunc(rest, func(x unit) bool { return x.norm == act.Needs || (act.Needs == "de" && x.norm == "des") }) {
		act = nil
	}
	if act != nil && u.nothing {
		o.negated = false
	}
	f := &Frame{Direction: 1, Negated: o.negated, Modality: o.modality, Main: o.main}
	if act != nil {
		f.Process, f.Direction = act.Process, act.Direction
	} else {
		l := u.lemma(lexicon.Infinitive, lexicon.Finite, lexicon.Participle, lexicon.Gerund, lexicon.Noun, lexicon.Adjective)
		if o.passive { // "limitée" is "limiter", whatever else the word may be
			l = u.lemma(lexicon.Participle)
		}
		if l == "" {
			l = u.norm
		}
		f.Process = "~" + l
	}
	object := p.complements(f, act, rest, o.passive)
	switch {
	case object == nil:
	case role(act, "subject", "") == "theme" && len(subject) > 0: // "le latin est équitable et neutre"
		f.rest("attribut", object)
	default:
		f.set(role(act, "object", "theme"), object)
	}
	if s := p.argument(subject); s != nil {
		r := "cause"
		switch {
		case o.causative:
		case o.passive:
			r = role(act, "object", "theme")
		case act != nil && act.Scalar && object == nil:
			r = "theme"
		default:
			r = role(act, "subject", "cause")
		}
		if s.place != nil && f.Place == nil && r != "place" {
			f.Place, s.place = s.place, nil
		}
		f.set(r, s)
	}
	p.settle(f)
	return f
}

func role(act *concept.Action, key, def string) string {
	if act != nil && act.Roles[key] != "" {
		return act.Roles[key]
	}
	return def
}

func (f *Frame) set(role string, a *Arg) {
	slot := map[string]**Arg{"theme": &f.Theme, "place": &f.Place, "cause": &f.Cause, "holder": &f.Holder}[role]
	if *slot == nil {
		*slot = a
	}
	if a.main {
		f.Main = true
	}
	if a.place != nil && f.Place == nil && role != "place" {
		f.Place, a.place = a.place, nil
	}
	if a.place != nil && a.Of == nil && a.Concept != "" {
		a.Of, a.place = a.place, nil // two places: each keeps its own
	}
}

// add is set for a complement: one that finds its role taken is kept under its preposition.
func (f *Frame) add(role, prep string, a *Arg) {
	if role == "holder" && f.Holder != nil || role == "place" && f.Place != nil {
		f.rest(prep, a)
		return
	}
	f.set(role, a)
}

func (f *Frame) rest(prep string, a *Arg) {
	if f.Rest == nil {
		f.Rest = map[string]*Arg{}
	}
	if f.Rest[prep] == nil {
		f.Rest[prep] = a
	}
}

// settle rewrites equivalent forms into one: not allowed → forbidden, and a better health
// of someone → that person is in better health.
func (p *Parser) settle(f *Frame) {
	if f.Negated && p.binary[f.Process] && (f.Modality == "" || f.Modality == "norme") {
		f.Negated, f.Direction = false, -f.Direction
	}
	if t := f.Theme; t != nil && t.Frame == nil && (f.Process == "quantite" || f.Process == "qualite") {
		if c := p.graph.Concept(t.Concept); c != nil && c.Measures != "" {
			switch {
			case t.Of != nil:
				f.Process, f.Theme = c.Measures, t.Of
			case f.Holder != nil:
				f.Process, f.Theme, f.Holder = c.Measures, f.Holder, nil
			}
		}
	}
}

// complements reads what follows a predicate, fills the roles and returns the direct object.
func (p *Parser) complements(f *Frame, act *concept.Action, us []unit, passive bool) *Arg {
	var object *Arg
	for i := 0; i < len(us); {
		u := &us[i]
		if u.punct || clitics[u.norm] || mainly[u.norm] || negations[u.norm] && !determiners[u.norm] || u.norm == "que" || connectors[u.norm] {
			i++
			continue
		}
		prep := ""
		if prepositions[u.norm] {
			prep = u.norm
			// "perdre du temps", "émettre de la fumée": a partitive, not a preposition.
			if prep == "de" && object == nil && role(act, "de", "") == "" && !(i+1 < len(us) && isNumber(&us[i+1])) && !passive && (act == nil || !act.Scalar && act.Needs == "") {
				prep = ""
			}
			i++
		} else if u.norm == "des" && role(act, "de", "") != "" {
			prep = "de"
			i++
		} else if u.is(lexicon.Adverb) && u.id == "" && !u.is(lexicon.Noun) && !quantifier(us[i:]) {
			i++
			continue
		}
		end := i
		for end < len(us) && !us[end].punct && !(end > i && prepositions[us[end].norm] && us[end].norm != "de" && !(us[end].norm == "à" && us[end-1].norm == "droit")) {
			// "réduire le trafic de 30 %": the amount is not part of the object.
			if end > i && determiners[us[end].norm] && fresh(us, i, end) {
				break
			}
			if end > i && us[end].norm == "de" && end+1 < len(us) && isNumber(&us[end+1]) {
				break
			}
			end++
		}
		end = enumeration(us, i, end)
		chunk := us[i:end]
		if len(chunk) == 0 {
			i = max(end, i+1)
			continue
		}
		if q, n := p.quantity(chunk); q != nil && n == len(chunk) {
			if prep == "" || prep == "de" {
				f.Extent = q
			} else { // "en 2019": a date is a name, not an amount
				f.rest(prep, &Arg{Concept: "~" + chunk[n-1].norm})
			}
			i = end
			continue
		}
		if when := times[chunk[len(chunk)-1].norm]; when != "" && (prep == "" || prep == "en") &&
			(len(chunk) == 1 || len(chunk) == 2 && determiners[chunk[0].norm] && chunk[0].norm != "un") {
			f.rest("quand", &Arg{Concept: "~" + when})
			i = end
			continue
		}
		// An action noun or an infinitive takes everything that follows it.
		if p.opensFrame(chunk) {
			chunk, end = us[i:], len(us)
		}
		a := p.argument(chunk)
		if a == nil {
			a = p.quality(chunk)
		}
		i = end
		if a == nil {
			continue
		}
		isPlace := a.Concept != "" && p.graph.Concept(a.Concept) != nil && p.graph.Concept(a.Concept).Kind == "place"
		known := !strings.HasPrefix(a.Concept, "~")
		switch {
		case prep == "" && object == nil && !passive:
			object = a
		case prep == "":
			f.rest("précision", a)
		case prep == causal && f.Cause == nil:
			f.Cause = a
		case role(act, prep, "") != "" && !(isPlace && act.Roles[prep] == "theme" && f.Theme != nil):
			f.set(act.Roles[prep], a)
		case isPlace, prep == "dans" && a.Concept != "", (prep == "en" || prep == "sur" || prep == "chez") && !known && a.Concept != "":
			f.add("place", prep, a)
		case prep == "à" && chunk[0].proper: // "à Lyon"
			f.add("place", prep, a)
		case prep == "par" && passive:
			f.set("cause", a)
		case prep == "à", prep == "pour":
			f.add("holder", prep, a)
		default:
			f.rest(prep, a)
		}
	}
	return object
}

// quality reads what only holds an adjective of the graph: "une ressource | négligeable".
func (p *Parser) quality(us []unit) *Arg {
	for i := range us {
		if a := us[i].act; a != nil && us[i].is(lexicon.Adjective) {
			return &Arg{Frame: &Frame{Process: a.Process, Direction: a.Direction}}
		}
	}
	return nil
}

// fresh reports whether the determiner at i opens another noun phrase than the one that
// starts at from: "sans réserve | la proposition".
func fresh(us []unit, from, i int) bool {
	prev := &us[i-1]
	if us[i].norm == "des" || determiners[prev.norm] || prepositions[prev.norm] || prev.punct || connectors[prev.norm] || coordinator(prev) || prev.is(lexicon.Adverb) || prev.norm == "que" {
		return false
	}
	for _, u := range us[from:i] {
		if u.is(lexicon.Infinitive) || u.act != nil {
			return false
		}
	}
	return !superlative(us, i+1)
}

func (p *Parser) opensFrame(us []unit) bool {
	for i := range us {
		if determiners[us[i].norm] {
			continue
		}
		return us[i].act != nil && !us[i].is(lexicon.Adjective) || us[i].is(lexicon.Infinitive) && !us[i].is(lexicon.Noun)
	}
	return false
}

// argument reads a noun phrase, or an infinitive used as one.
func (p *Parser) argument(us []unit) *Arg {
	for len(us) > 0 && (us[0].punct || connectors[us[0].norm] || clitics[us[0].norm]) {
		us = us[1:]
	}
	if len(us) > 2 && us[1].norm == "," { // "Oui, le trafic …"
		us = us[2:]
	}
	// "Au centre-ville, le dioxyde d'azote …": a place set in front.
	if len(us) > 2 && prepositions[us[0].norm] && us[0].norm != "de" {
		for i := 2; i < len(us); i++ {
			if us[i].norm == "," {
				front, a := p.argument(us[1:i]), p.argument(us[i+1:])
				if a != nil && front != nil && a.Frame == nil && a.place == nil {
					a.place = front
				}
				return a
			}
		}
	}
	if parts, or := members(us); parts != nil {
		a := &Arg{Or: or}
		for _, part := range parts {
			if b := p.argument(part); b != nil {
				if b.place != nil && a.place == nil {
					a.place, b.place = b.place, nil
				}
				a.main = a.main || b.main
				a.And = append(a.And, b)
			}
		}
		if len(a.And) > 1 {
			return a
		}
	}
	a := &Arg{}
	below := len(us) > 4 && us[0].norm == "moins" && us[1].norm == "de" && us[3].norm == "sur" // "moins d'un sur cinq"
	if below {
		us = us[2:]
	}
	// "un adulte sur trois", "un sur cinq": a share of the noun.
	for i := 1; i+1 < len(us); i++ {
		if x, y := count(&us[0]), count(&us[i+1]); us[i].norm == "sur" && x > 0 && y > x {
			a.Quantity = &Quantity{x / y, x / y, true}
			if below {
				a.Quantity.Low = 0
			}
			us = slices.Concat(us[1:i], us[i+2:])
			break
		}
	}
	if len(us) > 1 && us[0].norm == "de" && us[1].lemma(lexicon.Adjective) == "nombreux" { // "de nombreux logements"
		a.Quantity, us = &Quantity{.5, 1, true}, us[2:]
	}
	if q, n := p.quantity(us); q != nil {
		a.Quantity, us = q, us[n:]
	}
	for i := 0; i < len(us); i++ {
		u := &us[i]
		if superlative(us, i) {
			a.Mods = append(a.Mods, "~"+u.norm)
			continue
		}
		if vague[u.norm] && i+2 < len(us) && us[i+1].norm == "de" { // "le processus d'élargissement"
			continue
		}
		if u.norm == "propre" && i > 0 && determiners[us[i-1].norm] { // "leur propre langue"
			continue
		}
		if determiners[u.norm] || u.norm == "de" || u.punct || negations[u.norm] {
			continue
		}
		if prepositions[u.norm] {
			break
		}
		if u.is(lexicon.Infinitive) && u.id == "" && !u.is(lexicon.Noun) || u.act != nil && (u.is(lexicon.Infinitive) || u.is(lexicon.Noun)) && !(i > 0 && preposed[u.lemma(lexicon.Adjective)]) {
			a.Frame = p.nominal(u, us[i+1:])
			return a
		}
		if adj := u.lemma(lexicon.Adjective); u.id == "" && preposed[adj] && i+1 < len(us) && !prepositions[us[i+1].norm] {
			switch adj {
			case "principal":
				a.main = true
			case "vrai", "véritable": // they only insist
			default:
				a.Mods = append(a.Mods, "~"+adj)
			}
			continue
		}
		if u.act != nil && !u.is(lexicon.Noun) { // an adjective of the graph, not a thing
			continue
		}
		a.Concept = u.key()
		if p.isPlace(u.id) && inhabitants(us, i) { // "les Européens": those who live there
			a.Concept, a.place = "habitant", &Arg{Concept: u.id}
		} else if p.isPlace(u.id) && u.id != "union-europeenne" && u.last == u.end && u.is(lexicon.Adjective) && !strings.HasSuffix(u.norm, "e") && (i > 0 && (us[i-1].norm == "le" || us[i-1].norm == "en") || len(us) == 1) { // "l'espagnol", "en français": the language
			a.Concept = "~" + u.norm
		}
		p.modifiers(a, us[i+1:])
		slices.Sort(a.Mods)
		return a
	}
	if a.Quantity != nil {
		return a
	}
	return nil
}

func (p *Parser) isPlace(id string) bool {
	c := p.graph.Concept(id)
	return c != nil && c.Kind == "place"
}

// inhabitants tells "les Français" from "la France" and "le français".
func inhabitants(us []unit, i int) bool {
	if !us[i].is(lexicon.Adjective) {
		return false
	}
	if i > 0 && determiners[us[i-1].norm] {
		return strings.HasSuffix(us[i-1].norm, "s")
	}
	return strings.HasSuffix(us[i].norm, "s") && !strings.HasSuffix(us[i].lemma(lexicon.Adjective), "s")
}

// nominal builds the frame of an action noun: its "de" complement is what it acts on.
func (p *Parser) nominal(u *unit, rest []unit) *Frame {
	if u.is(lexicon.Infinitive) {
		return p.build(u, nil, rest, opts{})
	}
	if len(rest) > 1 && (rest[0].norm == "de" || rest[0].norm == "des") && role(u.act, "de", "") == "" && !isNumber(&rest[1]) {
		rest = rest[1:]
	}
	f := p.build(u, nil, rest, opts{})
	if by := f.Rest["par"]; by != nil && f.Cause == nil && f.Process != "" { // "l'utilisation de l'eau par les usines"
		f.Cause = by
		delete(f.Rest, "par")
	}
	return f
}

func (p *Parser) modifiers(a *Arg, us []unit) {
	for i := 0; i < len(us); i++ {
		u := &us[i]
		switch {
		case connectors[u.norm] && !coordinator(u):
			return
		case u.punct || coordinator(u) || determiners[u.norm] && u.norm != "des":
			continue
		case u.norm == "de" || u.norm == "des":
			if b := p.argument(us[i+1:]); b != nil {
				if c := p.graph.Concept(b.Concept); c != nil && c.Kind == "place" && a.place == nil {
					a.place = b
				} else {
					a.Of = b
					if b.place != nil && a.place == nil {
						a.place, b.place = b.place, nil
					}
				}
			}
			return
		case prepositions[u.norm]:
			if b := p.argument(us[i+1:]); b != nil && a.place == nil {
				if c := p.graph.Concept(b.Concept); c != nil && c.Kind == "place" || u.norm == "dans" {
					a.place = b
				} else {
					a.Mods = append(a.Mods, u.norm+":"+b.String())
				}
			}
			return
		case superlative(us, i):
			a.Mods = append(a.Mods, "~"+u.norm)
		case a.place == nil && p.isPlace(u.id) && u.is(lexicon.Adjective): // "un parlement européen"
			a.place = &Arg{Concept: u.id}
		case a.Of == nil && u.is(lexicon.Adjective) && p.graph.Concept(u.id) != nil: // "la politique agricole" is that of agriculture
			a.Of = &Arg{Concept: u.id}
		case empty[u.lemma(lexicon.Infinitive, lexicon.Finite)] || empty[u.norm]:
		case u.is(lexicon.Adjective) || u.is(lexicon.Noun) || u.is(lexicon.Participle) || u.id != "" || u.readings == nil:
			a.Mods = append(a.Mods, u.key())
		}
	}
}

func isNumber(u *unit) bool {
	_, err := strconv.ParseFloat(strings.ReplaceAll(u.norm, ",", "."), 64)
	return err == nil
}

var counts = map[string]float64{"un": 1, "une": 1, "deux": 2, "trois": 3, "quatre": 4, "cinq": 5, "six": 6, "sept": 7, "huit": 8, "neuf": 9, "dix": 10, "vingt": 20, "cent": 100, "mille": 1000}

// count reads a whole number, in figures or in words, or returns 0.
func count(u *unit) float64 {
	if n, ok := counts[u.norm]; ok {
		return n
	}
	n, _ := strconv.Atoi(u.norm)
	return float64(n)
}

var shares = map[string]Quantity{
	"moitié": {.5, .5, true}, "tiers": {1. / 3, 1. / 3, true}, "quart": {.25, .25, true}, "cinquième": {.2, .2, true}, "dixième": {.1, .1, true},
	"majorité": {.5, 1, true}, "essentiel": {.5, 1, true}, "plupart": {.5, 1, true}, "minorité": {0, .5, true}, "totalité": {1, 1, true},
}

func quantifier(us []unit) bool {
	return len(us) > 1 && (us[0].norm == "peu" || us[0].norm == "beaucoup") && us[1].norm == "de"
}

// quantity reads an amount at the start of us and returns how many units it takes.
func (p *Parser) quantity(us []unit) (*Quantity, int) {
	i := 0
	bound := 0 // -1 "moins de", +1 "plus de"
	for i < len(us) {
		switch us[i].norm {
		case "environ", "près", "presque", "un", "une", "le", "la", "les", "de", "des":
			i++
			continue
		case "moins":
			bound, i = -1, i+1
			continue
		case "plus":
			bound, i = 1, i+1
			continue
		}
		break
	}
	if i >= len(us) {
		return nil, 0
	}
	var q Quantity
	if s, ok := shares[us[i].norm]; ok {
		if us[i].norm != "tiers" && i == 0 && us[i].norm != "moitié" {
			return nil, 0
		}
		q, i = s, i+1
	} else if n := counts[us[i].norm]; isNumber(&us[i]) || n > 1 {
		x, err := strconv.ParseFloat(strings.ReplaceAll(us[i].norm, ",", "."), 64)
		if err != nil {
			x = n
		}
		i++
		q = Quantity{Low: x, High: x}
		if i < len(us) && us[i].norm == "%" {
			q, i = Quantity{x / 100, x / 100, true}, i+1
		} else if i+1 < len(us) && (us[i].norm == "à" || us[i].norm == "ou") && isNumber(&us[i+1]) { // "15 à 25 %"
			if y, _ := strconv.ParseFloat(strings.ReplaceAll(us[i+1].norm, ",", "."), 64); y > x {
				q, i = Quantity{Low: x, High: y}, i+2
				if i < len(us) && us[i].norm == "%" {
					q, i = Quantity{x / 100, y / 100, true}, i+1
				}
			}
		}
	} else if quantifier(us[i:]) {
		q = Quantity{0, .5, true}
		if us[i].norm == "beaucoup" {
			q = Quantity{.5, 1, true}
		}
		i++
	} else {
		return nil, 0
	}
	switch {
	case bound < 0:
		q.Low = 0
	case bound > 0 && q.Share:
		q.High = 1
	case bound > 0:
		q.High = 1e18
	}
	return &q, i
}

// HasVerb reports whether a text has a finite verb: a clause, not a mere complement.
func (p *Parser) HasVerb(text string) bool { return findFinite(p.units(p.tokenize(text), false)) >= 0 }
