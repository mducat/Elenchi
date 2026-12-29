package argumentation

import (
	"context"
	"slices"

	"elenchi/internal/snapshot"
)

// What an answer rests on. Each position of a debate is read with the claims that count for it
// or against it, directly or through others, and with the points that carry it: the smallest
// groups of claims that change its fate once refuted. Refuting a claim here is supposing a new
// objection to it that nothing answers.

// Support is what one position rests on.
type Support struct {
	ID       string
	Standing string // as in Answer, once the claims supposed refuted are
	Links    []SupportLink
	Status   map[string]string // grounded status of the position and of each claim linked to it
	Pivots   [][]string        // groups of claims, all of the same size, that change its fate if refuted together
	Searched int               // every group of this size or less was tried
}

// SupportKind says how a claim bears on another.
type SupportKind string

const (
	LinkReason    SupportKind = "REASON"
	LinkObjection SupportKind = "OBJECTION"
	LinkUndercut  SupportKind = "UNDERCUT" // objects to the reasoning that starts from a claim, not to the claim
)

// SupportLink is a reviewed link: only those count.
type SupportLink struct {
	ID       string // the argument or the objection; the premises of one argument share it
	Kind     SupportKind
	From, To string
	Assumed  bool   // the argument takes it for granted
	Limits   bool   // the objection leaves its target standing, with a limit
	Type     string // of the objection, once somebody said what it does
	Admitted bool   // by the side whose answer it contradicts
}

const (
	maxPivots   = 2     // claims in a group: beyond, there are too many groups to try
	pivotSearch = 6_000 // groups tried in all, shared by the positions
)

// Supports reads what each position of a debate rests on, supposing some claims refuted.
func Supports(ctx context.Context, s *snapshot.Snapshot, refuted []string) ([]Support, error) {
	r := read(s)
	f := r.m.framework(r.m.raw())
	links := r.supportLinks()

	var off []string
	for _, id := range refuted {
		if id = r.find(id); id != "" {
			off = append(off, id)
		}
	}
	// under labels the arguments once more claims are refuted.
	under := func(more ...string) []Label {
		var defeated []int
		for _, a := range r.m.refuted(append(slices.Clone(off), more...)) {
			defeated = append(defeated, f.index[a])
		}
		return f.groundedWithout(defeated)
	}
	status := func(labels []Label, id string) string {
		return groundedStatus(r.m.argsByConclusion[id], func(a string) Label { return labels[f.index[a]] })
	}
	now := under()

	ids := Positions(s)
	out := make([]Support, 0, len(ids))
	for _, id := range ids {
		sup := Support{ID: id, Standing: status(now, id), Status: map[string]string{}}
		holds := sup.Standing == "ACCEPTED"
		sup.Status[id] = sup.Standing
		var candidates []string
		for queue := []string{id}; len(queue) > 0; queue = queue[1:] {
			for _, l := range links[queue[0]] {
				sup.Links = append(sup.Links, l)
				if sup.Status[l.From] != "" {
					continue
				}
				sup.Status[l.From] = status(now, l.From)
				queue = append(queue, l.From)
				if sup.Status[l.From] != "REJECTED" { // refuting what has fallen changes nothing
					candidates = append(candidates, l.From)
				}
			}
		}
		if r.m.unargued(id, sup.Standing) {
			sup.Standing = Unargued
		}

		tries := pivotSearch / len(ids)
		for size := 1; size <= maxPivots && len(sup.Pivots) == 0 && tries > 0; size++ {
			all := groups(candidates, size, func(group []string) bool {
				if tries--; tries < 0 || ctx.Err() != nil {
					return false
				}
				if (status(under(group...), id) == "ACCEPTED") != holds {
					sup.Pivots = append(sup.Pivots, slices.Clone(group))
				}
				return true
			})
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if all {
				sup.Searched = size
			}
		}
		out = append(out, sup)
	}
	return out, nil
}

// groups gives the groups of some claims, one or two at a time, until told to stop. It reports
// whether it gave them all.
func groups(claims []string, size int, try func([]string) bool) bool {
	for i, a := range claims {
		if size == 1 {
			if !try([]string{a}) {
				return false
			}
			continue
		}
		for _, b := range claims[i+1:] {
			if !try([]string{a, b}) {
				return false
			}
		}
	}
	return true
}

// supportLinks lists, for each claim, the reviewed links that lead to it.
func (r *reading) supportLinks() map[string][]SupportLink {
	links := map[string][]SupportLink{}
	add := func(l SupportLink) {
		if l.From != "" && l.To != "" && l.From != l.To && !slices.Contains(links[l.To], l) {
			links[l.To] = append(links[l.To], l)
		}
	}
	first := map[string]string{} // argument -> the claim that stands for its reasoning
	for _, inf := range r.Inferences {
		if inf.Status != "VALIDATED" {
			continue
		}
		first[inf.ID] = r.conclusion[inf.ID]
		for i, p := range r.reason(inf).Claims {
			if i == 0 {
				first[inf.ID] = p
			}
			add(SupportLink{ID: inf.ID, Kind: LinkReason, From: p, To: r.conclusion[inf.ID],
				Assumed: slices.ContainsFunc(inf.Assumed, func(a string) bool { return r.find(a) == p })})
		}
	}
	for _, cf := range r.Conflicts {
		if !counts(cf) {
			continue
		}
		l := SupportLink{ID: cf.ID, Kind: LinkObjection, To: r.find(cf.TargetStatementID)}
		if cf.Kind == "UNDERCUT" {
			l.Kind, l.To = LinkUndercut, first[cf.TargetInferenceID]
		}
		mv := r.objection(cf)
		l.Limits, l.Type, l.Admitted = mv.State == Limits, mv.Type, mv.Admitted
		for _, from := range mv.Claims {
			l.From = from
			add(l)
		}
	}
	return links
}

// refuted lists the arguments that fall with some claims: those that conclude them, those that
// use them, and so on up to a claim that keeps another argument.
func (m *Mapping) refuted(claims []string) []string {
	var out []string
	gone := map[string]bool{}
	left := map[string]int{} // claim -> its arguments still there, once one is gone
	queue := slices.Clone(claims)
	drop := func(a string) {
		if gone[a] {
			return
		}
		gone[a] = true
		out = append(out, a)
		c := m.Arguments[a].ConclusionID
		if _, ok := left[c]; !ok {
			left[c] = len(m.argsByConclusion[c])
		}
		if left[c]--; left[c] == 0 {
			queue = append(queue, c)
		}
	}
	for ; len(queue) > 0; queue = queue[1:] {
		for _, a := range m.argsByConclusion[queue[0]] {
			drop(a)
		}
		for _, a := range m.users[queue[0]] {
			drop(a)
		}
	}
	return out
}
