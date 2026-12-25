// Package domain holds shared domain vocabulary: statement kinds, the versioned
// argumentation-scheme catalog with its critical questions, and domain event names.
package domain

import "sort"

// StatementKinds are the controlled statement types (§4.1, P1).
var StatementKinds = []string{"FACT", "NORM", "DEF", "QUAL", "MODAL"}

// ValidKind reports whether k is a controlled statement kind.
func ValidKind(k string) bool {
	for _, v := range StatementKinds {
		if v == k {
			return true
		}
	}
	return false
}

// CatalogVersion identifies the scheme catalog used for a snapshot.
const CatalogVersion = "schemes-2026.12-1"

// CriticalQuestionTemplate is an approved, versioned critical question (§6.1 step 7).
type CriticalQuestionTemplate struct {
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
	// Target is what a negative answer would attack (§2.3).
	Target string `json:"target"` // PREMISE | INFERENCE | CONCLUSION
}

// Scheme is a Walton-style (or internal) reasoning pattern.
type Scheme struct {
	ID          string                     `json:"id"`
	Version     string                     `json:"version"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Premises    []string                   `json:"premise_roles"`
	Questions   []CriticalQuestionTemplate `json:"critical_questions"`
}

// Catalog is the initial scheme catalog. Open question 13.4 #1: governance of its
// evolution is undecided; changes must bump Version and CatalogVersion.
var Catalog = map[string]Scheme{
	"causal_reasoning": {
		ID: "causal_reasoning", Version: "1", Name: "Argument from cause to effect",
		Description: "Generally, if A occurs then B will (might) occur; A occurred; so B.",
		Premises:    []string{"CAUSE", "OBSERVED_EFFECT"},
		Questions: []CriticalQuestionTemplate{
			{"cr_counterfactual", "What would the outcome have been without the cause (counterfactual)?", "INFERENCE"},
			{"cr_alternatives", "Which other causes or confounders could explain the effect?", "INFERENCE"},
			{"cr_strength", "How strong is the causal generalization, and is it supported by evidence?", "INFERENCE"},
			{"cr_timing", "Does the cause precede the effect within the stated period?", "PREMISE"},
		},
	},
	"correlation_to_cause": {
		ID: "correlation_to_cause", Version: "1", Name: "Argument from correlation to cause",
		Description: "A and B are correlated; therefore A causes B.",
		Premises:    []string{"CORRELATION"},
		Questions: []CriticalQuestionTemplate{
			{"cc_real", "Is there really a correlation, measured consistently over the stated period?", "PREMISE"},
			{"cc_chance", "Could the correlation be due to chance or selection?", "INFERENCE"},
			{"cc_third", "Could a third factor be causing both?", "INFERENCE"},
			{"cc_direction", "Could it be the other way round — the effect causing the cause?", "INFERENCE"},
		},
	},
	"consequences": {
		ID: "consequences", Version: "1", Name: "Argument from consequences",
		Description: "If A is brought about, good (bad) consequences will plausibly occur; so A should (not) be brought about.",
		Premises:    []string{"CONSEQUENCE"},
		Questions: []CriticalQuestionTemplate{
			{"co_likely", "How likely are the stated consequences?", "PREMISE"},
			{"co_evidence", "What evidence supports the claim that these consequences will occur?", "PREMISE"},
			{"co_opposite", "Are there consequences of the opposite value that should be weighed?", "CONCLUSION"},
			{"co_distribution", "Who bears the costs and who receives the benefits?", "CONCLUSION"},
		},
	},
	"practical_reasoning": {
		ID: "practical_reasoning", Version: "1", Name: "Practical reasoning (value-based)",
		Description: "In circumstances C, doing action A achieves goal G, which promotes value V; so A should be done.",
		Premises:    []string{"CIRCUMSTANCES", "ACTION_ACHIEVES_GOAL", "GOAL_PROMOTES_VALUE"},
		Questions: []CriticalQuestionTemplate{
			{"pr_alternatives", "Are there alternative actions that achieve the same goal?", "CONCLUSION"},
			{"pr_side_effects", "Does the action have side effects that demote other values?", "CONCLUSION"},
			{"pr_circumstances", "Are the stated circumstances true?", "PREMISE"},
			{"pr_value", "Is the value actually promoted, and is it shared?", "PREMISE"},
		},
	},
	"expert_opinion": {
		ID: "expert_opinion", Version: "1", Name: "Argument from expert opinion",
		Description: "E is an expert in domain D; E asserts A; so A.",
		Premises:    []string{"EXPERTISE", "ASSERTION"},
		Questions: []CriticalQuestionTemplate{
			{"ex_expertise", "How credible is the cited expert?", "PREMISE"},
			{"ex_field", "Is the expert competent in the field of this claim?", "PREMISE"},
			{"ex_said", "What exactly did the expert say (an exact quote)?", "PREMISE"},
			{"ex_reliable", "Is the expert reliable and free of conflicts of interest?", "PREMISE"},
			{"ex_consistent", "Do other experts agree?", "INFERENCE"},
			{"ex_evidence", "Does the expert's statement rest on evidence?", "INFERENCE"},
		},
	},
	"analogy": {
		ID: "analogy", Version: "1", Name: "Argument from analogy",
		Description: "Case C1 is similar to C2; A holds in C1; so A holds in C2.",
		Premises:    []string{"SIMILARITY", "SOURCE_CASE"},
		Questions: []CriticalQuestionTemplate{
			{"an_differences", "Are there relevant differences between the two cases?", "INFERENCE"},
			{"an_holds", "Is it actually true in the case used for comparison?", "PREMISE"},
			{"an_counter", "Is there a similar case where it does not hold?", "INFERENCE"},
		},
	},
	"definition": {
		ID: "definition", Version: "1", Name: "Argument from definition",
		Description: "Taken in this sense, X has property P; so what is said of X follows from what the word means.",
		Premises:    []string{"DEFINITION"},
		Questions: []CriticalQuestionTemplate{
			{"df_sense", "Is this the sense in which the word is taken in the rest of the debate?", "PREMISE"},
			{"df_follows", "Does it follow from the definition alone, or from something that is not said?", "INFERENCE"},
			{"df_other", "Would the conclusion still hold with another definition of the word?", "CONCLUSION"},
		},
	},
	"sign": {
		ID: "sign", Version: "1", Name: "Argument from sign",
		Description: "Finding B is generally a sign of A; B is found; so A.",
		Premises:    []string{"SIGN"},
		Questions: []CriticalQuestionTemplate{
			{"si_strength", "How strong is the correlation between the sign and what it signifies?", "INFERENCE"},
			{"si_other", "Are there other events that would more reliably account for the sign?", "INFERENCE"},
		},
	},
}

// SchemeIDs returns catalog ids in a stable order.
func SchemeIDs() []string {
	ids := make([]string, 0, len(Catalog))
	for id := range Catalog {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
