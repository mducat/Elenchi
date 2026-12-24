package frame

import (
	"slices"
	"strings"

	"elenchi/analysis/lexicon"
)

// This file gives one structure to the different turns of phrase of one idea: "la taxe a
// pour effet une baisse du trafic", "grâce à la taxe, le trafic baisse" and "la taxe
// réduit le trafic".

// because introduces a cause; the last word is the preposition that ends the expression.
var because = [][]string{
	{"grâce", "à"}, {"à", "cause", "de"}, {"en", "raison", "de"}, {"du", "fait", "de"}, {"de", "fait", "de"}, {"à", "le", "suite", "de"}, {"à", "la", "suite", "de"},
}

const causal = "grâce à"

// compound prepositions mean the same as a simple one: "afin de réduire", "pour réduire".
var compound = []struct {
	words []string
	as    string
}{
	{[]string{"afin", "de"}, "pour"}, {[]string{"en", "vue", "de"}, "pour"}, {[]string{"en", "faveur", "de"}, "pour"}, {[]string{"vis", "à", "vis", "de"}, "pour"},
	{[]string{"via"}, "par"}, {[]string{"à", "travers"}, "par"}, {[]string{"par", "le", "biais", "de"}, "par"}, {[]string{"à", "moyen", "de"}, "par"},
	{[]string{"lors", "de"}, "pendant"}, {[]string{"à", "cours", "de"}, "pendant"}, {[]string{"en", "fonction", "de"}, "selon"},
	{[]string{"à", "sein", "de"}, "dans"}, {[]string{"en", "matière", "de"}, "dans"}, {[]string{"en", "termes", "de"}, "dans"}, {[]string{"en", "terme", "de"}, "dans"},
}

var (
	effects = set("effet conséquence résultat")
	results = set("conséquence résultat fruit produit")
	goals   = set("but objectif vocation ambition")
	// performs are verbs that only carry the noun after them: "procéder à une réduction".
	performs = set("effectuer réaliser procéder opérer mener entreprendre")
	// equated nouns name another thing: "le problème, c'est la pollution".
	equated = set("problème solution priorité obstacle danger enjeu défi risque")
	insists = set("pas jamais donc ainsi aussi vraiment absolument toujours")
)

// causes turns "à cause de" and the like into a single preposition.
func causes(us []unit) []unit {
	var out []unit
	for i := 0; i < len(us); i++ {
		u := us[i]
		for _, words := range because {
			if i+len(words) < len(us) && slices.EqualFunc(us[i:i+len(words)], words, func(u unit, w string) bool { return u.norm == w || w == "de" && u.norm == "des" }) {
				u = unit{token: token{text: u.text, norm: causal, start: u.start, end: u.end}, last: us[i+len(words)-1].last}
				i += len(words) - 1
				break
			}
		}
		for _, c := range compound {
			n := len(c.words)
			if i+n < len(us) && slices.EqualFunc(us[i:i+n], c.words, func(u unit, w string) bool { return u.norm == w || w == "de" && u.norm == "des" }) {
				u = unit{token: token{text: u.text, norm: c.as, start: u.start, end: u.end}, last: us[i+n-1].last}
				i += n - 1
				break
			}
		}
		if i+3 < len(us) && u.norm == "de" && more[us[i+1].norm] != "" && us[i+2].norm == "en" && us[i+3].norm == us[i+1].norm {
			u, i = us[i+1], i+3 // "de plus en plus"
		}
		out = append(out, u)
	}
	return out
}

// cleft reads "c'est par le vote que la loi change" as "la loi change par le vote", and
// "c'est pour ça que S" as S.
func (p *Parser) cleft(us []unit) *Frame {
	if len(us) < 5 || us[0].norm != "ce" || us[1].lemma(lexicon.Finite) != "être" || us[2].norm != "par" && us[2].norm != "pour" && us[2].norm != causal {
		return nil
	}
	for i := 4; i < len(us)-1; i++ {
		if us[i].norm != "que" || findFinite(us[i+1:]) < 0 {
			continue
		}
		f := p.clause(us[i+1:])
		if f == nil {
			return nil
		}
		if us[2].norm == "pour" {
			if us[3].norm != "ça" && us[3].norm != "cela" {
				return nil
			}
			return f
		}
		if f.Cause != nil && f.Theme != nil {
			return nil
		}
		if f.Cause != nil { // "l'Europe se construit": its subject undergoes the action
			f.Theme, f.Cause = f.Cause, nil
		}
		f.Cause = p.argument(us[3:i])
		return f
	}
	return nil
}

