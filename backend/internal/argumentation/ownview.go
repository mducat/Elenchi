package argumentation

import (
	"maps"
	"slices"

	"elenchi/internal/snapshot"
)

// Where a person stands in a debate, worked out from what they answered about its points. What they
// did not answer stays open: the state of the debate never stands in for them. And agreeing with an
// objection makes nothing fall by itself, since most objections limit a claim more than they
// contradict it: the person says what it does to their view. One that the debate itself takes as a limit is one for them too,
// until they say otherwise.

// OwnChoices is what a person answered.
type OwnChoices struct {
	Lean    string            // the answer they leaned towards at first, or ""
	Agrees  map[string]*bool  // by claim, nil when they do not know
	Effects map[string]Effect // by objection, once they agree with it
}

// Effect is what an objection that a person agrees with does to its target, for them.
type Effect string

const (
	OwnFells  Effect = "FELLS"
	OwnLimits Effect = "LIMITS"
	OwnUnsure Effect = "UNSURE"
)

// OwnState is what an argument or an objection is worth to a person.
type OwnState string

const (
	OwnAgreed  OwnState = "AGREED" // and for an objection, its effect is not said yet
	OwnRefused OwnState = "REFUSED"
	OwnOpen    OwnState = "OPEN"
)

// Fate is what becomes of an answer with the choices of a person.
type Fate string

const (
	Follows       Fate = "FOLLOWS"
	FollowsLimits Fate = "FOLLOWS_WITH_LIMITS"
	Doubtful      Fate = "DOUBTFUL" // they agree with a reason, and an objection is still open
	SetAside      Fate = "SET_ASIDE"
	Unsupported   Fate = "UNSUPPORTED" // they refuse every reason
	StillOpen     Fate = "OPEN"
)

// supported tells whether a reason carries the answer; settled leaves the doubts and the limits out.
func (f Fate) supported() bool { return f == Follows || f == FollowsLimits || f == Doubtful }
func (f Fate) settled() Fate {
	switch f {
	case FollowsLimits:
		return Follows
	case Unsupported:
		return SetAside
	}
	return f
}

// OwnMove is a reason or an objection, as the person sees it.
type OwnMove struct {
	ID     string
	Claims []string
	To     string // the claim it bears on: for an undercut, the first premise of the reasoning
	Of     string // the argument that an undercut objects to, or ""
	State  OwnState
	Effect Effect // of an objection
}

// OwnAnswer is a position of the debate.
type OwnAnswer struct {
	ID         string
	Fate       Fate
	Reasons    []OwnMove
	Objections []OwnMove
}

// OwnQuestion is a claim to ask about.
type OwnQuestion struct {
	Claim   string
	ReplyTo *OwnMove // when it is asked as an objection to something the person agrees with
}

// Hinge is a claim about which another answer would change the fate of a position.
type Hinge struct {
	Claim, Answer string
	Fate          Fate // what it would become
}

// OwnView is where a person stands.
type OwnView struct {
	Answers []OwnAnswer
	Replies []OwnMove    // the objections to the claims and to the reasons above
	Weigh   *OwnMove     // an objection they agree with and whose effect they have not said
	Next    *OwnQuestion // nil when nothing more would change the result
	Hinges  []Hinge
}

// OwnPoint is a claim that a person can be asked about, or shown, with what it bears on: nothing for an answer.
type OwnPoint struct {
	Claim, To string
	Against   bool
}

// OwnPoints lists these claims once each, those that decide the most first: the answers, their reasons, the objections to them, then
// the replies.
func OwnPoints(s *snapshot.Snapshot, readable func(claim string) bool) []OwnPoint {
	v := ReadOwnView(s, OwnChoices{}, readable)
	var out, against []OwnPoint
	for _, a := range v.Answers {
		out = append(out, OwnPoint{Claim: a.ID})
	}
	add := func(to *[]OwnPoint, ms []OwnMove, objects bool) {
		for _, m := range ms {
			for _, c := range m.Claims {
				*to = append(*to, OwnPoint{Claim: c, To: m.To, Against: objects})
			}
		}
	}
	for _, a := range v.Answers {
		add(&out, a.Reasons, false)
		add(&against, a.Objections, true)
	}
	add(&against, v.Replies, true)
	seen := map[string]bool{}
	return slices.DeleteFunc(append(out, against...), func(p OwnPoint) bool {
		twice := seen[p.Claim]
		seen[p.Claim] = true
		return twice
	})
}

