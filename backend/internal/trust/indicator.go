package trust

import "fmt"

// SourceEvidence is one source attached to a statement, as the indicator sees it.
type SourceEvidence struct {
	SourceID          string
	Role              string // SUPPORTS | CONTESTS | CONTEXT
	HierarchyLevel    int    // 1 (strongest: primary data, systematic review) … 5 (weakest); 0 = unknown
	IndependenceGroup string // sources sharing a group are dependent (§9.3)
	Retracted         bool
}

// Indicator summarises what the sources on file say about a statement (§9).
type Indicator struct {
	Label             string // UNSOURCED | WEAK | SUPPORTED | CONTESTED | MIXED
	Report            FusionReport
	Supporting        int
	Contesting        int
	Context           int
	Retracted         int
	IndependentGroups int
}

// BaseRate is the prior used when nothing else is known about a claim.
const BaseRate = 0.5

// evidenceWeight converts the 1–5 source hierarchy (§9.3) into an amount of evidence:
// a systematic review counts for more than a newspaper article, and nothing counts as
// certainty — every source leaves uncertainty that only independent confirmation reduces.
func evidenceWeight(level int) float64 {
	switch level {
	case 1:
		return 4
	case 2:
		return 3
	case 3:
		return 2
	case 4:
		return 1
	case 5:
		return 0.5
	}
	return 1 // unknown level: an ordinary source
}

// Assess builds the indicator: each supporting or contesting source becomes an opinion
// from evidence (weighted by its level), dependent sources are averaged within their
// group and independent groups are fused cumulatively (Combine). Context sources and
// retracted sources are reported but not counted.
func Assess(sources []SourceEvidence) (Indicator, error) {
	ind := Indicator{}
	var ts []Testimony
	for i, s := range sources {
		switch {
		case s.Retracted:
			ind.Retracted++
			continue
		case s.Role == "CONTEXT":
			ind.Context++
			continue
		}
		w := evidenceWeight(s.HierarchyLevel)
		var o Opinion
		var err error
		if s.Role == "CONTESTS" {
			ind.Contesting++
			o, err = FromEvidence(0, w, BaseRate)
		} else {
			ind.Supporting++
			o, err = FromEvidence(w, 0, BaseRate)
		}
		if err != nil {
			return ind, err
		}
		id := s.SourceID
		if id == "" {
			id = fmt.Sprint(i)
		}
		ts = append(ts, Testimony{SourceID: id, IndependenceGroup: s.IndependenceGroup, Opinion: o})
	}
	rep, err := Combine(ts, BaseRate)
	if err != nil {
		return ind, err
	}
	rep.Assumptions = append(rep.Assumptions,
		"evidence per source by hierarchy level: 1→4, 2→3, 3→2, 4→1, 5→0.5 (unknown→1), prior weight 2",
		"context sources and retracted sources are not counted")
	ind.Report = rep
	ind.IndependentGroups = len(rep.GroupsFused)
	o := rep.Result
	switch {
	case len(ts) == 0:
		ind.Label = "UNSOURCED"
	case o.Belief >= 0.15 && o.Disbelief >= 0.15:
		ind.Label = "MIXED"
	case o.Uncertainty > 0.45:
		ind.Label = "WEAK"
	case o.Belief > o.Disbelief:
		ind.Label = "SUPPORTED"
	default:
		ind.Label = "CONTESTED"
	}
	return ind, nil
}
