package frame

import (
	"slices"
	"strconv"
	"strings"

	"elenchi/analysis/concept"
	"elenchi/analysis/lexicon"
)

// Parse splits a text into clauses and analyses each of them. A question claims nothing.
func (e *English) Parse(text string) []Clause {
	runes := []rune(text)
	var out []Clause
	var subject []word
	for _, c := range e.split(e.units(e.words(text))) {
		if c.asks {
			continue
		}
		ws := slices.Clone(c.ws)
		full := ws
		if c.shares && len(subject) > 0 { // "cars pollute and take up space"
			full = slices.Concat(subject, ws)
		}
		f := e.clause(full)
		if hollow(f) || enAsk[full[0].norm] {
			f = nil
		}
		if v := e.finite(full); v > 0 {
			subject = slices.Clone(full[:v])
		} else {
			subject = nil
		}
		k := Clause{Start: ws[0].start, End: ws[len(ws)-1].last, Frame: f}
		k.Text = string(runes[k.Start:k.End])
		if f != nil {
			for _, w := range full {
				if !w.read && !w.punct && !enConj[w.norm] && !enDet[w.norm] && !enFill[w.norm] {
					k.Unread = append(k.Unread, w.text)
				}
			}
		}
		if v := e.finite(ws); v > 0 && !c.shares && !slices.ContainsFunc(ws, func(w word) bool { return w.punct || enConj[w.norm] }) {
			k.Subject, k.Predicate = strings.TrimSpace(string(runes[k.Start:ws[v].start])), string(runes[ws[v].start:k.End])
		}
		out = append(out, k)
	}
	return out
}

// hollow finds the clauses cut short, like "the EU has", and those that only thank.
func hollow(f *Frame) bool {
	if f == nil || f.Process[0] != '~' || !enLight[f.Process[1:]] {
		return false
	}
	return strings.HasPrefix(f.Process, "~thank") || f.Theme == nil && f.Holder == nil && f.Extent == nil && f.Rest == nil || f.Theme != nil && f.Theme.Concept == "~plenty" && f.Theme.Of == nil
}

type piece struct {
	ws           []word
	asks, shares bool
}

// split cuts at strong punctuation, and at a comma or a conjunction when both sides have their
// own verb. A condition stays with its clause.
func (e *English) split(ws []word) []piece {
	var out []piece
	start, shares := 0, false
	flush := func(end int, asks bool) {
		c := ws[start:end]
		for len(c) > 0 && (c[0].punct || enConj[c[0].norm] && !conditional(&c[0]) || c[0].norm == causal) {
			c = c[1:]
		}
		for len(c) > 0 && c[len(c)-1].punct {
			c = c[:len(c)-1]
		}
		if len(c) > 1 {
			out = append(out, piece{c, asks, shares})
		}
		start, shares = end, false
	}
	for i := range ws {
		w := &ws[i]
		switch {
		case w.punct && w.norm != ",":
			flush(i, w.norm == "?")
		case i > start && (w.norm == "," || enConj[w.norm]) && !conditional(w):
			end := i + 1
			for end < len(ws) && !(ws[end].punct && ws[end].norm != ",") {
				end++
			}
			left, right := ws[start:i], ws[i+1:end]
			for len(right) > 0 && (enConj[right[0].norm] || right[0].norm == ",") && !conditional(&right[0]) {
				right = right[1:]
			}
			v, r := e.finite(left), e.finite(right)
			if len(right) == 0 || v < 0 || r < 0 || conditional(&left[0]) && !slices.ContainsFunc(left, func(x word) bool { return x.norm == "," }) || conditional(&right[0]) {
				continue
			}
			if r == 0 && enConj[w.norm] { // "and improves": the same subject
				flush(i, false)
				shares = true
			} else if w.norm != "," || r > 0 && !enRelative(ws, i+1) && oneSubject(right[:r]) {
				flush(i, false)
			}
		}
	}
	flush(len(ws), false)
	return out
}

func enRelative(ws []word, i int) bool {
	return i < len(ws) && (ws[i].norm == "which" || ws[i].norm == "who")
}

// oneSubject tells whether words look like a subject: "transport, housing and food cost more" is one.
func oneSubject(ws []word) bool {
	return !slices.ContainsFunc(ws, func(w word) bool { return enConj[w.norm] })
}

func conditional(w *word) bool {
	return w.norm == "if" || w.norm == "when" || w.norm == "unless" || w.norm == "whenever"
}

// finite returns the index of the main verb, or -1. Most English nouns are also verbs: the
// agreement with the word before tells them apart.
func (e *English) finite(ws []word) int { return e.finiteFrom(ws, 0) }

func (e *English) finiteFrom(ws []word, from int) int {
	best, bestScore := -1, 0
	for i := from; i < len(ws); i++ {
		w := &ws[i]
		if relativeAt(ws, i) { // skip "who live in town"
			if v := e.finiteFrom(ws, i+1); v > 0 {
				if main := e.finiteFrom(ws, v+1); main > 0 && !slices.ContainsFunc(ws[v:main], func(x word) bool { return x.norm == "that" }) {
					return main
				}
			}
			return best
		}
		if w.norm == "that" && best >= 0 {
			return best
		}
		if s := e.finiteScore(ws, i); s > bestScore {
			best, bestScore = i, s
		}
		if bestScore >= 5 {
			return best
		}
	}
	return best
}

// relativeAt recognises "who", "which" and "that" after the noun they describe.
func relativeAt(ws []word, i int) bool {
	if i == 0 || i+1 >= len(ws) || ws[i-1].closed() && ws[i-1].norm != "," && !enPron[ws[i-1].norm] {
		return false
	}
	return ws[i].norm == "who" || ws[i].norm == "which" || ws[i].norm == "that" && ws[i-1].noun() && !ws[i-1].verb() && !facts[ws[i-1].norm] && !enPron[ws[i-1].norm]
}

var facts = set("fact idea claim view opinion belief proof evidence conclusion point argument")

