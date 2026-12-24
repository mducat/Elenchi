// Package question reads the answers a question names: "Faut-il fermer le centre ?" gives
// "Il faut fermer le centre". Rules only; a question that names none gives nothing.
package question

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"elenchi/analysis/lexicon"
)

// Reader reads French questions.
type Reader struct {
	lex  *lexicon.Lexicon
	verb func(string) bool
}

// French tells the words apart with a lexicon; verb says whether a text has a finite verb.
func French(lex *lexicon.Lexicon, verb func(string) bool) *Reader { return &Reader{lex, verb} }

// Answers lists the answers a question names, each as a sentence. A question to answer by yes
// or no gives the only one it asks about: what goes against it is an objection to it, not
// another answer. "A ou B ?" gives both.
func (r *Reader) Answers(question string) []string {
	q := asked(question)
	before, after := "", q
	if i := strings.LastIndex(q, ": "); i >= 0 {
		before, after = q[:i], q[i+2:]
	}
	// "Voitures en ville : faut-il les interdire ?", then "Les interdire : bonne idée ?"
	for _, part := range []string{after, before} {
		if out, verb := r.read(part); verb {
			return out
		}
	}
	for _, part := range []string{after, before} {
		if out := r.listed(part); len(out) > 0 {
			return out
		}
	}
	return nil
}

var (
	spaces     = regexp.MustCompile(`[\s\p{Zs}]+`)
	hyphens    = strings.NewReplacer("‐", "-", "‑", "-", "–", "-")
	sentence   = regexp.MustCompile(`[^.!?…]+(?:[.!?…]+[^\s.!?…][^.!?…]*)*[.!?…]*`) // "1.5" does not end one
	leadingFR  = regexp.MustCompile(`(?i)^(?:(?:et|mais|alors|donc|or|finalement|au fond),? )+`)
	yesOrNoFR  = regexp.MustCompile(`(?i),? (?:oui )?ou (?:non|pas)$`)
	insertedFR = regexp.MustCompile(`(?i) ou (?:non|pas) `) // "faut-il ou non fermer"
	// Not an answer of its own: "le train, l'avion ou les deux".
	neitherFR = regexp.MustCompile(`(?i),? ou (?:les deux|les trois|aucune?(?: des (?:deux|trois))?|pas du tout|jamais|autre chose|un autre|une autre)$`)
)

// asked is the question of a text, without its question mark: its first sentence that has one,
// or the whole text when it is a single sentence.
func asked(text string) string {
	text = strings.TrimSpace(spaces.ReplaceAllString(hyphens.Replace(text), " "))
	all := sentence.FindAllString(text, -1)
	for _, s := range all {
		if strings.HasSuffix(s, "?") {
			return strings.TrimRight(strings.TrimSpace(s), "?!… ")
		}
	}
	if len(all) == 1 {
		return strings.TrimRight(text, ".!… ")
	}
	return ""
}

type word struct {
	low        string // lower case, with a straight apostrophe
	start, end int
}

var wordRe = regexp.MustCompile(`\p{L}+['’]|[\p{L}\d]+|[,;%]`)

func words(s string) []word {
	var out []word
	for _, m := range wordRe.FindAllStringIndex(s, -1) {
		out = append(out, word{strings.ReplaceAll(strings.ToLower(s[m[0]:m[1]]), "’", "'"), m[0], m[1]})
	}
	return out
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	asking       = set("comment pourquoi quand où qui que qu' quoi quel quelle quels quelles combien lequel laquelle lesquels lesquelles")
	prepositions = set("à au aux de du des d' en dans sur sous par pour avec sans chez vers depuis pendant entre contre selon après avant jusque jusqu'")
	determiners  = set("le la les l' un une des ce cet cette ces mon ma mes ton ta tes son sa ses notre nos votre vos leur leurs chaque plusieurs")
	pronouns     = set("je tu il elle on nous vous ils elles ce")
	subjects     = set("je j' tu il elle on nous vous ils elles ce c' ça cela")
	clitics      = set("ne n' se s' le la les l' lui leur y en me m' te t'")
	impersonal   = set("faut faudrait faudra fallait")
	// frequent verbs are read as inverted without their hyphen too: "faut il".
	frequent = set("faut faudrait faudra doit devrait doivent devraient peut pourrait peuvent pourraient est sont")
	degrees  = set("très trop plus moins assez plutôt aussi peu bien mieux vraiment")
	elides   = "aàâeéèêiîoôuûyhœ"
)

