package analysis

import (
	"strings"
	"testing"

	"elenchi/analysis/match"
)

func englishAnalyzer(t testing.TB) *Analyzer {
	t.Helper()
	a, err := English()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// score compares the pairs of a file and counts those read right and the wrong links.
func score(t *testing.T, a *Analyzer, path string) (right, wrong int) {
	total, good := map[string]int{}, map[string]int{}
	for _, r := range rows(t, path) {
		got := a.Compare(r[2], r[3])
		total[r[1]]++
		if verdict(got) == r[1] {
			good[r[1]]++
			right++
			continue
		}
		if got.Verdict.Linked() {
			wrong++
		}
		if strings.Contains(path, "dev") {
			f := func(s string) (out []string) {
				for _, c := range a.Parse(s) {
					out = append(out, c.Frame.String())
				}
				return out
			}
			t.Logf("%s, want %s %v\n  %s\n    %v\n  %s\n    %v", got.Verdict, r[1], got.Reasons, r[2], f(r[2]), r[3], f(r[3]))
		}
	}
	for _, v := range []string{"same", "refines", "opposite", "quantity", "none"} {
		t.Logf("%s: %d/%d", v, good[v], total[v])
	}
	t.Logf("%s: %d right, %d wrong links", path, right, wrong)
	return right, wrong
}

// The two files hold the same pairs as the French ones. The errors of the second were read after
// its first run and none was corrected: write new pairs before measuring the next change.
func TestEnglishPairs(t *testing.T) {
	a := englishAnalyzer(t)
	for path, known := range map[string][2]int{"testdata/en/pairs_dev.tsv": {79, 1}, "testdata/en/pairs_holdout.tsv": {83, 1}} {
		if right, wrong := score(t, a, path); right < known[0] || wrong > known[1] {
			t.Errorf("%s: %d right and %d wrong links, was %d and %d", path, right, wrong, known[0], known[1])
		}
	}
}

func TestEnglishLookalikes(t *testing.T) {
	a := englishAnalyzer(t)
	for _, c := range [][3]string{
		{"same", "Cars pollute the city", "The city is polluted by cars"},
		{"same", "I think that traffic has fallen", "Traffic has decreased"},
		{"same", "It is important to protect bees", "Bees must be protected"},
		{"same", "Voting must be compulsory", "We must make voting compulsory"},
		{"opposite", "It is false that traffic has fallen", "Traffic has fallen"},
		{"opposite", "Traffic didn’t fall", "Traffic fell"},
		{"opposite", "We should ban cars in town", "We should not ban cars in town"},
		{"opposite", "I am for a carbon tax", "I am against a carbon tax"},
		{"quantity", "One adult in three smokes", "One adult in five smokes"},
		{"none", "Buses reduce traffic", "Bikes reduce traffic"},
		{"none", "Traffic has fallen in London", "Traffic has fallen in Brussels"},
		{"none", "The bus is more expensive than the car", "The car is more expensive than the bus"},
		{"none", "The mayor wants to close the centre", "The centre is closed"},
		{"none", "Traffic will fall", "Traffic fell"},
		{"none", "Do cars pollute?", "Cars pollute"},
		{"none", "The EU has", "The EU has an army"},
	} {
		if got := a.Compare(c[1], c[2]); verdict(got) != c[0] {
			t.Errorf("%q / %q: %s, want %s %v", c[1], c[2], got.Verdict, c[0], got.Reasons)
		}
	}
	if r := a.Repeats([]Statement{{"1", "We need a common language"}, {"2", "Instead of fighting, we need a common language"}}); len(r) > 0 {
		t.Errorf("a clause left out was not noticed: %v", r)
	}
}

func TestEnglishRepeats(t *testing.T) {
	a := englishAnalyzer(t)
	for _, c := range []struct {
		one, other string
		want       bool
	}{
		{"Stop animal testing in the EU", "Animal testing must end in the EU", true},
		{"We should support this proposal to ban cars", "I support this proposal", false},
		{"I agree with this idea", "I support this proposal", false}, // two proposals, maybe
		{"GMT-1 should read GMT+1", "GMT+1 should read GMT-1", false},
		{"This should be banned", "This must be banned", false},
		{"They pollute the city", "The city is polluted by them", false},
		{"Cars pollute the city", "The city is polluted by cars", true},
		{"Cars do not pollute the city", "The city is polluted by cars", false},
		{"I support a carbon tax", "I am for a carbon tax", true},
	} {
		if got := len(a.Repeats([]Statement{{"1", c.one}, {"2", c.other}})) > 0; got != c.want {
			t.Errorf("%q / %q: %t %v %v", c.one, c.other, got, a.Parse(c.one), a.Parse(c.other))
		}
	}
}

func TestEnglishNeverPanics(t *testing.T) {
	a := englishAnalyzer(t)
	words := strings.Fields("Closing the centre , . to cars not that who if when is has done of a more than 30 % half it must see and so reduces better ' 's don't too many there no one in five make less London for by with")
	seed := uint32(1)
	for range 20000 {
		var b strings.Builder
		for range seed % 9 {
			seed = seed*1664525 + 1013904223
			b.WriteString(words[int(seed>>8)%len(words)] + " ")
		}
		seed = seed*1664525 + 1013904223
		for _, c := range a.Parse(b.String()) {
			_ = c.Frame.String()
			_ = match.Keys(a.graph, c.Frame)
		}
	}
}
