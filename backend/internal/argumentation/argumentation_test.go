package argumentation

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"elenchi/internal/snapshot"
)

// Preferred and Stable list every extension: the tests are small enough for that.
func (f *Framework) Preferred(ctx context.Context, budget int) ([][]string, int, error) {
	return f.extensions(ctx, SemPreferred, budget)
}

func (f *Framework) extensions(ctx context.Context, sem Semantics, budget int) ([][]string, int, error) {
	sol, err := solve(ctx, f, sem, budget)
	exts, _ := sol.list(math.MaxInt)
	return exts, sol.steps, err
}

// Stable is the definition: the preferred extensions that attack every argument outside.
func (f *Framework) Stable(preferred [][]string) [][]string {
	out := [][]string{}
	for _, ext := range preferred {
		if !slices.ContainsFunc(f.Args, func(a string) bool {
			return !slices.Contains(ext, a) && !slices.ContainsFunc(f.AttackersOf(a), func(b string) bool { return slices.Contains(ext, b) })
		}) {
			out = append(out, ext)
		}
	}
	return out
}

func TestGroundedChain(t *testing.T) {
	// a -> b -> c : a IN, b OUT, c IN
	f := NewFramework([]string{"a", "b", "c"}, []Attack{{"a", "b"}, {"b", "c"}})
	got := f.Grounded()
	want := map[string]Label{"a": In, "b": Out, "c": In}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("grounded = %v, want %v", got, want)
	}
}

func TestGroundedMutualAttackIsUndecided(t *testing.T) {
	f := NewFramework([]string{"a", "b"}, []Attack{{"a", "b"}, {"b", "a"}})
	got := f.Grounded()
	if got["a"] != Undec || got["b"] != Undec {
		t.Fatalf("mutual attack should be UNDEC, got %v", got)
	}
}

func TestPreferredMutualAttackHasTwoExtensions(t *testing.T) {
	f := NewFramework([]string{"a", "b"}, []Attack{{"a", "b"}, {"b", "a"}})
	exts, _, err := f.Preferred(context.Background(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"a"}, {"b"}}
	if !reflect.DeepEqual(exts, want) {
		t.Fatalf("preferred = %v, want %v", exts, want)
	}
	if st := f.Stable(exts); len(st) != 2 {
		t.Fatalf("stable = %v, want 2 extensions", st)
	}
}

