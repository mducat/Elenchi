package argumentation

import (
	"testing"

	"elenchi/internal/snapshot"
)

// An answer backed by one reason, an objection to the reason, and a reply to the objection.
func disputed(objection, reply string) *snapshot.Snapshot {
	claim := func(id string) snapshot.Statement {
		return snapshot.Statement{ID: id, CanonicalID: id, Kind: "FACT", Text: id}
	}
	s := &snapshot.Snapshot{Statements: []snapshot.Statement{claim("close"), claim("health"), claim("detour")}, Answers: []string{"close"},
		Inferences: []snapshot.Inference{{ID: "i", Premises: []string{"health"}, ConclusionID: "close", Status: "VALIDATED"}},
		Conflicts:  []snapshot.Conflict{{ID: "o", Kind: "REBUT", SourceStatementID: "detour", TargetStatementID: "health", Status: "VALIDATED", Type: objection}}}
	if reply != "" {
		s.Statements = append(s.Statements, claim("few"))
		s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "r", Kind: "REBUT", SourceStatementID: "few", TargetStatementID: "detour", Status: "VALIDATED", Type: reply})
	}
	return s
}

func TestWhatAnObjectionDoes(t *testing.T) {
	for _, c := range []struct {
		objection, reply string
		reason           Label
		state            MoveState // of the objection
	}{
		{"", "", Out, Holds},
		{"CONTRADICTION", "", Out, Holds},
		{"DOUBT", "", Out, Holds},
		{"LIMIT", "", In, Limits},
		{"CONTRADICTION", "CONTRADICTION", In, Defeated},
		{"CONTRADICTION", "LIMIT", In, Limits}, // the reply protects the reason, the objection stays as a limit
		{"LIMIT", "CONTRADICTION", In, Defeated},
		{"LIMIT", "LIMIT", In, Limits},
	} {
		s := disputed(c.objection, c.reply)
		r := read(s)
		if got := r.labels[premiseArg("health")]; got != c.reason {
			t.Errorf("%s answered by %q: the reason is %v, want %v", c.objection, c.reply, got, c.reason)
		}
		if mv := r.objection(s.Conflicts[0]); mv.State != c.state || mv.Type != c.objection {
			t.Errorf("%s answered by %q: the objection is %+v, want %s", c.objection, c.reply, mv, c.state)
		}
	}
}

// A limit put on an answer never brings it down, even one that also speaks against another.
func TestALimitSparesWhatSpeaksForSomething(t *testing.T) {
	s := disputed("CONTRADICTION", "LIMIT")
	s.Answers = append(s.Answers, "detour")
	if got := read(s).labels[premiseArg("detour")]; got == Out {
		t.Error("a nuance brought an answer down")
	}
	s = disputed("LIMIT", "")
	s.Conflicts[0].Kind, s.Conflicts[0].TargetStatementID, s.Conflicts[0].TargetInferenceID = "UNDERCUT", "", "i"
	if got := read(s).labels[inferenceArg("i")]; got != In {
		t.Errorf("a nuance undercut the reasoning: %v", got)
	}
}

// What a side gave up by admitting an objection does not hold it off, and stays beside only if it is a limit.
func TestGivenUpReply(t *testing.T) {
	for _, reply := range []string{"CONTRADICTION", "LIMIT"} {
		s := disputed("CONTRADICTION", reply)
		s.Conflicts[0].Admitted, s.Conflicts[1].GivenUp = true, true
		r := read(s)
		if got := r.labels[premiseArg("health")]; got != Out {
			t.Errorf("a reply given up (%s) defends the reason: %v", reply, got)
		}
		if mv := r.objection(s.Conflicts[0]); mv.State != Holds || !mv.Admitted {
			t.Errorf("the objection admitted: %+v", mv)
		}
		want := map[string]MoveState{"CONTRADICTION": Defeated, "LIMIT": Limits}[reply]
		if mv := r.objection(s.Conflicts[1]); mv.State != want {
			t.Errorf("a reply given up (%s): %+v", reply, mv)
		}
	}
}