func (e *English) finiteScore(ws []word, i int) int {
	w := &ws[i]
	if !w.is(lexicon.Finite) || w.id != "" && w.act == nil && !w.verb() {
		return 0
	}
	if enAux[w.norm] != "" {
		if i > 0 && enPrep[ws[i-1].norm] != "" && ws[i-1].norm != "than" {
			return 0
		}
		return 7
	}
	if i+1 < len(ws) && w.act == nil && w.noun() && w.third() && ws[i+1].third() { // "emergency rooms lasts"
		return 0
	}
	score := 1
	if w.id != "" && w.act == nil { // "traffic" seldom is a verb
		score -= 2
	}
	if !w.noun() && !w.adj() {
		score += 2
	}
	if w.act != nil {
		score++
	}
	if i+1 < len(ws) {
		n := &ws[i+1]
		if enDet[n.norm] || enPron[n.norm] || n.adverb() || n.norm == "that" || n.norm == "to" {
			score++
		}
		if n.norm == "of" || n.norm == possessive {
			return 0
		}
	}
	if i == 0 { // no subject: a request, or a verb shared with the clause before
		if w.third() || w.past() {
			return score
		}
		return score - 2
	}
	p := &ws[i-1]
	if p.adverb() && i > 1 && !p.noun() {
		p = &ws[i-2]
	}
	switch {
	case enPron[p.norm] && !(enDet[p.norm] && w.noun() && !(i == 1 && w.third())):
		return score + 5
	case enDet[p.norm], enPrep[p.norm] != "", p.norm == possessive, enAux[p.norm] != "", enConj[p.norm] && i > 1 && !p.punct && w.noun():
		return 0
	case p.adj() && (!p.noun() || p.id == "" && w.noun() && !p.is(lexicon.Gerund)):
		return 0
	case i == 1 && p.is(lexicon.Gerund) && w.noun() && slices.ContainsFunc(ws[i+1:], func(x word) bool { return enAux[x.norm] != "" }):
		return 0 // "raising taxes would hurt"
	case p.noun() || p.is(lexicon.Gerund) || p.norm == "%" || !p.closed():
		switch {
		case w.third() && p.is(lexicon.Gerund) && i > 1 && w.noun(): // "heating costs"
			score++
		case w.third() && (!p.plural || ws[0].is(lexicon.Gerund)), !w.third() && !w.past() && p.plural:
			score += 4
		case w.past():
			score += 2
		case w.third():
			score += 2 // "the closure of the shops reduces"
			if p.act != nil && p.verb() && !p.noun() {
				score -= 3
			}
		default: // "traffic increase"
			return max(0, score-3)
		}
	}
	return score
}

type voice struct {
	negated, passive, main bool
	compared               bool // after "faster"
	nominal                bool // the action is named by a noun
	modality               string
	manner                 []string
}

func (e *English) clause(ws []word) *Frame {
	for len(ws) > 0 && (ws[0].punct || enConj[ws[0].norm] && !conditional(&ws[0]) || ws[0].adverb() && enFill[ws[0].norm] && !(len(ws) > 1 && ws[1].norm == "of")) {
		ws[0].read = true
		ws = ws[1:]
	}
	if len(ws) == 0 {
		return nil
	}
	if f, ok := e.condition(ws); ok {
		return f
	}
	if f, ok := e.ahead(ws); ok {
		return f
	}
	v := e.finite(ws)
	if v < 0 || v == 0 && enAux[ws[0].norm] == "" && !ws[0].third() && !ws[0].past() {
		return e.demanded(ws)
	}
	if v == 0 && ws[0].base == "let" && len(ws) > 2 { // "let us build"
		ws[0].read, ws[1].read = true, true
		return e.verbs(nil, ws[2:], voice{modality: "norme"})
	}
	if f, ok := e.opinion(ws, v); ok {
		return f
	}
	for v > 1 && ws[v-1].adverb() { // "we never pay"
		v--
	}
	subject := ws[:v]
	var rel []word
	for i := 1; i < v; i++ {
		if relativeAt(ws, i) {
			subject, rel = ws[:i], ws[i+1:v]
			break
		}
	}
	if ws[0].norm == "there" && slices.ContainsFunc(ws[v:min(len(ws), v+4)], func(w word) bool { return w.base == "be" }) {
		ws[0].read = true
		return e.exists(ws[v:], voice{})
	}
	var o voice
	if len(subject) > 0 && (subject[0].norm == "no" || subject[0].norm == "nobody" || subject[0].norm == "nothing" || subject[0].norm == "none") {
		o.negated, subject[0].read = true, true
	}
	f := e.verbs(subject, ws[v:], o)
	if f != nil && rel != nil {
		a := &Arg{Frame: e.clause(rel)}
		if a.Frame == nil {
			a = &Arg{Concept: "~" + rel[0].norm}
		}
		f.rest("qui", a)
	}
	return f
}

// condition reads "if S, T" and "T when S": S is what brings T about.
func (e *English) condition(ws []word) (*Frame, bool) {
	at := slices.IndexFunc(ws, func(w word) bool { return conditional(&w) })
	if at < 0 || at+2 >= len(ws) || ws[at].norm == "unless" {
		return nil, false
	}
	main, cond := ws[:at], ws[at+1:]
	if at == 0 {
		if !slices.ContainsFunc(ws, func(w word) bool { return w.norm == "," || w.norm == "then" }) {
			return nil, true // "if a child sees this": the end is missing
		}
		cut := slices.IndexFunc(ws, func(w word) bool { return w.norm == "," || w.norm == "then" })
		if cut < 2 || cut+2 >= len(ws) {
			return nil, false
		}
		main, cond = ws[cut+1:], ws[1:cut]
	}
	f, c := e.clause(main), e.clause(cond)
	if f != nil && c != nil && f.Cause == nil {
		f.Cause = &Arg{Frame: c}
		ws[at].read = true
	}
	return f, f != nil
}

// ahead moves a complement set in front to its place: "in winter, panels produce little".
func (e *English) ahead(ws []word) (*Frame, bool) {
	if enPrep[ws[0].norm] == "" && ws[0].norm != causal {
		return nil, false
	}
	cut := slices.IndexFunc(ws, func(w word) bool { return w.norm == "," })
	if cut < 2 || cut+2 >= len(ws) || e.finite(ws[cut+1:]) < 0 {
		return nil, false
	}
	f := e.clause(ws[cut+1:])
	if f == nil {
		return nil, false
	}
	e.complements(f, nil, ws[:cut], &voice{})
	return f, true
}

