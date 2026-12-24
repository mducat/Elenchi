// Package argument breaks a post down into claims and the links between them: what is
// given as a reason, what is concluded, and which reported claim is disputed. It follows
// the words that announce these moves ("donc", "car", "il est faux de dire que"), in
// French and in English, and leaves a claim alone when nothing announces a link.
package argument

import (
	"slices"
	"strings"
	"unicode"
)

// Kind of link between two claims of a text.
type Kind string

const (
	Support   Kind = "support"   // From are reasons for To
	Objection Kind = "objection" // From disputes To
)

// Claim is one claim of the text. Offsets count Unicode code points; Text is the claim
// without the words that introduce it ("je pense que", "mais").
type Claim struct {
	Start    int    `json:"start"`
	End      int    `json:"end"`
	Text     string `json:"text"`
	Resolved bool   `json:"resolved,omitempty"` // Text names what a pronoun stands for
	Reported bool   `json:"reported,omitempty"` // somebody else's, quoted or attributed
	Disputed bool   `json:"disputed,omitempty"` // rejected by the author
	Answered bool   `json:"answered,omitempty"` // the claim the text answers, with a place in it if it says the same
}

// Link ties claims, by index, with the words that show it.
type Link struct {
	Kind Kind   `json:"kind"`
	From []int  `json:"from"`
	To   int    `json:"to"`
	Cue  string `json:"cue"`
	// Implicit: no word rejects the claim, it is only quoted or reported with doubt before
	// the author makes another.
	Implicit bool `json:"implicit,omitempty"`
}

// Breakdown is the result. Questions state nothing and are left out.
type Breakdown struct {
	Claims []Claim `json:"claims"`
	Links  []Link  `json:"links"`
}

// Reader reads one language.
type Reader struct {
	cues *cues
	verb func(string) bool
	// Echo tells whether a claim says the same as another, or the contrary. Without it (nil),
	// only their words tell.
	Echo func(said, claim string) (same, contrary bool)
}

// French needs a test for finite verbs, which tells a clause from a mere complement.
// Without one (nil), a short list of common verbs is used.
func French(verb func(string) bool) *Reader { return newReader(french, verb) }

// English reads English texts.
func English() *Reader { return newReader(english, nil) }

func newReader(c *cues, verb func(string) bool) *Reader {
	if verb == nil {
		verb = c.verb.MatchString
	}
	return &Reader{cues: c, verb: verb}
}

// Read breaks a text down.
func (r *Reader) Read(text string) Breakdown {
	b := r.builder(text)
	b.read()
	return b.out
}

func (r *Reader) builder(text string) *builder {
	// Same number of code points, so offsets stay those of the original.
	plain := []rune(strings.Map(func(c rune) rune {
		switch c {
		case '’', 'ʼ':
			return '\''
		case '\u00a0', '\u202f', '\t':
			return ' '
		}
		return c
	}, strings.ToValidUTF8(text, "\uFFFD")))
	return &builder{r: r, text: []rune(text), plain: plain, report: -1, thesis: -1}
}

func (b *builder) read() {
	for _, s := range sentences(b.plain) {
		b.sentence(s)
	}
	b.settle()
	b.closeList()
}

// maxPremises bounds the reasons gathered behind one conclusion.
const maxPremises = 5

// builder reads clause after clause and remembers the claim under discussion.
type builder struct {
	r           *Reader
	text, plain []rune
	out         Breakdown

	paragraph int
	sent      int   // number of the current sentence
	sentOf    []int // sentence of each claim
	parOf     []int
	afterBut  []bool // the claim follows "mais"
	used      map[int]bool

	// A claim that announces its reasons ("pour trois raisons"), and those found so far.
	thesis  int
	because string
	reasons []int
	listed  bool

	report   int    // reported or disputed claim waiting for an answer, or -1
	rejected bool   // the author said it is wrong
	block    bool   // it stands in a block quotation
	doubted  bool   // the way it is reported suggests the author does not share it
	cue      string // the words that said so
	back     []int  // what may already have answered it, before it was mentioned

	// A reply (reply.go): the claim answered is the first one.
	reply   bool
	asked   bool     // the last sentence was another question: "non" would answer it
	granted bool     // the last claim was granted: "c'est vrai que X, mais …"
	side    side     // the side the text takes, for the claims to come
	sideCue string   // the words that said so
	sides   []stance // of each claim
}

func (b *builder) str(p span) string { return string(b.plain[p.start:p.end]) }

