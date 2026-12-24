package argumentation

import (
	"reflect"
	"strings"
	"testing"

	"elenchi/internal/snapshot"
)

// outline writes threads one per line, each under what it is about.
func outline(points []Point) string {
	var b strings.Builder
	var threads func(ts []Thread, about, indent string)
	point := func(p Point, indent string) {
		b.WriteString(p.Claim)
		if p.Elsewhere {
			b.WriteString("…")
		}
		b.WriteString("\n")
		threads(p.Threads, p.Claim, indent+"  ")
	}
	threads = func(ts []Thread, about, indent string) {
		for _, t := range ts {
			b.WriteString(indent + strings.Join([]string{string(t.Kind), string(t.State), t.Nature}, " ") + " " + about + ":\n")
			for _, p := range t.Points {
				b.WriteString(indent + "  ")
				point(p, indent+"  ")
			}
			threads(t.Reasoning, t.ID, indent+"  ")
		}
	}
	for _, p := range points {
		point(p, "")
	}
	return b.String()
}

func sameOutline(t *testing.T, what, got, want string) {
	t.Helper()
	clean := func(s string) (lines []string) {
		for _, l := range strings.Split(s, "\n") {
			if l = strings.ReplaceAll(l, "\t", ""); strings.TrimSpace(l) != "" {
				lines = append(lines, l)
			}
		}
		return lines
	}
	if !reflect.DeepEqual(clean(got), clean(want)) {
		t.Errorf("%s:\n%s\nwant:\n%s", what, got, want)
	}
}

func TestThreads(t *testing.T) {
	s := cityCentre()
	sameOutline(t, "an answer", outline(Threads(s, []string{"close", "centre"})), `
close
  REASON HOLDS  close:
    health
      REASON HOLDS  health:
        air
  OBJECTION DEFEATED AXIOLOGICAL close:
    shops
      OBJECTION HOLDS EMPIRICAL shops:
        survey
centre
`)

	// What is said of a reasoning goes with it, and what is not reviewed is told as such.
	s.Conflicts = append(s.Conflicts,
		snapshot.Conflict{ID: "c-buses", Kind: "UNDERCUT", SourceStatementID: "buses", TargetInferenceID: "i-health", Status: "PROPOSED"},
		snapshot.Conflict{ID: "c-gone", Kind: "REBUT", SourceStatementID: "fines", TargetStatementID: "close", Status: "RETRACTED"})
	s.CriticalQuestions = []snapshot.CriticalQuestion{
		{ID: "q1", InferenceID: "i-health", Status: "ANSWERED", AnswerStatementID: "survey", Assessment: "SETTLED"},
		{ID: "q2", InferenceID: "i-health", Status: "CONCEDED"},
		{ID: "q3", InferenceID: "i-health", Status: "OPEN"},
		{ID: "q4", InferenceID: "i-air", Status: "ANSWERED", AnswerStatementID: "fines", Assessment: "UNASSESSED"},
	}
	sameOutline(t, "with what is said of the reasoning", outline(Threads(s, []string{"close"})), `
close
  REASON HOLDS  close:
    health
      REASON HOLDS  health:
        air
        REPLY PENDING  i-air:
          fines
    OBJECTION PENDING  i-health:
      buses
        REASON PENDING  buses:
          parking
    REPLY HOLDS  i-health:
      survey
    CONCEDED HOLDS  i-health:
  OBJECTION DEFEATED AXIOLOGICAL close:
    shops
      OBJECTION HOLDS EMPIRICAL shops:
        survey
`)
}

// A claim is told once, where the way to it is the shortest. Told again, it says where to look only
// if there is something to read there.
func TestThreadsTellEachClaimOnce(t *testing.T) {
	s := cityCentre()
	s.Inferences = append(s.Inferences,
		snapshot.Inference{ID: "i-again", Premises: []string{"health", "air"}, ConclusionID: "charge", Status: "VALIDATED"},
		snapshot.Inference{ID: "i-circle", Premises: []string{"close"}, ConclusionID: "air", Status: "PROPOSED"})
	sameOutline(t, "claims used twice, in a circle", outline(Threads(s, []string{"close", "charge"})), `
close
  REASON HOLDS  close:
    health
      REASON HOLDS  health:
        air…
  OBJECTION DEFEATED AXIOLOGICAL close:
    shops
      OBJECTION HOLDS EMPIRICAL shops:
        survey
charge
  REASON HOLDS  charge:
    health…
    air
      REASON PENDING  air:
        close…
`)
}

// An argument can be what objects: its conclusion does, for that reason.
func TestThreadsOfAnArgumentThatObjects(t *testing.T) {
	s := cityCentre()
	s.Inferences[2].Status = "VALIDATED"
	s.Conflicts = []snapshot.Conflict{{ID: "c", Kind: "REBUT", SourceInferenceID: "i-parking", TargetStatementID: "charge", Status: "VALIDATED"}}
	sameOutline(t, "an argument that objects", outline(Threads(s, []string{"charge"})), `
charge
  OBJECTION HOLDS AXIOLOGICAL charge:
    buses
      REASON HOLDS  buses:
        parking
`)
}

func TestPositions(t *testing.T) {
	s := cityCentre()
	is := func(what string, want ...string) {
		t.Helper()
		if got := Positions(s); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	is("the answers, when there are some", "close", "charge")
	s.Answers = nil
	is("what is argued for", "close", "buses")

	// One that only speaks against another is told with it; two that object to each other are rivals.
	s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "c1", Kind: "REBUT", SourceStatementID: "buses", TargetStatementID: "close", Status: "PROPOSED"})
	is("an objection with its own argument", "close")
	s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: "c2", Kind: "REBUT", SourceStatementID: "close", TargetStatementID: "buses", Status: "VALIDATED"})
	is("rivals", "close", "buses")

	s.Inferences = nil
	is("without any argument, what is objected to", "close", "buses")
	s.Conflicts = nil
	is("nothing said of anything")
}
