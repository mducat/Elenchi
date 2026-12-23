package argumentation

import (
	"context"
	"sort"

	"elenchi/internal/snapshot"
)

// What would change a conclusion (§7.5, beyond single changes). The search enumerates
// small sets of hypothetical moves in the debate — an objection refuted or upheld, an
// argument accepted or rejected, a critical question conceded, two adjacent values swapped
// in the profile — re-evaluates the snapshot under each set and keeps the minimal sets
// that change the target statement's status. Only moves that can reach the target
// through supports and attacks are considered. The search is bounded: an empty answer
// within the budget is not proof that the conclusion is robust.

type ChangeType string

const (
	RefuteObjection ChangeType = "REFUTE_OBJECTION" // a validated conflict is withdrawn or refuted
	UpholdObjection ChangeType = "UPHOLD_OBJECTION" // a proposed conflict is validated
	RejectArgument  ChangeType = "REJECT_ARGUMENT"  // a validated inference is judged not to hold
	AcceptArgument  ChangeType = "ACCEPT_ARGUMENT"  // a proposed inference is validated
	ConcedeQuestion ChangeType = "CONCEDE_QUESTION" // an open critical question is answered against its argument
	SwapValues      ChangeType = "SWAP_VALUES"      // two adjacent priorities of the profile trade places
)

// Change is one hypothetical move. Subject/Object are statements that let a reader
// recognise it: the objecting claim and the claim it targets, or an argument's
// conclusion; Values holds the swapped pair (higher first, as it would become).
type Change struct {
	Type     ChangeType `json:"type"`
	TargetID string     `json:"target_id,omitempty"` // conflict, inference or critical question
	Subject  string     `json:"subject_statement_id,omitempty"`
	Object   string     `json:"object_statement_id,omitempty"`
	Values   []string   `json:"values,omitempty"`
}

type ChangeSet struct {
	Changes     []Change `json:"changes"`
	NewStatus   string   `json:"new_status"`
	AlsoChanges []string `json:"also_changes"` // other statements whose status would change
}

type WhatIfResult struct {
	StatementID   string      `json:"statement_id"`
	CurrentStatus string      `json:"current_status"`
	MaxChanges    int         `json:"max_changes"`
	Candidates    int         `json:"candidates"`
	Checked       int         `json:"checked"`
	Complete      bool        `json:"complete"` // every combination up to MaxChanges was checked
	Sets          []ChangeSet `json:"sets"`
}

// WhatIfOptions bounds the search.
type WhatIfOptions struct {
	MaxChanges    int // set size, 1..3
	MaxChecks     int // re-evaluations
	MaxCandidates int // moves considered (closest to the target first)
	MaxResults    int
}

func DefaultWhatIf() WhatIfOptions {
	return WhatIfOptions{MaxChanges: 2, MaxChecks: 600, MaxCandidates: 40, MaxResults: 12}
}

// statuses evaluates a snapshot and returns the statement statuses (nil when the
// extension search ran out of budget: an incomplete answer is not compared).
func statuses(ctx context.Context, s *snapshot.Snapshot, sem Semantics, p Profile, b Budget) map[string]string {
	m := Build(s)
	values := map[string][]string{}
	for _, inf := range s.Inferences {
		values[inferenceArg(inf.ID)] = inf.Values
	}
	raw := make([]Attack, 0, len(m.Attacks))
	for _, a := range m.Attacks {
		raw = append(raw, Attack{From: a.From, To: a.To})
	}
	defeats, _ := ApplyValuePreferences(raw, values, p)
	labels, exts, _, err := computeSemantics(ctx, m.framework(defeats), sem, b)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, r := range statementStatuses(s, m, labels, exts, sem, true) {
		out[r.StatementID] = r.Status
	}
	return out
}

