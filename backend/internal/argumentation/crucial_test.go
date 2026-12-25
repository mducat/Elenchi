package argumentation

import (
	"context"
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"elenchi/internal/snapshot"
)

func TestCrucialQuestionsRankWhatWouldChange(t *testing.T) {
	// The Swedish argument (undercut only proposed: it stands) now also supports a main
	// claim n1; a second, independent argument concludes x with its own open question.
	s := swedish("PROPOSED")
	s.Statements = append(s.Statements,
		snapshot.Statement{ID: "n1", Kind: "NORM", Status: "UNVERIFIED"},
		snapshot.Statement{ID: "y", Kind: "FACT", Status: "UNVERIFIED"},
		snapshot.Statement{ID: "x", Kind: "FACT", Status: "UNVERIFIED"},
		snapshot.Statement{ID: "x2", Kind: "FACT", Status: "UNVERIFIED"})
	s.Inferences = append(s.Inferences,
		snapshot.Inference{ID: "inf_n1", Scheme: "practical_reasoning", Premises: []string{"s5"}, ConclusionID: "n1", Status: "VALIDATED"},
		// x has two derivations: one question on one of them changes nothing.
		snapshot.Inference{ID: "inf_x", Scheme: "sign", Premises: []string{"y"}, ConclusionID: "x", Status: "VALIDATED"},
		snapshot.Inference{ID: "inf_x2", Scheme: "sign", Premises: []string{"x2"}, ConclusionID: "x", Status: "VALIDATED"})
	s.CriticalQuestions = append(s.CriticalQuestions,
		snapshot.CriticalQuestion{ID: "cq_x", InferenceID: "inf_x", Status: "OPEN"},
		snapshot.CriticalQuestion{ID: "cq_done", InferenceID: "inf_s5", Status: "ANSWERED"})

	got, err := CrucialQuestions(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 { // cq1, cq2 (on inf_s5) and cq_x; the answered one is not listed
		t.Fatalf("got %d questions: %+v", len(got), got)
	}
	top := got[0]
	if top.InferenceID != "inf_s5" || !top.AffectsMainClaim || top.Dependents != 2 {
		t.Fatalf("top = %+v", top)
	}
	if len(top.WouldChange) != 2 || top.WouldChange[0] != "n1" || top.WouldChange[1] != "s5" {
		t.Fatalf("a negative answer should change s5 and the main claim n1 resting on it: %v", top.WouldChange)
	}
	last := got[2]
	if last.QuestionID != "cq_x" || len(last.WouldChange) != 0 || last.AffectsMainClaim {
		t.Fatalf("a question on one of two derivations changes nothing and ranks last: %+v", last)
	}
}

// What a question is worth is, by definition, what one validated and unattacked undercut on its
// argument would change.
func TestCrucialQuestionsMatchTheUndercut(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	changed := 0
	for trial := 0; trial < 1000; trial++ {
		s := &snapshot.Snapshot{}
		n := 3 + rng.Intn(8)
		any := func() string { return fmt.Sprintf("s%d", rng.Intn(n)) }
		for i := 0; i < n; i++ {
			s.Statements = append(s.Statements, snapshot.Statement{ID: fmt.Sprintf("s%d", i), Kind: "FACT", Status: "UNVERIFIED"})
		}
		for i := 0; i < 6; i++ {
			id := fmt.Sprintf("i%d", i)
			s.Inferences = append(s.Inferences, snapshot.Inference{ID: id, Premises: []string{any(), any()}, ConclusionID: any(),
				Status: []string{"VALIDATED", "VALIDATED", "PROPOSED"}[rng.Intn(3)]})
			s.CriticalQuestions = append(s.CriticalQuestions, snapshot.CriticalQuestion{ID: "q" + id, InferenceID: id, Status: "OPEN"})
		}
		for i := 0; i < rng.Intn(5); i++ {
			s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: fmt.Sprintf("c%d", i), Kind: "REBUT",
				SourceStatementID: any(), TargetStatementID: any(), Status: "VALIDATED"})
		}
		if rng.Intn(3) == 0 {
			s.Relations = append(s.Relations, snapshot.Relation{Kind: "DUPLICATE_OF", FromID: any(), ToID: any()})
		}
		before := GroundedStatuses(s)
		got, err := CrucialQuestions(context.Background(), s)
		if err != nil || len(got) != 6 {
			t.Fatalf("%d questions, %v", len(got), err)
		}
		for _, q := range got {
			alt := *s
			alt.Statements = append(slices.Clone(s.Statements), snapshot.Statement{ID: "sim", Kind: "FACT", Status: "UNVERIFIED"})
			alt.Conflicts = append(slices.Clone(s.Conflicts), snapshot.Conflict{ID: "sim", Kind: "UNDERCUT",
				SourceStatementID: "sim", TargetInferenceID: q.InferenceID, Status: "VALIDATED"})
			after := GroundedStatuses(&alt)
			want := []string{}
			for _, st := range s.Statements {
				if before[st.ID] != after[st.ID] {
					want = append(want, st.ID)
				}
			}
			if !slices.Equal(q.WouldChange, want) {
				t.Fatalf("trial %d: %s would change %v, want %v in %+v", trial, q.QuestionID, q.WouldChange, want, s)
			}
			changed += len(want)
		}
	}
	if changed == 0 {
		t.Fatal("no question changes anything: the test shows nothing")
	}
}
