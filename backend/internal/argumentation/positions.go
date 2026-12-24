package argumentation

import (
	"slices"
	"strings"
)

// Reading what one person accepts: where it starts from, and which of these starting points go
// together. Everything here follows from the arguments and the objections they were given; no
// truth is guessed.

// Step is an accepted argument.
type Step struct {
	ID         string
	Premises   []string
	Conclusion string
}

// Clash is an objection of the debate between two things that are accepted: a claim, and another
// claim or the reasoning of an argument.
type Clash struct {
	Claim   string
	Against string // a claim, or "" when it is
	Step    string // the argument it contests
}

// StartingPoints gives the claims that no accepted argument supports, in the order given. When
// arguments turn in circles, the first claim of each circle stands for it.
func StartingPoints(claims []string, steps []Step) []string {
	concluded := map[string]bool{}
	for _, s := range steps {
		concluded[s.Conclusion] = true
	}
	starts := map[string]bool{}
	for _, c := range claims {
		starts[c] = !concluded[c]
	}
	for {
		held, _ := follow(starts, steps)
		var open []string
		for _, c := range claims {
			if !held[c] {
				open = append(open, c)
			}
		}
		if len(open) == 0 {
			break
		}
		// Each of these rests on another of them: one with nothing further up is in the first circle.
		up := map[string]map[string]bool{}
		for _, c := range open {
			up[c] = restsOn(c, open, steps)
		}
		first := open[0]
		for _, c := range open {
			source := true
			for x := range up[c] {
				source = source && up[x][c]
			}
			if source {
				first = c
				break
			}
		}
		starts[first] = true
	}
	var out []string
	for _, c := range claims {
		if starts[c] && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// restsOn gives the claims, among some, that a claim rests on, near or far.
func restsOn(claim string, among []string, steps []Step) map[string]bool {
	seen := map[string]bool{}
	queue := []string{claim}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, s := range steps {
			if s.Conclusion != c {
				continue
			}
			for _, p := range s.Premises {
				if !seen[p] && slices.Contains(among, p) {
					seen[p] = true
					queue = append(queue, p)
				}
			}
		}
	}
	return seen
}

// follow gives the claims that some lead to, themselves included, and the arguments that apply.
func follow(from map[string]bool, steps []Step) (claims, applied map[string]bool) {
	claims, applied = map[string]bool{}, map[string]bool{}
	for c, in := range from {
		if in {
			claims[c] = true
		}
	}
	for again := true; again; {
		again = false
		for _, s := range steps {
			if applied[s.ID] || slices.ContainsFunc(s.Premises, func(p string) bool { return !claims[p] }) {
				continue
			}
			applied[s.ID], claims[s.Conclusion], again = true, true, true
		}
	}
	return claims, applied
}

// Bounds of the search for coherent groups.
const (
	maxGroups      = 8
	maxGroupChecks = 5000
)

// CoherentGroups gives the largest groups of starting points that lead to no clash. There is one
// with all of them when nothing clashes. It reports whether the search was complete.
func CoherentGroups(starts []string, steps []Step, clashes []Clash) (groups [][]string, complete bool) {
	checks := 0
	coherent := func(in map[string]bool) bool {
		checks++
		claims, applied := follow(in, steps)
		return !slices.ContainsFunc(clashes, func(c Clash) bool {
			return claims[c.Claim] && (c.Step == "" && claims[c.Against] || c.Step != "" && applied[c.Step])
		})
	}
	set := func(xs []string) map[string]bool {
		m := map[string]bool{}
		for _, x := range xs {
			m[x] = true
		}
		return m
	}
	without := func(xs []string, x string) []string {
		return slices.DeleteFunc(slices.Clone(xs), func(y string) bool { return y == x })
	}
	complete = true
	seen := map[string]bool{}
	// Whatever is left out of a coherent group breaks every knot, a smallest set that clashes: so
	// each claim of a knot is left out in turn. Going down first, a stopped search has groups to give.
	queue := [][]string{starts}
	for len(queue) > 0 {
		in := queue[0]
		queue = queue[1:]
		key := strings.Join(in, " ")
		if seen[key] {
			continue
		}
		seen[key] = true
		if slices.ContainsFunc(groups, func(g []string) bool {
			return !slices.ContainsFunc(in, func(x string) bool { return !slices.Contains(g, x) })
		}) {
			continue // within one already found
		}
		if checks > maxGroupChecks || len(groups) == maxGroups {
			complete = false
			break
		}
		if coherent(set(in)) {
			// More than needed may have been left out on the way.
			for _, x := range starts {
				if more := append(slices.Clone(in), x); !slices.Contains(in, x) && coherent(set(more)) {
					in = more
				}
			}
			if len(in) > 0 {
				groups = append(groups, slices.DeleteFunc(slices.Clone(starts), func(x string) bool { return !slices.Contains(in, x) }))
			}
			continue
		}
		knot := in
		for _, x := range in {
			if less := without(knot, x); !coherent(set(less)) {
				knot = less
			}
		}
		var next [][]string
		for _, x := range knot {
			next = append(next, without(in, x))
		}
		queue = append(next, queue...)
	}
	// The largest first, then in the order of the starting points.
	slices.SortFunc(groups, func(a, b []string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return slices.CompareFunc(a, b, func(x, y string) int { return slices.Index(starts, x) - slices.Index(starts, y) })
	})
	return groups, complete
}