func (b *builder) sentence(s sentence) {
	if s.paragraph != b.paragraph {
		if !b.block { // a block quotation is answered in the next paragraph
			b.settle()
		}
		b.paragraph = s.paragraph
	}
	b.sent++
	if s.heading {
		b.closeList()
		return
	}
	if s.quoted { // "> …": somebody else's claim, answered by what follows
		b.settle()
		if i := b.add(s.span, true); i >= 0 {
			b.report, b.doubted, b.block = i, true, true
		}
		return
	}
	b.block = false
	defer func() { b.asked = s.question && !b.asksIt(s.span) }()
	if s.question {
		// "Tu crois vraiment que X ?" puts X in doubt; any other question states nothing.
		b.settle()
		q := b.trim(s.span)
		text := b.str(q)
		loc := b.r.cues.reported.FindStringSubmatchIndex(text)
		if loc != nil && !b.r.cues.you.MatchString(text[:loc[2]]) {
			loc = nil
		}
		for _, d := range b.r.cues.disputes {
			if loc == nil && !d.after {
				loc = d.re.FindStringSubmatchIndex(text)
			}
		}
		if loc != nil {
			if i := b.add(span{q.start + runeLen(text[:loc[2]]), q.end}, true); i >= 0 {
				b.dispute(i, text[:loc[2]])
			}
		}
		return
	}
	before := len(b.out.Claims)
	for _, c := range b.r.clauses(b.plain, s.span) {
		b.clause(c)
	}
	b.enumerate(s, before)
}

// enumerate gathers the items of a list, or "premièrement … deuxièmement …", behind the
// claim that announced them.
func (b *builder) enumerate(s sentence, before int) {
	text := strings.TrimSpace(b.str(s.span))
	ordinal := b.r.cues.ordinal.MatchString(text)
	if b.thesis >= 0 && (s.item || ordinal && !b.listed) {
		for i := before; i < len(b.out.Claims); i++ {
			if !b.out.Claims[i].Reported {
				b.reasons = append(b.reasons, i)
				b.mark(i)
				break
			}
		}
		b.listed = s.item
		return
	}
	if b.thesis >= 0 && (b.listed || b.r.cues.concludes.MatchString(text)) {
		b.closeList()
	}
	if last := len(b.out.Claims) - 1; last >= before && !b.out.Claims[last].Reported {
		if loc := b.r.cues.enumerates.FindStringIndex(b.out.Claims[last].Text); loc != nil {
			b.closeList()
			if kept := strings.TrimRight(b.out.Claims[last].Text[:loc[0]], " ,"); len(strings.Fields(kept)) > 1 {
				b.because = strings.TrimLeft(b.out.Claims[last].Text[loc[0]:loc[1]], ", ")
				b.out.Claims[last].Text = kept
				b.thesis = last
			}
		}
	}
}

func (b *builder) closeList() {
	if b.thesis >= 0 && len(b.reasons) > 0 {
		b.link(Support, b.reasons, b.thesis, b.because)
	}
	b.thesis, b.reasons, b.listed = -1, nil, false
}

// add records a claim and returns its index, or -1 when nothing is left of it. A claim quoted
// from the one the text answers is that one.
func (b *builder) add(p span, reported bool) int {
	p = b.trim(p)
	start, words := p.start, 0
	if !reported {
		start += b.r.cues.skipIntro(b.str(p))
	}
	kept := b.trim(span{start, p.end})
	words = len(strings.Fields(b.str(kept)))
	if words < 2 {
		return -1
	}
	text := upperFirst(string(b.text[kept.start:kept.end]))
	if reported && b.reply && b.quotes(text) {
		b.sentOf[0] = b.sent
		return 0
	}
	b.out.Claims = append(b.out.Claims, Claim{Start: p.start, End: p.end, Text: text, Reported: reported})
	b.sentOf = append(b.sentOf, b.sent)
	b.parOf = append(b.parOf, b.paragraph)
	b.afterBut = append(b.afterBut, false)
	b.sides = append(b.sides, stance{})
	return len(b.out.Claims) - 1
}

func (b *builder) link(k Kind, from []int, to int, cue string) {
	b.out.Links = append(b.out.Links, Link{Kind: k, From: from, To: to, Cue: firstWords(cue, 8)})
}

