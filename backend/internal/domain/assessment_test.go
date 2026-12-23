package domain

import "testing"

func TestAggregateVerdicts(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, AssessmentUnassessed},
		{[]string{"SETTLES"}, AssessmentSettled},
		{[]string{"SETTLES", "SETTLES", "SETTLES"}, AssessmentSettled},
		{[]string{"PARTLY", "PARTLY"}, AssessmentPartly},
		{[]string{"DOES_NOT_SETTLE"}, AssessmentNotSettled},
		{[]string{"SETTLES", "DOES_NOT_SETTLE"}, AssessmentDisputed},
		// Volume does not outvote a single dissent (P5).
		{[]string{"SETTLES", "SETTLES", "SETTLES", "SETTLES", "PARTLY"}, AssessmentDisputed},
	}
	for _, c := range cases {
		if got := AggregateVerdicts(c.in); got != c.want {
			t.Errorf("%v → %s, want %s", c.in, got, c.want)
		}
	}
	if StatusForAssessment(AssessmentNotSettled) != "OPEN" || StatusForAssessment(AssessmentDisputed) != "ANSWERED" {
		t.Fatal("only a unanimous 'does not settle' reopens the question")
	}
}
