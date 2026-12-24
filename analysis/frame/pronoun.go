package frame

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"elenchi/analysis/lexicon"
)

// maxAntecedent bounds the words a pronoun may stand for.
const maxAntecedent = 8

// impersonal verbs have a subject that stands for nothing: "il faut", "il y a".
var impersonal = set("falloir agir sembler paraître convenir suffire exister rester manquer arriver résulter")

// Resolve replaces the pronoun that opens a claim by what it stands for in the claim before
// it: "La piste réduit le bruit." then "Elle coûte cher" gives "La piste coûte cher", and "Il
// faut fermer le centre." then "C'est trop cher" gives "Fermer le centre est trop cher". It
// gives the claim back when the gender, the number or the sentence leaves a doubt.
func (p *Parser) Resolve(before, claim string) string {
	us := p.units(p.tokenize(claim), false)
	if len(us) < 2 {
		return claim
	}
	if p.standsForAction(us) {
		if action := p.action(before); action != "" {
			return action + " " + string([]rune(claim)[us[1].start:])
		}
		return claim
	}
	pronoun := us[0].norm
	if !(pronoun == "il" || pronoun == "elle" || pronoun == "ils" || pronoun == "elles") || !personal(us) {
		return claim
	}
	np, fem, plural, known := p.subject(before)
	if np == "" || plural != strings.HasSuffix(pronoun, "s") || known && fem != strings.HasPrefix(pronoun, "elle") || !known && !plural {
		return claim
	}
	return np + string([]rune(claim)[us[0].last:])
}

var (
	// Said of a statement, not of an action: "c'est vrai", "cela montre que …", "ça suffit".
	ofStatements = set("vrai faux exact inexact juste clair évident certain sûr pareil différent dommage logique terminé")
	ofFacts      = set("signifier montrer prouver démontrer vouloir dire dépendre aller suffire étonner arriver devoir pouvoir falloir expliquer confirmer")
)

// standsForAction tells whether a claim opens with a "c'est …" or "cela …" that may take up an
// action. "C'est le trafic qui pollue" and "c'est utile de voter" have a subject of their own.
func (p *Parser) standsForAction(us []unit) bool {
	v := findFinite(us)
	if v < 1 || v > 3 {
		return false
	}
	for _, u := range us[1:v] { // "ce n'est", "cela ne nous coûterait"
		if u.norm != "ne" && !clitics[u.norm] {
			return false
		}
	}
	verb := us[v].lemma(lexicon.Finite)
	rest := us[v+1:]
	if len(rest) == 0 || slices.ContainsFunc(rest, func(u unit) bool { return relatives[u.norm] || u.norm == "que" }) {
		return false
	}
	switch us[0].norm {
	case "cela", "ça", "ceci":
		if verb != "être" {
			return !ofFacts[verb] && !(verb == "faire" && unicode.IsDigit([]rune(rest[0].text)[0]))
		}
	case "ce":
		if verb != "être" {
			return false
		}
	default:
		return false
	}
	for len(rest) > 1 && !rest[0].is(lexicon.Adjective) && (rest[0].is(lexicon.Adverb) || negations[rest[0].norm]) {
		rest = rest[1:]
	}
	if n := rest[0].norm; n == "un" || n == "une" {
		return len(rest) > 1
	}
	if !rest[0].is(lexicon.Adjective) || rest[0].is(lexicon.Participle) || ofStatements[rest[0].norm] {
		return false
	}
	for i := range rest {
		if rest[i].norm == "de" && startsWithInfinitive(plainObject(rest[i+1:])) {
			return false
		}
	}
	return true
}

// maxAction bounds the words of an action that "cela" may stand for.
const maxAction = 10

