package argument

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// A reply is read with the claim it answers in mind. "Oui", "c'est faux" or "mais" then say
// on which side its claims are; without that claim, they bear on nothing.

// side is what a reply says of the claim it answers.
type side int

const (
	sideOpen side = iota // no word says it
	sideFor
	sideAgainst
)

// stance is a side with the words that show it.
type stance struct {
	side  side
	cue   string
	given bool // announced as a reason: "je suis pour, car …"
	aside bool // a concession: later words do not change it
	same  bool // it says the claim answered
}

// Reply breaks down a text that answers a claim. That claim comes first, marked Answered, with
// its place in the text when the text says it too. The claims that nothing else takes are
// linked to it when the words say on which side they are, and a conclusion that opens the text
// follows from it.
func (r *Reader) Reply(text, answered string) Breakdown {
	b := r.builder(text)
	b.reply = true
	b.out.Claims = []Claim{{Text: answered, Reported: true, Answered: true}}
	b.sentOf, b.parOf, b.afterBut, b.sides = []int{0}, []int{-1}, []bool{false}, make([]stance, 1)
	b.read()
	b.attach()
	return b.out.Merge(func(i, j int) bool { return i == 0 && b.sides[j].same })
}

// opening reports whether the reply has claimed nothing yet: "oui" and "non" at its start are
// about the claim answered, further on they are not.
func (b *builder) opening() bool { return b.reply && len(b.out.Claims) == 1 && !b.asked }

// lead takes off the words by which a reply greets, agrees or disagrees before it claims
// anything, "Bonjour, tout à fait :", and returns the rest of the clause.
func (b *builder) lead(c clause) clause {
	for b.opening() {
		s := b.str(c.span)
		words, side := first(b.r.cues.greets, s), sideOpen
		if words == "" {
			words, side = first(b.r.cues.no, s), sideAgainst
		}
		if words == "" {
			words, side = first(b.r.cues.yes, s), sideFor
		}
		if words == "" {
			break
		}
		if side != sideOpen {
			b.take(side, strings.Trim(words, " ,;:!.…"))
		}
		c.start += runeLen(words)
	}
	return c
}

// first gives the words that open s, group 1 of the expression that finds them.
func first(leads []*regexp.Regexp, s string) string {
	for _, re := range leads {
		if m := re.FindStringSubmatch(s); m != nil {
			return m[1]
		}
	}
	return ""
}

// take records the side the text takes, for the claims to come. Stated after its claims,
// "je suis donc contre", it holds for them too.
func (b *builder) take(s side, cue string) {
	if !b.reply {
		return
	}
	b.side, b.sideCue = s, cue
	for i := 1; i < len(b.sides); i++ {
		switch st := &b.sides[i]; {
		case st.same && s == sideAgainst: // copied out only to reject it
			b.out.Claims[i].Reported = true
		case st.side == sideOpen && !st.aside:
			st.side, st.cue = s, cue
		}
	}
}

// repeats takes the side of a text that says the claim answered in its own words, or the
// contrary. The claims to come go with it, and those before unless it contrasts with them.
func (b *builder) repeats(i int, s string, contrast bool) {
	side := sideOpen
	switch same, contrary := b.r.echo(b.out.Claims[i].Text, b.out.Claims[0].Text); {
	case same:
		side, b.sides[i] = sideFor, stance{aside: true, same: true}
	case contrary:
		side, b.sides[i] = sideAgainst, stance{side: sideAgainst, cue: s}
	default:
		return
	}
	if contrast {
		b.side, b.sideCue = side, s
	} else {
		b.take(side, s)
	}
}

// asksIt reports whether a question is about the claim answered: "Faut-il fermer le centre ?
// Non, …" answers it.
func (b *builder) asksIt(q span) bool {
	if !b.reply {
		return false
	}
	same, _ := b.r.echo(b.str(b.trim(q)), b.out.Claims[0].Text)
	return same
}

func (r *Reader) echo(said, claim string) (same, contrary bool) {
	if r.Echo != nil {
		return r.Echo(said, claim)
	}
	if a := r.stems(said); len(a) < 2 || !maps.Equal(a, r.stems(claim)) {
		return false, false
	}
	same = r.cues.negates.MatchString(said) == r.cues.negates.MatchString(claim)
	return same, !same
}

// quotes reports whether what a text gives as somebody else's claim is the one it answers, even
// cut short: "Vous dites que les bus suffisent" is about "Les bus suffisent, même le dimanche".
func (b *builder) quotes(said string) bool {
	claim := b.out.Claims[0].Text
	a, k := b.r.stems(said), b.r.stems(claim)
	n := common(a, k)
	if n < 2 || 2*n < len(k) || 5*n < 4*len(a) {
		return false
	}
	if strings.Contains(strings.ToLower(claim), strings.ToLower(said)) {
		return true
	}
	_, contrary := b.r.echo(said, claim)
	return !contrary && b.r.cues.negates.MatchString(said) == b.r.cues.negates.MatchString(claim)
}

