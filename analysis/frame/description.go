package frame

import (
	"slices"

	"elenchi/analysis/concept"
	"elenchi/analysis/lexicon"
)

var (
	// holds are the participles of "équipé de X", "planté de X", "fait de X".
	holds = set("équipé doté muni planté composé constitué fait fabriqué produit issu tiré")
	// people are the nouns that a description of a person may start with.
	people = set("personne peuple")
	owners = set("son leur mon notre votre ses leurs")
)

// described groups the words of a text, and replaces a description by the notion it
// defines, with the definitions of the graph: "les personnes sans emploi" become "les
// chômeurs". A description that fits several notions, or holds a word the definitions do
// not, is left as it is.
func (p *Parser) described(ts []token) []unit {
	us := p.units(ts, false)
	for _, d := range p.descriptions(p.units(ts, true)) {
		from := slices.IndexFunc(us, func(u unit) bool { return u.start == d.start })
		to := from
		for from >= 0 && to < len(us) && us[to].start < d.last {
			to++
		}
		// A last word that goes on, "un impôt | sur le revenu", is not the one defined.
		if from >= 0 && us[to-1].last == d.last {
			us = slices.Concat(us[:from], []unit{d}, us[to:])
		}
	}
	return us
}

// descriptions lists the notions described in us, each as a unit in place of its words.
func (p *Parser) descriptions(us []unit) []unit {
	var out []unit
	for i := 0; i < len(us); i++ {
		head := us[i].id
		if head == "" || us[i].act != nil || !us[i].is(lexicon.Noun) || p.isPlace(head) {
			continue
		}
		if people[head] {
			head = "personne"
		}
		d := us[i]
		j, found := i+1, false
		if j < len(us) && us[j].act == nil && p.graph.Relate(us[j].id, head) == concept.Narrower { // "les personnes sans-abri"
			d.id, d.last, found = us[j].id, us[j].last, true
			j++
		}
		var features []concept.Feature
		for !found && j < len(us) {
			fs, end := p.feature(us, j)
			if len(fs) == 0 {
				break
			}
			features, j = append(features, fs...), end
			if id := p.graph.Described(head, features); id != "" {
				d.id, d.last = id, us[end-1].last
			}
		}
		if d.id != us[i].id {
			out = append(out, d)
			for i+1 < len(us) && us[i+1].start < d.last {
				i++
			}
		}
	}
	return out
}

// feature reads one part of a description at i, and returns where it ends.
func (p *Parser) feature(us []unit, i int) ([]concept.Feature, int) {
	at := func(j int) string {
		if j < len(us) {
			return us[j].norm
		}
		return ""
	}
	if us[i].norm == "," && (at(i+1) == "sans" || at(i+1) == "qui") || us[i].norm == "et" && (at(i+1) == "sans" || at(i+1) == "qui") {
		i++
	}
	switch {
	case us[i].norm == "sans":
		return p.things(us, i+1, concept.Lacks)
	case us[i].norm == "à" && owners[at(i+1)]: // "les gens | à leur nationalité" describes nobody
	case us[i].norm == "à", us[i].norm == "avec":
		return p.things(us, i+1, concept.Has)
	case us[i].norm == "en":
		return p.things(us, i+1, concept.MadeOf)
	case us[i].is(lexicon.Participle) && holds[us[i].lemma(lexicon.Participle, lexicon.Adjective)] || holds[participle(&us[i])]:
		switch at(i + 1) {
		case "de", "des", "avec", "par", "à", "en":
			return p.things(us, i+2, concept.MadeOf, concept.Has)
		}
	case us[i].norm == "pour":
		return p.deed(us, i+1)
	case us[i].norm == "qui", us[i].norm == "où":
		return p.said(us, i+1)
	}
	return nil, 0
}

// participle gives the masculine singular of a past participle, whose lemma is the infinitive.
func participle(u *unit) string {
	if !u.is(lexicon.Participle) {
		return ""
	}
	n := u.norm
	for _, end := range []string{"es", "s", "e"} {
		if len(n) > len(end)+3 && n[len(n)-len(end):] == end && holds[n[:len(n)-len(end)]] {
			return n[:len(n)-len(end)]
		}
	}
	return n
}

// said reads the relative clause of a description, after "qui" or "où".
func (p *Parser) said(us []unit, i int) ([]concept.Feature, int) {
	for i < len(us) && (us[i].text == "l" || us[i].norm == "on") { // "où l'on soigne"
		i++
	}
	negated := i < len(us) && us[i].norm == "ne"
	if negated {
		i++
	}
	if i >= len(us) {
		return nil, 0
	}
	switch l := us[i].lemma(lexicon.Finite); {
	case l == "avoir" && us[i].act == nil:
		link := concept.Has
		if i++; negated {
			link = concept.Lacks
			if i < len(us) && negations[us[i].norm] {
				i++
			}
		}
		return p.things(us, i, link)
	case negated:
		return nil, 0
	case (l == "servir" || l == "permettre") && us[i].act == nil && i+2 < len(us) && (us[i+1].norm == "à" || us[i+1].norm == "de"):
		return p.deed(us, i+2)
	case us[i].act != nil && us[i].act.Process == "origine" && us[i].act.Direction > 0 && us[i].act.Needs == "":
		return p.things(us, i+1, concept.Causes)
	}
	return p.deed(us, i)
}