// opinion keeps what is said in "I think that S", "it is false that S", "we must admit that S".
func (e *English) opinion(ws []word, v int) (*Frame, bool) {
	that := -1
	for i := v + 1; i < len(ws); i++ {
		if ws[i].norm == "that" {
			that = i
			break
		}
		if ws[i].punct {
			break
		}
	}
	negated := slices.ContainsFunc(ws[v:min(len(ws), v+4)], func(w word) bool { return w.norm == "not" || w.norm == "never" })
	l := ws[v].base
	verb := v
	for verb+1 < len(ws) && (enAux[ws[verb].norm] != "" && l != "be" || ws[verb].adverb()) {
		verb++
		if x := ws[verb].lemma(lexicon.Infinitive, lexicon.Participle); x != "" {
			l = x
		}
	}
	if !ws[verb].is(lexicon.Finite) && !ws[verb].is(lexicon.Infinitive) && !ws[verb].is(lexicon.Participle) {
		l = ""
	} else if x := ws[verb].lemma(lexicon.Finite, lexicon.Infinitive, lexicon.Participle); l != "be" {
		l = x
	}
	mark := func(to int) {
		for i := range ws[:to] {
			ws[i].read = true
		}
	}
	if enOpine[l] {
		from := that + 1
		if that < 0 && v > 0 && enPron[ws[v-1].norm] {
			from = verb + 1
		}
		if from > verb && from < len(ws)-1 && from <= verb+2+len(ws)*map[bool]int{true: 1}[that >= 0] && !ws[from].punct && e.finite(ws[from:]) > 0 && enPrep[ws[from].norm] == "" {
			f := e.clause(ws[from:])
			if f != nil {
				if negated && l != "doubt" || l == "doubt" && !negated {
					f.Negated = !f.Negated
					e.settle(f)
				}
				mark(from)
			}
			return f, true
		}
	}
	if (ws[0].norm == "it" || ws[0].norm == "this") && ws[v].base == "be" || ws[0].norm == "it" && slices.ContainsFunc(ws[v:min(len(ws), v+3)], func(w word) bool { return w.norm == "be" }) {
		for i := v + 1; i < min(len(ws)-2, v+7); i++ {
			to := ws[i+1].norm == "to" && ws[i+2].is(lexicon.Infinitive)
			if !to && ws[i+1].norm != "that" {
				continue
			}
			w := &ws[i]
			kind := ""
			switch {
			case w.act != nil && (w.act.Process == "necessite" || w.act.Process == "importance" || w.act.Process == "urgence") && w.act.Direction > 0, w.norm == "time":
				kind = "norme"
			case w.act != nil && w.act.Process == "possibilite":
				kind, negated = "possible", negated != (w.act.Direction < 0)
			case !to && truths[w.norm]:
			case !to && untruths[w.norm]:
				negated = !negated
			case w.act != nil || w.adj() || w.noun(): // "it is dangerous to close the centre"
				var a *Arg
				if to {
					a = &Arg{Frame: e.verbs(nil, ws[i+2:], voice{})}
				} else {
					a = &Arg{Frame: e.clause(ws[i+2:])}
				}
				f := &Frame{}
				o := voice{negated: negated}
				if f = e.copula(nil, ws[v+1:i+1], o); f != nil && a.Frame != nil {
					f.set("theme", a)
					mark(i + 2)
				}
				return f, true
			}
			var f *Frame
			if to {
				f = e.verbs(nil, ws[i+2:], voice{modality: kind})
			} else {
				f = e.clause(ws[i+2:])
			}
			if f != nil {
				if kind != "" {
					f.Modality = kind
				}
				f.Negated = f.Negated != negated
				e.settle(f)
				mark(i + 2)
			}
			return f, true
		}
	}
	return nil, false
}

var (
	truths   = set("true clear obvious evident certain sure fact likely")
	untruths = set("false untrue wrong")
)

// demanded reads what has no verb of its own: "ban cars", "more trains", "yes to the toll".
func (e *English) demanded(ws []word) *Frame {
	for len(ws) > 1 && ws[0].adverb() && !enTimesMore(&ws[0]) && ws[0].norm != "not" {
		ws[0].read = true
		ws = ws[1:]
	}
	if len(ws) < 2 {
		return nil
	}
	if (ws[0].norm == "yes" || ws[0].norm == "no") && ws[1].norm == "to" || ws[0].norm == "for" || ws[0].norm == "against" {
		act := e.graph.Action(map[bool]string{true: "soutenir", false: "rejeter"}[ws[0].norm == "yes" || ws[0].norm == "for"])
		from := 1
		if ws[1].norm == "to" {
			from, ws[1].read = 2, true
		}
		if act == nil || from >= len(ws) || ws[0].norm == "for" {
			return nil
		}
		ws[0].read = true
		f := &Frame{Process: act.Process, Direction: act.Direction}
		e.complements(f, act, ws[from:], &voice{})
		if f.Theme == nil {
			a, _ := e.np(ws, from)
			f.Theme = a
		}
		return f
	}
	if id := enMore[ws[0].norm]; id != "" && (ws[0].norm == "more" || ws[0].norm == "less" || ws[0].norm == "fewer") {
		if a, n := e.np(ws, 0); a != nil && a.Frame != nil {
			a.Frame.Modality = "norme"
			e.complements(a.Frame, nil, ws[n:], &voice{})
			return a.Frame
		}
		return nil
	}
	if ws[0].norm == "not" || ws[0].is(lexicon.Infinitive) && ws[0].act != nil || ws[0].is(lexicon.Infinitive) && !ws[0].noun() {
		if ws[0].id != "" && ws[0].act != nil && !(enDet[ws[1].norm] || ws[1].noun()) {
			return nil
		}
		return e.verbs(nil, ws, voice{modality: "norme"})
	}
	if ws[0].is(lexicon.Gerund) || ws[0].act != nil || ws[0].noun() || enDet[ws[0].norm] || ws[0].adj() {
		if a, n := e.np(ws, 0); a != nil && a.Frame != nil && a.Frame.Theme != nil {
			e.complements(a.Frame, nil, ws[n:], &voice{})
			if !enDet[ws[0].norm] {
				a.Frame.Modality = "norme"
			}
			return a.Frame
		}
	}
	return nil
}

func enTimesMore(w *word) bool { return enMore[w.norm] != "" }

// verbs follows a group of verbs, from the first auxiliary to the verb that says something.
func (e *English) verbs(subject, ws []word, o voice) *Frame {
	for i := 0; i < len(ws); i++ {
		w := &ws[i]
		next := func(t lexicon.Tag) bool { // past the adverbs
			j := i + 1
			for j < len(ws) && ws[j].adverb() {
				j++
			}
			return j < len(ws) && ws[j].is(t)
		}
		to := i+2 < len(ws) && ws[i+1].norm == "to" && (ws[i+2].is(lexicon.Infinitive) || ws[i+2].adverb())
		l := w.lemma(lexicon.Infinitive, lexicon.Finite, lexicon.Participle, lexicon.Gerund)
		if enAux[w.norm] != "" {
			l = enAux[w.norm]
		}
		switch {
		case w.norm == "not" || w.norm == "never" || w.norm == "longer":
			o.negated, w.read = w.norm == "longer" || !o.negated, true
			continue
		case w.norm == "no" && i+1 < len(ws) && ws[i+1].norm == "longer":
			w.read = true
			continue
		case w.adverb() && !w.verb():
			if enMain[w.norm] {
				o.main = true
			} else if !enFill[w.norm] {
				o.manner = append(o.manner, w.norm)
			}
			w.read = true
			continue
		case l == "ought" && to, w.norm == "used" && to:
			o.modality = map[bool]string{true: "norme", false: "passé"}[l == "ought"]
			w.read, ws[i+1].read = true, true
			i++
			continue
		case enModal[l] != "" || l == "would":
			w.read = true
			if m := enModal[l]; m != "" && o.modality == "" {
				o.modality = m
			}
			continue
		case (l == "have" || l == "need") && to, l == "need" && next(lexicon.Infinitive) && o.negated:
			o.modality, w.read = "norme", true
			if to {
				ws[i+1].read = true
				i++
			}
			continue
		case l == "want" && to || l == "wish" && to || l == "aim" && to || l == "plan" && to || l == "intend" && to:
			o.modality, w.read, ws[i+1].read = "souhait", true, true
			i++
			continue
		case l == "do" && (next(lexicon.Infinitive) || i+1 < len(ws) && ws[i+1].norm == "not"):
			w.read = true
			continue
		case l == "have" && next(lexicon.Participle) && !determined(ws, i+1):
			w.read = true
			continue
		case (enTry[l] || l == "help") && to: // "try to reduce" aims at "reduce"
			w.read, ws[i+1].read = true, true
			i++
			continue
		case l == "help" && i+1 < len(ws) && ws[i+1].is(lexicon.Infinitive) && !ws[i+1].noun():
			w.read = true
			continue
		case l == "stop" && i+1 < len(ws) && ws[i+1].is(lexicon.Gerund) && ws[i+1].id == "":
			o.negated, w.read = !o.negated, true
			continue
		case l == "be" && i+2 < len(ws) && ws[i+1].norm == "going" && ws[i+2].norm == "to":
			o.modality, w.read, ws[i+1].read, ws[i+2].read = "futur", true, true, true
			i += 2
			continue
		case (l == "make" || l == "let" || l == "render") && i+1 < len(ws):
			if f := e.made(subject, ws[i:], o); f != nil {
				return f
			}
		case (l == "make" || l == "get") && i+1 < len(ws) && enMake[ws[i+1].norm] != "":
		case enCopula[l] && w.act == nil && i+1 < len(ws):
			w.read = true
			return e.copula(subject, ws[i+1:], o)
		}
		if !w.verb() {
			return nil
		}
		if (l == "need" || l == "want" || l == "require") && (len(subject) == 0 || len(subject) == 1 && enPron[subject[0].norm]) && w.norm != "wanted" && e.graph.Action("augmenter") != nil && !w.is(lexicon.Gerund) {
			// "we need trains": there should be some, or more of them.
			act := e.graph.Action("augmenter")
			w.read = true
			readPronouns(subject)
			f := &Frame{Process: act.Process, Direction: act.Direction, Modality: "norme", Negated: o.negated}
			object := e.complements(f, nil, ws[i+1:], &o)
			if object == nil {
				return nil
			}
			if object.Frame != nil {
				if object.Frame.Modality == "" {
					object.Frame.Modality = "norme"
				}
				object.Frame.Negated = object.Frame.Negated != o.negated
				if object.Frame.Place == nil {
					object.Frame.Place = f.Place
				}
				return object.Frame
			}
			if o.negated {
				need := e.graph.Action("necessaire")
				f.Process, f.Direction, f.Modality = need.Process, need.Direction, ""
			}
			f.set("theme", object)
			e.settle(f)
			return f
		}
		return e.build(w, subject, ws[i+1:], o)
	}
	return nil
}

