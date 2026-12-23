package frame

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"elenchi/analysis/lexicon"
)

// token is one word or punctuation mark; offsets count Unicode code points.
type token struct {
	text       string // as written
	norm       string // lower case, elision and contraction undone ("aux" → "à")
	start, end int
	readings   []lexicon.Reading
	punct      bool
	proper     bool // capitalised inside a sentence: a name
}

var wordRe = regexp.MustCompile(`(?i:aujourd['’]hui)|\d+(?:[.,]\d+)?|[\p{L}\d]+|%|[.;:!?,«»"()…\n]`)

var expand = map[string]string{
	"l": "le", "d": "de", "qu": "que", "n": "ne", "s": "se", "c": "ce", "j": "je", "m": "me", "t": "te",
	"au": "à", "aux": "à", "du": "de", "lorsqu": "lorsque", "puisqu": "puisque", "jusqu": "jusque", "quelqu": "quelque",
}

var accents = strings.NewReplacer("à", "a", "â", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e", "î", "i", "ï", "i", "ô", "o", "ù", "u", "û", "u",
	"á", "a", "ä", "a", "í", "i", "ì", "i", "ó", "o", "ò", "o", "ö", "o", "ú", "u", "ü", "u")

func unaccented(w string) string { return accents.Replace(w) }

func (p *Parser) tokenize(text string) []token {
	var out []token
	pos, runes := 0, 0
	for _, m := range wordRe.FindAllStringIndex(text, -1) {
		runes += utf8.RuneCountInString(text[pos:m[0]])
		w := text[m[0]:m[1]]
		n := utf8.RuneCountInString(w)
		t := token{text: w, norm: strings.ToLower(w), start: runes, end: runes + n}
		runes += n
		pos = m[1]
		r, _ := utf8.DecodeRuneInString(w)
		t.punct = !unicode.IsLetter(r) && !unicode.IsDigit(r) && w != "%"
		if strings.HasPrefix(t.norm, "aujourd") {
			t.norm, t.readings = "aujourd'hui", []lexicon.Reading{{Lemma: "aujourd'hui", Tag: lexicon.Adverb}}
		} else if v := literary[t.norm]; v != "" {
			t.readings = []lexicon.Reading{{Lemma: v, Tag: lexicon.Finite}}
		} else if x, ok := expand[t.norm]; ok {
			t.norm = x
		} else if !t.punct {
			t.readings = p.lex.Lookup(t.norm)
			if t.readings == nil && strings.Contains(t.norm, "œ") {
				t.readings = p.lex.Lookup(strings.ReplaceAll(t.norm, "œ", "oe"))
			}
		}
		if t.readings == nil && !t.punct && expand[t.norm] == "" {
			t.norm, t.readings = p.respell(t.norm)
		}
		if w := p.plain[unaccented(t.norm)]; w != "" && t.readings == nil && !t.punct { // "esperanto", "europeen"
			t.norm, t.readings = w, p.lex.Lookup(w)
		}
		if connectors[t.norm] { // "mais", "car", "or" are not the maize, the coach and the gold
			t.readings = []lexicon.Reading{{Lemma: t.norm, Tag: lexicon.Adverb}}
		}
		if n > 3 && t.readings == nil && !t.punct && strings.HasSuffix(t.norm, "s") && expand[t.norm] == "" {
			// A word the dictionary lacks, probably plural ("smartphones").
			t.readings = []lexicon.Reading{{Lemma: strings.TrimSuffix(t.norm, "s"), Tag: lexicon.Noun}}
		}
		t.proper = unicode.IsUpper(r) && len(out) > 0 && (!out[len(out)-1].punct || out[len(out)-1].text == ",")
		out = append(out, t)
	}
	return out
}

// respell finds a word written with missing or wrong accents: "systeme", "dàns", "democratie".
func (p *Parser) respell(w string) (string, []lexicon.Reading) {
	bare := unaccented(w)
	if w == "près" || prepositions[w] || relatives[w] || fillers[w] || clitics[w] || connectors[w] || determiners[w] || negations[w] || conditions[w] {
		return w, nil
	}
	if bare != w {
		if bare == "a" {
			return "à", nil
		}
		if closed[bare] {
			return bare, p.lex.Lookup(bare)
		}
	}
	if len(bare) < 4 {
		return w, nil
	}
	if r := p.lex.Lookup(bare); r != nil {
		return bare, r
	}
	letters := map[byte][]string{'e': {"é", "è", "ê"}, 'a': {"â"}, 'o': {"ô"}, 'i': {"î"}, 'u': {"û"}, 'c': {"ç"}}
	try := func(from string, start int, f func(string, int) bool) bool {
		for i := start; i < len(from); i++ {
			for _, x := range letters[from[i]] {
				if f(from[:i]+x+from[i+1:], i+len(x)) {
					return true
				}
			}
		}
		return false
	}
	found := w
	var readings []lexicon.Reading
	hit := func(s string, _ int) bool {
		if r := p.lex.Lookup(s); r != nil {
			found, readings = s, r
			return true
		}
		return false
	}
	if !try(bare, 0, hit) {
		try(bare, 0, func(s string, next int) bool { return try(s, next, hit) })
	}
	return found, readings
}

