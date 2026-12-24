package synthesis

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"elenchi/internal/argumentation"
	"elenchi/internal/snapshot"
)

// tax is a debate on two measures: people argue for the tax and object to the ban.
func tax() *snapshot.Snapshot {
	st := func(id, kind string) snapshot.Statement {
		return snapshot.Statement{ID: id, Kind: kind, Status: "UNVERIFIED", Text: "words of " + id}
	}
	return &snapshot.Snapshot{
		Statements: []snapshot.Statement{st("tax", "NORM"), st("ban", "NORM"), st("traffic", "FACT"), st("shops", "FACT"),
			st("centre", "DEF"), st("lonely", "FACT"), st("again", "FACT")},
		Inferences: []snapshot.Inference{
			{ID: "i", Scheme: "consequences", Premises: []string{"traffic"}, ConclusionID: "tax", Status: "VALIDATED"},
			{ID: "waiting", Scheme: "consequences", Premises: []string{"shops"}, ConclusionID: "tax", Status: "PROPOSED"},
			{ID: "gone", Scheme: "consequences", Premises: []string{"lonely"}, ConclusionID: "tax", Status: "RETRACTED"},
		},
		Conflicts: []snapshot.Conflict{{ID: "k", Kind: "REBUT", SourceStatementID: "shops", TargetStatementID: "ban", Status: "VALIDATED"}},
		CriticalQuestions: []snapshot.CriticalQuestion{
			{ID: "q-waiting", InferenceID: "waiting", Status: "OPEN"}, {ID: "q", InferenceID: "i", Status: "OPEN"},
			{ID: "q-granted", InferenceID: "i", Status: "CONCEDED"}},
		Relations: []snapshot.Relation{{Kind: "DUPLICATE_OF", FromID: "again", ToID: "traffic"}},
	}
}

func read(t *testing.T, s *snapshot.Snapshot) Content {
	t.Helper()
	c, err := Read(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRead(t *testing.T) {
	s := tax()
	s.Answers = []string{"ban", "tax"}
	c := read(t, s)
	if !c.Listed || len(c.Answers) != 2 || c.Answers[0].Claim != "ban" || c.Answers[0].Standing != "REJECTED" || c.Answers[1].Standing != "ACCEPTED" {
		t.Errorf("answers: %+v", c.Answers)
	}
	if ts := c.Answers[1].Threads; len(ts) != 2 || ts[0].State != argumentation.Holds || ts[1].State != argumentation.Pending {
		t.Errorf("what is said of the tax: %+v", ts)
	}
	if want := (Counts{Claims: 6, Arguments: 2, Objections: 1, Pending: 1}); c.Counts != want || !c.Counts.Reviewed() {
		t.Errorf("counts: %+v", c.Counts)
	}
	if want := []Question{{"q", "tax", true}, {"q-waiting", "tax", false}}; !reflect.DeepEqual(c.Questions, want) {
		t.Errorf("questions: %+v", c.Questions)
	}
	if len(c.Definitions) != 1 || !reflect.DeepEqual(c.Unlinked, []string{"lonely"}) {
		t.Errorf("definitions %+v, unlinked %v", c.Definitions, c.Unlinked)
	}
	claims, questions := c.Named()
	if want := []string{"ban", "shops", "tax", "traffic", "centre", "lonely"}; !reflect.DeepEqual(claims, want) {
		t.Errorf("claims named: %v", claims)
	}
	if want := []string{"q-granted", "q", "q-waiting"}; !reflect.DeepEqual(questions, want) {
		t.Errorf("questions named: %v", questions)
	}

	b, err := json.Marshal(c)
	if err != nil || strings.Contains(string(b), "words of") {
		t.Errorf("a synthesis holds no words: %s, %v", b, err)
	}
	var back Content
	if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back, c) {
		t.Errorf("kept and read again: %+v, %v", back, err)
	}
}

func TestReadWithoutAnswers(t *testing.T) {
	c := read(t, tax())
	if c.Listed || len(c.Answers) != 1 || c.Answers[0].Claim != "tax" || !reflect.DeepEqual(c.Unlinked, []string{"ban", "lonely"}) {
		t.Errorf("what it comes down to: %+v, unlinked %v", c.Answers, c.Unlinked)
	}
	if c := read(t, &snapshot.Snapshot{}); c.Answers == nil || c.Counts.Reviewed() {
		t.Errorf("an empty debate: %+v", c)
	}
}
