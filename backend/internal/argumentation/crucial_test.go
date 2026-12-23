package argumentation

import (
	"context"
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
