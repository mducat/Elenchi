package argumentation

import (
	"fmt"
	"strings"
	"testing"
)

// steps reads "a b>c d>e": each argument is named after its text.
func steps(text string) (out []Step) {
	for _, s := range strings.Split(text, ", ") {
		if from, to, ok := strings.Cut(s, ">"); ok {
			out = append(out, Step{ID: s, Premises: strings.Fields(from), Conclusion: to})
		}
	}
	return out
}

func TestStartingPoints(t *testing.T) {
	for _, c := range []struct{ claims, steps, want string }{
		{"a b c", "", "a b c"},
		{"t a b", "a b>t", "a b"},
		{"t a b c", "a>t, b>a", "b c"},
		{"a b", "a>b, b>a", "a"},                    // a circle starts at its first claim
		{"c b a", "a>b, b>a, b>c", "b"},             // not at what follows from it
		{"a b x", "a>b, b>a, x>a", "x"},             // something else holds it up
		{"d c b a", "a>b, b>a, c>d, d>c, a>c", "b"}, // the second circle rests on the first
	} {
		if got := strings.Join(StartingPoints(strings.Fields(c.claims), steps(c.steps)), " "); got != c.want {
			t.Errorf("%s with %s: %q, want %q", c.claims, c.steps, got, c.want)
		}
	}
}

func TestCoherentGroups(t *testing.T) {
	for _, c := range []struct {
		starts, steps string
		clashes       []Clash
		want          string
	}{
		{"a b", "", nil, "a b"},
		{"", "", nil, ""},
		{"a b c", "", []Clash{{Claim: "a", Against: "b"}}, "a c | b c"},
		// The clash is further down: the claims that lead to it are left out in turn.
		{"a b c d", "a b>t", []Clash{{Claim: "c", Against: "t"}}, "a b d | a c d | b c d"},
		// Only the reasoning is contested: it needs both of its reasons.
		{"a b c", "a b>t", []Clash{{Claim: "c", Step: "a b>t"}}, "a b | a c | b c"},
		// t still follows from d.
		{"a c d", "a>t, d>t", []Clash{{Claim: "c", Against: "t"}}, "a d | c"},
		{"a b", "a>x, a>y", []Clash{{Claim: "x", Against: "y"}}, "b"}, // a contradicts itself
		{"a", "a>x, a>y", []Clash{{Claim: "x", Against: "y"}}, ""},
		{"a b c", "", []Clash{{Claim: "a", Against: "b"}, {Claim: "b", Against: "c"}}, "a c | b"},
	} {
		groups, complete := CoherentGroups(strings.Fields(c.starts), steps(c.steps), c.clashes)
		var got []string
		for _, g := range groups {
			got = append(got, strings.Join(g, " "))
		}
		if s := strings.Join(got, " | "); s != c.want || !complete {
			t.Errorf("%s with %s and %v: %q (complete: %v), want %q", c.starts, c.steps, c.clashes, s, complete, c.want)
		}
	}
}

// Many independent clashes make too many groups: the search stops and says so.
func TestCoherentGroupsAreBounded(t *testing.T) {
	var starts []string
	var clashes []Clash
	for i := range 40 {
		a, b := fmt.Sprintf("a%d", i), fmt.Sprintf("b%d", i)
		starts, clashes = append(starts, a, b), append(clashes, Clash{Claim: a, Against: b})
	}
	if groups, complete := CoherentGroups(starts, nil, clashes); complete || len(groups) != maxGroups || len(groups[0]) != 40 {
		t.Errorf("%d groups, complete: %v", len(groups), complete)
	}
}