func readPronouns(ws []word) {
	for i := range ws {
		if n := ws[i].norm; n == "we" || n == "i" || n == "you" || n == "one" {
			ws[i].read = true
		}
	}
}

func determined(ws []word, i int) bool { return i < len(ws) && enDet[ws[i].norm] }

// made reads "makes shops lose customers" and "makes voting compulsory".
func (e *English) made(subject, ws []word, o voice) *Frame {
	for j := 2; j < len(ws) && !ws[j].punct; j++ {
		w := &ws[j]
		mid := ws[1:j]
		if w.is(lexicon.Infinitive) && !w.noun() && !enPrepOpen(&ws[j-1]) || w.is(lexicon.Infinitive) && enAux[w.norm] == "" && !w.adj() && ws[j-1].plural && w.act != nil {
			who, _ := e.np(mid, 0)
			if who == nil {
				return nil
			}
			ws[0].read = true
			f := e.build(w, nil, ws[j+1:], o)
			if f.Theme == nil {
				f.set("theme", who)
			} else if f.Holder == nil {
				f.Holder = who
			}
			f.Cause = e.subject(subject)
			e.settle(f)
			return f
		}
		last := j+1 == len(ws) || ws[j+1].punct || enPrep[ws[j+1].norm] != "" || enConj[ws[j+1].norm]
		if last && w.norm != "more" && (w.adj() && !w.noun() || w.adj() && w.act != nil || enMake[w.norm] != "") {
			from := j
			for from > 2 && ws[from-1].adverb() {
				from--
			}
			ws[0].read = true
			if id := enMake[w.norm]; id != "" && from == j && e.graph.Action(id) != nil {
				act := e.graph.Action(id)
				f := &Frame{Process: act.Process, Direction: act.Direction, Negated: o.negated, Modality: o.modality}
				if t, _ := e.np(ws[1:j], 0); t != nil {
					f.set("theme", t)
				}
				f.Cause, w.read = e.subject(subject), true
				e.complements(f, act, ws[j+1:], &o)
				e.settle(f)
				return f
			}
			f := e.copula(ws[1:from], ws[from:], o)
			if f != nil && f.Cause == nil {
				f.Cause = e.subject(subject)
			}
			return f
		}
		if enPrep[w.norm] != "" && w.norm != "of" {
			break
		}
	}
	return nil
}

func enPrepOpen(w *word) bool { return enPrep[w.norm] != "" || w.norm == "to" }

// exists reads "there are fewer buses", "there is a shortage of doctors".
func (e *English) exists(ws []word, o voice) *Frame {
	f := &Frame{Process: "~exister", Direction: 1}
	i := 0
	for ; i < len(ws) && (enAux[ws[i].norm] != "" || ws[i].adverb() && enMore[ws[i].norm] == "" && ws[i].norm != "enough" && ws[i].norm != "too" && ws[i].norm != "little" || ws[i].norm == "no" && i+1 < len(ws) && ws[i+1].norm != "need"); i++ {
		w := &ws[i]
		w.read = true
		if m := enModal[w.base]; m != "" {
			f.Modality = m
		}
		if w.norm == "not" || w.norm == "no" || w.norm == "never" {
			f.Negated = true
		} else if w.adverb() && !enFill[w.norm] && w.norm != "longer" {
			o.manner = append(o.manner, w.norm)
		}
	}
	ws = ws[i:]
	if len(ws) == 0 {
		return nil
	}
	if d, n := degree(ws); n > 0 && (d != 0 || f.Negated) {
		for k := range n {
			ws[k].read = true
		}
		if d == 0 {
			d, f.Negated = -1, false // "not enough"
		}
		f.Process, f.Direction, ws = "suffisance", d, ws[n:]
	}
	a := e.complements(f, nil, ws, &o)
	if a == nil {
		return nil
	}
	if g := a.Frame; g != nil && f.Process == "~exister" { // "there is a lack of beds"
		g.Negated, g.Modality = g.Negated != f.Negated, f.Modality
		if g.Place == nil {
			g.Place = f.Place
		}
		if g.Theme != nil {
			return g
		}
	}
	f.set("theme", a)
	e.manner(f, o)
	e.settle(f)
	return f
}

// degree reads "too many" (1), "too few" (-1) and "enough" (0), and counts their words.
func degree(ws []word) (direction, n int) {
	switch {
	case ws[0].norm == "enough" || ws[0].norm == "sufficient":
		return 0, 1
	case len(ws) > 1 && ws[0].norm == "too" && (ws[1].norm == "many" || ws[1].norm == "much"):
		return 1, 2
	case len(ws) > 1 && ws[0].norm == "too" && (ws[1].norm == "few" || ws[1].norm == "little"):
		return -1, 2
	}
	return 0, 0
}

