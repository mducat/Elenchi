package argumentation

import (
	"context"
	"reflect"
	"testing"

	"elenchi/internal/snapshot"
)

// cityCentre is a debate with two possible answers, "close" and "charge", and two claims
// linked to neither.
func cityCentre() *snapshot.Snapshot {
	st := func(id, kind string) snapshot.Statement {
		return snapshot.Statement{ID: id, Kind: kind, Status: "UNVERIFIED"}
	}
	inf := func(id, premise, conclusion, status string) snapshot.Inference {
		return snapshot.Inference{ID: id, Scheme: "consequences", Premises: []string{premise}, ConclusionID: conclusion, Status: status}
	}
	return &snapshot.Snapshot{
		Answers: []string{"close", "charge"},
		Statements: []snapshot.Statement{
			st("close", "NORM"), st("charge", "NORM"), st("health", "FACT"), st("air", "FACT"), st("shops", "FACT"),
			st("survey", "FACT"), st("buses", "FACT"), st("parking", "FACT"), st("fines", "FACT"), st("centre", "DEF"),
		},
		Inferences: []snapshot.Inference{
			inf("i-health", "health", "close", "VALIDATED"),
			inf("i-air", "air", "health", "VALIDATED"),
			inf("i-parking", "parking", "buses", "PROPOSED"), // linked to nothing, with "buses" at its head
			inf("i-gone", "fines", "close", "REJECTED"),
		},
		Conflicts: []snapshot.Conflict{
			{ID: "c-shops", Kind: "REBUT", SourceStatementID: "shops", TargetStatementID: "close", Status: "VALIDATED"},
			{ID: "c-survey", Kind: "REBUT", SourceStatementID: "survey", TargetStatementID: "shops", Status: "VALIDATED"},
		},
	}
}

func TestReadAnswers(t *testing.T) {
	answers, unlinked := ReadAnswers(cityCentre())
	want := []Answer{
		{ID: "close", Standing: "ACCEPTED", // the survey answers the objection about shops
			Reasons:    []Move{{ID: "i-health", Claims: []string{"health"}, State: Holds}},
			Objections: []Move{{ID: "c-shops", Claims: []string{"shops"}, State: Defeated}}},
		{ID: "charge", Standing: Unargued},
	}
	if !reflect.DeepEqual(answers, want) {
		t.Errorf("answers = %+v", answers)
	}
	// The definition argues for nothing; a rejected argument links nothing.
	if want := []Unlinked{{"buses", 1}, {"fines", 0}}; !reflect.DeepEqual(unlinked, want) {
		t.Errorf("unlinked = %+v", unlinked)
	}
	s := cityCentre()
	s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "c-centre", Kind: "REBUT", SourceStatementID: "fines", TargetStatementID: "centre", Status: "VALIDATED"})
	if _, unlinked := ReadAnswers(s); len(unlinked) != 1 {
		t.Errorf("with a claim that disputes the definition: %+v", unlinked)
	}
}

func TestAnswerStandings(t *testing.T) {
	s := cityCentre()
	s.Conflicts = append(s.Conflicts,
		snapshot.Conflict{ID: "c-fines", Kind: "REBUT", SourceStatementID: "fines", TargetStatementID: "charge", Status: "VALIDATED"},
		snapshot.Conflict{ID: "c-buses", Kind: "UNDERCUT", SourceStatementID: "buses", TargetInferenceID: "i-health", Status: "VALIDATED"})
	answers, unlinked := ReadAnswers(s)
	if a := answers[0]; a.Standing != "REJECTED" || a.Reasons[0].State != Defeated {
		t.Errorf("an objection to its only reasoning goes against the answer: %+v", a)
	}
	if a := answers[1]; a.Standing != "REJECTED" || len(a.Reasons) != 0 || a.Objections[0].State != Holds {
		t.Errorf("an answer with an objection and no argument does not hold: %+v", a)
	}
	if len(unlinked) != 0 {
		t.Errorf("unlinked = %+v", unlinked)
	}

	// An objection to the answer itself says nothing of its reasons.
	s = cityCentre()
	s.Conflicts[1].Status = "REJECTED"
	answers, _ = ReadAnswers(s)
	if a := answers[0]; a.Standing != "REJECTED" || a.Reasons[0].State != Holds || a.Objections[0].State != Holds {
		t.Errorf("with an objection that holds: %+v", a)
	}

	s = cityCentre()
	s.Inferences[0].Status = "PROPOSED"
	answers, unlinked = ReadAnswers(s)
	if a := answers[0]; a.Standing != Unargued || a.Reasons[0].State != Pending || len(unlinked) != 2 {
		t.Errorf("a proposed argument links its claims and does not count yet: %+v", a)
	}
}

