package argumentation

import (
	"cmp"
	"context"
	"fmt"
	"math/bits"
	"slices"
)

// Preferred and stable extensions, found without listing them.
//
// Every preferred extension contains the grounded extension and excludes what it attacks (the
// grounded extension is the least complete one), so only the arguments the grounded labelling
// leaves UNDEC are open. Those fall into separate clashes, groups of arguments that no attack
// links together: an extension is the grounded one plus a choice in each clash, made
// independently of the others. Each clash is therefore searched on its own, and what is true of
// an argument in its clash is true of it in the whole debate. Twenty clashes with two sides make
// a million extensions, but only forty choices.

// workPerStep is how many attacks followed, or words compared, cost as much as one search node,
// so that the budget bounds the time spent whatever the shape of the graph.
const workPerStep = 256

// acceptance is what the extensions found say of an argument. When it is not settled, the
// search stopped early: false then means "not known to be".
type acceptance struct{ credulous, skeptical, settled bool }

// solution is the outcome of a semantics on a framework, by position in f.Args.
type solution struct {
	f        *Framework
	sem      Semantics
	labels   []Label // grounded
	accepted []acceptance
	clashes  []*clash
	complete bool
	steps    int
}

// solve runs a semantics. When the budget or ctx runs out it returns what was found, together
// with the error.
func solve(ctx context.Context, f *Framework, sem Semantics, budget int) (*solution, error) {
	sol := &solution{f: f, sem: sem, labels: f.groundedWithout(nil), complete: true, steps: len(f.Args)}
	switch sem {
	case SemGrounded:
		return sol, nil
	case SemPreferred, SemStable:
	default:
		return nil, fmt.Errorf("unknown semantics %q", sem)
	}

	sol.steps = 0
	sol.clashes = f.clashes(sol.labels)
	// The smallest first: a clash too large to solve must not keep the others from being solved.
	order := slices.Clone(sol.clashes)
	slices.SortStableFunc(order, func(a, b *clash) int { return cmp.Compare(len(a.args), len(b.args)) })
	var err error
	for _, c := range order {
		if err == nil {
			var steps int
			steps, err = c.search(ctx, budget-sol.steps)
			sol.steps += steps
		}
		c.complete = err == nil
		if sem == SemStable {
			c.keepStable()
		}
		if c.complete && len(c.found) == 0 { // no stable extension at all, whatever the others say
			sol.accepted = make([]acceptance, len(f.Args))
			for i := range sol.accepted {
				sol.accepted[i].settled = true
			}
			return sol, nil
		}
	}
	sol.complete = err == nil
	sol.read()
	return sol, err
}

// read tells, for each argument, whether some extension has it and whether all do.
func (sol *solution) read() {
	// With the stable semantics, a clash where nothing was found yet may well have nothing: no
	// argument is then known to be in an extension of the whole debate.
	exists := sol.sem != SemStable || !slices.ContainsFunc(sol.clashes, func(c *clash) bool { return len(c.found) == 0 })
	sol.accepted = make([]acceptance, len(sol.f.Args))
	for i, l := range sol.labels {
		sol.accepted[i] = acceptance{credulous: l == In, skeptical: l == In, settled: true}
	}
	for _, c := range sol.clashes {
		for k, i := range c.args {
			n := 0
			for _, e := range c.found {
				if e.has(k) {
					n++
				}
			}
			sol.accepted[i] = acceptance{
				credulous: n > 0 && exists,
				skeptical: n > 0 && c.complete && n == len(c.found),
				settled:   c.complete && (exists || n == 0),
			}
		}
	}
}

// status is the status of a statement concluded by the arguments given.
func (sol *solution) status(args []string) string {
	if len(args) == 0 {
		return "NOT_EVALUATED"
	}
	if sol.sem == SemGrounded {
		return groundedStatus(args, func(a string) Label { return sol.labels[sol.f.index[a]] })
	}
	any := acceptance{settled: true}
	for _, arg := range args {
		a := sol.accepted[sol.f.index[arg]]
		any.credulous = any.credulous || a.credulous
		any.skeptical = any.skeptical || a.skeptical
		any.settled = any.settled && a.settled
	}
	switch {
	case any.skeptical:
		return "SKEPTICALLY_ACCEPTED"
	case any.credulous:
		return "CREDULOUSLY_ACCEPTED"
	case any.settled:
		return "REJECTED"
	}
	return "UNDECIDED" // the search was cut short: absence from what it found proves nothing
}