// stance reads "oui à la taxe", "contre la taxe" and "pour la taxe" as titles.
func (p *Parser) stance(us []unit) *Frame {
	if len(us) < 2 {
		return nil
	}
	side, from := "", 1
	switch us[0].norm {
	case "oui", "non":
		if us[1].norm != "à" {
			return nil
		}
		side, from = map[string]string{"oui": "soutenir", "non": "rejeter"}[us[0].norm], 2
	case "pour", "contre":
		if us[1].is(lexicon.Infinitive) || times[us[1].norm] != "" {
			return nil
		}
		side = map[string]string{"pour": "soutenir", "contre": "rejeter"}[us[0].norm]
	default:
		return nil
	}
	act, a := p.graph.Action(side), p.argument(us[from:])
	if act == nil || a == nil {
		return nil
	}
	f := &Frame{Process: act.Process, Direction: act.Direction}
	f.set("theme", a)
	return f
}

// purpose reads "avoir pour effet de V" and "avoir pour but de V", i being the word after
// "avoir".
func (p *Parser) purpose(us []unit, i int, subject []unit, o opts) *Frame {
	if i+2 >= len(us) || us[i].norm != "pour" || !effects[us[i+1].norm] && !goals[us[i+1].norm] {
		return nil
	}
	return p.effect(&us[i+1], subject, us[i+2:], o)
}

// goal reads "le but de la loi est de V", v being the verb "être".
func (p *Parser) goal(us []unit, subject []unit, i int, o opts) *Frame {
	for len(subject) > 0 && determiners[subject[0].norm] {
		subject = subject[1:]
	}
	if len(subject) == 0 || !goals[subject[0].norm] || !us[i].is(lexicon.Infinitive) || us[i-1].norm != "de" {
		return nil
	}
	who := subject[1:]
	if len(who) > 0 && who[0].norm == "de" {
		who = who[1:]
	}
	return p.effect(&subject[0], who, us[i:], o)
}

func (p *Parser) effect(noun *unit, subject, rest []unit, o opts) *Frame {
	act := p.graph.Action("causer")
	if act == nil {
		return nil
	}
	if goals[noun.norm] && o.modality == "" {
		o.modality = "souhait"
	}
	u := *noun
	u.act = act
	return p.build(&u, subject, rest, o)
}

// swapped reads "le problème, c'est la pollution" as "la pollution est un problème".
func (p *Parser) swapped(us []unit, i int, subject []unit, o opts) *Frame {
	for len(subject) > 0 && (subject[len(subject)-1].punct || subject[len(subject)-1].norm == "ce") {
		subject = subject[:len(subject)-1]
	}
	if len(subject) < 2 || !determiners[subject[0].norm] || !determiners[us[i].norm] {
		return nil
	}
	h := 1
	for h < len(subject)-1 && subject[h].act == nil && preposed[subject[h].lemma(lexicon.Adjective)] {
		h++
	}
	u := &subject[h]
	if !u.is(lexicon.Noun) || !equated[u.norm] && (u.act == nil || u.act.Roles["subject"] == "") {
		return nil
	}
	for j := i; j < len(us) && !prepositions[us[j].norm]; j++ { // "le problème est une source de …"
		if us[j].act != nil && us[j].act.Roles["subject"] != "" {
			return nil
		}
	}
	if u.act != nil {
		return p.build(u, us[i:], subject[h+1:], o)
	}
	f := &Frame{Process: u.key(), Direction: 1, Negated: o.negated, Modality: o.modality, Main: o.main, Theme: p.argument(us[i:])}
	if more := p.complements(f, nil, subject[h+1:], false); more != nil {
		f.rest("attribut", more)
	}
	return f
}

// turn rewrites a whole frame into the plainest equivalent one.
func (p *Parser) turn(f *Frame) *Frame { return p.plainly(f, true) }