var fillers = set("bien plutôt alors encore simplement seulement ,")

// past skips the words that may follow "ou" without changing the alternative, from the one at
// i: "ou, au contraire,".
func past(ws []word, i int) int {
	for ; i < len(ws)-1; i++ {
		if ws[i].low == "au" && ws[i+1].low == "contraire" {
			i++
		} else if !fillers[ws[i].low] {
			break
		}
	}
	return i
}

func (r *Reader) is(w string, tag lexicon.Tag) bool {
	return slices.ContainsFunc(r.lex.Lookup(w), func(x lexicon.Reading) bool { return x.Tag == tag })
}

// bare tells the words that say something by themselves: a noun, an adjective, or a name that
// is not in the lexicon.
func (r *Reader) bare(w string) bool {
	return !degrees[w] && !prepositions[w] && !determiners[w] && !clitics[w] && w != "," &&
		(r.is(w, lexicon.Noun) || r.is(w, lexicon.Adjective) || len(r.lex.Lookup(w)) == 0)
}

// asks tells the questions that name no answer: "Comment…", "Dans quelle mesure…".
func asks(ws []word) bool {
	return len(ws) == 0 || asking[ws[0].low] || len(ws) > 1 && prepositions[ws[0].low] && asking[ws[1].low]
}

// trim removes what a question adds to what it asks: "Et…", "…, oui ou non".
func trim(q string) string {
	q = leadingFR.ReplaceAllString(strings.Trim(q, " ,;"), "")
	if rest := neitherFR.ReplaceAllString(q, ""); rest != q {
		q = rest
		if i := strings.LastIndex(q, ","); i >= 0 && !strings.Contains(q, " ou ") {
			q = q[:i] + " ou" + q[i+1:]
		}
	}
	return insertedFR.ReplaceAllString(yesOrNoFR.ReplaceAllString(q, ""), " ")
}

