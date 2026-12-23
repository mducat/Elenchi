// Package argumentation implements the abstract argumentation semantics used by the
// argumentation engine (§7): Dung grounded / preferred / stable extensions, the
// h-categorizer gradual semantics and value-based (VAF) attack filtering.
//
// Everything here is pure, deterministic computation over an immutable framework.
// Exponential procedures take an explicit step budget so adversarial graphs cannot
// block the service (§7.6, §10.7 "Computational exhaustion").
package argumentation

import (
	"context"
	"errors"
	"sort"
)

// Label is the status of an argument in a labelling.
type Label string

const (
	In    Label = "IN"
	Out   Label = "OUT"
	Undec Label = "UNDEC"
)

// Attack is a directed attack From -> To.
type Attack struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Framework is a Dung abstract argumentation framework (Args, Attacks).
type Framework struct {
	Args    []string
	Attacks []Attack

	attackersOf map[string][]string
	attacksOf   map[string][]string
	index       map[string]int
	grounded    map[string]Label // cached by groundedLabel
}

// NewFramework builds a framework with deterministic (sorted, de-duplicated) arguments
// and attacks. Attacks referencing unknown arguments are dropped.
func NewFramework(args []string, attacks []Attack) *Framework {
	seen := map[string]bool{}
	var as []string
	for _, a := range args {
		if !seen[a] {
			seen[a] = true
			as = append(as, a)
		}
	}
	sort.Strings(as)
	f := &Framework{Args: as, attackersOf: map[string][]string{}, attacksOf: map[string][]string{}, index: map[string]int{}}
	for i, a := range as {
		f.index[a] = i
	}
	dedup := map[Attack]bool{}
	for _, at := range attacks {
		if !seen[at.From] || !seen[at.To] || dedup[at] {
			continue
		}
		dedup[at] = true
		f.Attacks = append(f.Attacks, at)
	}
	sort.Slice(f.Attacks, func(i, j int) bool {
		if f.Attacks[i].From != f.Attacks[j].From {
			return f.Attacks[i].From < f.Attacks[j].From
		}
		return f.Attacks[i].To < f.Attacks[j].To
	})
	for _, at := range f.Attacks {
		f.attackersOf[at.To] = append(f.attackersOf[at.To], at.From)
		f.attacksOf[at.From] = append(f.attacksOf[at.From], at.To)
	}
	return f
}

// AttackersOf returns the attackers of a (sorted).
func (f *Framework) AttackersOf(a string) []string { return f.attackersOf[a] }

// Grounded computes the grounded labelling: the least fixpoint of the
// characteristic function. Polynomial; always exists and is unique.
func (f *Framework) Grounded() map[string]Label {
	lab := make(map[string]Label, len(f.Args))
	for _, a := range f.Args {
		lab[a] = Undec
	}
	for changed := true; changed; {
		changed = false
		for _, a := range f.Args {
			if lab[a] != Undec {
				continue
			}
			allOut, someIn := true, false
			for _, b := range f.attackersOf[a] {
				switch lab[b] {
				case In:
					someIn = true
				case Undec:
					allOut = false
				}
			}
			switch {
			case someIn:
				lab[a] = Out
				changed = true
			case allOut:
				lab[a] = In
				changed = true
			}
		}
	}
	return lab
}

// groundedLabel returns a's grounded label, computing the labelling once.
func (f *Framework) groundedLabel(a string) Label {
	if f.grounded == nil {
		f.grounded = f.Grounded()
	}
	return f.grounded[a]
}

// ErrBudgetExhausted is returned (with partial results) when a search exceeds its budget.
var ErrBudgetExhausted = errors.New("argumentation: compute budget exhausted")