// groundedStatus is the grounded status of a statement concluded by the arguments given.
func groundedStatus[A any](args []A, label func(A) Label) string {
	if len(args) == 0 {
		return "NOT_EVALUATED"
	}
	status := "REJECTED"
	for _, a := range args {
		switch label(a) {
		case In:
			return "ACCEPTED"
		case Undec:
			status = "UNDECIDED"
		}
	}
	return status
}

// list writes out the extensions, until they have more members than max in all, and reports
// whether that is all of them. In a clash where the search found nothing in time, none of the
// arguments is taken: the sets listed are then admissible, but not known to be maximal.
func (sol *solution) list(max int) ([][]string, bool) {
	var ground []int
	for i, l := range sol.labels {
		if l == In {
			ground = append(ground, i)
		}
	}
	out := [][]string{}
	if sol.sem == SemStable && slices.ContainsFunc(sol.clashes, func(c *clash) bool { return len(c.found) == 0 }) {
		return out, true
	}
	choice := make([]int, len(sol.clashes))
	for {
		members := slices.Clone(ground)
		for k, c := range sol.clashes {
			if len(c.found) == 0 {
				continue
			}
			e := c.found[choice[k]]
			for j := e.next(0); j >= 0; j = e.next(j + 1) {
				members = append(members, c.args[j])
			}
		}
		if max -= len(members) + 1; max < 0 {
			return out, false
		}
		slices.Sort(members)
		ext := make([]string, len(members))
		for k, i := range members {
			ext[k] = sol.f.Args[i]
		}
		out = append(out, ext)

		// Next choice, the last clash turning fastest.
		k := len(choice) - 1
		for ; k >= 0; k-- {
			if choice[k]++; choice[k] < len(sol.clashes[k].found) {
				break
			}
			choice[k] = 0
		}
		if k < 0 {
			return out, true
		}
	}
}

// bitset is a set of small integers.
type bitset []uint64

func newBitset(n int) bitset    { return make(bitset, (n+63)/64) }
func (b bitset) has(i int) bool { return b[i/64]&(1<<(i%64)) != 0 }
func (b bitset) set(i int)      { b[i/64] |= 1 << (i % 64) }
func (b bitset) clear(i int)    { b[i/64] &^= 1 << (i % 64) }
func (b bitset) within(o bitset) bool {
	for i, w := range b {
		if w&^o[i] != 0 {
			return false
		}
	}
	return true
}

// next is the first member at i or after, or -1.
func (b bitset) next(i int) int {
	for w := i / 64; w < len(b); w++ {
		word := b[w]
		if w == i/64 {
			word &= ^uint64(0) << (i % 64)
		}
		if word != 0 {
			return w*64 + bits.TrailingZeros64(word)
		}
	}
	return -1
}

// clash is a group of arguments the grounded labelling leaves open, linked by attacks, and the
// search for its preferred extensions. Arguments are numbered by their position in args.
type clash struct {
	args      []int // positions in the framework
	attackers [][]int
	attacks   [][]int

	in   bitset // taken
	open bitset // not decided yet
	may  bitset // taken or open
	// For each argument: how many of its attackers may still be taken, how many are, and how
	// many arguments it attacks are.
	mayDefend, defended, threatens []int
	trail                          []decision

	found    []bitset // maximal admissible sets
	complete bool     // found has them all

	work, budget int
	ctx          context.Context
}

type decision struct {
	arg int
	in  bool
}

// clashes groups the UNDEC arguments. An attacker outside their clash is always OUT, so what the
// grounded extension attacks: every member is defended against it.
func (f *Framework) clashes(labels []Label) []*clash {
	var out []*clash
	local := make([]int, len(f.Args))
	seen := make([]bool, len(f.Args))
	for start, l := range labels {
		if l != Undec || seen[start] {
			continue
		}
		seen[start] = true
		c := &clash{args: []int{start}}
		for k := 0; k < len(c.args); k++ {
			for _, near := range [][]int{f.attackersOf[c.args[k]], f.attacksOf[c.args[k]]} {
				for _, i := range near {
					if labels[i] == Undec && !seen[i] {
						seen[i] = true
						c.args = append(c.args, i)
					}
				}
			}
		}
		// The most contested first: deciding them decides the most others.
		slices.SortFunc(c.args, func(a, b int) int {
			links := func(i int) int { return len(f.attackersOf[i]) + len(f.attacksOf[i]) }
			return cmp.Or(cmp.Compare(links(b), links(a)), cmp.Compare(a, b))
		})
		for k, i := range c.args {
			local[i] = k
		}
		within := func(all []int) []int {
			var in []int
			for _, i := range all {
				if labels[i] == Undec {
					in = append(in, local[i])
				}
			}
			return in
		}
		for _, i := range c.args {
			c.attackers = append(c.attackers, within(f.attackersOf[i]))
			c.attacks = append(c.attacks, within(f.attacksOf[i]))
		}
		out = append(out, c)
	}
	return out
}