// relevant returns the statements and inferences that can influence target, with
// their distance (in hops) from it.
func relevant(s *snapshot.Snapshot, target string) map[string]int {
	dist := map[string]int{target: 0}
	queue := []string{target}
	add := func(id string, d int) {
		if id == "" {
			return
		}
		if _, ok := dist[id]; !ok {
			dist[id] = d
			queue = append(queue, id)
		}
	}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		d := dist[x] + 1
		for _, inf := range s.Inferences {
			if inf.Status == "REJECTED" || inf.Status == "RETRACTED" {
				continue
			}
			if inf.ConclusionID == x {
				add(inf.ID, d)
			}
			if inf.ID == x {
				for _, p := range inf.Premises {
					add(p, d)
				}
			}
		}
		for _, c := range s.Conflicts {
			if c.Status == "REJECTED" || c.Status == "RETRACTED" {
				continue
			}
			if c.TargetStatementID == x || c.TargetInferenceID == x {
				add(c.SourceStatementID, d)
				add(c.SourceInferenceID, d)
			}
		}
		for _, r := range s.Relations {
			if r.Kind == "DUPLICATE_OF" && r.FromID == x {
				add(r.ToID, d)
			} else if r.Kind == "DUPLICATE_OF" && r.ToID == x {
				add(r.FromID, d)
			}
		}
	}
	return dist
}

type candidate struct {
	change Change
	dist   int
	apply  func(s *snapshot.Snapshot, p *Profile)
}

func candidates(s *snapshot.Snapshot, target string, p Profile) []candidate {
	dist := relevant(s, target)
	conclusion := map[string]string{}
	for _, inf := range s.Inferences {
		conclusion[inf.ID] = inf.ConclusionID
	}
	stmtOf := func(stmt, inf string) string {
		if stmt != "" {
			return stmt
		}
		return conclusion[inf]
	}
	var out []candidate
	for i, c := range s.Conflicts {
		tgt := c.TargetStatementID + c.TargetInferenceID
		d, ok := dist[tgt]
		if !ok {
			continue
		}
		i := i
		ch := Change{TargetID: c.ID, Subject: stmtOf(c.SourceStatementID, c.SourceInferenceID), Object: stmtOf(c.TargetStatementID, c.TargetInferenceID)}
		switch c.Status {
		case "VALIDATED":
			ch.Type = RefuteObjection
			out = append(out, candidate{ch, d, func(s *snapshot.Snapshot, _ *Profile) { s.Conflicts[i].Status = "REJECTED" }})
		case "PROPOSED":
			ch.Type = UpholdObjection
			out = append(out, candidate{ch, d, func(s *snapshot.Snapshot, _ *Profile) { s.Conflicts[i].Status = "VALIDATED" }})
		}
	}
	for i, inf := range s.Inferences {
		d, ok := dist[inf.ID]
		if !ok {
			continue
		}
		i := i
		ch := Change{TargetID: inf.ID, Object: inf.ConclusionID}
		if len(inf.Premises) > 0 {
			ch.Subject = inf.Premises[0]
		}
		switch inf.Status {
		case "VALIDATED":
			ch.Type = RejectArgument
			out = append(out, candidate{ch, d, func(s *snapshot.Snapshot, _ *Profile) { s.Inferences[i].Status = "REJECTED" }})
		case "PROPOSED":
			ch.Type = AcceptArgument
			out = append(out, candidate{ch, d, func(s *snapshot.Snapshot, _ *Profile) { s.Inferences[i].Status = "VALIDATED" }})
		}
	}
	for _, q := range s.CriticalQuestions {
		d, ok := dist[q.InferenceID]
		if !ok || q.Status != "OPEN" {
			continue
		}
		q := q
		sim := "whatif-cq:" + q.ID
		ch := Change{Type: ConcedeQuestion, TargetID: q.ID, Object: conclusion[q.InferenceID]}
		out = append(out, candidate{ch, d + 1, func(s *snapshot.Snapshot, _ *Profile) {
			s.Statements = append(s.Statements, snapshot.Statement{ID: sim, Kind: "FACT", Status: "UNVERIFIED"})
			s.Conflicts = append(s.Conflicts, snapshot.Conflict{ID: sim, Kind: "UNDERCUT", SourceStatementID: sim, TargetInferenceID: q.InferenceID, Status: "VALIDATED"})
		}})
	}
	// Value swaps only matter for values carried by relevant arguments.
	carried := map[string]bool{}
	for _, inf := range s.Inferences {
		if _, ok := dist[inf.ID]; ok {
			for _, v := range inf.Values {
				carried[v] = true
			}
		}
	}
	for k := 0; k+1 < len(p.Priorities); k++ {
		a, b := p.Priorities[k], p.Priorities[k+1]
		if !carried[a] && !carried[b] {
			continue
		}
		k := k
		out = append(out, candidate{Change{Type: SwapValues, Values: []string{b, a}}, 2, func(_ *snapshot.Snapshot, p *Profile) {
			p.Priorities[k], p.Priorities[k+1] = p.Priorities[k+1], p.Priorities[k]
		}})
	}
	order := map[ChangeType]int{RefuteObjection: 0, ConcedeQuestion: 1, RejectArgument: 2, UpholdObjection: 3, AcceptArgument: 4, SwapValues: 5}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].dist != out[j].dist {
			return out[i].dist < out[j].dist
		}
		if order[out[i].change.Type] != order[out[j].change.Type] {
			return order[out[i].change.Type] < order[out[j].change.Type]
		}
		return out[i].change.TargetID+stringsJoin(out[i].change.Values) < out[j].change.TargetID+stringsJoin(out[j].change.Values)
	})
	return out
}

