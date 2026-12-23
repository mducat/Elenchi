package argumentation

import (
	"context"
	"testing"

	"elenchi/internal/snapshot"
)

// c ← inf_c ← {p1}; c ← inf_c2 ← {p2}: two independent arguments for c.
// o1 rebuts c's first argument chain (undercut on inf_c), o2 undercuts inf_c2.
func twoArguments(o1, o2 string) *snapshot.Snapshot {
	st := func(id, kind string) snapshot.Statement { return snapshot.Statement{ID: id, Kind: kind, Status: "UNVERIFIED"} }
	return &snapshot.Snapshot{
		DebateID:   "d",
		Statements: []snapshot.Statement{st("c", "NORM"), st("p1", "FACT"), st("p2", "FACT"), st("o1", "FACT"), st("o2", "FACT"), st("far", "FACT")},
		Inferences: []snapshot.Inference{
			{ID: "inf_c", Scheme: "practical_reasoning", Premises: []string{"p1"}, ConclusionID: "c", Status: "VALIDATED"},
			{ID: "inf_c2", Scheme: "practical_reasoning", Premises: []string{"p2"}, ConclusionID: "c", Status: "VALIDATED"},
		},
		Conflicts: []snapshot.Conflict{
			{ID: "k1", Kind: "UNDERCUT", SourceStatementID: "o1", TargetInferenceID: "inf_c", Status: o1},
			{ID: "k2", Kind: "UNDERCUT", SourceStatementID: "o2", TargetInferenceID: "inf_c2", Status: o2},
		},
		CriticalQuestions: []snapshot.CriticalQuestion{{ID: "q_far", InferenceID: "inf_unrelated", Status: "OPEN"}},
	}
}

func TestWhatIfFindsMinimalSets(t *testing.T) {
	// k2 validated: both arguments are undercut, c is rejected. Refuting either
	// objection is enough; rejecting nothing else is needed.
	r := WhatIf(context.Background(), twoArguments("VALIDATED", "VALIDATED"), "c", SemGrounded, Profile{}, DefaultBudget(), DefaultWhatIf())
	if r.CurrentStatus != "REJECTED" {
		t.Fatalf("current = %s", r.CurrentStatus)
	}
	single := map[string]bool{}
	for _, s := range r.Sets {
		if len(s.Changes) == 1 && s.Changes[0].Type == RefuteObjection {
			single[s.Changes[0].TargetID] = true
			if s.NewStatus != "ACCEPTED" {
				t.Fatalf("refuting one objection should restore c: %+v", s)
			}
		}
		for _, ch := range s.Changes {
			if ch.TargetID == "q_far" {
				t.Fatal("a question on an unrelated argument is not a candidate")
			}
		}
	}
	if !single["k1"] || !single["k2"] {
		t.Fatalf("expected both single refutations: %+v", r.Sets)
	}
	if !r.Complete {
		t.Fatalf("small search should be complete: %+v", r)
	}
}

func TestWhatIfNeedsTwoChanges(t *testing.T) {
	// Both objections only proposed: c stands on two arguments. To bring it down both
	// must fall — no single move is enough, and pairs are found.
	r := WhatIf(context.Background(), twoArguments("PROPOSED", "PROPOSED"), "c", SemGrounded, Profile{}, DefaultBudget(), DefaultWhatIf())
	if r.CurrentStatus != "ACCEPTED" {
		t.Fatalf("current = %s", r.CurrentStatus)
	}
	if len(r.Sets) == 0 {
		t.Fatal("expected pairs of changes")
	}
	upheld := false
	for _, s := range r.Sets {
		if len(s.Changes) != 2 {
			t.Fatalf("no single move changes c: %+v", s)
		}
		for _, ch := range s.Changes {
			if ch.Type == UpholdObjection && ch.TargetID == "k2" {
				upheld = true
			}
		}
	}
	if !upheld {
		t.Fatalf("upholding the proposed objection k2 should appear: %+v", r.Sets)
	}
	r1 := WhatIf(context.Background(), twoArguments("PROPOSED", "PROPOSED"), "c", SemGrounded, Profile{}, DefaultBudget(), WhatIfOptions{MaxChanges: 1, MaxChecks: 100, MaxCandidates: 40, MaxResults: 10})
	if len(r1.Sets) != 0 || !r1.Complete {
		t.Fatalf("with one change at most, nothing changes c: %+v", r1)
	}
}

func TestWhatIfBudget(t *testing.T) {
	r := WhatIf(context.Background(), twoArguments("PROPOSED", "PROPOSED"), "c", SemGrounded, Profile{}, DefaultBudget(), WhatIfOptions{MaxChanges: 2, MaxChecks: 3, MaxCandidates: 40, MaxResults: 10})
	if r.Complete || r.Checked > 3 {
		t.Fatalf("budget not respected: %+v", r)
	}
}
