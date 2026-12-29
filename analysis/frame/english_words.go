package frame

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"elenchi/analysis/concept"
	"elenchi/analysis/lexicon"
)

// English reads English clauses into the same frames as Parser does French ones: the notions,
// the processes and the names of the complements ("à", "pour", "manière") are shared, so that
// frames of both languages are compared by the same rules.
type English struct {
	*Parser // its graph only: the words are read here
	labels  map[string][]label
}

// NewEnglish indexes the English labels of the graph.
func NewEnglish(lex *lexicon.Lexicon, g *concept.Graph) *English {
	e := &English{Parser: &Parser{lex: lex, graph: g, binary: map[string]bool{}}, labels: map[string][]label{}}
	g.Labels(func(text, id string) {
		l := label{id: id}
		if a := g.Action(id); a != nil {
			l.action = true
			e.binary[a.Process] = e.binary[a.Process] || a.Binary
		}
		if len([]rune(text)) <= 3 && strings.ToUpper(text) == text && !strings.ContainsFunc(text, unicode.IsDigit) {
			l.acronym = text
		}
		for _, t := range e.words(text) {
			l.words = append(l.words, t.norm)
		}
		if len(l.words) > 0 {
			e.labels[l.words[0]] = append(e.labels[l.words[0]], l)
		}
	})
	for _, ls := range e.labels { // longest expression first; of two equal ones, the last declared
		slices.Reverse(ls)
		slices.SortStableFunc(ls, func(a, b label) int { return len(b.words) - len(a.words) })
	}
	return e
}

// word is a word or an expression. The same one may name a thing and an action ("work", "vote"):
// its place in the sentence decides.
type word struct {
	token
	last   int
	id     string // concept
	act    *concept.Action
	plural bool
	read   bool   // the frame accounts for it
	base   string // of the adjective or verb, for "faster"
	grade  int    // 1 for "faster", 2 for "fastest"
}

