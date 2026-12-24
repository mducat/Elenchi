package argumentation

import (
	"slices"
	"sort"

	"elenchi/internal/snapshot"
)

// Reading a debate from its question. A debate may list the possible answers to its
// question, which are ordinary statements. Every other claim is then read by what it does to
// them: it speaks for an answer or against it, directly or through other claims. A claim that
// does neither is unlinked: the debate does not say yet what it is there for.

// Unargued is the standing of an answer nobody has objected to nor backed with a reviewed
// argument: the engine accepts such a statement by default, which must not read as a result.
const Unargued = "UNARGUED"

// Answer is what a debate says of one possible answer to its question.
type Answer struct {
	ID         string
	Standing   string // Unargued, or the grounded status: ACCEPTED, REJECTED, UNDECIDED
	Reasons    []Move // the arguments that conclude it, whatever is said against it directly
	Objections []Move // the objections that aim at it
	For        int    // claims that speak for it, directly or through others
	Against    int    // claims that speak against it; a claim may do both
}

// Move is an argument for an answer, or an objection to it.
type Move struct {
	ID     string   // the inference or the conflict
	Claims []string // the premises, or the claim that objects
	State  MoveState
}

// MoveState says whether a move counts right now.
type MoveState string

const (
	Holds     MoveState = "HOLDS"
	Undecided MoveState = "UNDECIDED"
	Pending   MoveState = "PENDING"  // not reviewed yet: it does not count
	Defeated  MoveState = "DEFEATED" // answered by an objection that stands
)

// Unlinked is a claim that bears on no answer.
type Unlinked struct {
	ID   string
	With int // the other unlinked claims that rest on it or dispute it, and would follow it
}