// trim drops the spaces, quotes and punctuation around a piece.
func (b *builder) trim(p span) span {
	edge := func(c rune) bool {
		return unicode.IsSpace(c) || strings.ContainsRune(".,;:!?…«»“”\"—–-•*", c)
	}
	for p.start < p.end && edge(b.plain[p.start]) {
		p.start++
	}
	for p.end > p.start && edge(b.plain[p.end-1]) {
		p.end--
	}
	return p
}

// clause reads one clause: a rejection ("je n'y crois pas"), a claim of somebody else, or
// a claim of the author.
func (b *builder) clause(c clause) {
	for c.start < c.end && unicode.IsSpace(b.plain[c.start]) {
		c.start++
	}
	for c.end > c.start && strings.ContainsRune(" .,;!…", b.plain[c.end-1]) {
		c.end--
	}
	if c = b.explains(b.lead(c)); c.start >= c.end {
		return
	}
	s, cues := b.str(c.span), b.r.cues
	at := func(loc []int, group int) span { // a regexp group as a span of the text
		return span{c.start + runeLen(s[:loc[2*group]]), c.start + runeLen(s[:loc[2*group+1]])}
	}
	quote, quoted := b.claimQuote(c.span)

	// "il est faux de dire que X", "rien ne prouve que X"
	for _, d := range cues.disputes {
		loc := d.re.FindStringSubmatchIndex(s)
		if loc == nil {
			continue
		}
		claim := at(loc, 1)
		if quoted && quote.start >= claim.start-2 {
			claim = quote
		}
		earlier := b.earlier()
		to := b.add(claim, true)
		if to < 0 {
			return
		}
		cue := strings.TrimSpace(s[:loc[2]])
		if d.after {
			cue = strings.TrimSpace(s[loc[3]:])
		}
		b.dispute(to, cue)
		if (d.back || cues.therefore.MatchString(s[:loc[2]])) && len(earlier) > 0 {
			b.object(earlier)
		} else {
			b.back = earlier
		}
		if len(loc) > 4 && loc[4] >= 0 { // "dire que X oublie que Y"
			b.answer(at(loc, 2))
		}
		return
	}

	// "« X »", "Martin écrit que « X »", "selon Nadia, X"
	claim, rest, attributed := quote, span{}, quoted
	if quoted {
		rest = span{quote.end, c.end}
		if own := b.trim(rest); own.end-own.start > 0 && strings.HasPrefix(b.str(own), "»") {
			rest = own
		}
	} else if loc := cues.reported.FindStringSubmatchIndex(s); loc != nil && (cues.grants.MatchString(s) || !cues.own.MatchString(s[:loc[2]])) {
		claim, attributed = at(loc, 1), true
	}
	if attributed {
		b.settle()
		if to := b.add(claim, true); to >= 0 {
			b.report = to
			b.doubted = quoted || cues.doubts.MatchString(string(b.plain[c.start:claim.start]))
			if words := string(b.plain[c.start:claim.start]); cues.agree.MatchString(words) {
				b.report = -1
				if to == 0 {
					b.take(sideFor, words)
				}
			}
		}
		if tail := b.trim(rest); quoted && tail.end > tail.start {
			t := b.str(tail)
			if loc := cues.overlooks.FindStringSubmatchIndex(t); loc != nil {
				b.dispute(b.report, t[:loc[2]])
				b.answer(span{tail.start + runeLen(t[:loc[2]]), tail.end})
			} else if cues.rejects(t) {
				b.dispute(b.report, t)
			}
		}
		return
	}

	about := b.report // what "c'est" stands for
	if about < 0 && b.reply {
		about = 0
	}
	// "ce que démentent les essais"
	if loc := cues.refutedBy.FindStringSubmatchIndex(s); loc != nil && about >= 0 {
		b.dispute(about, s[:loc[2]])
		b.answer(at(loc, 1))
		return
	}
	// "c'est oublier que Y"
	if loc := cues.overlooks.FindStringSubmatchIndex(s); loc != nil && about >= 0 {
		b.dispute(about, s[:loc[2]])
		b.answer(at(loc, 1))
		return
	}
	// "ce n'est plus vrai depuis Y, qui …": Y is what changed.
	if loc := cues.since.FindStringSubmatchIndex(s); loc != nil && about >= 0 {
		b.dispute(about, s[:loc[2]])
		subject, predicate := at(loc, 1), b.trim(at(loc, 2))
		if i := b.add(span{subject.start, predicate.end}, false); i >= 0 {
			b.out.Claims[i].Text = upperFirst(string(b.text[subject.start:subject.end]) + " " + string(b.text[predicate.start:predicate.end]))
			b.object([]int{i})
		}
		return
	}
	// "c'est vrai que X", in a reply: X goes with the claim answered.
	if loc := cues.grantsThat.FindStringSubmatchIndex(s); loc != nil && b.reply && b.report < 0 {
		before := b.side
		b.side, b.sideCue = sideFor, s[:loc[2]]
		b.own(clause{span: at(loc, 1)})
		b.side, b.granted = before, true
		return
	}
	if b.reply && b.report < 0 { // "je suis pour": the claim answered
		if side := cues.sideOf(s); side != sideOpen {
			b.take(side, s)
			return
		}
	} else if cues.agrees(s) { // "ils ont raison"
		b.report = -1
		return
	} else if cues.rejects(s) {
		if b.report >= 0 {
			b.dispute(b.report, s)
		}
		return
	}
	if cues.announces.MatchString(s) && cues.contrast.MatchString(s) && about >= 0 {
		b.dispute(about, s)
		return
	}
	if c.label || cues.says.MatchString(s) { // "Côté santé :" announces a subject and claims nothing
		return
	}
	b.own(c)
}