// deed reads a verb, with its object when the graph has a name for both: "tuer les insectes".
func (p *Parser) deed(us []unit, i int) ([]concept.Feature, int) {
	if i >= len(us) || us[i].act == nil || !us[i].is(lexicon.Finite) && !us[i].is(lexicon.Infinitive) && !clitics[us[i].norm] {
		return nil, 0
	}
	if i+1 < len(us) && (determiners[us[i+1].norm] || us[i+1].is(lexicon.Noun)) { // an object the definition does not have
		return nil, 0
	}
	return []concept.Feature{{Links: []concept.Link{concept.Does, concept.UsedFor}, Target: us[i].act.ID}}, i + 1
}

// things reads "un moteur", or "du charbon, du pétrole et du gaz".
func (p *Parser) things(us []unit, i int, links ...concept.Link) ([]concept.Feature, int) {
	var out []concept.Feature
	end := i
	for {
		for i < len(us) && (determiners[us[i].norm] || us[i].norm == "de" || owners[us[i].norm]) {
			i++
		}
		if i >= len(us) || us[i].id == "" || us[i].act != nil {
			return out, end
		}
		out = append(out, concept.Feature{Links: links, Target: us[i].id})
		i++
		end = i
		if i+1 >= len(us) || us[i].norm != "," && us[i].norm != "et" && us[i].norm != "ou" || !determiners[us[i+1].norm] && us[i+1].norm != "de" {
			return out, end
		}
		i++
	}
}

// Word is a word of a text, or an expression of the graph, for those who read definitions.
type Word struct {
	Start, End int      // Unicode code points
	Term       string   // the concept or action it names, or ""
	Lemmas     []string // its possible base forms, the likeliest first, when Term is ""
	Name       bool     // a capitalised name or a number: it points to a thing, not to a meaning
}

// Words lists the words of a text that carry a meaning, leaving out grammar words.
func (p *Parser) Words(text string) []Word {
	var out []Word
	us := p.units(p.tokenize(text), false)
	for i, u := range us {
		w := Word{Start: u.start, End: u.last, Term: u.id}
		if u.id == "" {
			if u.punct || determiners[u.norm] && u.norm != "tout" || prepositions[u.norm] && u.norm != "avant" && u.norm != "après" || clitics[u.norm] || connectors[u.norm] ||
				relatives[u.norm] || negations[u.norm] && u.norm != "plus" || conditions[u.norm] || grammar[u.norm] || u.lemma(lexicon.Finite) == "être" {
				continue
			}
			w.Name = u.proper || isNumber(&u) || counts[u.norm] > 2 || numerals[u.norm]
			tags := []lexicon.Tag{lexicon.Noun, lexicon.Adjective, lexicon.Infinitive, lexicon.Finite, lexicon.Participle, lexicon.Gerund, lexicon.Adverb}
			if i > 0 && (clitics[us[i-1].norm] || relatives[us[i-1].norm] || us[i-1].lemma(lexicon.Finite) == "avoir" || us[i-1].lemma(lexicon.Finite, lexicon.Infinitive) == "être") {
				tags = []lexicon.Tag{lexicon.Finite, lexicon.Infinitive, lexicon.Participle, lexicon.Adjective, lexicon.Noun, lexicon.Gerund, lexicon.Adverb} // "ce que l'on fait"
			}
			for _, tag := range tags {
				for _, r := range u.readings {
					if r.Tag == tag && !slices.Contains(w.Lemmas, r.Lemma) {
						w.Lemmas = append(w.Lemmas, r.Lemma)
					}
				}
			}
			if !slices.Contains(w.Lemmas, u.norm) {
				w.Lemmas = append(w.Lemmas, u.norm)
			}
		}
		out = append(out, w)
	}
	return out
}

var numerals = set("onze douze treize quatorze quinze seize trente quarante cinquante soixante")

// grammar words join the others and have no definition of their own.
var grammar = set("que quoi où dont ou ni si comme lequel laquelle celui celle ceux celles soi lui eux elle elles un une uns unes autrui auquel duquel pourquoi comment quel quelle quelque non oui déjà enfin très rien presque plutôt parmi surtout autant aussi envers auprès delà sien nôtre lesquels lesquelles faut")