func (t *token) has(f func(lexicon.Tag) bool) bool {
	for _, r := range t.readings {
		if f(r.Tag) {
			return true
		}
	}
	return false
}

func (t *token) is(tag lexicon.Tag) bool { return t.has(func(x lexicon.Tag) bool { return x == tag }) }

// frequent verbs win over rare ones that share a form ("verraient": voir, not verrer).
var frequent = set("être avoir faire aller voir venir devoir pouvoir vouloir falloir savoir")

func (t *token) lemma(tags ...lexicon.Tag) string {
	for _, want := range tags {
		for _, r := range t.readings {
			if r.Tag == want && want.IsVerb() && frequent[r.Lemma] {
				return r.Lemma
			}
		}
		for _, r := range t.readings {
			if r.Tag == want {
				return r.Lemma
			}
		}
	}
	return ""
}

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// literary forms, left out of the word list, that posts still use.
var literary = map[string]string{"fut": "être", "furent": "être", "eut": "avoir", "eurent": "avoir", "fit": "faire", "firent": "faire", "devint": "devenir", "devinrent": "devenir"}

// Closed classes of French words.
var (
	determiners  = set("le la les un une des ce cet cette ces mon ma mes ton ta tes son sa ses notre nos votre vos leur leurs chaque plusieurs quelques aucun aucune tout toute tous toutes")
	prepositions = with(set("à de en dans sur sous par pour avec sans chez vers depuis pendant entre contre selon après avant"), causal)
	// more are the actions of "plus de" and "moins de".
	more       = map[string]string{"plus": "augmenter", "davantage": "augmenter", "moins": "diminuer"}
	clitics    = set("je tu il elle on nous vous ils elles ça cela ceci y se me te lui ne")
	negations  = set("pas plus jamais aucun aucune")
	conditions = set("si quand lorsque")
	connectors = set("et mais or donc car parce puisque pourtant alors ainsi cependant toutefois")
	relatives  = set("qui dont où")
	modals     = map[string]string{"devoir": "norme", "falloir": "norme", "pouvoir": "possible", "risquer": "possible", "vouloir": "souhait", "convenir": "norme", "viser": "souhait", "mériter": "norme"}
	lights     = set("faire permettre contribuer aider laisser")
	copulas    = set("être rester demeurer devenir")
	attempts   = set("tenter essayer continuer chercher commencer veiller efforcer réussir parvenir arriver")
	// vague nouns say nothing of the thing they introduce.
	vague = set("processus phénomène problématique")
	stops = set("arrêter cesser")
	// closed words are recognised under a wrong accent.
	closed = set("le la les un une des de du dans sur par pour avec sans et ou il ils elle elles je tu nous vous on qui que car ca cela est a au aux en se ne pas plus")
	// empty words add nothing to a noun.
	empty    = set("être avoir se si comme ou et pas que qui")
	mainly   = set("surtout principalement essentiellement majoritairement")
	preposed = set("petit grand gros nouveau vrai même autre premier dernier fort faible principal bon mauvais seul meilleur véritable futur ancien vieux beau")
	// rare verbs share their forms with everyday nouns, adjectives and prepositions.
	rare = set("membrer politiquer facer idéer carboner sommer miser clairer avir outrer typer positiver priser poindre médeciner fauter angler " +
		"chiner chinoiser écheler concréter pager haver arer porteuser permaner articler pierrer ligner feuiller monopoler phraser conter " +
		"corser volanter airer kilométrer siester machiner annexer artistiquer victimer broncher euthanasier harmonier sempler littératurer " +
		"monder imager hydrogéner minuter lettrer rimer pommer gardienner multipler suffixer cadetter tomer rôler esclavager régimer " +
		"ouvrager impréciser choser négativer passiver lourder verrer zoner transir bouillir retraire")
	reporting = set("dire écrire penser croire affirmer montrer prouver soutenir estimer admettre trouver constater considérer remarquer savoir rappeler reconnaître sembler paraître")
	degrees   = set("mieux davantage peu beaucoup trop assez très plus moins")
	// synonyms gives one name to adverbs of the same meaning.
	synonyms = map[string]string{"rapidement": "vite", "énormément": "beaucoup", "souvent": "fréquemment", "extrêmement": "très"}
	// times are the moments that may follow a verb without a preposition: "le soir".
	times = map[string]string{"soir": "soir", "soirée": "soir", "matin": "matin", "matinée": "matin", "nuit": "nuit", "jour": "jour", "week-end": "week-end",
		"hiver": "hiver", "été": "été", "printemps": "printemps", "automne": "automne"}
	comparatives = set("plus moins aussi autant")
	// fillers change nothing to what is claimed.
	fillers       = set("bien aussi donc ainsi alors déjà encore vraiment effectivement réellement purement simplement ici là oui non ne pas plutôt même en y")
	futureEndings = set("ai as a ons ez ont")
	futureStems   = map[string]string{"être": "ser", "avoir": "aur", "faire": "fer", "aller": "ir", "pouvoir": "pourr", "devoir": "devr",
		"falloir": "faudr", "vouloir": "voudr", "voir": "verr", "savoir": "saur", "venir": "viendr", "tenir": "tiendr", "devenir": "deviendr", "obtenir": "obtiendr"}
)

func with(m map[string]bool, more ...string) map[string]bool {
	for _, w := range more {
		m[w] = true
	}
	return m
}