var (
	wordRE = regexp.MustCompile(`\d+(?:[.,]\d+)*|[+-]\d+|[\p{L}\d]+(?:['’][\p{L}]+)?|%|['’]|[.;:!?,«»"“”()…\n]`)

	enDet   = set("the a an this these those our your their his her its my some any each every several all both such another no various certain which")
	enPrep  = map[string]string{"to": "à", "for": "pour", "of": "de", "from": "de", "by": "par", "with": "avec", "without": "sans", "against": "contre", "in": "dans", "into": "dans", "inside": "dans", "within": "dans", "at": "dans", "on": "sur", "upon": "sur", "onto": "sur", "about": "sur", "over": "sur", "under": "sous", "between": "entre", "during": "pendant", "after": "après", "before": "avant", "since": "depuis", "through": "par", "via": "par", "among": "parmi", "amongst": "parmi", "per": "par", "despite": "malgré", "towards": "vers", "toward": "vers", "until": "jusque", "as": "comme", "than": "que", "around": "dans", "across": "dans", "outside": "hors", "beyond": "hors", "above": "sur", "below": "sous", "regarding": "sur", "concerning": "sur", "throughout": "dans", "like": "comme", "along": "avec", "near": "dans", "nearby": "dans", causal: causal}
	enPron  = set("i you he she it we they me him us them one ones this that these those there who whom what myself itself themselves ourselves yourself himself herself someone somebody anyone anybody everyone everybody nobody nothing something anything everything mine yours theirs ours")
	enConj  = set("and or but so because while whereas although though nor if when unless whenever once whether")
	enAux   = map[string]string{"am": "be", "is": "be", "are": "be", "was": "be", "were": "be", "be": "be", "been": "be", "being": "be", "has": "have", "have": "have", "had": "have", "having": "have", "do": "do", "does": "do", "did": "do", "will": "will", "would": "would", "shall": "shall", "should": "should", "can": "can", "could": "could", "may": "may", "might": "might", "must": "must", "ought": "ought", "let": "let"}
	enModal = map[string]string{"must": "norme", "should": "norme", "ought": "norme", "shall": "norme", "can": "possible", "could": "possible", "may": "possible", "might": "possible", "will": "futur", "would": ""}
	// enAdv are the adverbs that are also, or rather, other words in the dictionary.
	enAdv = set("not never yet also just only really actually even still already always often then therefore thus hence however indeed simply clearly obviously basically very too quite rather much more less most least little well here now today almost again ever probably perhaps maybe together away instead else moreover furthermore especially particularly mostly mainly primarily largely chiefly essentially fast quickly rapidly slowly currently finally sometimes yes ok sure please far longer enough better alone directly effectively certainly definitely absolutely completely fully totally truly soon long back forward anymore anyway besides first secondly firstly lastly where why how nowadays recently out up down off")
	// enFill change nothing to what is claimed.
	enFill  = set("yet also just really actually even still already then therefore thus hence however indeed simply clearly obviously basically quite rather here now again ever please yes ok sure moreover furthermore certainly definitely absolutely truly currently finally anyway besides first secondly firstly lastly nowadays perhaps maybe probably too instead well")
	enMain  = set("mostly mainly primarily largely chiefly essentially")
	enParts = set("up down away back off out in")
	// enIng are the forms in -ing that describe a noun: "rising prices".
	enIng    = set("growing rising increasing falling existing working developing remaining leading living interesting striking struggling emerging ongoing upcoming following missing boring surprising worrying outstanding overwhelming neighbouring neighboring promising alarming")
	enPlural = set("people police men women children data media majority criteria phenomena staff")
	// enNever are verbs that share their form with everyday words of another kind.
	enNever = set("people good better other well back out down up off long own even still like near state way time man woman future member country nation city town house home school car bus train plane doctor nurse student teacher pupil parent child worker law law market border army church party side part case fact point example reason thing idea issue problem solution system level power money economy society culture language person life world year day week month hour night one two total common public private social national european low high free clean clear single double equal similar different simple general real big small large more less much many little few enough best worst right wrong wage price")
	// enLight say nothing without their object, and some nothing at all: "thanks for your comment".
	enLight  = set("have be do make get say take give go come exister thank thanks please")
	enAsk    = set("why how what who where which whose")
	enOpine  = set("think believe say agree know feel suppose consider find argue claim show prove mean guess assume admit suggest note recall add hope confirm state notice see doubt")
	enTry    = set("try start begin continue tend seem manage appear happen attempt")
	enCopula = set("be remain stay become seem appear get")
	enSwap   = set("fermer ouvrir modifier fabriquer appliquer") // "the shop closes" is said of the thing closed
	enIn     = set("trust confidence belief faith interest change")
	enUnits  = map[string]float64{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "twelve": 12, "twenty": 20, "fifty": 50, "hundred": 100, "thousand": 1e3, "million": 1e6, "billion": 1e9}
	enShares = map[string]float64{"half": .5, "third": 1. / 3, "quarter": .25, "fifth": .2, "tenth": .1, "thirds": 1. / 3, "quarters": .25, "fifths": .2, "tenths": .1}
	enTimes  = map[string]string{"evening": "soir", "evenings": "soir", "morning": "matin", "night": "nuit", "winter": "hiver", "summer": "été", "spring": "printemps", "autumn": "automne", "weekend": "week-end", "weekends": "week-end", "daytime": "jour"}
	enSyn    = map[string]string{"quickly": "fast", "rapidly": "fast", "a lot": "much", "frequently": "often", "greatly": "much", "considerably": "much", "significantly": "much", "poorly": "badly", "ill": "badly", "extremely": "very"}
	// enMore are the actions that a comparison names: "higher taxes", "make hiring easier".
	enMore = map[string]string{"more": "augmenter", "higher": "augmenter", "greater": "augmenter", "bigger": "augmenter", "larger": "augmenter", "increased": "augmenter", "growing": "augmenter", "rising": "augmenter",
		"less": "diminuer", "fewer": "diminuer", "lower": "diminuer", "smaller": "diminuer", "reduced": "diminuer", "falling": "diminuer"}
	enMake = map[string]string{"easier": "faciliter", "simpler": "faciliter", "harder": "compliquer", "worse": "augmenter", "better": "ameliorer", "stronger": "renforcer", "weaker": "affaiblir",
		"higher": "augmenter", "lower": "diminuer"}
	enIrregular = map[string]string{"better": "good", "best": "good", "worse": "bad", "worst": "bad"}
	enSpell     = map[string]string{"center": "centre", "color": "colour", "labor": "labour", "neighbor": "neighbour", "favor": "favour", "honor": "honour", "behavior": "behaviour", "harbor": "harbour", "defense": "defence", "program": "programme", "programs": "programme", "tyre": "tire", "colored": "coloured", "neighborhood": "neighbourhood", "licence": "license", "fulfil": "fulfill"}
	enSplit     = map[string][]string{"cannot": {"can", "not"}, "gonna": {"going", "to"}, "wanna": {"want", "to"}, "won't": {"will", "not"}, "can't": {"can", "not"}, "shan't": {"shall", "not"}, "let's": {"let", "us"},
		"dont": {"do", "not"}, "doesnt": {"does", "not"}, "didnt": {"did", "not"}, "isnt": {"is", "not"}, "arent": {"are", "not"}, "wasnt": {"was", "not"}, "cant": {"can", "not"}, "wont": {"will", "not"}, "shouldnt": {"should", "not"}}
	enSuffix = map[string]string{"re": "are", "ve": "have", "ll": "will", "d": "would", "m": "am"}
)