// read gives the answers of a question, and whether it has a verb.
func (r *Reader) read(q string) ([]string, bool) {
	q = trim(q)
	ws := words(q)
	if asks(ws) {
		return nil, false
	}
	var out []string
	subject := ""
	for i, part := range r.questions(q, ws) {
		c, ok := r.clause(part, subject)
		if !ok {
			return nil, i > 0
		}
		subject = c.subject
		for _, a := range r.alternatives(c) {
			if a = tidy(a); !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	return out, true
}

// listed gives the answers a question lists without a verb: "Le train ou l'avion ?"
func (r *Reader) listed(q string) []string {
	q = trim(q)
	ws := words(q)
	if asks(ws) || prepositions[ws[0].low] || !slices.ContainsFunc(ws, func(w word) bool { return w.low == "ou" }) {
		return nil
	}
	var out []string
	from := 0
	for i, w := range ws {
		if w.low == "ou" || w.low == "," {
			if i > 0 && w.start > from {
				out = append(out, tidy(q[from:w.start]))
			}
			from = w.end
		}
	}
	return append(out, tidy(q[from:]))
}

func tidy(s string) string {
	s = strings.Trim(spaces.ReplaceAllString(s, " "), " ,;")
	c, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(c)) + s[n:]
}

// questions splits a question at each "ou" that starts another one: "ou faut-il…", "ou on…".
func (r *Reader) questions(q string, ws []word) []string {
	var out []string
	from := 0
	for i, w := range ws {
		if w.low != "ou" {
			continue
		}
		next := past(ws, i+1)
		for next < len(ws) && clitics[ws[next].low] {
			next++
		}
		_, ok := r.inverted(q, ws, next)
		if !ok {
			_, ok = r.stated(ws, past(ws, i+1))
		}
		if ok {
			out = append(out, strings.Trim(q[from:w.start], " ,"))
			from = w.end
		}
	}
	return append(out, strings.TrimSpace(q[from:]))
}

// inverted reports whether the word at i is a verb followed by its pronoun, "doit-on" or
// "a-t-il", and where that pronoun is.
func (r *Reader) inverted(q string, ws []word, i int) (int, bool) {
	if i >= len(ws)-1 {
		return 0, false
	}
	j := i + 1
	if ws[j].low == "t" || ws[j].low == "t'" {
		j++
	}
	if j >= len(ws) || !pronouns[ws[j].low] || !r.is(ws[i].low, lexicon.Finite) || ws[i].low == "rendez" {
		return 0, false
	}
	return j, q[ws[i].end:ws[i+1].start] == "-" || frequent[ws[i].low]
}

// stated reports whether a statement starts at i with its pronoun, "on en fait…", and where
// its verb is.
func (r *Reader) stated(ws []word, i int) (int, bool) {
	if i >= len(ws) || !subjects[ws[i].low] {
		return 0, false
	}
	for i++; i < len(ws) && clitics[ws[i].low]; i++ {
	}
	return i, i < len(ws) && r.is(ws[i].low, lexicon.Finite)
}

// clause is a sentence that answers a question, before its alternatives are told apart.
type clause struct {
	text    string
	from    int    // where they may start: after the verb
	subject string // of the verb, for another question that only has its pronoun
}

// clause turns a question into the sentence it asks about.
func (r *Reader) clause(q, subject string) (clause, bool) {
	ws := words(q)
	for i := range ws {
		if j, ok := r.inverted(q, ws, i); ok {
			return r.uninvert(q, ws, i, j, subject), true
		}
	}
	if r.kindAt(q, ws, 0) == infinitive { // "Fermer le centre ?"
		return clause{text: must + lower(q), from: len(must)}, true
	}
	if ws[0].low == "si" {
		return r.supposed(q, ws)
	}
	if i, ok := r.stated(ws, 0); ok { // "On ferme le centre ?"
		return clause{text: q, from: ws[i].end}, true
	}
	if !r.verb(q) {
		return clause{}, false
	}
	for i, w := range ws[1:] {
		if w.low == "ou" { // "Une chance ou une menace ?"
			break
		}
		if r.is(w.low, lexicon.Finite) && !determiners[ws[i].low] && !prepositions[ws[i].low] && !prepositions[w.low] {
			return clause{text: q, from: w.end}, true
		}
	}
	return clause{}, false
}

const must = "Il faut "

// supposed reads "Et si on fermait le centre ?".
func (r *Reader) supposed(q string, ws []word) (clause, bool) {
	i := 1
	if i < len(ws) && ws[i].low == "l'" {
		i++
	}
	if i >= len(ws) || ws[i].low != "on" && ws[i].low != "nous" {
		return clause{}, false
	}
	i++
	first := i
	for i < len(ws) && clitics[ws[i].low] {
		i++
	}
	if i >= len(ws) {
		return clause{}, false
	}
	for _, x := range r.lex.Lookup(ws[i].low) {
		if x.Tag == lexicon.Finite && x.Lemma != "avoir" && x.Lemma != "être" {
			with := must + q[ws[first].start:ws[i].start]
			return clause{text: with + x.Lemma + q[ws[i].end:], from: len(with)}, true
		}
	}
	return clause{}, false
}

// uninvert puts the subject back before the verb at i, whose pronoun is at j.
func (r *Reader) uninvert(q string, ws []word, i, j int, subject string) clause {
	verb, pronoun, rest := ws[i].low, ws[j].low, strings.TrimSpace(q[ws[j].end:])
	first := i // of the words that go with the verb: "ne", "se", "y"
	for first > 0 && clitics[ws[first-1].low] {
		first--
	}
	before := strings.TrimSpace(q[:ws[first].start])
	with := ""
	negated := false
	for _, w := range ws[first:i] {
		if w.low == "ne" || w.low == "n'" {
			negated = true
			continue
		}
		with += glue(w.low)
	}
	if after, ok := strings.CutPrefix(rest+" ", "pas "); ok && negated { // "ne faut-il pas" asks whether it should
		rest, negated = strings.TrimSpace(after), false
	}

	if pronoun == "ce" && strings.HasPrefix(verb, "est") {
		if p, ok := cutThat(rest); ok { // "est-ce que"
			return r.declared(before, p)
		}
	}
	if verb == "est" && pronoun == "il" && (before == "" || strings.HasSuffix(before, ",")) {
		for _, w := range []string{"vrai ", "exact ", "certain ", "vraiment vrai "} {
			if p, ok := cutThat(strings.TrimPrefix(rest, w)); ok && strings.HasPrefix(rest, w) {
				return r.declared(before, p)
			}
		}
	}
	if verb == "puis" {
		verb = "peux"
	}
	named := pronoun == "il" || pronoun == "elle" || pronoun == "ils" || pronoun == "elles"
	if ws := words(before[strings.LastIndex(before, ",")+1:]); impersonal[verb] || strings.HasSuffix(with, "y ") ||
		before != "" && (len(ws) == 0 || prepositions[ws[0].low]) { // "En France, reste-t-il…"
		named = false
	}
	if named && before == "" {
		before = subject
	}
	if named {
		subject = before
	}
	predicate := with + verb
	if negated {
		predicate = join("ne", predicate)
	}
	switch {
	case named && before != "":
		predicate = before + " " + predicate
	case before == "":
		predicate = join(pronoun, predicate)
	default:
		predicate = before + " " + join(pronoun, predicate)
	}
	if !strings.HasPrefix(rest, ",") { // "doit-on, en ville, …"
		predicate += " "
	}
	return clause{text: predicate + rest, from: len(predicate), subject: subject}
}

// declared is the sentence after "est-ce que", with what comes before it.
func (r *Reader) declared(before, p string) clause {
	from := 0
	for _, w := range words(p)[min(1, len(words(p))):] {
		if r.is(w.low, lexicon.Finite) {
			from = w.end
			break
		}
	}
	if before != "" {
		p, from = before+" "+p, from+len(before)+1
	}
	return clause{text: p, from: from}
}

// cutThat removes "que" or "qu'" from the start of a clause.
func cutThat(s string) (string, bool) {
	for _, that := range []string{"que ", "qu'", "qu’"} {
		if p, ok := strings.CutPrefix(s, that); ok {
			return p, true
		}
	}
	return s, false
}

// glue writes a word as it stands before another: "l'" keeps no space.
func glue(w string) string {
	if strings.HasSuffix(w, "'") {
		return w
	}
	return w + " "
}

// join writes a pronoun or "ne" before a word: "c'est", "n'est", "j'ai".
func join(w, next string) string {
	if (w == "je" || w == "ce" || w == "ne") && strings.ContainsRune(elides, []rune(next)[0]) {
		w = w[:1] + "'"
	}
	return glue(w) + next
}

func lower(s string) string {
	c, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(c)) + s[n:]
}