type ownReader struct {
	answers []OwnAnswer
	replies []OwnMove
	OwnChoices
}

// ReadOwnView works out where a person stands. Claims that cannot be read are left out, with what uses them.
func ReadOwnView(s *snapshot.Snapshot, choices OwnChoices, readable func(claim string) bool) OwnView {
	r := read(s)
	o := &ownReader{OwnChoices: choices}
	if o.Effects = maps.Clone(choices.Effects); o.Effects == nil {
		o.Effects = map[string]Effect{}
	}
	for _, cf := range s.Conflicts {
		if _, said := o.Effects[cf.ID]; !said && cf.Limits() {
			o.Effects[cf.ID] = OwnLimits
		}
	}
	at := map[string]int{}
	for _, id := range Positions(s) {
		if readable(id) {
			at[id] = len(o.answers)
			o.answers = append(o.answers, OwnAnswer{ID: id})
		}
	}
	asks := func(claims []string, to string) bool {
		return len(claims) > 0 && !slices.ContainsFunc(claims, func(c string) bool { return c == to || !readable(c) })
	}
	points, first := map[string]bool{}, map[string]string{} // first: by argument, the claim that stands for its reasoning
	for _, inf := range s.Inferences {
		to := r.conclusion[inf.ID]
		i, ok := at[to]
		if !ok || inf.Status != "VALIDATED" {
			continue
		}
		claims := r.reason(inf).Claims
		if !asks(claims, to) {
			continue
		}
		first[inf.ID] = claims[0]
		o.answers[i].Reasons = append(o.answers[i].Reasons, OwnMove{ID: inf.ID, Claims: claims, To: to})
		for _, c := range claims {
			points[c] = true
		}
	}
	var others []OwnMove
	for _, cf := range s.Conflicts {
		if !counts(cf) {
			continue
		}
		mv := OwnMove{ID: cf.ID, Claims: r.objection(cf).Claims, To: r.find(cf.TargetStatementID)}
		if cf.Kind == "UNDERCUT" {
			mv.To, mv.Of = first[cf.TargetInferenceID], cf.TargetInferenceID
		}
		if mv.To == "" || !asks(mv.Claims, mv.To) {
			continue
		}
		if i, ok := at[mv.To]; ok && mv.Of == "" {
			o.answers[i].Objections = append(o.answers[i].Objections, mv)
			for _, c := range mv.Claims {
				points[c] = true
			}
		} else {
			others = append(others, mv)
		}
	}
	for _, mv := range others {
		if points[mv.To] {
			o.replies = append(o.replies, mv)
		}
	}
	return o.view()
}

func (o *ownReader) view() OwnView {
	out := OwnView{Weigh: o.weigh(), Next: o.next()}
	for _, a := range o.answers {
		v := OwnAnswer{ID: a.ID, Fate: o.fate(a)}
		for _, m := range a.Reasons {
			m.State = o.reason(m)
			v.Reasons = append(v.Reasons, m)
		}
		for _, m := range a.Objections {
			v.Objections = append(v.Objections, o.told(m))
		}
		out.Answers = append(out.Answers, v)
	}
	for _, m := range o.replies {
		out.Replies = append(out.Replies, o.told(m))
	}
	// The claims in the order of the answers, so that the same choices always read the same.
	for _, c := range o.claims() {
		said := o.Agrees[c]
		if said == nil {
			continue
		}
		other := !*said
		o.Agrees[c] = &other
		for i, a := range o.answers {
			if now := o.fate(a); now.settled() != out.Answers[i].Fate.settled() {
				out.Hinges = append(out.Hinges, Hinge{Claim: c, Answer: a.ID, Fate: now})
			}
		}
		o.Agrees[c] = said
	}
	return out
}