// words cuts a text into base forms, and undoes contractions: "don't" is "do not".
func (e *English) words(text string) []word {
	var out []word
	pos, runes := 0, 0
	add := func(w, norm string, start, end int) {
		t := token{text: w, norm: norm, start: start, end: end}
		r, _ := utf8.DecodeRuneInString(w)
		t.punct = norm != possessive && !unicode.IsLetter(r) && !unicode.IsDigit(r) && w != "%"
		t.proper = unicode.IsUpper(r) && len(out) > 0 && !out[len(out)-1].punct && w != "I"
		x := word{token: t, last: end}
		e.classify(&x)
		out = append(out, x)
	}
	for _, m := range wordRE.FindAllStringIndex(text, -1) {
		runes += utf8.RuneCountInString(text[pos:m[0]])
		w := text[m[0]:m[1]]
		start, end := runes, runes+utf8.RuneCountInString(w)
		runes, pos = end, m[1]
		norm := strings.ReplaceAll(strings.ToLower(w), "’", "'")
		head, tail, cut := strings.Cut(norm, "'")
		switch {
		case enSplit[norm] != nil:
			for _, x := range enSplit[norm] {
				add(w, x, start, end)
			}
		case norm == "'":
			if len(out) > 0 && strings.HasSuffix(out[len(out)-1].text, "s") && m[0] > 0 && text[m[0]-1] != ' ' {
				add(w, possessive, start, end) // "the nurses' wages"
			}
		case cut && tail == "t" && strings.HasSuffix(head, "n"):
			add(w, strings.TrimSuffix(head, "n"), start, end)
			add(w, "not", start, end)
		case cut && enSuffix[tail] != "":
			add(w, head, start, end)
			add(w, enSuffix[tail], start, end)
		case cut && tail == "s":
			add(w, head, start, end)
			if enPron[head] || enConj[head] || head == "here" || head == "where" {
				add(w, "is", start, end)
			} else {
				add(w, possessive, start, end)
			}
		default:
			add(w, norm, start, end)
		}
	}
	return out
}

const possessive = "'s"

