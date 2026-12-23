package argumentation

// Value-based argumentation (Bench-Capon, §7.4). An attack A -> B succeeds as a
// defeat unless B promotes a value that the selected profile strictly prefers to
// every value promoted by A. Attacks from, or against, arguments without a ranked
// value always succeed: value priorities never override value-neutral objections.
//
// A profile is a parameter of a simulation, not a property of a person (ADR-005).

// Profile ranks values, most preferred first.
type Profile struct {
	ID         string
	Priorities []string
}

func (p Profile) rank() map[string]int {
	r := make(map[string]int, len(p.Priorities))
	for i, v := range p.Priorities {
		if _, dup := r[v]; !dup {
			r[v] = i
		}
	}
	return r
}

// AttackOutcome records why an attack did or did not become a defeat.
type AttackOutcome struct {
	Attack
	Defeat bool   `json:"defeat"`
	Reason string `json:"reason"`
}

// ApplyValuePreferences returns the subset of attacks that succeed under the profile,
// plus an explanation for each attack. With an empty profile every attack succeeds.
func ApplyValuePreferences(attacks []Attack, values map[string][]string, p Profile) ([]Attack, []AttackOutcome) {
	rank := p.rank()
	best := func(arg string) (int, string, bool) {
		bestRank, bestVal, found := 0, "", false
		for _, v := range values[arg] {
			if r, ok := rank[v]; ok && (!found || r < bestRank) {
				bestRank, bestVal, found = r, v, true
			}
		}
		return bestRank, bestVal, found
	}
	var defeats []Attack
	outcomes := make([]AttackOutcome, 0, len(attacks))
	for _, at := range attacks {
		rt, vt, okT := best(at.To)
		if !okT {
			defeats = append(defeats, at)
			outcomes = append(outcomes, AttackOutcome{at, true, "target promotes no ranked value"})
			continue
		}
		rf, vf, okF := best(at.From)
		if !okF {
			// Value-neutral attacks (typically empirical objections) are never
			// overridden by value priorities: values do not settle facts (P4).
			defeats = append(defeats, at)
			outcomes = append(outcomes, AttackOutcome{at, true, "attacker promotes no ranked value (value-neutral attack)"})
			continue
		}
		if rt >= rf {
			defeats = append(defeats, at)
			outcomes = append(outcomes, AttackOutcome{at, true, "attacker value '" + vf + "' is not less preferred than '" + vt + "'"})
			continue
		}
		outcomes = append(outcomes, AttackOutcome{at, false, "profile prefers '" + vt + "' over '" + vf + "'"})
	}
	return defeats, outcomes
}