// explains takes off "parce que" at the start of a sentence that is only a reason: "Oui, parce
// que X", "Il faut fermer le centre. Parce que X".
func (b *builder) explains(c clause) clause {
	s := b.str(c.span)
	word := b.r.cues.reason.FindString(s)
	if word == "" || c.joint != plain || strings.Contains(s, ",") { // "parce que X, Y" concludes too
		return c
	}
	c.start += runeLen(word)
	c.joint, c.word, c.opens = because, strings.TrimSpace(word), true
	return c
}

// explained reports whether the claim i is what a clause that starts with "car" explains.
func (b *builder) explained(i int, c clause) bool {
	if i < 0 || b.out.Claims[i].Disputed {
		return false
	}
	if c.opens {
		return b.sentOf[i] == b.sent-1 && b.parOf[i] == b.paragraph && !b.out.Claims[i].Reported
	}
	return b.sentOf[i] == b.sent
}

// own records a claim of the author with its links.
func (b *builder) own(c clause) {
	s, cues := b.str(c.span), b.r.cues
	previous := len(b.out.Claims) - 1
	marker := cues.concludes.FindString(s)
	if marker == "" && cues.therefore.MatchString(firstWords(s, 5)) {
		marker = strings.TrimSpace(cues.therefore.FindString(s))
	}
	conclusion := marker != "" || c.joint == so || cues.next.MatchString(s)
	contrast := c.joint == contrasts || cues.contrast.MatchString(s)
	disputed := b.report >= 0 && (b.rejected || contrast)
	var premises []int
	if hence := cues.hence.FindString(s); hence != "" && marker == "" && b.opening() && cues.demands.MatchString(s) {
		marker = strings.Trim(hence, " ,") // "alors réduisons …"
		c.start += runeLen(hence)
	}
	if marker != "" && !disputed {
		premises = b.premises()
	}
	i := b.add(c.span, false)
	if i < 0 {
		return
	}
	b.afterBut[i] = contrast
	if b.reply && !disputed {
		b.sides[i] = b.stand(s, c, contrast)
		b.repeats(i, s, contrast)
	}
	if marker != "" {
		b.out.Claims[i].Text = upperFirst(cues.dropTherefore(b.out.Claims[i].Text))
	}
	switch {
	case disputed:
		if b.cue == "" {
			if b.cue = strings.Trim(cues.contrast.FindString(s), " ,"); b.cue == "" {
				b.cue = c.word
			}
		}
		b.object([]int{i})
	case b.report >= 0 && b.doubted && !conclusion && c.joint != because && b.sentOf[b.report] != b.sent:
		b.object([]int{i})
		l := &b.out.Links[len(b.out.Links)-1]
		l.Implicit, l.Cue = true, ""
	case len(premises) > 0:
		b.link(Support, premises, i, marker)
		for _, p := range premises {
			b.mark(p)
		}
	case c.joint == because && b.explained(previous, c):
		b.link(Support, []int{i}, previous, c.word)
		b.mark(i)
	}
	b.settle()
}

func (b *builder) mark(i int) {
	if b.used == nil {
		b.used = map[int]bool{}
	}
	b.used[i] = true
}

