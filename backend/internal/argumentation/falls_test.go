package argumentation

import (
	"reflect"
	"testing"

	"elenchi/internal/snapshot"
)

func TestWhatBringsAnAnswerDown(t *testing.T) {
	falls := func(s *snapshot.Snapshot, want ...Fall) {
		t.Helper()
		if got := Falls(s); !reflect.DeepEqual(got, want) {
			t.Errorf("falls = %+v, want %+v", got, want)
		}
	}
	// Its only reason is refuted.
	falls(disputed("DOUBT", ""), Fall{"close", []string{"detour"}})
	falls(disputed("LIMIT", ""))
	falls(disputed("CONTRADICTION", "LIMIT"))

	// An objection to the answer itself comes before those to its reasons.
	s := disputed("CONTRADICTION", "")
	s.Statements = append(s.Statements, snapshot.Statement{ID: "shops", CanonicalID: "shops", Kind: "FACT", Text: "shops"})
	s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "a", Kind: "REBUT", SourceStatementID: "shops", TargetStatementID: "close", Status: "VALIDATED"})
	falls(s, Fall{"close", []string{"shops"}})
	s.Conflicts[1].Status = "PROPOSED"
	falls(s, Fall{"close", []string{"detour"}})

	// What the reason takes for granted falls with its own objections.
	s = disputed("CONTRADICTION", "")
	s.Statements = append(s.Statements, snapshot.Statement{ID: "wind", CanonicalID: "wind", Kind: "FACT", Text: "wind"})
	s.Inferences[0].Premises, s.Inferences[0].Assumed = append(s.Inferences[0].Premises, "wind"), []string{"wind"}
	s.Conflicts[0].TargetStatementID = "wind"
	falls(s, Fall{"close", []string{"detour"}})
}