// search finds the preferred extensions of the clash by backtracking, taking an argument before
// trying without it. A set is thus always met after those that contain it, which is how the sets
// that are not maximal are told apart. It returns the steps used.
func (c *clash) search(ctx context.Context, budget int) (int, error) {
	n := len(c.args)
	c.ctx, c.budget = ctx, budget
	c.in, c.open, c.may = newBitset(n), newBitset(n), newBitset(n)
	c.mayDefend, c.defended, c.threatens = make([]int, n), make([]int, n), make([]int, n)
	for i := range c.args {
		c.open.set(i)
		c.may.set(i)
		c.mayDefend[i] = len(c.attackers[i])
	}
	var self []decision
	for i := range c.args {
		if slices.Contains(c.attacks[i], i) { // attacks itself: never taken
			self = append(self, decision{i, false})
		}
	}
	err := c.explore(0, self)
	return c.steps(), err
}

func (c *clash) steps() int { return c.work / workPerStep }

// explore searches every set that agrees with the decisions made so far and with those given.
// Every argument before from is decided.
func (c *clash) explore(from int, given []decision) error {
	c.work += workPerStep
	if c.steps() > c.budget {
		return ErrBudgetExhausted
	}
	if err := c.ctx.Err(); err != nil {
		return err
	}
	mark := len(c.trail)
	defer c.undo(mark)
	if !c.decide(given) {
		return nil
	}
	for _, e := range c.found {
		c.work += len(c.may)
		if c.may.within(e) {
			return nil // nothing new to find here
		}
	}
	i := c.open.next(from)
	if i < 0 {
		c.found = append(c.found, slices.Clone(c.in))
		return nil
	}
	if err := c.explore(i, []decision{{i, true}}); err != nil {
		return err
	}
	return c.explore(i, []decision{{i, false}})
}

// decide records decisions and all that follows from them, and reports false when they cannot
// all hold in an admissible set.
func (c *clash) decide(queue []decision) bool {
	for len(queue) > 0 {
		d := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if !c.open.has(d.arg) {
			if c.in.has(d.arg) != d.in {
				return false
			}
			continue
		}
		c.apply(d, 1)
		c.trail = append(c.trail, d)

		check := c.attacks[d.arg] // they have one possible attacker less
		if d.in {
			for _, near := range [][]int{c.attackers[d.arg], c.attacks[d.arg]} {
				for _, i := range near {
					queue = append(queue, decision{i, false})
				}
			}
			check = c.attackers[d.arg] // they have to be attacked back
		}
		for _, b := range check {
			switch {
			case c.mayDefend[b] == 0: // nothing can answer b: what it attacks cannot be taken
				c.work += len(c.attacks[b])
				for _, i := range c.attacks[b] {
					queue = append(queue, decision{i, false})
				}
			case c.mayDefend[b] == 1 && c.defended[b] == 0 && c.threatens[b] > 0: // only one answer left
				c.work += len(c.attackers[b])
				for _, i := range c.attackers[b] {
					if c.may.has(i) {
						queue = append(queue, decision{i, true})
					}
				}
			}
		}
	}
	return true
}

// undo takes back the decisions made since mark.
func (c *clash) undo(mark int) {
	for len(c.trail) > mark {
		c.apply(c.trail[len(c.trail)-1], -1)
		c.trail = c.trail[:len(c.trail)-1]
	}
}

// apply makes a decision (by = 1) or takes it back (by = -1).
func (c *clash) apply(d decision, by int) {
	c.work += len(c.attacks[d.arg])
	if by > 0 {
		c.open.clear(d.arg)
	} else {
		c.open.set(d.arg)
	}
	if !d.in {
		if by > 0 {
			c.may.clear(d.arg)
		} else {
			c.may.set(d.arg)
		}
		for _, i := range c.attacks[d.arg] {
			c.mayDefend[i] -= by
		}
		return
	}
	if by > 0 {
		c.in.set(d.arg)
	} else {
		c.in.clear(d.arg)
	}
	for _, i := range c.attacks[d.arg] {
		c.defended[i] += by
	}
	c.work += len(c.attackers[d.arg])
	for _, i := range c.attackers[d.arg] {
		c.threatens[i] += by
	}
}

// keepStable keeps the sets that attack every other argument of the clash.
func (c *clash) keepStable() {
	c.found = slices.DeleteFunc(c.found, func(e bitset) bool {
		for i := range c.args {
			if !e.has(i) && !slices.ContainsFunc(c.attackers[i], e.has) {
				return true
			}
		}
		return false
	})
}