// Preferred enumerates the preferred extensions (maximal admissible sets).
//
// Every preferred extension contains the grounded extension and excludes what it
// attacks (the grounded extension is the least complete extension), so only the
// arguments the grounded labelling leaves UNDEC are searched, by backtracking. In a
// real debate that is usually a handful of arguments around a genuine clash, not the
// whole framework. The budget bounds the number of search nodes; when exhausted,
// the extensions found so far are returned with ErrBudgetExhausted so callers can
// publish a PARTIAL result instead of failing.
func (f *Framework) Preferred(ctx context.Context, budget int) ([][]string, int, error) {
	n := len(f.Args)
	in := make([]bool, n)
	var free []int // grounded-UNDEC arguments: the only open decisions
	for i, a := range f.Args {
		switch f.groundedLabel(a) {
		case In:
			in[i] = true
		case Undec:
			free = append(free, i)
		}
	}
	var admissible [][]bool
	steps := 0
	var exhausted error

	conflictsWith := func(i int) bool {
		a := f.Args[i]
		if in[i] {
			return false
		}
		for _, b := range f.attackersOf[a] {
			if b == a || in[f.index[b]] {
				return true
			}
		}
		for _, b := range f.attacksOf[a] {
			if in[f.index[b]] {
				return true
			}
		}
		return false
	}
	isAdmissible := func() bool {
		for i, ok := range in {
			if !ok {
				continue
			}
			for _, b := range f.attackersOf[f.Args[i]] {
				defended := false
				for _, c := range f.attackersOf[b] {
					if in[f.index[c]] {
						defended = true
						break
					}
				}
				if !defended {
					return false
				}
			}
		}
		return true
	}

	var rec func(k int)
	rec = func(k int) {
		if exhausted != nil {
			return
		}
		steps++
		if steps > budget {
			exhausted = ErrBudgetExhausted
			return
		}
		if steps%1024 == 0 && ctx.Err() != nil {
			exhausted = ctx.Err()
			return
		}
		if k == len(free) {
			if isAdmissible() {
				cp := make([]bool, n)
				copy(cp, in)
				admissible = append(admissible, cp)
			}
			return
		}
		i := free[k]
		if !conflictsWith(i) {
			in[i] = true
			rec(k + 1)
			in[i] = false
		}
		rec(k + 1)
	}
	rec(0)

	// Keep maximal sets only.
	var out [][]string
	for i, s := range admissible {
		maximal := true
		for j, t := range admissible {
			if i != j && strictSubset(s, t) {
				maximal = false
				break
			}
		}
		if maximal {
			var ext []string
			for k, ok := range s {
				if ok {
					ext = append(ext, f.Args[k])
				}
			}
			if ext == nil {
				ext = []string{}
			}
			out = append(out, ext)
		}
	}
	out = dedupExtensions(out)
	return out, steps, exhausted
}

// Stable filters preferred extensions to those attacking every outside argument.
// A stable extension may not exist (§7.2).
func (f *Framework) Stable(preferred [][]string) [][]string {
	var out [][]string
	for _, ext := range preferred {
		inSet := map[string]bool{}
		for _, a := range ext {
			inSet[a] = true
		}
		ok := true
		for _, a := range f.Args {
			if inSet[a] {
				continue
			}
			attacked := false
			for _, b := range f.attackersOf[a] {
				if inSet[b] {
					attacked = true
					break
				}
			}
			if !attacked {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, ext)
		}
	}
	return out
}

// HCategorizer computes the h-categorizer strength
//
//	h(a) = 1 / (1 + Σ_{b attacks a} h(b))
//
// by fixpoint iteration (Besnard & Hunter). Values lie in (0, 1]. Callers MUST
// collapse confirmed duplicates first (§7.3), otherwise repetition inflates influence.
func (f *Framework) HCategorizer(maxIter int, eps float64) map[string]float64 {
	h := make(map[string]float64, len(f.Args))
	for _, a := range f.Args {
		h[a] = 1
	}
	for it := 0; it < maxIter; it++ {
		next := make(map[string]float64, len(f.Args))
		delta := 0.0
		for _, a := range f.Args {
			sum := 0.0
			for _, b := range f.attackersOf[a] {
				sum += h[b]
			}
			v := 1 / (1 + sum)
			next[a] = v
			if d := v - h[a]; d > delta {
				delta = d
			} else if -d > delta {
				delta = -d
			}
		}
		h = next
		if delta < eps {
			break
		}
	}
	return h
}

func strictSubset(a, b []bool) bool {
	strict := false
	for i := range a {
		if a[i] && !b[i] {
			return false
		}
		if b[i] && !a[i] {
			strict = true
		}
	}
	return strict
}

func dedupExtensions(exts [][]string) [][]string {
	seen := map[string]bool{}
	var out [][]string
	for _, e := range exts {
		k := ""
		for _, a := range e {
			k += a + "\x00"
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, e)
		}
	}
	return out
}