func TestStatusesOfAnswers(t *testing.T) {
	s := cityCentre()
	got := GroundedStatuses(s)
	if got["close"] != "ACCEPTED" || got["charge"] != "NOT_EVALUATED" || got["buses"] != "ACCEPTED" {
		t.Errorf("an answer without arguments must not read as a result: %v", got)
	}
	s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "c-buses", Kind: "REBUT", SourceStatementID: "buses", TargetStatementID: "charge", Status: "VALIDATED"})
	if got := GroundedStatuses(s); got["charge"] != "REJECTED" {
		t.Errorf("an answer with an objection that holds: %v", got)
	}
}

func TestAnswersFollowDuplicatesAndCircles(t *testing.T) {
	s := cityCentre()
	s.Answers = append(s.Answers, "buses", "elsewhere")
	s.Relations = []snapshot.Relation{
		{Kind: "DUPLICATE_OF", FromID: "charge", ToID: "buses"},
		{Kind: "REFINES", FromID: "fines", ToID: "parking"},
	}
	if got := AnswerIDs(s); !reflect.DeepEqual(got, []string{"close", "buses"}) {
		t.Errorf("answers = %v", got)
	}
	answers, unlinked := ReadAnswers(s)
	if len(answers) != 2 || len(unlinked) != 0 {
		t.Errorf("a refined claim is linked like the one it refines: %+v, unlinked %+v", answers[1], unlinked)
	}
	s.Answers = nil
	_, unlinked = ReadAnswers(s)
	if len(unlinked) != 2 || unlinked[0].ID != "close" || unlinked[0].With != 4 {
		t.Errorf("without answers every group of claims is listed: %+v", unlinked)
	}
	s.Inferences = append(s.Inferences, snapshot.Inference{ID: "back", Premises: []string{"close"}, ConclusionID: "air", Status: "PROPOSED"})
	if _, again := ReadAnswers(s); len(again) != 2 || again[0].With != 4 {
		t.Errorf("claims that rest on each other are listed once: %+v", again)
	}
}

func TestMainClaimsAreTheAnswers(t *testing.T) {
	s := cityCentre()
	if got := MainClaims(s); !reflect.DeepEqual(got, []string{"close", "charge"}) {
		t.Errorf("main claims = %v", got)
	}
	s.CriticalQuestions = []snapshot.CriticalQuestion{
		{ID: "q-health", InferenceID: "i-health", Status: "OPEN"}, {ID: "q-parking", InferenceID: "i-parking", Status: "OPEN"}}
	ranked, err := CrucialQuestions(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if ranked[0].QuestionID != "q-health" || !ranked[0].AffectsMainClaim || ranked[1].AffectsMainClaim {
		t.Errorf("crucial questions = %+v", ranked)
	}
	s.Answers = nil
	if got := MainClaims(s); !reflect.DeepEqual(got, []string{"buses", "close"}) {
		t.Errorf("without answers, main claims = %v", got)
	}
}

// Two theses that face each other: each step answers the last objection of the other one, which no
// longer counts, and aims at the thesis that it came from.
func TestStepsOfTheses(t *testing.T) {
	s := &snapshot.Snapshot{
		Answers:    []string{"close"},
		Statements: []snapshot.Statement{{ID: "close"}, {ID: "air"}, {ID: "shops"}, {ID: "s1"}, {ID: "s2"}},
		Inferences: []snapshot.Inference{{ID: "i", Premises: []string{"air"}, ConclusionID: "close", Status: "VALIDATED"}},
		Conflicts: []snapshot.Conflict{
			{ID: "c0", Kind: "REBUT", SourceStatementID: "shops", TargetStatementID: "air", Status: "VALIDATED"},
			{ID: "c1", Kind: "REBUT", SourceStatementID: "s1", TargetStatementID: "shops", Status: "VALIDATED"},
			{ID: "c2", Kind: "REBUT", SourceStatementID: "s2", TargetStatementID: "air", Status: "VALIDATED"},
		},
	}
	for answered, want := range [][2]string{{"REJECTED", Unargued}, {Unargued, "REJECTED"}, {"REJECTED", Unargued}} {
		x := clone(s)
		x.Conflicts = x.Conflicts[:answered+1]
		for i := range answered {
			x.Conflicts[i].Answered = true
		}
		said := ReadClaims(x, []string{"air", "shops"})
		if got := [2]string{said["air"].Standing, said["shops"].Standing}; got != want {
			t.Errorf("after %d steps: %v, want %v", answered, got, want)
		}
		if o := said["air"].Objections[len(said["air"].Objections)-1]; answered > 0 && (o.ID != "c0" || o.State != Defeated) {
			t.Errorf("the objection that was answered: %+v", o)
		}
		if answered < 2 {
			continue
		}
		for _, set := range WhatIf(context.Background(), x, "air", SemGrounded, Profile{}, DefaultBudget(), DefaultWhatIf()).Sets {
			for _, ch := range set.Changes {
				if ch.TargetID != "c2" {
					t.Errorf("more than the last objection could change the conclusion: %+v", ch)
				}
			}
		}
	}
}
