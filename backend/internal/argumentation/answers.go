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

func (m *Mapping) unargued(id, status string) bool {
	_, byDefault := m.Arguments[premiseArg(id)]
	return byDefault && status == "ACCEPTED"
}

// Answer is what a debate says of one possible answer to its question.
type Answer struct {
	ID         string
	Standing   string // Unargued, or the grounded status: ACCEPTED, REJECTED, UNDECIDED
	Reasons    []Move // the arguments that conclude it, whatever is said against it directly
	Objections []Move // the objections that aim at it
}

// Move is an argument for an answer, or an objection to it.
type Move struct {
	ID     string   // the inference or the conflict
	Claims []string // the premises, or the claim that objects
	State  MoveState
	Type   string // of an objection, once somebody said what it does
	// Admitted by the side whose answer it contradicts.
	Admitted bool
}

// MoveState says whether a move counts right now.
type MoveState string

const (
	Holds     MoveState = "HOLDS"
	Limits    MoveState = "LIMITS" // an objection that stands and only limits its target, or that is held off by such replies alone
	Undecided MoveState = "UNDECIDED"
	Pending   MoveState = "PENDING"  // not reviewed yet: it does not count
	Defeated  MoveState = "DEFEATED" // answered by an objection that stands, or by a step of the thesis it aimed at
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
		if id = resolve(id); known[id] {
			return id
		}
		return ""
	}
}

func live(reviewStatus string) bool { return reviewStatus != "REJECTED" && reviewStatus != "RETRACTED" }

// reading is a debate with what the engine says of its moves.
type reading struct {
	*snapshot.Snapshot
	find       func(string) string
	m          *Mapping
	labels     map[string]Label
	attack     func(snapshot.Conflict) bool
	limits     map[string]bool             // the conflicts that only limit their target
	conclusion map[string]string           // of each argument
	alone      map[string]map[string]Label // by claim: the labels if nothing objected to it directly
}

func read(s *snapshot.Snapshot) *reading {
	r := &reading{Snapshot: s, find: Finder(s), m: Build(s), conclusion: map[string]string{}, alone: map[string]map[string]Label{},
		attack: attacks(s), limits: map[string]bool{}}
	for _, c := range s.Conflicts {
		if c.Limits() {
			r.limits[c.ID] = true
		}
	}
	r.labels = r.m.grounded()
	for _, inf := range s.Inferences {
		r.conclusion[inf.ID] = r.find(inf.ConclusionID)
	}
	return r
}

// reason reads an argument as a move for its conclusion.
func (r *reading) reason(inf snapshot.Inference) Move {
	mv := Move{ID: inf.ID, State: Pending}
	for _, p := range append(inf.Given(), inf.Assumed...) { // what is put forward first
		if p = r.find(p); p != "" {
			mv.Claims = append(mv.Claims, p)
		}
	}
	if inf.Status == "VALIDATED" {
		c := r.conclusion[inf.ID]
		if r.alone[c] == nil {
			r.alone[c] = r.unopposed(c)
		}
		mv.State = moveState(r.alone[c], []string{inferenceArg(inf.ID)})
	}
	return mv
}

// objection reads a conflict as a move of the claim that objects. It has no claim when the
// debate does not have it any more.
func (r *reading) objection(cf snapshot.Conflict) Move {
	from := r.find(cf.SourceStatementID)
	attackers := r.m.argsByConclusion[from]
	if cf.SourceInferenceID != "" {
		from, attackers = r.conclusion[cf.SourceInferenceID], nil
		if a := inferenceArg(cf.SourceInferenceID); r.m.Arguments[a].ID != "" {
			attackers = []string{a}
		}
	}
	mv := Move{ID: cf.ID, State: Pending, Type: cf.Type, Admitted: cf.Admitted}
	if from != "" {
		mv.Claims = []string{from}
	}
	if cf.Answered || cf.GivenUp && !cf.Limits() {
		mv.State = Defeated
	} else if cf.Status == "VALIDATED" {
		mv.State = moveState(r.labels, attackers)
		if mv.State == Holds && !r.attack(cf) || mv.State == Defeated && r.limited(attackers) {
			mv.State = Limits
		}
	}
	return mv
}

// limited tells whether what holds off some arguments only limits them.
func (r *reading) limited(args []string) bool {
	some := false
	for _, a := range r.m.Attacks {
		if slices.Contains(args, a.To) && r.labels[a.From] == In {
			if !r.limits[a.ConflictID] {
				return false
			}
			some = true
		}
	}
	return some
}

// bearings tells which claims speak for others or against them, reviewed or not.
func (r *reading) bearings() bearings {
	b := bearings{}
	for _, inf := range r.Inferences {
		if live(inf.Status) {
			for _, p := range inf.Premises {
				b.add(r.find(p), r.conclusion[inf.ID])
			}
		}
	}
	for _, cf := range r.Conflicts {
		if !live(cf.Status) {
			continue
		}
		to := r.find(cf.TargetStatementID) // or the claim that the reasoning objected to leads to
		if cf.TargetInferenceID != "" {
			to = r.conclusion[cf.TargetInferenceID]
		}
		for _, from := range r.objection(cf).Claims {
			b.add(from, to)
		}
	}
	for _, q := range r.CriticalQuestions {
		if q.AnswerStatementID != "" { // defends the argument in question
			b.add(r.find(q.AnswerStatementID), r.conclusion[q.InferenceID])
		}
	}
	for _, rel := range r.Relations {
		if rel.Kind == "REFINES" {
			b.add(r.find(rel.FromID), r.find(rel.ToID))
			b.add(r.find(rel.ToID), r.find(rel.FromID))
		}
	}
	return b
}