// kind says what an alternative is made of, to find what it replaces.
type kind int

const (
	other kind = iota
	infinitive
	noun
	place // after a preposition
	adjective
	number
	name
)

func (r *Reader) kindAt(s string, ws []word, i int) kind {
	j := i
	for j < len(ws) && (clitics[ws[j].low] || j > i && set("pas rien plus jamais")[ws[j].low]) {
		j++
	}
	if j < len(ws) && r.is(ws[j].low, lexicon.Infinitive) {
		return infinitive
	}
	for i < len(ws) && degrees[ws[i].low] {
		i++
	}
	if i >= len(ws) {
		return other
	}
	first, _ := utf8.DecodeRuneInString(s[ws[i].start:])
	switch {
	case determiners[ws[i].low] && ws[i].low != "des":
		return noun
	case prepositions[ws[i].low]:
		return place
	case unicode.IsDigit(first):
		return number
	case unicode.IsUpper(first):
		return name
	case r.is(ws[i].low, lexicon.Adjective), r.is(ws[i].low, lexicon.Participle):
		return adjective
	}
	return other
}

// alternatives tells apart the answers of "A ou B": B takes the place of the last words of the
// same kind in A. Gives none when it finds no such words.
func (r *Reader) alternatives(c clause) []string {
	ws := words(c.text)
	first := 0 // word where alternatives may start
	for first < len(ws) && ws[first].start < c.from {
		first++
	}
	or := -1
	for i := first; i < len(ws); i++ {
		if ws[i].low == "ou" {
			or = i
		}
	}
	if or < 0 {
		return []string{fixNegation(c.text, c.from)}
	}
	start := func(i int) int { return past(ws, i+1) } // of the alternative after the word at i
	k := r.kindAt(c.text, ws, start(or))
	at := r.parallel(c.text, ws, first, or, start(or), k)
	if at < 0 && or == len(ws)-2 && or > first && r.bare(ws[or-1].low) && r.bare(ws[or+1].low) &&
		(or == first+1 || r.is(ws[or-2].low, lexicon.Infinitive)) { // "être propriétaire ou locataire"
		at = or - 1
	}
	if at < 0 {
		return nil
	}
	list := at // "en bleu, en vert ou en blanc"
	for list > first && ws[list-1].low == "," {
		i := r.parallel(c.text, ws, first, list-1, start(or), k)
		if i < 0 {
			break
		}
		list = i
	}
	if !slices.ContainsFunc(ws[first:list], func(w word) bool { return w.low == "," }) { // no aside, as in "le centre, comme à Gand, aux bus ou aux vélos"
		at = list
	}
	// The alternatives start at `at`, then after each comma or "ou" followed by the same kind.
	starts, ends := []int{at}, []int{}
	for i := at + 1; i <= or; i++ {
		if i == or || (ws[i].low == "ou" || ws[i].low == ",") && r.kindAt(c.text, ws, start(i)) == k {
			starts, ends = append(starts, start(i)), append(ends, i-1)
		}
	}
	ends = append(ends, len(ws)-1)
	head, last := c.text[:ws[at].start], starts[len(starts)-1]
	single := func(from, to int) bool { // "interdire", "laisser circuler", "16"
		for i := from; i <= to; i++ {
			if k == infinitive && !r.is(ws[i].low, lexicon.Infinitive) || k != infinitive && i > from {
				return false
			}
		}
		return k == infinitive || k == number || k == adjective
	}
	shared := last // what the last one shares with the others: "interdire ou taxer les voitures"
	for shared < len(ws) && single(last, shared) {
		shared++
	}
	var out []string
	for i, s := range starts {
		if ends[i] < s {
			continue
		}
		piece := c.text[ws[s].start:ws[ends[i]].end]
		if s != last && last < shared && shared < len(ws) && single(s, ends[i]) {
			piece += c.text[ws[shared-1].end:]
		}
		out = append(out, fixNegation(head+piece, len(head)))
	}
	return out
}