// copula reads what follows "be": a participle, an adjective, a noun or a place.
func (e *English) copula(subject, ws []word, o voice) *Frame {
	for len(ws) > 0 && (ws[0].adverb() && !(ws[0].is(lexicon.Adjective) && enIrregular[ws[0].norm] != "") || enAux[ws[0].norm] != "" || ws[0].norm == "no" && len(ws) > 1 && ws[1].norm == "longer") {
		w := &ws[0]
		switch {
		case w.norm == "not" || w.norm == "never" || w.norm == "longer":
			o.negated = !o.negated
		case enMain[w.norm]:
			o.main = true
		case w.norm == "too" && len(ws) > 1:
			o.manner = append(o.manner, "too")
		case w.adverb() && w.norm != "no" && !enFill[w.norm]:
			o.manner = append(o.manner, w.norm)
		case w.base == "be" && len(ws) > 1 && ws[1].is(lexicon.Participle): // "is being built"
		}
		w.read = true
		ws = ws[1:]
	}
	if len(ws) == 0 {
		return nil
	}
	w := &ws[0]
	if side := map[string]string{"for": "soutenir", "against": "rejeter"}[w.norm]; side != "" && len(ws) > 1 && e.graph.Action(side) != nil && len(subject) == 1 && enPron[subject[0].norm] {
		act := e.graph.Action(side)
		a, n := e.np(ws, 1)
		if a == nil {
			return nil
		}
		w.read = true
		readPronouns(subject)
		f := &Frame{Process: act.Process, Direction: act.Direction, Negated: o.negated, Modality: o.modality, Theme: a}
		e.complements(f, act, ws[n:], &o)
		return f
	}
	if q, n := amount(ws, 0); q != nil && (n == len(ws) || !ws[n].closed() || ws[n].norm == "%") { // "the rent is 700 euros"
		f := &Frame{Process: "valeur", Direction: 1, Negated: o.negated, Modality: o.modality, Extent: q}
		if t := e.subject(subject); t != nil {
			f.set("theme", t)
		}
		mark(ws[:n])
		if unit := e.complements(f, nil, ws[n:], &o); unit != nil {
			f.rest("unité", unit)
		}
		return f
	}
	object := len(ws) > 1 && (enDet[ws[1].norm] || ws[1].noun() && !ws[1].verb())
	participle := w.is(lexicon.Participle) && !(w.adj() && w.act == nil) && w.lemma(lexicon.Participle) != w.norm
	switch {
	case participle && !(w.act != nil && w.act.Roles["subject"] == "theme"):
		o.passive = true
		return e.build(w, subject, ws[1:], o)
	case w.is(lexicon.Gerund) && w.act == nil && !w.adj() && w.id == "", w.is(lexicon.Gerund) && w.act != nil && w.verb() && (!w.adj() || object || w.act.Scalar):
		return e.build(w, subject, ws[1:], o)
	case enPrep[w.norm] != "" || w.norm == "than":
		f := &Frame{Process: "~être", Direction: 1, Negated: o.negated, Modality: o.modality}
		if t := e.subject(subject); t != nil {
			f.set("theme", t)
		}
		e.complements(f, nil, ws, &o)
		e.manner(f, o)
		return f
	case enIrregular[w.norm] == "bad" && w.grade > 0, enIrregular[w.norm] == "good" && w.grade > 0, w.adj() && (len(ws) == 1 || !ws[1].noun() || ws[1].closed()) && w.act == nil || w.act != nil && !w.act.Scalar && (w.adj() || w.act.Roles["subject"] != ""):
		if w.grade == 1 && !slices.ContainsFunc(ws, func(x word) bool { return x.norm == "than" }) || w.grade == 2 {
			o.manner = append(o.manner, map[int]string{1: "more", 2: "most"}[w.grade])
		}
		if w.act == nil {
			if ls := e.labels[w.base]; w.grade > 0 && len(ls) > 0 {
				for _, l := range ls {
					if len(l.words) == 1 && l.action {
						w.act = e.graph.Action(l.id)
					}
				}
			}
		}
		f := &Frame{Process: "~" + w.base, Direction: 1, Negated: o.negated, Modality: o.modality, Main: o.main}
		act := w.act
		if act != nil && (act.Needs == "" || slices.ContainsFunc(ws, func(x word) bool { return enPrep[x.norm] == act.Needs })) {
			f.Process, f.Direction = act.Process, act.Direction
		} else {
			act = nil
		}
		w.read = true
		if t := e.subject(subject); t != nil {
			f.set(role(act, "subject", "theme"), t)
			if act != nil && act.Roles["subject"] == "" && f.Theme == t { // "is good for health": what is good acts
				f.Theme, f.Cause = nil, t
			}
		}
		if act != nil && act.Roles["subject"] == "" && f.Cause == nil && f.Theme != nil {
			f.Cause, f.Theme = f.Theme, nil
		}
		o.compared = w.grade == 1
		if x := e.complements(f, act, ws[1:], &o); x != nil {
			f.rest("attribut", x)
		}
		if act != nil && act.Roles["subject"] == "" && f.Theme == nil && f.Cause != nil && act.Process != "benefice" {
			f.Theme, f.Cause = f.Cause, nil
		}
		tooFew(f, &o)
		e.manner(f, o)
		e.settle(f)
		return f
	}
	// "is the main source of", "is a Celtic language"
	i := 0
	for i < len(ws)-1 && (enDet[ws[i].norm] || ws[i].adj() && ws[i+1].noun() && ws[i].act == nil && !ws[i+1].closed() && ws[i+1].act != nil) {
		if n := ws[i].norm; n == "main" || n == "primary" || n == "principal" || n == "biggest" || n == "leading" {
			o.main = true
		}
		ws[i].read = true
		i++
	}
	if ws[i].act != nil && ws[i].act.Roles["subject"] != "" {
		act := ws[i].act
		if act.Needs == "" || slices.ContainsFunc(ws[i:], func(x word) bool { return enPrep[x.norm] == act.Needs }) {
			return e.build(&ws[i], subject, ws[i+1:], o)
		}
	}
	a, n := e.np(ws, 0)
	if a == nil {
		return nil
	}
	f := &Frame{Process: "~être", Direction: 1, Negated: o.negated, Modality: o.modality, Main: o.main}
	switch {
	case a.And == nil && a.Frame == nil && a.Concept != "":
		f.Process = a.Concept
		if a.Of != nil {
			f.rest("attribut", a.Of)
		}
		if a.Mods != nil {
			f.rest("qualité", &Arg{Concept: strings.Join(a.Mods, " ")})
		}
	default:
		f.rest("attribut", a)
	}
	if t := e.subject(subject); t != nil {
		f.set("theme", t)
	}
	e.complements(f, nil, ws[n:], &o)
	e.manner(f, o)
	e.settle(f)
	return f
}

// tooFew reads "buses are too rare" as "there are not enough buses".
func tooFew(f *Frame, o *voice) {
	if len(o.manner) != 1 || o.manner[0] != "too" || f.Negated {
		return
	}
	switch f.Process {
	case "~rare", "~scarce", "~few":
		f.Process, f.Direction, o.manner = "suffisance", -1, nil
	case "~numerous", "~many":
		f.Process, f.Direction, o.manner = "suffisance", 1, nil
	}
}