func TestStableMayNotExist(t *testing.T) {
	// Odd cycle: a -> b -> c -> a. Preferred = {∅}; no stable extension.
	f := NewFramework([]string{"a", "b", "c"}, []Attack{{"a", "b"}, {"b", "c"}, {"c", "a"}})
	exts, _, err := f.Preferred(context.Background(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(exts) != 1 || len(exts[0]) != 0 {
		t.Fatalf("preferred = %v, want [[]]", exts)
	}
	if st := f.Stable(exts); len(st) != 0 {
		t.Fatalf("stable = %v, want none", st)
	}
}

func TestSelfAttackerNeverIn(t *testing.T) {
	f := NewFramework([]string{"a"}, []Attack{{"a", "a"}})
	if f.Grounded()["a"] != Undec {
		t.Fatal("self-attacking argument must be UNDEC in grounded labelling")
	}
	exts, _, _ := f.Preferred(context.Background(), 100)
	if len(exts) != 1 || len(exts[0]) != 0 {
		t.Fatalf("preferred = %v", exts)
	}
}

// tangle is one clash of n arguments: each is at odds with the next, and attacks one at random.
func tangle(rng *rand.Rand, n int) *Framework {
	var args []string
	var attacks []Attack
	for i := 0; i < n; i++ {
		args = append(args, fmt.Sprintf("a%04d", i))
	}
	for i, a := range args {
		attacks = append(attacks, Attack{a, args[(i+1)%n]}, Attack{args[(i+1)%n], a}, Attack{a, args[rng.Intn(n)]})
	}
	return NewFramework(args, attacks)
}

func TestPreferredBudget(t *testing.T) {
	f := tangle(rand.New(rand.NewSource(1)), 60)
	exts, steps, err := f.Preferred(context.Background(), 50)
	if err != ErrBudgetExhausted || len(exts) == 0 || steps > 60 {
		t.Fatalf("expected budget exhaustion with something found, got %d extensions in %d steps, %v", len(exts), steps, err)
	}
}

// However large and tangled the debate, the search ends when its budget does.
func TestPreferredStopsInTime(t *testing.T) {
	f := tangle(rand.New(rand.NewSource(1)), 3000)
	start := time.Now()
	sol, err := solve(context.Background(), f, SemPreferred, DefaultBudget().ExtensionSteps)
	if err != ErrBudgetExhausted || sol.complete {
		t.Fatalf("expected budget exhaustion, got %v", err)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Fatalf("took %s", d)
	}
}

// Clashes that nothing links are solved one by one: 40 of them have 2^40 extensions.
func TestIndependentClashes(t *testing.T) {
	snap := &snapshot.Snapshot{}
	for i := 0; i < 40; i++ {
		a, b := fmt.Sprintf("a%02d", i), fmt.Sprintf("b%02d", i)
		for _, id := range []string{a, b} {
			snap.Statements = append(snap.Statements, snapshot.Statement{ID: id, Kind: "FACT", Status: "UNVERIFIED"})
		}
		snap.Conflicts = append(snap.Conflicts,
			snapshot.Conflict{ID: "x" + a, Kind: "REBUT", SourceStatementID: a, TargetStatementID: b, Status: "VALIDATED"},
			snapshot.Conflict{ID: "x" + b, Kind: "REBUT", SourceStatementID: b, TargetStatementID: a, Status: "VALIDATED"})
	}
	for _, sem := range []Semantics{SemPreferred, SemStable} {
		res, err := Evaluate(context.Background(), snap, sem, Profile{}, DefaultBudget())
		if err != nil {
			t.Fatal(err)
		}
		if !res.Complete || res.StepsUsed > 400 || len(res.Pivots) == 0 {
			t.Fatalf("%s: complete=%v steps=%d pivots=%d", sem, res.Complete, res.StepsUsed, len(res.Pivots))
		}
		for _, st := range res.Statements {
			if st.Status != "CREDULOUSLY_ACCEPTED" {
				t.Fatalf("%s: %+v", sem, st)
			}
		}
		if n := len(res.Extensions); n == 0 || n*40 > maxListedMembers {
			t.Fatalf("%s: %d extensions listed", sem, n)
		}
		if !slices.ContainsFunc(res.Explanation, func(e string) bool { return strings.Contains(e, "extensions are listed") }) {
			t.Fatalf("%s: the list is cut without a word: %v", sem, res.Explanation)
		}
	}
}

// Arguments the grounded labelling decides are not searched: a large debate with a
// single real clash is solved in a few steps (it used to exhaust the budget).
func TestPreferredOnlySearchesUndecidedArguments(t *testing.T) {
	var args []string
	var attacks []Attack
	for i := 0; i < 40; i++ { // 40 unattacked arguments and 20 defeated ones
		args = append(args, fmt.Sprintf("u%02d", i))
		if i%2 == 0 {
			args = append(args, fmt.Sprintf("d%02d", i))
			attacks = append(attacks, Attack{fmt.Sprintf("u%02d", i), fmt.Sprintf("d%02d", i)})
		}
	}
	args = append(args, "x", "y") // one genuine clash
	attacks = append(attacks, Attack{"x", "y"}, Attack{"y", "x"})
	f := NewFramework(args, attacks)
	exts, steps, err := f.Preferred(context.Background(), 1000)
	if err != nil || len(exts) != 2 || steps > 20 {
		t.Fatalf("exts=%d steps=%d err=%v", len(exts), steps, err)
	}
	for _, e := range exts {
		if len(e) != 41 { // the 40 unattacked arguments + x or y
			t.Fatalf("extension of size %d: %v", len(e), e)
		}
	}
}

// When the search is cut short, statuses fall back to what is certain instead of
// reporting everything as REJECTED.
func TestPartialPreferredIsNotAllRejected(t *testing.T) {
	// The Swedish case (s5 undercut, s1 unattacked) plus two proposals that rebut each
	// other: only those two are left open by the grounded labelling.
	snap := swedish("VALIDATED")
	snap.Statements = append(snap.Statements,
		snapshot.Statement{ID: "ban", Kind: "NORM", Status: "UNVERIFIED"},
		snapshot.Statement{ID: "charge", Kind: "NORM", Status: "UNVERIFIED"})
	snap.Conflicts = append(snap.Conflicts,
		snapshot.Conflict{ID: "c2", Kind: "REBUT", SourceStatementID: "ban", TargetStatementID: "charge", Status: "VALIDATED"},
		snapshot.Conflict{ID: "c3", Kind: "REBUT", SourceStatementID: "charge", TargetStatementID: "ban", Status: "VALIDATED"})
	b := DefaultBudget()
	b.ExtensionSteps = 1
	res, err := Evaluate(context.Background(), snap, SemPreferred, Profile{}, b)
	if err != nil {
		t.Fatal(err)
	}
	if res.Complete {
		t.Fatal("expected a PARTIAL result with a budget of 1")
	}
	got := map[string]string{}
	for _, s := range res.Statements {
		got[s.StatementID] = s.Status
	}
	if got["s1"] != "SKEPTICALLY_ACCEPTED" || got["s5"] != "REJECTED" || got["ban"] == "REJECTED" || got["charge"] == "REJECTED" {
		t.Fatalf("partial statuses = %v", got)
	}
}

func TestHCategorizer(t *testing.T) {
	f := NewFramework([]string{"a", "b"}, []Attack{{"a", "b"}})
	h := f.HCategorizer(100, 1e-12)
	if h["a"] != 1 || math.Abs(h["b"]-0.5) > 1e-9 {
		t.Fatalf("h = %v", h)
	}
}

func TestVAFValuePreferenceBlocksAttack(t *testing.T) {
	attacks := []Attack{{"x", "y"}}
	values := map[string][]string{"x": {"cost"}, "y": {"climate"}}
	defeats, out := ApplyValuePreferences(attacks, values, Profile{ID: "p", Priorities: []string{"climate", "cost"}})
	if len(defeats) != 0 || out[0].Defeat {
		t.Fatalf("climate-first profile should block cost attack on climate argument: %+v", out)
	}
	defeats, _ = ApplyValuePreferences(attacks, values, Profile{ID: "q", Priorities: []string{"cost", "climate"}})
	if len(defeats) != 1 {
		t.Fatal("cost-first profile should let the attack succeed")
	}
}

func TestVAFValueNeutralAttackAlwaysSucceeds(t *testing.T) {
	attacks := []Attack{{"evidence", "policy"}}
	values := map[string][]string{"policy": {"climate"}}
	defeats, _ := ApplyValuePreferences(attacks, values, Profile{Priorities: []string{"climate"}})
	if len(defeats) != 1 {
		t.Fatal("value priorities must not override a value-neutral (empirical) objection")
	}
}

// swedish builds the running example of §1.2 / §5.4 / §7.7.
func swedish(undercutStatus string) *snapshot.Snapshot {
	return &snapshot.Snapshot{
		DebateID: "deb",
		Statements: []snapshot.Statement{
			{ID: "s1", Kind: "FACT", Status: "UNVERIFIED"},
			{ID: "s4", Kind: "FACT", Status: "UNVERIFIED"},
			{ID: "s5", Kind: "FACT", Status: "UNVERIFIED"},
			{ID: "d1", Kind: "FACT", Status: "UNVERIFIED"}, // Dubois: confounders not excluded
		},
		Inferences: []snapshot.Inference{
			{ID: "inf_s5", Scheme: "causal_reasoning", SchemeVersion: "1", Premises: []string{"s1", "s4"}, ConclusionID: "s5", Status: "VALIDATED"},
		},
		Conflicts: []snapshot.Conflict{
			{ID: "c1", Kind: "UNDERCUT", SourceStatementID: "d1", TargetInferenceID: "inf_s5", Status: undercutStatus},
		},
		CriticalQuestions: []snapshot.CriticalQuestion{
			{ID: "cq1", InferenceID: "inf_s5", Status: "OPEN"},
			{ID: "cq2", InferenceID: "inf_s5", Status: "OPEN"},
		},
	}
}

func statusOf(r *Result, id string) string {
	for _, s := range r.Statements {
		if s.StatementID == id {
			return s.Status
		}
	}
	return ""
}

func TestSwedishUndercutRejectsCausalConclusionButNotPremises(t *testing.T) {
	r, err := Evaluate(context.Background(), swedish("VALIDATED"), SemGrounded, Profile{}, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	if got := statusOf(r, "s5"); got != "REJECTED" {
		t.Fatalf("s5 = %s, want REJECTED under a validated, unanswered undercut", got)
	}
	for _, id := range []string{"s1", "s4"} {
		if got := statusOf(r, id); got != "ACCEPTED" {
			t.Fatalf("%s = %s: an undercut must not deny the premises", id, got)
		}
	}
	if r.Dimensions.CriticalQuestionsOpen != 2 || r.Dimensions.ValidatedAttacks != 1 {
		t.Fatalf("dimensions = %+v", r.Dimensions)
	}
	if len(r.Disagreements) != 1 || r.Disagreements[0].Type != "INFERENTIAL" {
		t.Fatalf("disagreements = %+v", r.Disagreements)
	}
	if len(r.Pivots) != 1 {
		t.Fatalf("expected removing the undercut to be a pivot, got %+v", r.Pivots)
	}
}

func TestProposedConflictIsIgnored(t *testing.T) {
	// Invariant §4.8 / App. E: a PROPOSED conflict does not count as an attack.
	r, err := Evaluate(context.Background(), swedish("PROPOSED"), SemGrounded, Profile{}, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	if got := statusOf(r, "s5"); got != "ACCEPTED" {
		t.Fatalf("s5 = %s, want ACCEPTED when the undercut is only proposed", got)
	}
	if r.Dimensions.ProposedAttacksIgnored != 1 {
		t.Fatalf("dimensions = %+v", r.Dimensions)
	}
}

func TestEvaluationIsDeterministic(t *testing.T) {
	// App. E #9: identical snapshot + parameters => identical result.
	a, _ := Evaluate(context.Background(), swedish("VALIDATED"), SemPreferred, Profile{}, DefaultBudget())
	b, _ := Evaluate(context.Background(), swedish("VALIDATED"), SemPreferred, Profile{}, DefaultBudget())
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("evaluation is not deterministic")
	}
}

func TestDuplicatesAreCollapsed(t *testing.T) {
	// Repeating a premise must not create additional independent arguments (§7.3).
	s := swedish("VALIDATED")
	s.Statements = append(s.Statements, snapshot.Statement{ID: "s1bis", Kind: "FACT"})
	s.Relations = []snapshot.Relation{{Kind: "DUPLICATE_OF", FromID: "s1bis", ToID: "s1"}}
	m := Build(s)
	if _, ok := m.Arguments["P:s1bis"]; ok {
		t.Fatal("duplicate statement should be collapsed onto its canonical target")
	}
}

func TestDuplicatesOfAnotherDebate(t *testing.T) {
	// Both claims repeat one that only another debate has: they count here, as one.
	s := &snapshot.Snapshot{
		Statements: []snapshot.Statement{{ID: "close", Kind: "NORM"}, {ID: "shops2", Kind: "FACT"}, {ID: "shops1", Kind: "FACT"}},
		Relations:  []snapshot.Relation{{Kind: "DUPLICATE_OF", FromID: "shops1", ToID: "elsewhere"}, {Kind: "DUPLICATE_OF", FromID: "shops2", ToID: "elsewhere"}},
		Conflicts:  []snapshot.Conflict{{ID: "c", Kind: "REBUT", SourceStatementID: "shops2", TargetStatementID: "close", Status: "VALIDATED"}},
	}
	if m := Build(s); len(m.Arguments) != 2 || m.Arguments["P:shops1"].ID == "" || len(m.Notes) != 1 {
		t.Errorf("arguments = %v, notes = %v", m.Arguments, m.Notes)
	}
	if got := GroundedStatuses(s); got["close"] != "REJECTED" || got["shops1"] != "ACCEPTED" {
		t.Errorf("the objection does not count: %v", got)
	}
}

func TestSettledQuestionsAreCountedSeparately(t *testing.T) {
	s := swedish("VALIDATED")
	s.CriticalQuestions = []snapshot.CriticalQuestion{
		{ID: "a", InferenceID: "inf_s5", Status: "ANSWERED", AnswerStatementID: "s1", Assessment: "SETTLED"},
		{ID: "b", InferenceID: "inf_s5", Status: "ANSWERED", AnswerStatementID: "s4", Assessment: "UNASSESSED"},
		{ID: "c", InferenceID: "inf_s5", Status: "ANSWERED", AnswerStatementID: "s4", Assessment: "DISPUTED"},
	}
	r, err := Evaluate(context.Background(), s, SemGrounded, Profile{}, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	d := r.Dimensions
	if d.CriticalQuestionsAnswered != 3 || d.CriticalQuestionsSettled != 1 || d.AnswersAwaitingAssessment != 1 {
		t.Fatalf("dimensions = %+v", d)
	}
}

// bruteForcePreferred is the textbook definition — maximal admissible subsets, by
// exhaustive enumeration — used as a reference for the optimised search.
func bruteForcePreferred(f *Framework) map[string]bool {
	n := len(f.Args)
	var adm []uint32
	for mask := uint32(0); mask < 1<<n; mask++ {
		has := func(a string) bool { return mask&(1<<f.index[a]) != 0 }
		ok := true
		for i := 0; i < n && ok; i++ {
			if mask&(1<<i) == 0 {
				continue
			}
			for _, b := range f.AttackersOf(f.Args[i]) {
				if has(b) { // not conflict-free
					ok = false
					break
				}
				defended := false
				for _, c := range f.AttackersOf(b) {
					defended = defended || has(c)
				}
				if !defended {
					ok = false
					break
				}
			}
		}
		if ok {
			adm = append(adm, mask)
		}
	}
	out := map[string]bool{}
	for _, m := range adm {
		maximal := true
		for _, o := range adm {
			if o != m && o&m == m {
				maximal = false
				break
			}
		}
		if maximal {
			var ext []string
			for i := 0; i < n; i++ {
				if m&(1<<i) != 0 {
					ext = append(ext, f.Args[i])
				}
			}
			out[fmt.Sprint(ext)] = true
		}
	}
	return out
}

func TestPreferredMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for trial := 0; trial < 3000; trial++ {
		n := 1 + rng.Intn(9)
		var args []string
		for i := 0; i < n; i++ {
			args = append(args, fmt.Sprintf("a%d", i))
		}
		var attacks []Attack
		density := rng.Float64() * 0.4
		for _, a := range args {
			for _, b := range args {
				if rng.Float64() < density {
					attacks = append(attacks, Attack{a, b})
				}
			}
		}
		f := NewFramework(args, attacks)
		exts, _, err := f.Preferred(context.Background(), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, e := range exts {
			got[fmt.Sprint(e)] = true
		}
		want := bruteForcePreferred(f)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("trial %d: args=%v attacks=%v\n got %v\nwant %v", trial, args, attacks, got, want)
		}

		// What is read off the clashes is what the full list of extensions says, for both semantics.
		stable, _, err := f.extensions(context.Background(), SemStable, 1<<20)
		if err != nil || fmt.Sprint(stable) != fmt.Sprint(f.Stable(exts)) {
			t.Fatalf("trial %d: attacks=%v\nstable %v (%v)\n  want %v", trial, attacks, stable, err, f.Stable(exts))
		}
		for sem, exts := range map[Semantics][][]string{SemPreferred: exts, SemStable: stable} {
			whole, _ := solve(context.Background(), f, sem, 1<<20)
			for budget := 0; budget < 12; budget += 1 + rng.Intn(3) {
				part, err := solve(context.Background(), f, sem, budget)
				if part.complete != (err == nil) && sem == SemPreferred {
					t.Fatalf("trial %d: complete=%v with %v", trial, part.complete, err)
				}
				for i, a := range f.Args {
					in := 0
					for _, e := range exts {
						if slices.Contains(e, a) {
							in++
						}
					}
					want := acceptance{credulous: in > 0, skeptical: in > 0 && in == len(exts), settled: true}
					if whole.accepted[i] != want {
						t.Fatalf("trial %d %s: attacks=%v %s = %+v, want %+v", trial, sem, attacks, a, whole.accepted[i], want)
					}
					// Cut short, it may know less but never says anything false.
					got := part.accepted[i]
					if len(exts) > 0 && (got.credulous && !want.credulous || got.skeptical && !want.skeptical || got.settled && got != want) {
						t.Fatalf("trial %d %s budget %d: attacks=%v %s = %+v, want %+v", trial, sem, budget, attacks, a, got, want)
					}
				}
			}
		}
	}
}