// parallel finds where the words of the same kind as those at `after` start, before "ou".
func (r *Reader) parallel(s string, ws []word, first, or, after int, k kind) int {
	if k == infinitive {
		for i := first; i < or; i++ {
			if r.kindAt(s, ws, i) == k && (i == first || !determiners[ws[i-1].low]) {
				return i
			}
		}
		return -1
	}
	found := -1
	same := false // as close a match as can be
	for i := or - 1; i >= first && !same && k != other; i-- {
		if r.kindAt(s, ws, i) != k || k == noun && i > 0 && prepositions[ws[i-1].low] {
			continue
		}
		same = k != noun && k != place || k == noun && definite[ws[i].low] == definite[ws[after].low]
		if j := after; k == place {
			for degrees[ws[j].low] {
				j++
			}
			same = plain(ws[i].low) == plain(ws[j].low)
		}
		if same || found < 0 {
			found = i
		}
	}
	for ; found > first && k == name && (r.kindAt(s, ws, found-1) == name || s[ws[found-1].end:ws[found].start] == "-"); found-- {
	}
	for ; found > first && (k == adjective || degrees[ws[after].low]) && degrees[ws[found-1].low]; found-- {
	}
	return found
}

var definite = set("le la les l'")

// plain undoes the contraction of a preposition with its article.
func plain(p string) string {
	switch p {
	case "au", "aux":
		return "à"
	case "du", "des", "d'":
		return "de"
	}
	return p
}

var negatedInfinitive = regexp.MustCompile(`^ne (pas|rien|plus|jamais) `)

// fixNegation moves a negation before the verb: "il faut ne rien changer" reads better as
// "il ne faut rien changer". The verb is the last word before `at`.
func fixNegation(s string, at int) string {
	m := negatedInfinitive.FindStringSubmatch(s[at:])
	head := strings.TrimSpace(s[:at])
	i := strings.LastIndex(head, " ")
	if m == nil || i < 0 {
		return s
	}
	return head[:i+1] + join("ne", head[i+1:]) + " " + m[1] + " " + s[at+len(m[0]):]
}