func (e *English) manner(f *Frame, o voice) {
	var ms []string
	for _, m := range o.manner {
		if s := enSyn[m]; s != "" {
			m = s
		}
		if !slices.Contains(ms, m) {
			ms = append(ms, m)
		}
	}
	if ms != nil {
		slices.Sort(ms)
		f.rest("manière", &Arg{Concept: "~" + strings.Join(ms, " ")})
	}
}

// build assembles the frame of one verb.
func (e *English) build(w *word, subject, rest []word, o voice) *Frame {
	act := w.act
	if act != nil && act.Needs != "" && !slices.ContainsFunc(rest, func(x word) bool { return enPrep[x.norm] == act.Needs }) {
		act = nil
	}
	w.read = true
	f := &Frame{Direction: 1, Negated: o.negated, Modality: o.modality, Main: o.main}
	if act != nil {
		f.Process, f.Direction = act.Process, act.Direction
	} else {
		l := w.lemma(lexicon.Infinitive, lexicon.Participle, lexicon.Gerund, lexicon.Finite, lexicon.Noun, lexicon.Adjective)
		if l == "" {
			l = w.norm
		}
		f.Process = "~" + l
	}
	object := e.complements(f, act, rest, &o)
	s := e.subject(subject)
	if len(rest) > 0 && rest[0].norm == "no" && object != nil && !o.negated { // "saves no lives"
		f.Negated, rest[0].read = true, true
	}
	if q := object; q != nil && q.Quantity != nil && act != nil && act.Scalar && q.Concept == "" && q.Frame == nil {
		f.Extent, object = q.Quantity, nil
	}
	switch {
	case o.passive:
		if object != nil && s != nil { // "foreigners are given the right to vote"
			f.Holder = s
			f.set("theme", object)
			s = nil
		} else if object != nil {
			f.rest("précision", object)
		}
		if s != nil {
			f.set(role(act, "object", "theme"), s)
		}
	case object != nil:
		if role(act, "subject", "") == "theme" && s != nil {
			f.rest("attribut", object)
		} else {
			f.set(role(act, "object", "theme"), object)
		}
		if s != nil {
			f.set(role(act, "subject", "cause"), s)
		}
	case s != nil:
		r := role(act, "subject", "cause")
		if act != nil && (act.Scalar || enSwap[act.ID]) && f.Theme == nil {
			r = role(act, "object", "theme")
		}
		if s.place != nil && f.Place == nil && r != "place" {
			f.Place, s.place = s.place, nil
		}
		f.set(r, s)
	}
	e.manner(f, o)
	e.settle(f)
	return f
}

func (e *English) subject(ws []word) *Arg {
	readPronouns(ws)
	for len(ws) > 0 && (ws[0].adverb() && (enMore[ws[0].norm] == "" || len(ws) == 1 || !ws[1].noun()) || ws[0].punct) {
		ws = ws[1:]
	}
	if len(ws) == 0 || len(ws) == 1 && enPron[ws[0].norm] {
		return nil
	}
	a, n := e.np(ws, 0)
	if a == nil {
		return nil
	}
	if n < len(ws) { // "teachers at school", "traffic in the centre"
		into := &Frame{}
		if a.Frame != nil {
			into = a.Frame
		}
		e.complements(into, nil, ws[n:], &voice{})
		if a.Frame == nil {
			a.place = into.Place
			for _, k := range restNames(into) {
				a.Mods = append(a.Mods, k+":"+into.Rest[k].String())
			}
			if into.Holder != nil {
				a.Mods = append(a.Mods, "pour:"+into.Holder.String())
			}
		}
	}
	return a
}