func (p *Parser) plainly(f *Frame, top bool) *Frame {
	if f == nil {
		return nil
	}
	for _, r := range f.Roles() {
		if r.Arg != nil && r.Arg.Frame != nil {
			r.Arg.Frame = p.plainly(r.Arg.Frame, false)
		}
	}
	inner := func(a *Arg) *Frame {
		if a == nil {
			return nil
		}
		return a.Frame
	}
	if performs[strings.TrimPrefix(f.Process, "~")] && f.Theme == nil && inner(f.Holder) != nil { // "procéder à"
		f.Theme, f.Holder = f.Holder, nil
	}
	if m := f.Rest["manière"]; m != nil && m.Concept == "~assez" && f.Negated { // "ne contrôle pas assez" is "un contrôle insuffisant"
		in := *f
		in.Negated, in.Rest = false, nil
		for k, a := range f.Rest {
			if k != "manière" {
				in.rest(k, a)
			}
		}
		return &Frame{Process: "suffisance-de", Direction: -1, Modality: f.Modality, Theme: &Arg{Frame: &in}}
	}
	if f.Process == "quantite" && f.Direction > 0 && f.Theme != nil && f.Theme.Concept == "impot" && len(f.Theme.Mods) == 0 && f.Theme.Of == nil {
		// "introduire une taxe sur les billets" is "taxer les billets"
		on := f.Rest["sur"]
		if on != nil {
			delete(f.Rest, "sur")
		} else if f.Place != nil && !p.isPlace(f.Place.Concept) {
			on, f.Place = f.Place, nil
		}
		if on != nil {
			f.Process, f.Theme = "taxation", on
		}
	}
	if of := f.Rest["de"]; f.Process == "necessite" && f.Theme == nil && inner(of) != nil { // "il est vital pour tous de voter"
		f.Theme = of
		delete(f.Rest, "de")
	}
	in := inner(f.Theme)
	switch {
	case in != nil && (performs[strings.TrimPrefix(f.Process, "~")] || f.Process == "evenement"),
		in != nil && f.Process == "origine" && f.Direction > 0 && (f.Cause != nil || f.Modality != ""):
		return p.lift(f, in)
	case in != nil && f.Process == "promotion" && f.Direction > 0 && in.Process == "quantite" && in.Direction > 0 && !in.Negated && in.Modality == "" &&
		in.Theme != nil && in.Cause == nil && in.Extent == nil && in.Rest == nil:
		f.Theme = in.Theme // favouring the growth of a thing is favouring it
		if f.Place == nil {
			f.Place = in.Place
		}
	case top && f.Direction > 0 && !f.Negated && f.Modality == "" && in != nil && (f.Process == "necessite" || f.Process == "importance" || f.Process == "urgence"):
		if in.Modality == "" {
			f.Modality = "norme"
			return p.lift(f, in)
		}
	case top && f.Direction > 0 && !f.Negated && f.Modality == "" && f.Theme != nil && f.Process == "necessite" && f.Holder == nil:
		f.Process, f.Modality = "quantite", "norme"
		p.belongs(f)
	case f.Process == "suffisance" && f.Cause == nil && f.Rest["de"] != nil && f.Theme != nil: // "le pays manque de médecins"
		f.Theme, f.Cause = f.Rest["de"], f.Theme
		delete(f.Rest, "de")
		p.belongs(f)
	case (f.Process == "gain" || f.Process == "suffisance") && f.Cause != nil:
		if en := f.Rest["en"]; en != nil && f.Theme == nil {
			f.Theme = en
			delete(f.Rest, "en")
		}
		if f.Theme != nil && f.Theme.Frame == nil {
			if f.Process == "gain" {
				f.Process = "quantite"
			}
			p.belongs(f)
		}
	}
	return f
}

// belongs reads "le pays perd des emplois" as "les emplois du pays baissent".
func (p *Parser) belongs(f *Frame) {
	c := f.Cause
	switch {
	case c == nil || c.Frame != nil || c.And != nil:
	case p.isPlace(c.Concept) && f.Place == nil:
		f.Place, f.Cause = c, nil
	case f.Theme.Of == nil && f.Theme.Frame == nil && f.Theme.And == nil && f.Modality == "":
		f.Theme.Of, f.Cause = c, nil
	}
}

// lift replaces an empty predicate by the action it introduces, unless both hold a role.
func (p *Parser) lift(out, in *Frame) *Frame {
	if out.Modality != "" && in.Modality != "" || out.Cause != nil && in.Cause != nil || out.Extent != nil && in.Extent != nil || out.Negated && in.Negated {
		return out
	}
	f := *in
	f.Rest = nil
	for k, a := range in.Rest {
		f.rest(k, a)
	}
	if f.Modality == "" {
		f.Modality = out.Modality
	}
	if f.Cause == nil {
		f.Cause = out.Cause
	}
	if f.Extent == nil {
		f.Extent = out.Extent
	}
	if out.Place != nil {
		f.add("place", "dans", out.Place)
	}
	if out.Holder != nil {
		f.add("holder", "pour", out.Holder)
	}
	for k, a := range out.Rest {
		f.rest(k, a)
	}
	f.Negated = f.Negated || out.Negated
	f.Main = f.Main || out.Main
	p.settle(&f)
	return &f
}