// ReadAnswers reads a debate from its possible answers: what is said of each, then the claims
// linked to none, those that bring the most others with them first. Links count as soon as they
// are proposed, standings only once they are reviewed.
func ReadAnswers(s *snapshot.Snapshot) ([]Answer, []Unlinked) {
	r := read(s)
	answers := r.answers(AnswerIDs(s))
	bearing := r.bearings()
	linked := map[string]bool{}
	for _, a := range answers {
		linked[a.ID] = true
		for id := range bearing.on(a.ID) {
			linked[id] = true
		}
	}
	return answers, bearing.unlinked(s, r.find, linked)
}

// ReadClaims reads what a debate says of some of its claims, as it reads its answers. A claim
// that it does not have is left out.
func ReadClaims(s *snapshot.Snapshot, claims []string) map[string]Answer {
	r := read(s)
	var ids []string
	for _, id := range claims {
		if id = r.find(id); id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	said := map[string]Answer{}
	for _, a := range r.answers(ids) {
		said[a.ID] = a
	}
	out := map[string]Answer{}
	for _, id := range claims {
		if a, ok := said[r.find(id)]; ok {
			out[id] = a
		}
	}
	return out
}

// answers reads what is said of some claims, each given once.
func (r *reading) answers(ids []string) []Answer {
	status := r.m.statuses(r.Snapshot, r.labels)
	answers := make([]Answer, len(ids))
	at := map[string]int{}
	for i, id := range ids {
		at[id] = i
		answers[i] = Answer{ID: id, Standing: status[id]}
		if r.m.unargued(id, status[id]) {
			answers[i].Standing = Unargued
		}
	}
	for _, inf := range r.Inferences {
		if i, ok := at[r.conclusion[inf.ID]]; ok && live(inf.Status) {
			answers[i].Reasons = append(answers[i].Reasons, r.reason(inf))
		}
	}
	for _, cf := range r.Conflicts {
		if i, ok := at[r.find(cf.TargetStatementID)]; ok && live(cf.Status) && cf.TargetInferenceID == "" {
			if mv := r.objection(cf); len(mv.Claims) > 0 {
				answers[i].Objections = append(answers[i].Objections, mv)
			}
		}
	}
	for _, a := range answers {
		for _, ms := range [][]Move{a.Reasons, a.Objections} {
			sort.SliceStable(ms, func(i, j int) bool { return moveRank(ms[i].State) < moveRank(ms[j].State) })
		}
	}
	return answers
}

// unopposed labels the arguments as if nothing objected to the claim itself: such an objection
// defeats every argument that concludes it, and says nothing of what those rest on.
func (r *reading) unopposed(claim string) map[string]Label {
	objects := map[string]bool{}
	for _, c := range r.Conflicts {
		if c.TargetStatementID != "" && r.find(c.TargetStatementID) == claim {
			objects[c.ID] = true
		}
	}
	// The arguments do not depend on the conflicts: only the attacks change.
	var raw []Attack
	for _, a := range r.m.Attacks {
		if !objects[a.ConflictID] {
			raw = append(raw, Attack{From: a.From, To: a.To})
		}
	}
	if len(raw) == len(r.m.Attacks) {
		return r.labels
	}
	return r.m.framework(raw).Grounded()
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
	return slices.Index([]MoveState{Holds, Limits, Undecided, Pending, Defeated}, m)
}

// Positions are what a debate comes down to: the possible answers to its question when it lists
// some, otherwise the main claims, or failing any the claims objected to, that are not there
// only to speak for another of them or against it.
func Positions(s *snapshot.Snapshot) []string {
	if ids := AnswerIDs(s); len(ids) > 0 {
		return ids
	}
	r := read(s)
	among := map[string]bool{}
	for _, id := range MainClaims(s) {
		among[r.find(id)] = true
	}
	if len(among) == 0 {
		for _, cf := range s.Conflicts {
			if live(cf.Status) {
				among[r.find(cf.TargetStatementID)] = true
			}
		}
	}
	var ids []string
	bearing, on := r.bearings(), map[string]map[string]bool{}
	for _, st := range s.Statements {
		if among[st.ID] && st.Kind != "DEF" {
			ids = append(ids, st.ID)
			on[st.ID] = bearing.on(st.ID)
		}
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		return slices.ContainsFunc(ids, func(other string) bool { return on[other][id] && !on[id][other] })
	})
}

// bearings lists, for each claim, those that speak for it or against it.
type bearings map[string][]string

func (b bearings) add(from, to string) {
	if from != "" && to != "" && from != to {
		b[to] = append(b[to], from)
	}
}

// on gathers the claims that bear on one, through any number of others.
func (b bearings) on(id string) map[string]bool {
	seen := map[string]bool{id: true}
	queue := []string{id}
	for len(queue) > 0 {
		next := b[queue[0]]
		queue = queue[1:]
		for _, x := range next {
			if !seen[x] {
				seen[x] = true
				queue = append(queue, x)
			}
		}
	}
	delete(seen, id)
	return seen
}

// unlinked lists the claims to link: those that bear on no other claim, since the claims that
// bear on them would follow.
func (b bearings) unlinked(s *snapshot.Snapshot, find func(string) string, linked map[string]bool) []Unlinked {
	bears := map[string]bool{}
	for _, from := range b {
		for _, x := range from {
			bears[x] = true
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
			if !covered[x] && !linked[x] {
				covered[x] = true
				u.With++
			}
		}
		if st.Kind == "DEF" { // a definition argues for nothing, nor does what disputes it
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
