package argumentation

import (
	"context"
	"sort"

	"elenchi/internal/snapshot"
)

// Crucial questions (§11.2). An open critical question matters as much as what would
// change if it were answered against the argument it targets. That is simulated by
// defeating the argument and those built on it, as one validated, unattacked undercut
// would, and re-running the grounded semantics (polynomial): the statements whose status changes are what hangs on the
// question, the same for every question on one argument. Questions that change nothing — because the argument is already defeated,
// not yet validated, or backed by another derivation — rank last.

// Crucial describes one open question and what depends on it.
type Crucial struct {
	QuestionID       string   `json:"question_id"`
	InferenceID      string   `json:"inference_id"`
	ConclusionID     string   `json:"conclusion_id"`
	WouldChange      []string `json:"would_change"`
	AffectsMainClaim bool     `json:"affects_main_claim"`
	Dependents       int      `json:"dependents"`
}

// CrucialQuestions ranks the open critical questions of a snapshot, most crucial first.
func CrucialQuestions(ctx context.Context, s *snapshot.Snapshot) ([]Crucial, error) {
	m := Build(s)
	f := m.framework(m.raw())
	resting := make([][]int, len(s.Statements)) // statement -> its arguments
	for i, st := range s.Statements {
		for _, a := range m.argsByConclusion[st.ID] {
			resting[i] = append(resting[i], f.index[a])
		}
	}
	status := func(labels []Label, statement int) string {
		return groundedStatus(resting[statement], func(arg int) Label { return labels[arg] })
	}
	base := f.groundedWithout(nil)

	infs := map[string]snapshot.Inference{}
	usedBy := map[string][]snapshot.Inference{} // statement -> live inferences using it as a premise
	for _, inf := range s.Inferences {
		if !live(inf.Status) {
			continue
		}
		infs[inf.ID] = inf
		for _, p := range inf.Premises {
			usedBy[p] = append(usedBy[p], inf)
		}
	}
	main := map[string]bool{}
	for _, id := range MainClaims(s) {
		main[id] = true
	}

	// simulate tells what a question on an argument is worth.
	simulate := func(inf snapshot.Inference) Crucial {
		c := Crucial{InferenceID: inf.ID, ConclusionID: inf.ConclusionID, WouldChange: []string{},
			Dependents: dependents(inf.ConclusionID, usedBy)}
		id := inferenceArg(inf.ID)
		arg, ok := m.Arguments[id]
		if !ok { // not validated: it carries nothing yet
			return c
		}
		defeated := []int{f.index[id]}
		for _, a := range m.superArgs(arg.ConclusionID, map[string]bool{id: true}) {
			defeated = append(defeated, f.index[a])
		}
		after := f.groundedWithout(defeated)
		for i, st := range s.Statements {
			if status(after, i) != status(base, i) {
				c.WouldChange = append(c.WouldChange, st.ID)
				c.AffectsMainClaim = c.AffectsMainClaim || main[st.ID]
			}
		}
		sort.Strings(c.WouldChange)
		return c
	}

	out := []Crucial{}
	simulated := map[string]Crucial{}
	for _, q := range s.CriticalQuestions {
		if q.Status != "OPEN" || q.InferenceID == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		inf, ok := infs[q.InferenceID]
		if !ok {
			continue
		}
		c, done := simulated[inf.ID]
		if !done {
			c = simulate(inf)
			simulated[inf.ID] = c
		}
		c.QuestionID = q.ID
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.AffectsMainClaim != b.AffectsMainClaim {
			return a.AffectsMainClaim
		}
		if len(a.WouldChange) != len(b.WouldChange) {
			return len(a.WouldChange) > len(b.WouldChange)
		}
		if a.Dependents != b.Dependents {
			return a.Dependents > b.Dependents
		}
		// Questions on the same argument weigh the same: keep them together.
		if a.InferenceID != b.InferenceID {
			return a.InferenceID < b.InferenceID
		}
		return a.QuestionID < b.QuestionID
	})
	return out, nil
}

// dependents counts the statements resting on a conclusion: itself and every
// conclusion reached from it through other arguments.
func dependents(conclusion string, usedBy map[string][]snapshot.Inference) int {
	seen := map[string]bool{conclusion: true}
	queue := []string{conclusion}
	for len(queue) > 0 {
		st := queue[0]
		queue = queue[1:]
		for _, inf := range usedBy[st] {
			if !seen[inf.ConclusionID] {
				seen[inf.ConclusionID] = true
				queue = append(queue, inf.ConclusionID)
			}
		}
	}
	return len(seen)
}

// raw lists the attacks of a mapping, every one succeeding.
func (m *Mapping) raw() []Attack {
	raw := make([]Attack, 0, len(m.Attacks))
	for _, a := range m.Attacks {
		raw = append(raw, Attack{From: a.From, To: a.To})
	}
	return raw
}

// statuses is the statement-level grounded status under a labelling.
func (m *Mapping) statuses(s *snapshot.Snapshot, grounded map[string]Label) map[string]string {
	out := map[string]string{}
	for _, st := range s.Statements {
		out[st.ID] = groundedStatus(m.argsByConclusion[st.ID], func(a string) Label { return grounded[a] })
	}
	return out
}

// grounded labels the arguments with every attack succeeding.
func (m *Mapping) grounded() map[string]Label { return m.framework(m.raw()).Grounded() }

// GroundedStatuses is the statement-level grounded status of a snapshot, without value
// preferences: the reference reading shown while people work on a debate. An answer that is
// Unargued is NOT_EVALUATED.
func GroundedStatuses(s *snapshot.Snapshot) map[string]string {
	m := Build(s)
	out := m.statuses(s, m.grounded())
	for _, id := range AnswerIDs(s) {
		if m.unargued(id, out[id]) {
			out[id] = "NOT_EVALUATED"
		}
	}
	return out
}

// MainClaims are what the debate is ultimately about: the possible answers to its question
// when it lists some, in order, otherwise the conclusions of live arguments that no live
// argument uses as a premise.
func MainClaims(s *snapshot.Snapshot) []string {
	if ids := AnswerIDs(s); len(ids) > 0 {
		return ids
	}
	premise := map[string]bool{}
	concl := map[string]bool{}
	for _, inf := range s.Inferences {
		if !live(inf.Status) {
			continue
		}
		concl[inf.ConclusionID] = true
		for _, p := range inf.Premises {
			premise[p] = true
		}
	}
	out := []string{}
	for _, st := range s.Statements {
		if concl[st.ID] && !premise[st.ID] {
			out = append(out, st.ID)
		}
	}
	sort.Strings(out)
	return out
}
