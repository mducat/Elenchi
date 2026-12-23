package argumentation

import (
	"context"
	"sort"

	"elenchi/internal/snapshot"
)

// Crucial questions (§11.2). An open critical question matters as much as what would
// change if it were answered against the argument it targets. That is simulated by
// adding one validated, unattacked undercut on the argument and re-running the grounded
// semantics (polynomial): the statements whose status changes are what hangs on the
// question. Questions that change nothing — because the argument is already defeated,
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
	base := groundedStatuses(s)

	infs := map[string]snapshot.Inference{}
	usedBy := map[string][]snapshot.Inference{} // statement -> live inferences using it as a premise
	premise := map[string]bool{}
	for _, inf := range s.Inferences {
		if inf.Status == "REJECTED" || inf.Status == "RETRACTED" {
			continue
		}
		infs[inf.ID] = inf
		for _, p := range inf.Premises {
			usedBy[p] = append(usedBy[p], inf)
			premise[p] = true
		}
	}
	main := map[string]bool{} // conclusions not used as a premise: the debate's main claims
	for _, inf := range infs {
		if !premise[inf.ConclusionID] {
			main[inf.ConclusionID] = true
		}
	}

	out := []Crucial{}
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
		c := Crucial{QuestionID: q.ID, InferenceID: inf.ID, ConclusionID: inf.ConclusionID, WouldChange: []string{},
			Dependents: dependents(inf.ConclusionID, usedBy)}

		alt := *s
		sim := "crucial-sim:" + q.ID
		alt.Statements = append(append([]snapshot.Statement{}, s.Statements...), snapshot.Statement{ID: sim, Kind: "FACT", Status: "UNVERIFIED"})
		alt.Conflicts = append(append([]snapshot.Conflict{}, s.Conflicts...), snapshot.Conflict{
			ID: sim, Kind: "UNDERCUT", SourceStatementID: sim, TargetInferenceID: inf.ID, Status: "VALIDATED"})
		after := groundedStatuses(&alt)
		for _, st := range s.Statements {
			if after[st.ID] != base[st.ID] {
				c.WouldChange = append(c.WouldChange, st.ID)
				c.AffectsMainClaim = c.AffectsMainClaim || main[st.ID]
			}
		}
		sort.Strings(c.WouldChange)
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

// groundedStatuses is the statement-level grounded status, without value preferences
// (a question's weight should not depend on whose priorities are selected).
func groundedStatuses(s *snapshot.Snapshot) map[string]string {
	m := Build(s)
	raw := make([]Attack, 0, len(m.Attacks))
	for _, a := range m.Attacks {
		raw = append(raw, Attack{From: a.From, To: a.To})
	}
	f := m.framework(raw)
	out := map[string]string{}
	for _, r := range statementStatuses(s, m, f.Grounded(), nil, SemGrounded, true) {
		out[r.StatementID] = r.Status
	}
	return out
}

// GroundedStatuses is the statement-level grounded status of a snapshot, without value
// preferences: the reference reading shown while people work on a debate.
func GroundedStatuses(s *snapshot.Snapshot) map[string]string { return groundedStatuses(s) }

// MainClaims are the conclusions of live arguments that no live argument uses as a
// premise: what the debate is ultimately about.
func MainClaims(s *snapshot.Snapshot) []string {
	premise := map[string]bool{}
	concl := map[string]bool{}
	for _, inf := range s.Inferences {
		if inf.Status == "REJECTED" || inf.Status == "RETRACTED" {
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