// claims lists all that can be asked about, once each.
func (o *ownReader) claims() []string {
	var out []string
	add := func(ms []OwnMove) {
		for _, m := range ms {
			for _, c := range m.Claims {
				if !slices.Contains(out, c) {
					out = append(out, c)
				}
			}
		}
	}
	for _, a := range o.answers {
		add(a.Reasons)
		add(a.Objections)
	}
	add(o.replies)
	return out
}

const maxFelled = 8 // objections that fell each other in a row: beyond, there are too many ways to follow

// claim tells whether the person agrees with a claim, and still does after the replies to it.
// `within` holds the claims being looked at: objections in a circle do not fell each other for ever.
func (o *ownReader) claim(c string, within []string) OwnState {
	said, asked := o.Agrees[c]
	switch {
	case !asked || said == nil:
		return OwnOpen
	case !*said:
		return OwnRefused
	case slices.Contains(within, c) || len(within) == maxFelled:
		return OwnAgreed
	}
	for _, m := range o.replies {
		if m.To == c && m.Of == "" && o.Effects[m.ID] == OwnFells && o.all(m.Claims, append(within, c)) == OwnAgreed {
			return OwnRefused
		}
	}
	return OwnAgreed
}

func (o *ownReader) all(claims, within []string) OwnState {
	out := OwnAgreed
	for _, c := range claims {
		switch o.claim(c, slices.Clone(within)) {
		case OwnRefused:
			return OwnRefused
		case OwnOpen:
			out = OwnOpen
		}
	}
	return out
}

// reason tells whether the person agrees with an argument: with its claims, and with where it goes.
func (o *ownReader) reason(m OwnMove) OwnState {
	for _, r := range o.replies {
		if r.Of == m.ID && o.Effects[r.ID] == OwnFells && o.all(r.Claims, nil) == OwnAgreed {
			return OwnRefused
		}
	}
	return o.all(m.Claims, nil)
}

func (o *ownReader) told(m OwnMove) OwnMove {
	if m.State = o.all(m.Claims, nil); m.State == OwnAgreed {
		m.Effect = o.Effects[m.ID]
	}
	return m
}

func (o *ownReader) fate(a OwnAnswer) Fate {
	limited, open := false, false
	for _, m := range a.Objections {
		switch m = o.told(m); {
		case m.Effect == OwnFells:
			return SetAside
		case m.Effect == OwnLimits:
			limited = true
		case m.State != OwnRefused:
			open = true
		}
	}
	refused := 0
	for _, m := range a.Reasons {
		switch o.reason(m) {
		case OwnAgreed:
			switch {
			case open:
				return Doubtful
			case limited:
				return FollowsLimits
			}
			return Follows
		case OwnRefused:
			refused++
		}
	}
	if refused > 0 && refused == len(a.Reasons) {
		return Unsupported
	}
	return StillOpen
}

// weigh gives an objection that the person agrees with, as they do with its target, and whose effect they have not said.
func (o *ownReader) weigh() *OwnMove {
	find := func(ms []OwnMove, against func(OwnMove) bool) *OwnMove {
		for _, m := range ms {
			if m = o.told(m); m.State == OwnAgreed && m.Effect == "" && against(m) {
				return &m
			}
		}
		return nil
	}
	for _, a := range o.answers {
		if m := find(a.Objections, func(OwnMove) bool { return true }); m != nil {
			return m
		}
	}
	return find(o.replies, o.contests)
}

// contests tells whether a reply bears on something that the person agrees with.
func (o *ownReader) contests(m OwnMove) bool {
	if m.Of == "" {
		return o.claim(m.To, nil) == OwnAgreed
	}
	for _, a := range o.answers {
		for _, r := range a.Reasons {
			if r.ID == m.Of {
				return o.reason(r) == OwnAgreed
			}
		}
	}
	return false
}