// premises are the claims before a conclusion, in its paragraph, not yet used by another.
func (b *builder) premises() []int {
	b.mark(-1)
	var out []int
	for i := len(b.out.Claims) - 1; i >= 0 && len(out) < maxPremises; i-- {
		if b.parOf[i] != b.paragraph || b.used[i] || b.out.Claims[i].Disputed {
			break
		}
		out = append([]int{i}, out...)
	}
	if len(out) > 0 {
		return out
	}
	if b.opening() {
		if b.side == sideAgainst {
			return nil
		}
		return []int{0} // "donc …" in reply to a claim: it follows from it
	}
	// The conclusion opens its paragraph: it follows from what the text concluded so far, or
	// else from the last claim.
	for _, l := range b.out.Links {
		if l.Kind == Support && !b.used[l.To] && !slices.Contains(out, l.To) && len(out) < maxPremises {
			out = append(out, l.To)
		}
	}
	if last := len(b.out.Claims) - 1; len(out) == 0 && last >= 0 && !b.out.Claims[last].Disputed && !b.used[last] {
		out = []int{last}
	}
	slices.Sort(out)
	return out
}

// Merge joins the claims that same tells apart only by their words: a long text often
// repeats its main claim. The first wording is kept, with the links of both.
func (b Breakdown) Merge(same func(i, j int) bool) Breakdown {
	to := make([]int, len(b.Claims)) // claim → its index in the result
	var out Breakdown
	var kept []int
	for j, c := range b.Claims {
		to[j] = -1
		for n, i := range kept {
			if (b.Claims[i].Reported == c.Reported || b.Claims[i].Answered) && same(i, j) {
				to[j] = n
				k := &out.Claims[n]
				k.Disputed = k.Disputed || c.Disputed
				if k.Answered && k.End == 0 && !c.Reported { // the text says it too
					k.Start, k.End = c.Start, c.End
				}
				break
			}
		}
		if to[j] < 0 {
			to[j] = len(kept)
			kept = append(kept, j)
			out.Claims = append(out.Claims, c)
		}
	}
	for _, l := range b.Links {
		m := l
		m.To, m.From = to[l.To], nil
		for _, f := range l.From {
			if n := to[f]; n != m.To && !slices.Contains(m.From, n) {
				m.From = append(m.From, n)
			}
		}
		if len(m.From) > 0 {
			out.Links = append(out.Links, m)
		}
	}
	return out
}

// earlier gives the author's claim of the last sentence, the part after "mais" if any.
func (b *builder) earlier() []int {
	last := len(b.out.Claims) - 1
	if last < 0 || b.parOf[last] != b.paragraph || b.out.Claims[last].Reported {
		return nil
	}
	first := last
	for i := last; i >= 0 && b.sentOf[i] == b.sentOf[last] && !b.out.Claims[i].Reported; i-- {
		first = i
		if b.afterBut[i] {
			break
		}
	}
	return []int{first}
}

// answer records what the author opposes to the claim under discussion.
func (b *builder) answer(p span) {
	if i := b.add(p, false); i >= 0 {
		b.object([]int{i})
	}
}

func (b *builder) dispute(i int, cue string) {
	if i < 0 {
		return
	}
	if i == 0 && b.reply {
		b.take(sideAgainst, cue)
	}
	b.report, b.rejected, b.cue = i, true, cue
	b.out.Claims[i].Disputed = true
}

func (b *builder) object(from []int) {
	b.out.Claims[b.report].Disputed = true
	if b.reply && b.report == 0 {
		b.side, b.sideCue = sideAgainst, b.cue // and so will what follows
	}
	b.link(Objection, from, b.report, b.cue)
	b.report, b.rejected, b.doubted, b.cue, b.back = -1, false, false, "", nil
}

// settle closes the claim under discussion; when nothing answered it afterwards, what came
// before does.
func (b *builder) settle() {
	if b.report >= 0 && b.rejected && len(b.back) > 0 {
		b.object(b.back)
	}
	b.report, b.rejected, b.doubted, b.cue, b.back = -1, false, false, "", nil
}

// claimQuote finds a quotation long enough to be a claim, not a mere word.
func (b *builder) claimQuote(p span) (span, bool) {
	for _, q := range quotes(b.plain, p) {
		if len(strings.Fields(b.str(q))) >= 4 {
			return q, true
		}
	}
	return span{}, false
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func firstWords(s string, n int) string {
	f := strings.Fields(s)
	return strings.Join(f[:min(n, len(f))], " ")
}