// classify gives a word its base form and its possible categories.
func (e *English) classify(w *word) {
	form := w.norm
	if w.punct || form == possessive || form == "%" {
		return
	}
	if l := enAux[form]; l != "" {
		w.norm, w.base = form, l
		tags := []lexicon.Tag{lexicon.Finite}
		switch form {
		case "be":
			tags = []lexicon.Tag{lexicon.Infinitive}
		case "been":
			tags = []lexicon.Tag{lexicon.Participle}
		case "being", "having":
			tags = []lexicon.Tag{lexicon.Gerund}
		case "have", "do", "let":
			tags = append(tags, lexicon.Infinitive)
		case "had":
			tags = append(tags, lexicon.Participle)
		}
		for _, t := range tags {
			w.readings = append(w.readings, lexicon.Reading{Lemma: l, Tag: t})
		}
		return
	}
	if enDet[form] || enPrep[form] != "" && form != "like" && form != "before" || enPron[form] || enConj[form] {
		w.base = form
		return
	}
	readings := e.lex.Lookup(form)
	if s := enSpell[form]; s != "" {
		form, readings = s, e.lex.Lookup(s)
	}
	if z := zed(form); z != form { // "organise" is "organize"; labels are cut in the same way
		if r := e.lex.Lookup(z); r != nil {
			form, readings = z, r
		}
	}
	if readings == nil && len(form) > 3 && strings.HasSuffix(form, "s") {
		readings = []lexicon.Reading{{Lemma: strings.TrimSuffix(form, "s"), Tag: lexicon.Noun}}
	}
	for _, r := range readings {
		r.Lemma = zed(r.Lemma)
		if s := enSpell[r.Lemma]; s != "" {
			r.Lemma = s
		}
		if r.Tag.IsVerb() && enNever[r.Lemma] || r.Tag == lexicon.Participle && len(form) < 3 {
			continue
		}
		w.readings = append(w.readings, r)
	}
	if enAdv[form] {
		w.readings = append([]lexicon.Reading{{Lemma: form, Tag: lexicon.Adverb}}, slices.DeleteFunc(slices.Clone(w.readings), func(r lexicon.Reading) bool {
			return r.Tag != lexicon.Adjective && (r.Tag != lexicon.Noun || form != "back" && form != "well")
		})...)
	}
	w.plural = enPlural[form]
	w.base = form
	for _, r := range w.readings {
		if r.Tag == lexicon.Noun && r.Lemma != form && (strings.HasSuffix(form, "s") || w.plural) {
			w.plural, w.base = true, r.Lemma
			break
		}
	}
	for _, r := range w.readings {
		if r.Tag == lexicon.Adjective && r.Lemma != form {
			w.base = r.Lemma
			if strings.HasSuffix(form, "er") {
				w.grade = 1
			} else if strings.HasSuffix(form, "est") {
				w.grade = 2
			}
		}
	}
	if b := enIrregular[form]; b != "" {
		w.base, w.grade = b, map[bool]int{true: 2, false: 1}[strings.HasSuffix(form, "st")]
	}
	w.norm = form
}

// zed writes "-ise" words with a z.
func zed(w string) string {
	for _, end := range []string{"ise", "ised", "ises", "ising", "isation", "isations", "iser", "isers"} {
		if len(w) > len(end)+3 && strings.HasSuffix(w, end) && !unZed[w[:len(w)-len(end)]] {
			return w[:len(w)-len(end)] + "iz" + end[2:]
		}
	}
	return w
}

// unZed are the beginnings of the words that keep their s: "exercise", "promise".
var unZed = set("exerc prom prem superv adv surpr comprom enterpr rev telev improv expert disgu desp merchand franch parad treat prec conc")

func (w *word) verb() bool { return w.has(lexicon.Tag.IsVerb) }

// noun tells whether a word can head a noun phrase.
func (w *word) noun() bool {
	return w.is(lexicon.Noun) || w.id != "" || w.proper || w.readings == nil && !w.closed()
}

func (w *word) adj() bool { return w.is(lexicon.Adjective) }

func (w *word) adverb() bool {
	return w.is(lexicon.Adverb) && (enAdv[w.norm] || !w.noun() && !w.adj())
}

func (w *word) closed() bool {
	return w.punct || w.norm == possessive || enDet[w.norm] || enPrep[w.norm] != "" || enPron[w.norm] || enConj[w.norm] || enAux[w.norm] != "" || w.norm == "%"
}

// third recognises "reduces", whose subject is singular.
func (w *word) third() bool {
	return w.norm == "is" || w.norm == "has" || w.norm == "does" || w.norm == "was" || w.is(lexicon.Finite) && strings.HasSuffix(w.norm, "s") && w.lemma(lexicon.Finite) != w.norm
}

// past recognises "banned" and "fell".
func (w *word) past() bool {
	return !w.third() && slices.ContainsFunc(w.readings, func(r lexicon.Reading) bool { return r.Tag == lexicon.Finite && r.Lemma != w.norm })
}

