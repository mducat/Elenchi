package analysis

import (
	"maps"
	"slices"
	"testing"
)

// tally counts the verdicts on a file of pairs: right, missed (a link not seen) and wrong
// (a link that does not exist, or of another kind).
type tally struct{ right, missed, wrong, total int }

func measure(t *testing.T, a *Analyzer, path string, show bool) (all tally, by map[string]tally) {
	by = map[string]tally{}
	for _, r := range rows(t, path) {
		got := verdict(a.Compare(r[2], r[3]))
		for _, key := range []string{r[0], "= " + r[1]} {
			c := by[key]
			count(&c, got, r[1])
			by[key] = c
		}
		count(&all, got, r[1])
		if show && got != r[1] {
			t.Logf("%s, want %s: %s / %s", got, r[1], r[2], r[3])
		}
	}
	return all, by
}

func count(c *tally, got, want string) {
	c.total++
	switch {
	case got == want:
		c.right++
	case got == "none":
		c.missed++
	default:
		c.wrong++
	}
}

// TestTopicPairs measures the comparison on ten subjects. It fails when a wrong link
// appears beyond those known: a missed link costs little, a wrong one misleads. The known
// ones say "refines" for "same": "les maisons" for "les logements".
func TestTopicPairs(t *testing.T) {
	a := analyzer(t)
	for path, known := range map[string]int{"testdata/pairs_topics_dev.tsv": 2, "testdata/pairs_topics_holdout.tsv": 0} {
		all, by := measure(t, a, path, testing.Verbose())
		for _, k := range slices.Sorted(maps.Keys(by)) {
			t.Logf("%-14s %d/%d right, %d missed, %d wrong", k, by[k].right, by[k].total, by[k].missed, by[k].wrong)
		}
		t.Logf("%s: %d/%d right, %d missed, %d wrong", path, all.right, all.total, all.missed, all.wrong)
		if all.wrong > known {
			t.Errorf("%s: %d wrong links, at most %d known", path, all.wrong, known)
		}
	}
}