func stringsJoin(v []string) string {
	s := ""
	for _, x := range v {
		s += x
	}
	return s
}

// clone copies the parts of a snapshot that candidate moves modify.
func clone(s *snapshot.Snapshot) *snapshot.Snapshot {
	c := *s
	c.Statements = append([]snapshot.Statement{}, s.Statements...)
	c.Inferences = append([]snapshot.Inference{}, s.Inferences...)
	c.Conflicts = append([]snapshot.Conflict{}, s.Conflicts...)
	return &c
}

// WhatIf searches the minimal sets of moves (up to opt.MaxChanges) that change the
// status of target.
func WhatIf(ctx context.Context, s *snapshot.Snapshot, target string, sem Semantics, p Profile, b Budget, opt WhatIfOptions) WhatIfResult {
	opt.MaxChanges = min(max(opt.MaxChanges, 1), 3)
	base := statuses(ctx, s, sem, p, b)
	res := WhatIfResult{StatementID: target, CurrentStatus: base[target], MaxChanges: opt.MaxChanges, Sets: []ChangeSet{}, Complete: true}
	if base == nil {
		res.Complete = false
		return res
	}
	cands := candidates(s, target, p)
	if len(cands) > opt.MaxCandidates {
		cands = cands[:opt.MaxCandidates]
		res.Complete = false
	}
	res.Candidates = len(cands)

	var found [][]int
	supersetOfFound := func(set []int) bool {
	next:
		for _, f := range found {
			for _, x := range f {
				if !containsInt(set, x) {
					continue next
				}
			}
			return true
		}
		return false
	}
	try := func(set []int) {
		alt := clone(s)
		prof := Profile{ID: p.ID, Priorities: append([]string{}, p.Priorities...)}
		for _, k := range set {
			cands[k].apply(alt, &prof)
		}
		after := statuses(ctx, alt, sem, prof, b)
		res.Checked++
		if after == nil || after[target] == base[target] {
			return
		}
		cs := ChangeSet{NewStatus: after[target], AlsoChanges: []string{}}
		for _, k := range set {
			cs.Changes = append(cs.Changes, cands[k].change)
		}
		for _, st := range s.Statements {
			if st.ID != target && after[st.ID] != base[st.ID] {
				cs.AlsoChanges = append(cs.AlsoChanges, st.ID)
			}
		}
		found = append(found, append([]int{}, set...))
		res.Sets = append(res.Sets, cs)
	}

	// Breadth first by set size, so every reported set is minimal.
	var combo func(start int, set []int, size int) bool
	combo = func(start int, set []int, size int) bool {
		if len(set) == size {
			if supersetOfFound(set) {
				return true
			}
			if res.Checked >= opt.MaxChecks || ctx.Err() != nil || len(res.Sets) >= opt.MaxResults {
				res.Complete = false
				return false
			}
			try(set)
			return true
		}
		for k := start; k < len(cands); k++ {
			if !combo(k+1, append(set, k), size) {
				return false
			}
		}
		return true
	}
	for size := 1; size <= opt.MaxChanges; size++ {
		if !combo(0, nil, size) {
			break
		}
	}
	return res
}

func containsInt(xs []int, x int) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