// stand tells on which side a claim of the author is. What a text says of its own claims, as
// "mais" does after the first, tells nothing about the claim answered.
func (b *builder) stand(s string, c clause, contrast bool) stance {
	cues := b.r.cues
	first := !slices.ContainsFunc(b.out.Claims[1:len(b.out.Claims)-1], func(c Claim) bool { return !c.Reported })
	granted := b.granted
	b.granted = false
	judged := func(re *regexp.Regexp) string { // "c'est trop cher", "cette idée est irréaliste"
		loc := re.FindStringSubmatchIndex(s)
		if loc == nil || !first && loc[2] < 0 {
			return ""
		}
		return s[loc[0]:loc[1]]
	}
	if contrast {
		side, demand := b.side, cues.demands.MatchString(s)
		if side != sideAgainst {
			b.side = sideOpen
		}
		if side == sideOpen && !first && !granted {
			// "X, mais Y": it grants X, and Y is on the side that it may tell later.
			if i := len(b.out.Claims) - 2; b.parOf[i] == b.paragraph {
				b.sides[i].aside = true
			}
			return stance{}
		}
		// "Oui, mais les bus sont pleins" objects; "oui, mais il faut des bus" sets a condition.
		if side == sideAgainst || !first && !granted || side == sideFor && demand {
			return stance{aside: true}
		}
		cue := strings.Trim(cues.contrast.FindString(s), " ,")
		if cue == "" {
			cue = c.word
		}
		return stance{side: sideAgainst, cue: cue}
	}
	if cue := judged(cues.faults); cue != "" {
		return stance{side: sideAgainst, cue: cue}
	}
	if cue := judged(cues.credits); cue != "" {
		return stance{side: sideFor, cue: cue}
	}
	if cues.speaks.MatchString(s) {
		return stance{aside: true}
	}
	if c.opens && b.side == sideOpen && len(b.out.Claims) == 2 { // "Parce que …" gives a reason for it
		return stance{side: sideFor, cue: c.word, given: true}
	}
	return stance{side: b.side, cue: b.sideCue, given: c.joint == because}
}

// attach links the claims of a reply that nothing else takes to the claim answered.
func (b *builder) attach() {
	taken := map[int]bool{}
	for _, l := range b.out.Links {
		for _, f := range l.From {
			taken[f] = true
		}
		if slices.ContainsFunc(l.From, func(f int) bool { return f == 0 || b.sides[f].same }) {
			taken[l.To] = true // it already follows from the claim answered
		}
	}
	for i, c := range b.out.Claims {
		if i == 0 || c.Reported || taken[i] {
			continue
		}
		switch st := b.sides[i]; {
		case st.side == sideAgainst:
			b.out.Claims[0].Disputed = true
			b.link(Objection, []int{i}, 0, st.cue)
		// "Oui. Il faut aussi des bus" adds a demand: it is no reason for the first one.
		case st.side == sideFor && (st.given || !b.r.cues.demands.MatchString(c.Text)):
			b.link(Support, []int{i}, 0, st.cue)
		}
	}
}

// Answered tells which of several claims a text answers: the one it quotes or reports, one that
// same finds in both, or else the one that shares most words with it. It is -1 when nothing
// tells. Without same (nil), only words count.
func (r *Reader) Answered(text string, claims []string, same func(said, claim string) bool) int {
	keys := make([]map[string]bool, len(claims))
	for i, c := range claims {
		keys[i] = r.stems(c)
	}
	best, at, said := 0.0, -1, r.Read(text).Claims
	for _, c := range said {
		words := r.stems(c.Text)
		for i, k := range keys {
			if s := shared(words, k); c.Reported && s >= 0.6 && s > best {
				best, at = s, i
			}
		}
	}
	if at >= 0 {
		return at
	}
	for _, c := range said {
		for i := range claims {
			if same != nil && same(c.Text, claims[i]) {
				return i
			}
		}
	}
	all, most, tie := r.stems(text), 0, false
	for i, k := range keys {
		n := 0
		for w := range k {
			if all[w] {
				n++
			}
		}
		if n > most {
			most, at, tie = n, i, false
		} else if n == most {
			tie = true
		}
	}
	if most < 2 || tie {
		return -1
	}
	return at
}

// shared is the share of the smaller set of words that the other has too, at least two words.
func shared(a, b map[string]bool) float64 {
	n := common(a, b)
	if n < 2 {
		return 0
	}
	return float64(n) / float64(min(len(a), len(b)))
}

// Alike tells how much of two claims is the same, from 0 to 1, by the words that carry a meaning,
// give or take a typing error. It is 0 when only one of them says "not" or "less": it may be the
// contrary.
func (r *Reader) Alike(a, b string) float64 {
	x, y := r.words(a), r.words(b)
	all := len(x) + len(y)
	differ := func(re *regexp.Regexp) bool { return re.MatchString(a) != re.MatchString(b) }
	if all == 0 || differ(r.cues.negates) || differ(r.cues.fewer) {
		return 0
	}
	n := 0
	for _, same := range []func(v, w string) bool{func(v, w string) bool { return stem(v) == stem(w) }, mistyped} {
		x = slices.DeleteFunc(x, func(v string) bool {
			i := slices.IndexFunc(y, func(w string) bool { return same(v, w) })
			if i >= 0 {
				n, y = n+1, slices.Delete(y, i, i+1)
			}
			return i >= 0
		})
	}
	return 2 * float64(n) / float64(all)
}

// mistyped reports whether two words only differ by one letter.
func mistyped(v, w string) bool {
	a, b := []rune(v), []rune(w)
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	return len(a) < 2 && len(b) < 2
}

func common(a, b map[string]bool) int {
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	return n
}

// stems gives the words of a text that carry a meaning, cut to their start: a rough way to join
// "ferme", "fermer" and "fermeture", enough to tell one claim of a post from another.
func (r *Reader) stems(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range r.words(s) {
		out[stem(w)] = true
	}
	return out
}

func (r *Reader) words(s string) []string {
	return slices.DeleteFunc(strings.FieldsFunc(strings.ToLower(s), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }), func(w string) bool {
		n := []rune(w)
		return len(n) < 3 && !unicode.IsDigit(n[0]) || r.cues.common[w]
	})
}

func stem(w string) string {
	n := []rune(w)
	return string(n[:min(5, len(n))])
}
