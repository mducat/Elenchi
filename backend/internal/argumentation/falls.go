package argumentation

import (
	"slices"

	"elenchi/internal/snapshot"
)

// Fall is an answer that does not hold as things stand, with the claims whose objections nothing holds off and that bring it
// down: those made to it or, when there are none, those made to the reasons that it no longer has.
type Fall struct {
	Answer string
	By     []string
}

// Falls lists the possible answers that do not hold, in the order of the debate.
func Falls(s *snapshot.Snapshot) []Fall {
	r := read(s)
	status := func(id string) string {
		return groundedStatus(r.m.argsByConclusion[id], func(a string) Label { return r.labels[a] })
	}
	var out []Fall
	for _, id := range AnswerIDs(s) {
		if status(id) != "REJECTED" {
			continue
		}
		f := Fall{Answer: id}
		seen := map[string]bool{}
		var blame func(string)
		blame = func(id string) {
			if seen[id] {
				return
			}
			seen[id] = true
			found := false
			against := func(aims func(snapshot.Conflict) bool) {
				for _, cf := range r.Conflicts {
					if !counts(cf) || !aims(cf) {
						continue
					}
					if mv := r.objection(cf); mv.State == Holds && len(mv.Claims) > 0 {
						found = true
						if !slices.Contains(f.By, mv.Claims[0]) {
							f.By = append(f.By, mv.Claims[0])
						}
					}
				}
			}
			against(func(cf snapshot.Conflict) bool {
				return cf.TargetStatementID != "" && r.find(cf.TargetStatementID) == id
			})
			if found {
				return
			}
			for _, inf := range r.Inferences {
				if inf.Status != "VALIDATED" || r.conclusion[inf.ID] != id {
					continue
				}
				against(func(cf snapshot.Conflict) bool { return cf.TargetInferenceID == inf.ID })
				for _, p := range r.reason(inf).Claims {
					if status(p) == "REJECTED" {
						blame(p)
					}
				}
			}
		}
		blame(id)
		out = append(out, f)
	}
	return out
}
