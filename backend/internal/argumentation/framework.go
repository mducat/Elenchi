// Package argumentation implements the abstract argumentation semantics used by the
// argumentation engine (§7): Dung grounded / preferred / stable extensions, the
// h-categorizer gradual semantics and value-based (VAF) attack filtering.
//
// Everything here is pure, deterministic computation over an immutable framework.
// Exponential procedures take an explicit step budget so adversarial graphs cannot
// block the service (§7.6, §10.7 "Computational exhaustion").
package argumentation

import (
	"cmp"
	"errors"
	"math"
	"slices"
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

	index       map[string]int
	attackersOf [][]int // by position in Args, sorted
	attacksOf   [][]int
}

// NewFramework builds a framework with deterministic (sorted, de-duplicated) arguments
// and attacks. Attacks referencing unknown arguments are dropped.
func NewFramework(args []string, attacks []Attack) *Framework {
	as := slices.Clone(args)
	slices.Sort(as)
	as = slices.Compact(as)
	f := &Framework{Args: as, index: make(map[string]int, len(as)), attackersOf: make([][]int, len(as)), attacksOf: make([][]int, len(as))}
	for i, a := range as {
		f.index[a] = i
	}
	edges := make([][2]int, 0, len(attacks))
	for _, at := range attacks {
		from, known := f.index[at.From]
		to, ok := f.index[at.To]
		if known && ok {
			edges = append(edges, [2]int{from, to})
		}
	}
	slices.SortFunc(edges, func(a, b [2]int) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	for _, e := range slices.Compact(edges) {
		f.Attacks = append(f.Attacks, Attack{From: as[e[0]], To: as[e[1]]})
		f.attackersOf[e[1]] = append(f.attackersOf[e[1]], e[0])
		f.attacksOf[e[0]] = append(f.attacksOf[e[0]], e[1])
	}
	return f
}

// AttackersOf returns the attackers of a (sorted).
func (f *Framework) AttackersOf(a string) []string {
	i, ok := f.index[a]
	if !ok {
		return nil
	}
	var out []string
	for _, b := range f.attackersOf[i] {
		out = append(out, f.Args[b])
	}
	return out
}

// Grounded computes the grounded labelling: the least fixpoint of the
// characteristic function. Polynomial; always exists and is unique.
func (f *Framework) Grounded() map[string]Label {
	lab := make(map[string]Label, len(f.Args))
	for i, l := range f.groundedWithout(nil) {
		lab[f.Args[i]] = l
	}
	return lab
}

// groundedWithout is the grounded labelling, by position in Args, when each of the arguments
// listed is also attacked by an argument that nothing attacks. It visits each attack at most
// twice.
func (f *Framework) groundedWithout(defeated []int) []Label {
	lab := make([]Label, len(f.Args))
	open := make([]int, len(f.Args)) // attackers that are not OUT
	for i := range lab {
		lab[i], open[i] = Undec, len(f.attackersOf[i])
	}
	var queue []int // arguments decided, whose consequences are to be drawn
	decide := func(i int, l Label) {
		if lab[i] == Undec {
			lab[i] = l
			queue = append(queue, i)
		}
	}
	for _, i := range defeated {
		decide(i, Out)
	}
	for i, n := range open {
		if n == 0 {
			decide(i, In)
		}
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, t := range f.attacksOf[i] {
			if lab[i] == In {
				decide(t, Out)
			} else if open[t]--; open[t] == 0 {
				decide(t, In)
			}
		}
	}
	return lab
}

// ErrBudgetExhausted is returned (with partial results) when a search exceeds its budget.
var ErrBudgetExhausted = errors.New("argumentation: compute budget exhausted")

// HCategorizer computes the h-categorizer strength
//
//	h(a) = 1 / (1 + Σ_{b attacks a} h(b))
//
// by fixpoint iteration (Besnard & Hunter). Values lie in (0, 1]. Callers MUST
// collapse confirmed duplicates first (§7.3), otherwise repetition inflates influence.
func (f *Framework) HCategorizer(maxIter int, eps float64) map[string]float64 {
	h := make([]float64, len(f.Args))
	for i := range h {
		h[i] = 1
	}
	for it := 0; it < maxIter; it++ {
		next := make([]float64, len(h))
		delta := 0.0
		for i := range h {
			sum := 0.0
			for _, b := range f.attackersOf[i] {
				sum += h[b]
			}
			next[i] = 1 / (1 + sum)
			delta = max(delta, math.Abs(next[i]-h[i]))
		}
		h = next
		if delta < eps {
			break
		}
	}
	out := make(map[string]float64, len(h))
	for i, a := range f.Args {
		out[a] = h[i]
	}
	return out
}
