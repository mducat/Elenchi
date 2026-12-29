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

// score compares the pairs of a file and gives those read right, the links missed and the wrong
// links, by verdict wanted.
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

func TestEnglishDevPairs(t *testing.T) {
	score(t, englishAnalyzer(t), "testdata/en/pairs_dev.tsv")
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