// units groups the words that a label of the graph names, the longest expression first.
func (e *English) units(ws []word) []word {
	for i := 0; i+1 < len(ws); i++ { // "no longer" is "not"
		if ws[i].norm == "no" && ws[i+1].norm == "longer" {
			ws[i+1].norm = "not"
			ws = slices.Delete(ws, i, i+1)
		}
	}
	for i := 0; i+3 < len(ws); i++ { // "one adult in ten" is "one in ten adults"
		if x := number(ws, i); x > 0 && ws[i+1].noun() && !ws[i+1].closed() {
			ws[i+1].plural = ws[i+1].plural && x > 1
			k := i + 2
			if ws[k].norm == "out" && ws[k+1].norm == "of" {
				ws = slices.Delete(ws, k, k+1)
				ws[k].norm = "in"
			}
			if k+1 < len(ws) && ws[k].norm == "in" && number(ws, k+1) > x && number(ws, k+1) < 1900 {
				counted := ws[i+1]
				ws[i+1], ws[i+2], ws[i+3] = ws[i+2], ws[i+3], counted
			}
		}
	}
	var out []word
	for i := 0; i < len(ws); {
		w := ws[i]
		n := 1
		var keys []string
		for _, k := range append([]string{w.norm, w.base}, lemmas(&w)...) {
			if k != "" && !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
		if i+1 < len(ws) || !w.closed() {
			longest := 0
			var gap int
			for _, k := range keys {
				for _, l := range e.labels[k] {
					if len(l.words) < longest || l.acronym != "" && w.text != l.acronym && len(l.acronym) < 4 {
						continue
					}
					m, g, ok := spans(ws[i:], l)
					if !ok || len(l.words) == 1 && w.closed() {
						continue
					}
					if len(l.words) > longest {
						longest, n, gap = len(l.words), m, g
						w.id, w.act = "", nil
					}
					if l.action && w.act == nil {
						w.act = e.graph.Action(l.id)
					} else if !l.action && w.id == "" && (w.is(lexicon.Noun) || w.adj() || w.is(lexicon.Gerund) || w.readings == nil || len(l.words) > 1) {
						w.id = l.id
					}
				}
			}
			if gap > 0 { // "brings the traffic down": the particle joins its verb
				ws = slices.Delete(slices.Clone(ws), i+gap, i+gap+1)
				n = 1
			}
			if n > 1 {
				end := ws[i+n-1]
				w.last, w.plural = end.end, end.plural
				w.read = false
				if w.id != "" && w.act == nil {
					w.readings, w.norm, w.base = []lexicon.Reading{{Lemma: w.id, Tag: lexicon.Noun}}, w.id, w.id
				} else if w.act != nil && !w.verb() {
					w.readings = end.readings
				}
			}
		}
		out = append(out, w)
		i += n
	}
	return out
}

func lemmas(w *word) (out []string) {
	for _, r := range w.readings {
		out = append(out, r.Lemma)
	}
	return out
}

// spans matches a label at the start of ws. gap is the place of a particle further on.
func spans(ws []word, l label) (n, gap int, ok bool) {
	for i, want := range l.words {
		if i > 0 && n < len(ws) && (ws[n].norm == "the" || ws[n].norm == "a") && want != ws[n].norm {
			n++
		}
		if i == 1 && len(l.words) == 2 && l.action && enParts[want] && n < len(ws) && ws[n].norm != want && ws[0].verb() {
			for j := n; j < min(n+6, len(ws)) && !ws[j].punct && enAux[ws[j].norm] == ""; j++ {
				if ws[j].norm == want && (j+1 == len(ws) || ws[j+1].closed()) && want != "in" {
					return 1, j, true
				}
			}
		}
		if n >= len(ws) || !same(&ws[n], want, l.action || len(l.words) > 1) {
			return 0, 0, false
		}
		n++
	}
	return n, 0, true
}

func same(w *word, want string, verb bool) bool {
	if w.norm == want || w.base == want && w.grade == 0 {
		return true
	}
	return w.grade == 0 && slices.ContainsFunc(w.readings, func(r lexicon.Reading) bool { return r.Lemma == want && (verb || !r.Tag.IsVerb()) })
}