const (
	maxWeighed      = 12  // claims of an answer whose combinations are all tried: 4,096 of them
	objectionWeight = .25 // against the share of a reason, one at most: an answer still open mostly comes first
)

// next picks what to ask. An answer about which nothing was asked comes first, the one that the
// person leaned towards before the others; then what decides most often.
func (o *ownReader) next() *OwnQuestion {
	asked := func(c string) bool { _, ok := o.Agrees[c]; return ok }
	var fresh []OwnAnswer
	for _, a := range o.answers {
		points := append(slices.Clone(a.Reasons), a.Objections...)
		if len(points) > 0 && !slices.ContainsFunc(points, func(m OwnMove) bool { return slices.ContainsFunc(m.Claims, asked) }) {
			if a.ID == o.Lean {
				fresh = []OwnAnswer{a}
				break
			}
			fresh = append(fresh, a)
		}
	}
	if len(fresh) == 0 {
		fresh = o.answers
	}
	var order []string
	worth := map[string]float64{}
	for _, a := range fresh {
		for _, w := range o.deciding(a) {
			if worth[w.claim] == 0 {
				order = append(order, w.claim)
			}
			worth[w.claim] += w.share
		}
	}
	best := ""
	for _, c := range order {
		if best == "" || worth[c] > worth[best] {
			best = c
		}
	}
	if best != "" {
		return &OwnQuestion{Claim: best}
	}
	// Then one reply to each thing that they agree with.
	heard := map[string]bool{}
	for _, m := range o.replies {
		if slices.ContainsFunc(m.Claims, asked) {
			heard[m.To+m.Of] = true
		}
	}
	for _, m := range o.replies {
		if !heard[m.To+m.Of] && o.contests(m) {
			return &OwnQuestion{Claim: m.Claims[0], ReplyTo: &m}
		}
	}
	return nil
}

type decisive struct {
	claim string
	share float64
}

// deciding weighs the claims to ask about an answer. While it is open, the weight of a claim is the
// share of the ways to answer about the others in which it decides whether a reason is agreed with.
// Once a reason carries the answer, the objections are asked.
func (o *ownReader) deciding(a OwnAnswer) []decisive {
	var free []string
	unasked := func(ms []OwnMove) {
		for _, m := range ms {
			for _, c := range m.Claims {
				if _, asked := o.Agrees[c]; !asked && !slices.Contains(free, c) {
					free = append(free, c)
				}
			}
		}
	}
	fate := o.fate(a)
	if fate.supported() {
		unasked(a.Objections)
		out := make([]decisive, len(free))
		for i, c := range free {
			out[i] = decisive{c, objectionWeight}
		}
		return out
	}
	if fate != StillOpen {
		return nil
	}
	var reasons []OwnMove
	for _, m := range a.Reasons {
		if o.reason(m) == OwnOpen {
			reasons = append(reasons, m)
		}
	}
	unasked(reasons)
	free = free[:min(len(free), maxWeighed)]
	// Each reason as the claims it still needs, and whether something else keeps it open for good.
	var needs []int
	for _, m := range reasons {
		need := 0
		for _, c := range m.Claims {
			if i := slices.Index(free, c); i >= 0 {
				need |= 1 << i
			} else if o.claim(c, nil) != OwnAgreed {
				need = -1
				break
			}
		}
		if need > 0 {
			needs = append(needs, need)
		}
	}
	ways := 1 << len(free)
	carried := make([]bool, ways)
	for w := range carried {
		carried[w] = slices.ContainsFunc(needs, func(need int) bool { return w&need == need })
	}
	var out []decisive
	for i, c := range free {
		n := 0
		for w := range carried {
			if w&(1<<i) == 0 && carried[w] != carried[w|1<<i] {
				n++
			}
		}
		if n > 0 {
			out = append(out, decisive{c, float64(2*n) / float64(ways)})
		}
	}
	return out
}