func restNames(f *Frame) []string {
	var ks []string
	for k := range f.Rest {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// complements reads what follows a verb, fills the roles and returns the direct object.
func (e *English) complements(f *Frame, act *concept.Action, ws []word, o *voice) *Arg {
	var object *Arg
	compared := map[bool]string{true: "plus que"}[o.compared]
	for i := 0; i < len(ws); {
		w := &ws[i]
		if w.norm == "that" && object == nil && i+2 < len(ws) && e.finite(ws[i+1:]) > 0 {
			if s := e.clause(ws[i+1:]); s != nil {
				w.read = true
				return &Arg{Frame: s}
			}
		}
		if relativeAt(ws, i) && e.finite(ws[i+1:]) >= 0 { // the clause that ends the sentence describes the last thing named
			if s := e.clause(ws[i+1:]); s != nil {
				w.read = true
				f.rest("qui", &Arg{Frame: s})
				return object
			}
		}
		if w.punct || enConj[w.norm] || w.norm == "not" || enAux[w.norm] != "" {
			i++
			continue
		}
		if w.norm == "a" && i+1 < len(ws) && ws[i+1].norm == "lot" && !(i+2 < len(ws) && ws[i+2].norm == "of") {
			o.manner = append(o.manner, "a lot")
			w.read, ws[i+1].read = true, true
			i += 2
			continue
		}
		if q, n := amount(ws, i); w.adverb() && q == nil || n == 0 && w.norm == "too" {
			noun := i+1 < len(ws) && ws[i+1].noun() && !ws[i+1].adverb() && !ws[i+1].closed()
			switch {
			case enMain[w.norm]:
				f.Main = true
			case (w.norm == "more" || w.norm == "less") && slices.ContainsFunc(ws[i:], func(x word) bool { return x.norm == "than" }):
				compared = map[string]string{"more": "plus que", "less": "moins que"}[w.norm]
			case enMore[w.norm] != "" && noun:
				goto phrase
			case w.grade == 1 && slices.ContainsFunc(ws[i:], func(x word) bool { return x.norm == "than" }):
				compared = "plus que"
				o.manner = append(o.manner, w.base)
			case !enFill[w.norm] || w.norm == "too" || w.norm == "well":
				o.manner = append(o.manner, w.norm)
			}
			w.read = true
			i++
			continue
		}
	phrase:
		prep, english := "", w.norm
		if p := enPrep[w.norm]; p != "" {
			prep = p
			i++
			if i >= len(ws) {
				break
			}
			if (english == "to" || english == "in" && ws[i].norm == "order") && ws[i].is(lexicon.Infinitive) && (!ws[i].noun() || i+1 < len(ws) && !ws[i+1].closed() || ws[i].act != nil && i+1 < len(ws) && enDet[ws[i+1].norm]) {
				if g := e.verbs(nil, ws[i:], voice{}); g != nil { // "to reduce pollution"
					w.read = true
					f.rest("pour", &Arg{Frame: g})
					return object
				}
			}
			if english == "than" {
				a, n := e.np(ws, i)
				if a != nil {
					w.read = true
					if compared == "" {
						compared = "plus que"
					}
					f.rest(compared, a)
				}
				i = max(n, i+1)
				continue
			}
		} else if enPron[w.norm] {
			if w.norm == "us" || w.norm == "you" || w.norm == "me" {
				w.read = true
			}
			i++
			continue
		}
		if q, n := amount(ws, i); q != nil && (n == len(ws) || ws[n].closed()) && !(n < len(ws) && (ws[n].norm == "of" || enDet[ws[n].norm])) {
			w.read = true
			mark(ws[i:n])
			if prep == "par" || prep == "" {
				f.Extent = q
			} else {
				f.rest(prep, &Arg{Concept: "~" + ws[n-1].norm})
			}
			i = n
			continue
		}
		if t := i; t < len(ws) {
			if enDet[ws[t].norm] && t+1 < len(ws) {
				t++
			}
			if when := enTimes[ws[t].norm]; when != "" && (t+1 == len(ws) || ws[t+1].closed()) && (prep == "dans" || prep == "sur" || prep == "") {
				w.read, ws[t].read = true, true
				f.rest("quand", &Arg{Concept: "~" + when})
				i = t + 1
				continue
			}
		}
		a, n := e.np(ws, i)
		if a == nil {
			i = max(n, i+1)
			continue
		}
		i = n
		if prep != "" {
			w.read = true
		}
		isPlace := a.Concept != "" && e.graph.Concept(a.Concept) != nil && e.graph.Concept(a.Concept).Kind == "place"
		known := !strings.HasPrefix(a.Concept, "~")
		in := english == "in" && act != nil && act.Scalar && object == nil && f.Theme == nil && !isPlace && a.Concept != ""
		switch {
		case prep == "" && object == nil:
			object = a
		case prep == "" && a.Quantity != nil: // "4 hours a day"
			f.rest("précision", a)
		case prep == "" && f.Holder == nil && object.Quantity == nil: // "give foreigners the vote"
			f.Holder, object = object, a
		case prep == "":
			f.rest("précision", a)
		case prep == causal && f.Cause == nil:
			f.Cause = a
		case in && o.nominal: // "a drop in pollution"
			f.set("theme", a)
		case role(act, prep, "") != "" && !(isPlace && act.Roles[prep] == "theme" && f.Theme != nil):
			f.set(act.Roles[prep], a)
		case prep == "de" && object == nil && !o.passive && !(act != nil && act.Needs != "") && english == "of":
			object = a
		case isPlace, prep == "dans" && a.Concept != "", prep == "sur" && !known && a.Concept != "" && ws[n-1].proper:
			f.add("place", prep, a)
		case prep == "par" && (o.passive || o.nominal):
			f.set("cause", a)
		case prep == "à", prep == "pour":
			f.add("holder", prep, a)
		default:
			f.rest(prep, a)
		}
	}
	return object
}

func mark(ws []word) {
	for i := range ws {
		ws[i].read = true
	}
}

// np reads a noun phrase, or a verb used as one, from ws[i], and returns where it ends.
func (e *English) np(ws []word, i int) (*Arg, int) {
	a, i := e.single(ws, i)
	if a == nil {
		return nil, i
	}
	list, or := []*Arg{a}, false
	for j := i; j < len(ws) && (ws[j].norm == "," || ws[j].norm == "and" || ws[j].norm == "or"); {
		k := j + 1
		if ws[j].norm == "," && k < len(ws) && (ws[k].norm == "and" || ws[k].norm == "or") {
			k++
		}
		final := ws[k-1].norm != ","
		// A comma only lists when "and" comes later.
		if !final && !slices.ContainsFunc(ws[k:min(len(ws), k+12)], func(w word) bool { return w.norm == "and" || w.norm == "or" }) || k >= len(ws) || ws[k].adverb() || enPrep[ws[k].norm] != "" || a.Frame != nil && !ws[k].is(lexicon.Gerund) && !ws[k].noun() {
			break
		}
		b, n := e.single(ws, k)
		if b == nil {
			break
		}
		or = or || ws[k-1].norm == "or"
		mark(ws[j:k])
		list = append(list, b)
		i, j = n, n
		if final {
			break
		}
	}
	if len(list) > 1 {
		return &Arg{And: list, Or: or}, i
	}
	return a, i
}

func (e *English) single(ws []word, i int) (*Arg, int) {
	start := i
	for i < len(ws) && enDet[ws[i].norm] {
		if q, _ := amount(ws, i); q != nil { // "a lot of", "a third of"
			break
		}
		ws[i].read = true
		i++
	}
	if q, _ := amount(ws, min(i, len(ws)-1)); i >= len(ws) || q == nil && ws[i].closed() && ws[i].norm != "%" {
		if i < len(ws) && enPron[ws[i].norm] {
			return nil, i + 1
		}
		return nil, i
	}
	a := &Arg{}
	if q, n := amount(ws, i); q != nil {
		mark(ws[i:n])
		a.Quantity, i = q, n
		for i < len(ws) && (enDet[ws[i].norm] || ws[i].norm == "of") {
			ws[i].read = true
			i++
		}
		if i >= len(ws) || ws[i].closed() {
			return a, i
		}
	}
	w := &ws[i]
	if w.is(lexicon.Gerund) && w.id == "" && (i == 0 || !enDet[ws[i-1].norm]) && !(enIng[w.norm] && i+1 < len(ws) && ws[i+1].noun()) || w.is(lexicon.Gerund) && w.act != nil && i+1 < len(ws) && (enDet[ws[i+1].norm] || w.id == "" && ws[i+1].noun()) {
		end := i + 1
		for end < len(ws) && !ws[end].punct && !(enConj[ws[end].norm] && end+1 < len(ws) && ws[end+1].is(lexicon.Gerund)) {
			end++
		}
		return &Arg{Frame: e.build(w, nil, ws[i+1:end], voice{})}, end // "closing the centre to cars"
	}
	more := ""
	if enMore[w.norm] != "" && i+1 < len(ws) && (ws[i+1].noun() || ws[i+1].adj()) && !ws[i+1].closed() {
		more = enMore[w.norm]
		if w.norm == "more" && ws[i+1].adj() && !ws[i+1].noun() { // "more expensive homes"
			more = ""
			a.Mods = append(a.Mods, "~more")
		}
		w.read = true
		i++
	}
	first := i
	for i < len(ws) && !ws[i].closed() && !ws[i].adverb() {
		x := &ws[i]
		if i > first && ws[i-1].noun() {
			if !x.noun() && !(x.adj() && i+1 < len(ws) && ws[i+1].noun() && !ws[i+1].closed()) || x.act != nil && x.id == "" && x.past() {
				break
			}
			if x.grade > 0 {
				break
			}
		}
		if !x.noun() && !x.adj() && !(x.is(lexicon.Participle) || x.is(lexicon.Gerund)) {
			break
		}
		i++
	}
	if i == first {
		return nil, max(i, start+1)
	}
	head := i - 1
	for head > first && !ws[head].noun() { // "homes empty": the adjective says something of them
		head--
	}
	if !ws[head].noun() {
		head = i - 1
	}
	i = head + 1
	h := &ws[head]
	h.read = true
	var of *Arg
	for _, x := range ws[first:head] {
		switch {
		case x.id != "" && e.graph.Concept(x.id).Kind == "place", x.noun() && !(x.adj() && x.id == "") && x.grade == 0:
			key := x.notion()
			of = &Arg{Concept: key, Of: of}
		case x.norm == "main" || x.norm == "primary" || x.norm == "principal":
			a.main = true
		default:
			if x.grade > 0 {
				a.Mods = append(a.Mods, map[int]string{1: "~more", 2: "~most"}[x.grade])
			}
			a.Mods = append(a.Mods, "~"+x.base)
		}
	}
	mark(ws[first:head])
	slices.Sort(a.Mods)
	if i < len(ws) && ws[i].norm == possessive { // "the nurses' wages"
		ws[i].read = true
		owner := &Arg{Concept: h.notion(), Mods: a.Mods, Of: of, Quantity: a.Quantity}
		b, n := e.single(ws, i+1)
		if b == nil {
			return owner, i + 1
		}
		switch {
		case b.Frame != nil && b.Frame.Theme == nil:
			b.Frame.set("theme", owner)
		case b.Frame != nil:
			b.Frame.Cause = owner
		case b.Of == nil:
			b.Of = owner
		default:
			b.Of.Of = owner
		}
		return b, n
	}
	wrap := func(x *Arg) *Arg {
		if more == "" || e.graph.Action(more) == nil {
			return x
		}
		act := e.graph.Action(more)
		return &Arg{Frame: &Frame{Process: act.Process, Direction: act.Direction, Theme: x}}
	}
	if h.act != nil && h.id == "" && (h.is(lexicon.Noun) || h.is(lexicon.Gerund)) && (h.act.Needs == "") { // "home insulation", "the closure of the centre"
		f := &Frame{Process: h.act.Process, Direction: h.act.Direction, Main: a.main}
		if of != nil {
			f.set(role(h.act, "object", "theme"), of)
		}
		end := i
		for end < len(ws) && !ws[end].punct && !enConj[ws[end].norm] {
			end++
		}
		if i < end && enPrep[ws[i].norm] != "" {
			object := e.complements(f, h.act, ws[i:end], &voice{nominal: true})
			if object != nil {
				f.set(role(h.act, "object", "theme"), object)
			}
			i = end
		}
		if a.Mods != nil {
			f.rest("qualité", &Arg{Concept: strings.Join(a.Mods, " ")})
		}
		e.settle(f)
		return wrap(&Arg{Frame: f, noun: true}), i
	}
	a.Concept, a.Of, a.noun = h.notion(), of, true
	if h.adj() && !h.is(lexicon.Noun) && h.grade > 0 {
		a.Mods = append(a.Mods, map[int]string{1: "~more", 2: "~most"}[h.grade])
	}
	for i+1 < len(ws) && (ws[i].norm == "of" || ws[i].norm == "among" || ws[i].norm == "in" && enIn[h.base]) {
		b, n := e.single(ws, i+1)
		if b == nil {
			break
		}
		ws[i].read = true
		in := a
		for in.Of != nil {
			in = in.Of
		}
		in.Of, i = b, n
	}
	return wrap(a), i
}

func (w *word) notion() string {
	switch {
	case w.id != "":
		return w.id
	case w.proper:
		return "~" + w.norm
	case w.act != nil && !w.is(lexicon.Noun):
		return w.act.ID
	}
	if l := w.lemma(lexicon.Noun, lexicon.Adjective, lexicon.Infinitive, lexicon.Finite, lexicon.Participle); l != "" {
		return "~" + l
	}
	return "~" + w.norm
}

// amount reads "70%", "a third of", "one in ten", "most", "3 million".
func amount(ws []word, i int) (*Quantity, int) {
	start := i
	at := func(k int) string {
		if k < len(ws) {
			return ws[k].norm
		}
		return ""
	}
	if n := at(i); n == "about" || n == "around" || n == "nearly" || n == "almost" || n == "over" {
		if _, m := amount(ws, i+1); m > i+1 {
			i++
		}
	}
	switch {
	case at(i) == "most" && i+1 < len(ws) && !ws[i+1].adj(), at(i) == "many" || at(i) == "numerous":
		return &Quantity{.5, 1, true}, i + 1
	case at(i) == "a" && at(i+1) == "lot" && at(i+2) == "of", at(i) == "lots" && at(i+1) == "of":
		if at(i) == "a" {
			i++
		}
		return &Quantity{.5, 1, true}, i + 2
	case (at(i) == "majorite" || at(i) == "majority") && at(i+1) == "of":
		return &Quantity{.5, 1, true}, i + 2
	case at(i) == "all" && at(i+1) == "the":
		return nil, start
	}
	x := number(ws, i)
	n := i + 1
	if x < 0 && at(i) != "a" && enShares[at(i)] == 0 {
		return nil, start
	}
	for x >= 0 && n < len(ws) && enUnits[at(n)] >= 100 {
		x *= enUnits[at(n)]
		n++
	}
	if s := enShares[at(n)]; s != 0 && (x >= 0 || at(i) == "a") { // "a third", "two thirds"
		return &Quantity{max(x, 1) * s, max(x, 1) * s, true}, n + 1
	}
	if s := enShares[at(i)]; s != 0 && (at(i) == "half" || at(n) == "of") {
		return &Quantity{s, s, true}, n
	}
	if x < 0 {
		return nil, start
	}
	if at(n) == "%" || at(n) == "percent" {
		return &Quantity{x / 100, x / 100, true}, n + 1
	}
	if at(n) == "in" { // "one in ten"
		if y := number(ws, n+1); y > x && y < 1900 {
			return &Quantity{x / y, x / y, true}, n + 2
		}
	}
	return &Quantity{Low: x, High: x}, n
}

func number(ws []word, i int) float64 {
	if i >= len(ws) {
		return -1
	}
	if x := enUnits[ws[i].norm]; x != 0 {
		if ws[i].norm == "one" && (i+1 == len(ws) || ws[i+1].closed() && ws[i+1].norm != "in" && ws[i+1].norm != "out") {
			return -1
		}
		return x
	}
	if x, err := strconv.ParseFloat(strings.ReplaceAll(ws[i].norm, ",", ""), 64); err == nil {
		return x
	}
	return -1
}

// HasVerb tells whether a text has a finite verb, and so may be a clause.
func (e *English) HasVerb(text string) bool { return e.finite(e.units(e.words(text))) >= 0 }

// Resolve would name what a pronoun stands for. "It" and "they" do not say enough in English,
// where nouns have no gender: the claim is left as it is, and its pronoun counts as unread.
func (e *English) Resolve(_, claim string) string { return claim }

// Words lists the words of a text that carry a meaning, leaving out grammar words.
func (e *English) Words(text string) []Word {
	var out []Word
	for _, w := range e.units(e.words(text)) {
		if w.closed() {
			continue
		}
		x := Word{Start: w.start, End: w.last, Term: w.id, Name: w.proper || enUnits[w.norm] != 0 || w.norm[0] >= '0' && w.norm[0] <= '9'}
		if x.Term == "" && w.act != nil {
			x.Term = w.act.ID
		}
		if x.Term == "" {
			for _, l := range append(lemmas(&w), w.norm) {
				if !slices.Contains(x.Lemmas, l) {
					x.Lemmas = append(x.Lemmas, l)
				}
			}
		}
		out = append(out, x)
	}
	return out
}