// action gives the action a claim is about: "fermer le centre" in "il faut fermer le centre"
// as in "fermer le centre coûte cher".
func (p *Parser) action(text string) string {
	us := p.units(p.tokenize(text), false)
	for len(us) > 0 && us[len(us)-1].punct {
		us = us[:len(us)-1]
	}
	v := findFinite(us)
	if v < 0 {
		return ""
	}
	from, to := 0, v
	if !startsWithInfinitive(us) {
		verb := us[v].lemma(lexicon.Finite)
		if v != 1 || !(verb == "falloir" || verb == "devoir" && us[0].norm == "on") { // "il ne faut pas" asks for nothing
			return ""
		}
		from, to = v+1, len(us)
		for from+1 < to && us[from].is(lexicon.Adverb) && !us[from].is(lexicon.Infinitive) && !negations[us[from].norm] { // "il faut aussi"
			from++
		}
	}
	for to > from && (clitics[us[to-1].norm] || us[to-1].norm == "le" || us[to-1].norm == "la" || us[to-1].norm == "les") {
		to--
	}
	if to-from < 2 || to-from > maxAction || !us[from].is(lexicon.Infinitive) || prepositions[us[to-1].norm] {
		return ""
	}
	for _, u := range us[from:to] {
		if u.punct || relatives[u.norm] || u.norm == "que" || conditions[u.norm] {
			return ""
		}
	}
	s := string([]rune(text)[us[from].start:us[to-1].last])
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// refer fills in what the pronouns of a clause stand for in the clause before it, and
// returns the words still unread: "fermer le centre déplace le trafic ; cela ne le réduit pas".
// "Cela" takes up an action, "le" the object, when it agrees with it.
func (p *Parser) refer(before []unit, last *Frame, us []unit, f *Frame, unread []string) []string {
	drop := func(word string) {
		if i := slices.Index(unread, word); i >= 0 {
			unread = slices.Delete(slices.Clone(unread), i, i+1)
		}
	}
	for len(us) > 0 && (us[0].punct || connectors[us[0].norm]) {
		us = us[1:]
	}
	if len(us) < 2 {
		return unread
	}
	if n := us[0].norm; (n == "cela" || n == "ça" || n == "ceci") && f.Cause == nil && last.Cause != nil && last.Cause.Frame != nil {
		f.Cause = last.Cause
		drop(us[0].text)
	}
	v := findFinite(us)
	if v < 2 || f.Theme != nil || last.Theme == nil || last.Theme.Concept == "" {
		return unread
	}
	pronoun := us[v-1].norm
	if pronoun != "le" && pronoun != "la" && pronoun != "les" {
		return unread
	}
	for i := 1; i < len(before); i++ {
		if before[i].key() != last.Theme.Concept {
			continue
		}
		fem, plural := false, false
		switch before[i-1].norm {
		case "le", "un", "ce", "cet":
			if before[i-1].text == "l" {
				return unread
			}
		case "la", "une", "cette":
			fem = true
		case "les", "des", "ces":
			plural = true
		default:
			return unread
		}
		if plural == (pronoun == "les") && (plural || us[v-1].text == "l" || fem == (pronoun == "la")) {
			f.Theme = last.Theme
			drop(us[v-1].text)
		}
		return unread
	}
	return unread
}

// personal excludes "il faut …", "il y a …" and "il est utile de …".
func personal(us []unit) bool {
	if us[0].norm != "il" {
		return true
	}
	v := findFinite(us)
	if v < 1 || v > 4 || us[v-1].norm == "y" {
		return false
	}
	if impersonal[us[v].lemma(lexicon.Finite)] {
		return false
	}
	// "il est utile de", "il serait bon que": the real subject comes after.
	for i := v + 1; i < len(us) && copulas[us[v].lemma(lexicon.Finite)]; i++ {
		if us[i].norm == "que" || us[i].norm == "de" && startsWithInfinitive(plainObject(us[i+1:])) || us[i].norm == "temps" {
			return false
		}
		if prepositions[us[i].norm] {
			break
		}
	}
	return true
}

// plainObject skips an object pronoun: "de le rappeler".
func plainObject(us []unit) []unit {
	for len(us) > 1 && (us[0].norm == "le" || us[0].norm == "la" || us[0].norm == "les") {
		us = us[1:]
	}
	return us
}

// subject finds the noun phrase before the main verb, with its gender when its determiner
// tells it, and its number.
func (p *Parser) subject(text string) (np string, fem, plural, known bool) {
	ts := p.tokenize(text)
	us := p.units(ts, false)
	v := findFinite(us)
	if v < 1 {
		return "", false, false, false
	}
	end := v
	for i := 0; i < v; i++ {
		if relatives[us[i].norm] || us[i].norm == "que" || us[i].punct || coordinator(&us[i]) || conditions[us[i].norm] {
			return "", false, false, false
		}
	}
	for end > 0 && (clitics[us[end-1].norm] || us[end-1].norm == "le" || us[end-1].norm == "la" || us[end-1].norm == "les") {
		end--
	}
	if end == 0 || end > maxAntecedent || !determiners[us[0].norm] {
		return "", false, false, false
	}
	switch us[0].norm {
	case "le", "un", "ce", "cet", "mon", "ton", "son":
		known = us[0].text != "l" && us[0].text != "L" && us[0].norm != "mon" && us[0].norm != "ton" && us[0].norm != "son"
	case "la", "une", "cette", "ma", "ta", "sa":
		fem, known = true, true
	case "les", "des", "ces", "mes", "tes", "ses", "nos", "vos", "leurs", "plusieurs", "quelques":
		plural = true
	default:
		return "", false, false, false
	}
	np = string([]rune(text)[us[0].start:us[end-1].last])
	r, n := utf8.DecodeRuneInString(np)
	return string(unicode.ToUpper(r)) + np[n:], fem, plural, known
}

// idle expressions add nothing to a claim.
var idle = [][]string{
	{"tout", "à", "fait"}, {"en", "effet"}, {"de", "ailleurs"}, {"avant", "tout"}, {"par", "exemple"}, {"à", "mon", "avis"},
	{"en", "fait"}, {"bien", "sûr"}, {"quand", "même"}, {"en", "réalité"}, {"bien", "entendu"}, {"en", "particulier"}, {"en", "général"}, {"en", "attendant"}, {"par", "conséquent"}, {"à", "contraire"}, {"en", "aucun", "cas"}, {"à", "le", "contraire"}, {"selon", "moi"}, {"pour", "moi"}, {"de", "abord"},
}

func dropIdle(us []unit) []unit {
	for i := 0; i < len(us); i++ {
		for _, words := range idle {
			if i+len(words) > len(us) || !slices.EqualFunc(us[i:i+len(words)], words, func(u unit, w string) bool { return u.norm == w }) {
				continue
			}
			us = slices.Concat(us[:i], us[i+len(words):])
			for i > 0 && i < len(us) && us[i-1].norm == "," && us[i].norm == "," { // ", d'ailleurs,"
				us = slices.Concat(us[:i-1], us[i+1:])
				i--
			}
			i--
			break
		}
	}
	return us
}

// pseudocleft reads "ce qui est scandaleux, c'est la hausse des loyers" as "la hausse des
// loyers est scandaleuse".
func (p *Parser) pseudocleft(us []unit) *Frame {
	for i := 1; i < min(len(us), 6); i++ { // "en attendant, ce qui …"
		if us[i].norm == "," && findFinite(us[:i]) < 0 {
			us = us[i+1:]
			break
		}
	}
	if len(us) < 6 || us[0].norm != "ce" || us[1].norm != "qui" {
		return nil
	}
	for i := 3; i+2 < len(us); i++ {
		if us[i].norm != "ce" || us[i+1].lemma(lexicon.Finite) != "être" {
			continue
		}
		end := i
		if us[end-1].norm == "," {
			end--
		}
		f := p.clause(us[2:end])
		if f == nil {
			return nil
		}
		rest := us[i+2:]
		about := (*Arg)(nil)
		if rest[0].norm == "que" {
			if inner := p.clause(rest[1:]); inner != nil {
				about = &Arg{Frame: inner}
			}
		} else {
			about = p.argument(rest)
		}
		switch {
		case about == nil:
			return nil
		case f.Theme == nil:
			f.Theme = about
		case f.Cause == nil:
			f.Cause = about
		}
		return f
	}
	return nil
}
