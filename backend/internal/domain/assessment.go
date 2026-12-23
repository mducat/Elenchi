package domain

// Answer assessment (§4.1, §8.2): whether an answer *settles* a critical question is
// a peer judgement, distinct from the question merely being "answered".
//
// Aggregation reflects agreement, never volume (P5): ten identical verdicts weigh
// the same as one; any disagreement makes the answer DISPUTED.
const (
	AssessmentUnassessed = "UNASSESSED"
	AssessmentSettled    = "SETTLED"
	AssessmentPartly     = "PARTLY_SETTLED"
	AssessmentNotSettled = "NOT_SETTLED"
	AssessmentDisputed   = "DISPUTED"
)

// AggregateVerdicts maps the verdicts on one answer (SETTLES | PARTLY |
// DOES_NOT_SETTLE) to the question's assessment.
func AggregateVerdicts(verdicts []string) string {
	if len(verdicts) == 0 {
		return AssessmentUnassessed
	}
	first := verdicts[0]
	for _, v := range verdicts[1:] {
		if v != first {
			return AssessmentDisputed
		}
	}
	switch first {
	case "SETTLES":
		return AssessmentSettled
	case "PARTLY":
		return AssessmentPartly
	default:
		return AssessmentNotSettled
	}
}

// StatusForAssessment: an answer judged not to settle the question reopens it, so a
// better answer can be given; otherwise the question stays ANSWERED.
func StatusForAssessment(assessment string) string {
	if assessment == AssessmentNotSettled {
		return "OPEN"
	}
	return "ANSWERED"
}
