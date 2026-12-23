package trust

import "testing"

func TestAssess(t *testing.T) {
	cases := []struct {
		name string
		src  []SourceEvidence
		want string
	}{
		{"nothing", nil, "UNSOURCED"},
		{"context only", []SourceEvidence{{Role: "CONTEXT", HierarchyLevel: 1}}, "UNSOURCED"},
		{"one newspaper", []SourceEvidence{{Role: "SUPPORTS", HierarchyLevel: 4}}, "WEAK"},
		{"two independent studies", []SourceEvidence{{SourceID: "a", Role: "SUPPORTS", HierarchyLevel: 1}, {SourceID: "b", Role: "SUPPORTS", HierarchyLevel: 2}}, "SUPPORTED"},
		{"contested by a review", []SourceEvidence{{Role: "CONTESTS", HierarchyLevel: 1}, {Role: "CONTESTS", HierarchyLevel: 2}}, "CONTESTED"},
		{"both ways", []SourceEvidence{{SourceID: "a", Role: "SUPPORTS", HierarchyLevel: 1}, {SourceID: "b", Role: "CONTESTS", HierarchyLevel: 1}}, "MIXED"},
		{"retracted ignored", []SourceEvidence{{Role: "SUPPORTS", HierarchyLevel: 1, Retracted: true}}, "UNSOURCED"},
	}
	for _, c := range cases {
		ind, err := Assess(c.src)
		if err != nil {
			t.Fatal(err)
		}
		if ind.Label != c.want {
			t.Errorf("%s: %s (b=%.2f d=%.2f u=%.2f), want %s", c.name, ind.Label, ind.Report.Result.Belief, ind.Report.Result.Disbelief, ind.Report.Result.Uncertainty, c.want)
		}
		if err := ind.Report.Result.Validate(); err != nil {
			t.Error(err)
		}
	}
	// Five syndicated copies of one article are one line of evidence, not five.
	var copies []SourceEvidence
	for i := 0; i < 5; i++ {
		copies = append(copies, SourceEvidence{SourceID: string(rune('a' + i)), Role: "SUPPORTS", HierarchyLevel: 4, IndependenceGroup: "wire-story"})
	}
	one, _ := Assess(copies[:1])
	five, _ := Assess(copies)
	if five.IndependentGroups != 1 || five.Report.Result.Belief != one.Report.Result.Belief {
		t.Fatalf("dependent copies must not add up: %+v vs %+v", five.Report.Result, one.Report.Result)
	}
}
