package frame

import (
	"maps"
	"slices"
	"strings"
	"unicode"

	"elenchi/analysis/lexicon"
)

var (
	// silent words may be left out of a frame: they join the others or only insist.
	silent = set("que qui dont où comme ni même aussi bien donc ainsi alors déjà encore vraiment effectivement réellement purement simplement ici oui non ne pas " +
		"on je nous vous me te se en là y a tout fait faire environ près presque quand si ailleurs certes d'abord ensuite enfin également notamment")
	// leaked words are never a thing: a frame that names one misread the sentence.
	leaked = set("plus moins mieux bien très trop comme même autre certain tel tant si non oui que qui ou et ni soit voire etc afin lors via est fait être avoir pouvoir devoir " +
		"rien tout chacun celui celle ceux celles moi toi eux lui soi beaucoup peu assez aussi absolument également ensemble seul point pas jamais comment pourquoi delà dan")
	// misplaced words are never what specifies a thing.
	misplaced = set("afin ne y on il via rien si dont voire comme fait dit suivant devant au of in ou")
	// unsaid are the pronouns that name something a clause does not say.
	unsaid = set("elle ils elles ça cela ceci")
)

// unread lists the words of a clause that its frame does not account for, and those it holds
// but cannot mean. Whoever draws conclusions from a frame needs this list to be empty: a word
// left out may be an exception or a condition.
func (p *Parser) unread(us []unit, f *Frame) []string {
	if f == nil {
		return nil
	}
	said, amounts := map[string]bool{}, false
	var out []string
	things := map[string]bool{} // what the frame names, adverbs aside
	if !strings.ContainsFunc(f.Process, unicode.IsLetter) {
		out = append(out, f.Process)
	}
	f.walk(func(g *Frame) {
		said[g.Process] = true
		amounts = amounts || g.Extent != nil
	}, func(a *Arg) {
		amounts = amounts || a.Quantity != nil
		if a == f.Rest["manière"] {
			return
		}
		things[a.Concept] = true
		for _, m := range a.Mods {
			w := strings.TrimLeft(m, "~")
			if head, _, ok := strings.Cut(w, "+"); ok {
				w = head
			}
			if misplaced[w] || connectors[w] || clitics[w] || prepositions[w] {
				out = append(out, w)
			}
		}
		if w := strings.TrimPrefix(a.Concept, "~"); w != a.Concept && (connectors[w] || clitics[w] || prepositions[w] || w == "là" || w == "ici") {
			out = append(out, w)
		}
	})
	for _, w := range strings.FieldsFunc(f.String(), func(r rune) bool { return strings.ContainsRune(" +−~&|()[]=:%", r) }) {
		said[w] = true
	}
	mentioned := func(u *unit) bool {
		return slices.ContainsFunc(u.readings, func(r lexicon.Reading) bool { return said[r.Lemma] })
	}
	for i := range us { // "les études montrent que S": S is what the frame holds
		if us[i].norm == "que" && slices.ContainsFunc(us[:i], func(u unit) bool { return reporting[u.lemma(lexicon.Finite, lexicon.Infinitive, lexicon.Participle)] }) && !said["que"] {
			us = us[i+1:]
			break
		}
	}
	v := findFinite(us)
	for i := range us {
		u := &us[i]
		key := strings.TrimPrefix(u.key(), "~")
		l := u.lemma(lexicon.Finite, lexicon.Infinitive, lexicon.Participle)
		switch {
		case things["~"+key] && u.id == "" && (leaked[key] || leaked[u.norm] || !u.is(lexicon.Noun) && !u.proper && u.readings != nil && !strings.Contains(key, " ") && !u.is(lexicon.Adjective) && !u.is(lexicon.Adverb)):
			out = append(out, u.text)
		case unsaid[u.norm], u.norm == "il" && v >= 0 && !(impersonal[us[v].lemma(lexicon.Finite)] || us[v].lemma(lexicon.Finite) == "être" || v > 0 && us[v-1].norm == "y"):
			out = append(out, u.text)
		case (u.text == "l" || u.norm == "le" || u.norm == "la" || u.norm == "les") && i == v-1 && i > 0: // "ne le réduit pas"
			out = append(out, u.text)
		case u.punct, determiners[u.norm], prepositions[u.norm], connectors[u.norm], clitics[u.norm], negations[u.norm], silent[u.norm]:
		case said[key], u.id != "" && said[u.id], said[u.norm], mentioned(u), said[synonyms[u.norm]], u.act != nil && said[u.act.Process]:
		case u.act != nil && (u.act.Process == "quantite" || u.act.Process == "qualite") && p.measured(said):
		case u.id != "" && p.graph.Concept(u.id) != nil && said[p.graph.Concept(u.id).Measures]:
		case amounts && (isNumber(u) || counts[u.norm] > 0 || shares[u.norm] != Quantity{} || u.norm == "%" || u.norm == "beaucoup" || u.norm == "nombreux"):
		case u.lemma(lexicon.Adjective) == "principal" || mainly[u.norm]:
		case preposed[u.lemma(lexicon.Adjective)] && (u.norm == "vrai" || u.norm == "véritable"):
		case i == v || v >= 0 && i < v+4: // auxiliaries, and verbs that only carry another
			if modals[l] != "" || lights[l] || copulas[l] || l == "avoir" || l == "aller" || attempts[l] || stops[l] || wishes[l] || performs[l] || duties[u.lemma(lexicon.Adjective)] {
				continue
			}
			out = append(out, u.text)
		case copulas[l], l == "avoir":
		default:
			out = append(out, u.text)
		}
	}
	return out
}

func (p *Parser) measured(said map[string]bool) bool {
	for _, c := range p.graph.Dictionary().Concepts {
		if c.Measures != "" && said[c.Measures] {
			return true
		}
	}
	return false
}

// walk visits a frame, its arguments and the frames they hold.
func (f *Frame) walk(frame func(*Frame), arg func(*Arg)) {
	if f == nil {
		return
	}
	frame(f)
	var visit func(a *Arg)
	visit = func(a *Arg) {
		if a == nil {
			return
		}
		arg(a)
		visit(a.Of)
		for _, b := range a.And {
			visit(b)
		}
		a.Frame.walk(frame, arg)
	}
	for _, r := range f.Roles() {
		visit(r.Arg)
	}
	for _, k := range slices.Sorted(maps.Keys(f.Rest)) {
		visit(f.Rest[k])
	}
}

// Concepts lists the notions and words a frame names.
func (f *Frame) Concepts() []string {
	var out []string
	f.walk(func(*Frame) {}, func(a *Arg) {
		if a.Concept != "" && !slices.Contains(out, a.Concept) {
			out = append(out, a.Concept)
		}
	})
	return out
}
