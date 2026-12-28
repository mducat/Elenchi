package argumentation

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"elenchi/internal/snapshot"
)

func supportOf(t *testing.T, s *snapshot.Snapshot, answer int, refuted ...string) Support {
	t.Helper()
	all, err := Supports(context.Background(), s, refuted)
	if err != nil {
		t.Fatal(err)
	}
	return all[answer]
}

func TestSupports(t *testing.T) {
	s := cityCentre()
	want := Support{ID: "close", Standing: "ACCEPTED",
		Links: []SupportLink{ // neither the argument that waits for a review nor the rejected one
			{"i-health", LinkReason, "health", "close", false, false, "", false},
			{"c-shops", LinkObjection, "shops", "close", false, false, "", false},
			{"i-air", LinkReason, "air", "health", false, false, "", false},
			{"c-survey", LinkObjection, "survey", "shops", false, false, "", false},
		},
		Status:   map[string]string{"close": "ACCEPTED", "health": "ACCEPTED", "air": "ACCEPTED", "shops": "REJECTED", "survey": "ACCEPTED"},
		Pivots:   [][]string{{"health"}, {"air"}, {"survey"}},
		Searched: 1}
	if got := supportOf(t, s, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("close = %+v", got)
	}
	if got := supportOf(t, s, 1); got.Standing != Unargued || got.Links != nil || got.Pivots != nil {
		t.Errorf("an answer nobody spoke of = %+v", got)
	}

	// Supposing the reply refuted brings the objection back; refuting that one too restores the answer.
	got := supportOf(t, s, 0, "survey")
	if got.Standing != "REJECTED" || got.Status["shops"] != "ACCEPTED" || got.Status["health"] != "ACCEPTED" ||
		!reflect.DeepEqual(got.Pivots, [][]string{{"shops"}}) {
		t.Errorf("without the reply = %+v", got)
	}
	if got := supportOf(t, s, 0, "survey", "shops", "unknown"); got.Standing != "ACCEPTED" {
		t.Errorf("without the reply nor the objection = %+v", got)
	}
}

// Two reasons for an answer have to fall together, whether or not a claim between has its own two.
func TestSupportPairs(t *testing.T) {
	s := cityCentre()
	s.Conflicts = nil
	s.Inferences = append(s.Inferences, snapshot.Inference{ID: "i-buses", Premises: []string{"buses"}, ConclusionID: "close", Status: "VALIDATED"})
	got := supportOf(t, s, 0)
	if want := [][]string{{"health", "buses"}, {"buses", "air"}}; !reflect.DeepEqual(got.Pivots, want) || got.Searched != 2 {
		t.Errorf("two reasons: %+v", got)
	}

	s = cityCentre()
	s.Conflicts = nil
	s.Inferences = append(s.Inferences, snapshot.Inference{ID: "i-fumes", Premises: []string{"fines"}, ConclusionID: "health", Status: "VALIDATED"})
	if got = supportOf(t, s, 0); !reflect.DeepEqual(got.Pivots, [][]string{{"health"}}) {
		t.Errorf("a reason that has two reasons still carries the answer: %+v", got.Pivots)
	}
	if got = supportOf(t, s, 0, "air", "fines"); got.Standing != "REJECTED" || got.Status["health"] != "REJECTED" {
		t.Errorf("without its two reasons, it falls and the answer with it: %+v", got)
	}

	s.Inferences = append(s.Inferences,
		snapshot.Inference{ID: "i-buses", Premises: []string{"buses"}, ConclusionID: "close", Status: "VALIDATED"},
		snapshot.Inference{ID: "i-shops", Premises: []string{"shops"}, ConclusionID: "close", Status: "VALIDATED"})
	if got = supportOf(t, s, 0); got.Pivots != nil || got.Searched != 2 {
		t.Errorf("three reasons: %+v", got)
	}
}

func TestSupportUndercut(t *testing.T) {
	s := cityCentre()
	s.Inferences[0].Premises = []string{"health", "parking"} // both are needed
	s.Conflicts = []snapshot.Conflict{{ID: "c-buses", Kind: "UNDERCUT", SourceStatementID: "buses", TargetInferenceID: "i-health", Status: "VALIDATED"}}
	got := supportOf(t, s, 0)
	if got.Standing != "REJECTED" || got.Status["health"] != "ACCEPTED" || !reflect.DeepEqual(got.Pivots, [][]string{{"buses"}}) {
		t.Errorf("the reasoning is objected to, not the claim: %+v", got)
	}
	if want := (SupportLink{"c-buses", LinkUndercut, "buses", "health", false, false, "", false}); !slices.Contains(got.Links, want) {
		t.Errorf("links = %+v", got.Links)
	}
	if got = supportOf(t, s, 0, "buses"); got.Standing != "ACCEPTED" || len(got.Pivots) != 3 { // air as well
		t.Errorf("each premise carries the argument: %+v", got)
	}
}

// Claims that dispute or back each other in a circle.
func TestSupportCircles(t *testing.T) {
	s := cityCentre()
	s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "c-back", Kind: "REBUT", SourceStatementID: "shops", TargetStatementID: "survey", Status: "VALIDATED"})
	got := supportOf(t, s, 0)
	if got.Standing != "UNDECIDED" || !reflect.DeepEqual(got.Pivots, [][]string{{"shops"}}) {
		t.Errorf("an objection and its reply against each other: %+v", got)
	}
	s.Inferences[1].Premises = []string{"close"}
	if got = supportOf(t, s, 0); len(got.Links) != 5 {
		t.Errorf("an answer that backs its own reason: %+v", got.Links)
	}
}

// What a reason takes for granted carries the answer as the reason does.
func TestSupportAssumed(t *testing.T) {
	s := cityCentre()
	s.Conflicts = nil
	for i := range s.Inferences {
		if s.Inferences[i].ID == "i-health" {
			s.Inferences[i].Premises = []string{"buses", "health"}
			s.Inferences[i].Assumed = []string{"buses"}
		}
	}
	got := supportOf(t, s, 0)
	if want := []SupportLink{{"i-health", LinkReason, "health", "close", false, false, "", false}, {"i-health", LinkReason, "buses", "close", true, false, "", false}}; !reflect.DeepEqual(got.Links[:2], want) {
		t.Errorf("links = %+v", got.Links)
	}
	if want := [][]string{{"health"}, {"buses"}, {"air"}}; !reflect.DeepEqual(got.Pivots, want) {
		t.Errorf("pivots = %v", got.Pivots)
	}
}