// AnswerIDs lists the possible answers of a debate in order, confirmed duplicates once.
func AnswerIDs(s *snapshot.Snapshot) []string {
	var out []string
	find := Finder(s)
	for _, id := range s.Answers {
		if id = find(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// Finder maps a statement to the one of the debate that stands for it and its confirmed
// duplicates, or to "" when the debate has neither.
func Finder(s *snapshot.Snapshot) func(string) string {
	resolve, _ := resolver(s)
	known := map[string]bool{}
	for _, st := range s.Statements {
		known[st.ID] = true
	}
	return func(id string) string {
		if r := resolve(id); known[r] {
			return r
		}
		if known[id] {
			return id
		}
		return ""
	}
}

func live(reviewStatus string) bool { return reviewStatus != "REJECTED" && reviewStatus != "RETRACTED" }

// ReadAnswers reads a debate from its possible answers: what is said of each, then the claims
// linked to none, those that bring the most others with them first. Links count as soon as they
// are proposed, standings only once they are reviewed.
func ReadAnswers(s *snapshot.Snapshot) ([]Answer, []Unlinked) {
	find := Finder(s)
	resolve, _ := resolver(s)
	m := Build(s)
	labels := m.grounded()
	status := map[string]string{}
	for _, r := range statementStatuses(s, m, labels, nil, SemGrounded, true) {
		status[r.StatementID] = r.Status
	}
	ids := AnswerIDs(s)
	answers := make([]Answer, len(ids))
	at := map[string]int{}
	for i, id := range ids {
		at[id] = i
		answers[i] = Answer{ID: id, Standing: status[id]}
		if !slices.ContainsFunc(m.argsByConclusion[resolve(id)], func(a string) bool { return m.Arguments[a].Kind == "INFERENCE" }) &&
			(status[id] == "ACCEPTED" || status[id] == "NOT_EVALUATED") {
			answers[i].Standing = Unargued
		}
	}

	bearing := bearings{} // what bears on each claim
	conclusion := map[string]string{}
	alone := map[string]map[string]Label{} // by answer
	for _, inf := range s.Inferences {
		conclusion[inf.ID] = inf.ConclusionID
		if !live(inf.Status) {
			continue
		}
		c := find(inf.ConclusionID)
		var premises []string
		for _, p := range inf.Premises {
			if p = find(p); p != "" {
				premises = append(premises, p)
				bearing.add(p, c, false)
			}
		}
		if i, ok := at[c]; ok {
			mv := Move{ID: inf.ID, Claims: premises, State: Pending}
			if inf.Status == "VALIDATED" {
				if alone[c] == nil {
					alone[c] = unopposed(s, labels, find, c)
				}
				mv.State = moveState(alone[c], []string{inferenceArg(inf.ID)})
			}
			answers[i].Reasons = append(answers[i].Reasons, mv)
		}
	}
	for _, cf := range s.Conflicts {
		if !live(cf.Status) {
			continue
		}
		from, attackers := find(cf.SourceStatementID), m.argsByConclusion[resolve(cf.SourceStatementID)]
		if cf.SourceInferenceID != "" {
			from, attackers = find(conclusion[cf.SourceInferenceID]), nil
			if a := inferenceArg(cf.SourceInferenceID); m.Arguments[a].ID != "" {
				attackers = []string{a}
			}
		}
		// An objection to the reasoning that leads to a claim goes against that claim.
		to := find(cf.TargetStatementID)
		if cf.TargetInferenceID != "" {
			to = find(conclusion[cf.TargetInferenceID])
		}
		bearing.add(from, to, true)
		if i, ok := at[to]; ok && cf.TargetInferenceID == "" && from != "" {
			mv := Move{ID: cf.ID, Claims: []string{from}, State: Pending}
			if cf.Status == "VALIDATED" {
				mv.State = moveState(labels, attackers)
			}
			answers[i].Objections = append(answers[i].Objections, mv)
		}
	}
	for _, q := range s.CriticalQuestions {
		if q.AnswerStatementID != "" { // defends the argument in question
			bearing.add(find(q.AnswerStatementID), find(conclusion[q.InferenceID]), false)
		}
	}
	for _, r := range s.Relations {
		if r.Kind == "REFINES" {
			bearing.add(find(r.FromID), find(r.ToID), false)
			bearing.add(find(r.ToID), find(r.FromID), false)
		}
	}

	linked := map[string]bool{}
	for i := range answers {
		a := &answers[i]
		for _, ms := range [][]Move{a.Reasons, a.Objections} {
			sort.SliceStable(ms, func(i, j int) bool { return moveRank(ms[i].State) < moveRank(ms[j].State) })
		}
		linked[a.ID] = true
		for side := range bearing.on(a.ID) {
			linked[side.id] = true
			if side.id == a.ID {
				continue
			}
			if side.against {
				a.Against++
			} else {
				a.For++
			}
		}
	}
	return answers, bearing.unlinked(s, find, linked)
}

// unopposed labels the arguments as if nothing objected to the claim itself: such an objection
// defeats every argument that concludes it, and says nothing of what those rest on.
func unopposed(s *snapshot.Snapshot, labels map[string]Label, find func(string) string, claim string) map[string]Label {
	objects := func(c snapshot.Conflict) bool { return c.TargetStatementID != "" && find(c.TargetStatementID) == claim }
	if !slices.ContainsFunc(s.Conflicts, objects) {
		return labels
	}
	without := *s
	without.Conflicts = slices.DeleteFunc(slices.Clone(s.Conflicts), objects)
	return Build(&without).grounded()
}

// moveState tells whether one of the arguments a move rests on stands.
func moveState(labels map[string]Label, args []string) MoveState {
	if len(args) == 0 {
		return Pending
	}
	out := 0
	for _, a := range args {
		switch labels[a] {
		case In:
			return Holds
		case Out:
			out++
		}
	}
	if out == len(args) {
		return Defeated
	}
	return Undecided
}

func moveRank(m MoveState) int {
	return slices.Index([]MoveState{Holds, Undecided, Pending, Defeated}, m)
}

// side is a claim that speaks for another one, or against it.
type side struct {
	id      string
	against bool
}

// bearings lists, for each claim, those given directly for it or against it.
type bearings map[string][]side

func (b bearings) add(from, to string, against bool) {
	if from != "" && to != "" && from != to {
		b[to] = append(b[to], side{from, against})
	}
}

// on gathers every claim that bears on one, through any number of others: what speaks
// against an objection speaks for the claim it aims at.
func (b bearings) on(id string) map[side]bool {
	seen := map[side]bool{{id: id}: true}
	queue := []side{{id: id}}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		for _, y := range b[x.id] {
			y.against = y.against != x.against
			if !seen[y] {
				seen[y] = true
				queue = append(queue, y)
			}
		}
	}
	delete(seen, side{id: id})
	return seen
}

// unlinked lists the claims to link: those that bear on no other claim, since the claims that
// bear on them would follow.
func (b bearings) unlinked(s *snapshot.Snapshot, find func(string) string, linked map[string]bool) []Unlinked {
	bears := map[string]bool{}
	for _, from := range b {
		for _, x := range from {
			bears[x.id] = true
		}
	}
	covered := map[string]bool{}
	out := []Unlinked{}
	take := func(st snapshot.Statement) {
		if linked[st.ID] || covered[st.ID] || find(st.ID) != st.ID || st.Status == "RETRACTED" {
			return
		}
		covered[st.ID] = true
		u := Unlinked{ID: st.ID}
		for x := range b.on(st.ID) {
			if !covered[x.id] && !linked[x.id] {
				covered[x.id] = true
				u.With++
			}
		}
		if st.Kind == "DEF" && u.With == 0 { // a definition argues for nothing
			return
		}
		out = append(out, u)
	}
	for _, st := range s.Statements {
		if !bears[st.ID] {
			take(st)
		}
	}
	for _, st := range s.Statements { // claims that rest on each other in a circle
		take(st)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].With > out[j].With })
	return out
}
