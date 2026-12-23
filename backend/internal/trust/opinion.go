// Package trust implements the factual-trust engine of §9: Jøsang subjective
// opinions, cumulative fusion restricted to independent testimony, averaging fusion
// for dependent testimony, and Brier-score calibration.
//
// Outputs are opinions under explicit assumptions (base rate, independence groups),
// never absolute truth labels (§3.3 "Trust engine").
package trust

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

const tolerance = 1e-9

// Opinion is a binomial subjective opinion (b, d, u, a) with b+d+u = 1.
type Opinion struct {
	Belief      float64 `json:"b"`
	Disbelief   float64 `json:"d"`
	Uncertainty float64 `json:"u"`
	BaseRate    float64 `json:"a"`
}

// Vacuous returns the opinion expressing total ignorance with base rate a.
func Vacuous(a float64) Opinion { return Opinion{0, 0, 1, a} }

// Validate checks non-negativity, b+d+u = 1 and a ∈ [0,1].
func (o Opinion) Validate() error {
	for _, v := range []float64{o.Belief, o.Disbelief, o.Uncertainty, o.BaseRate} {
		if v < -tolerance || v > 1+tolerance || math.IsNaN(v) {
			return fmt.Errorf("trust: opinion component out of [0,1]: %+v", o)
		}
	}
	if s := o.Belief + o.Disbelief + o.Uncertainty; math.Abs(s-1) > 1e-6 {
		return fmt.Errorf("trust: b+d+u = %v, want 1", s)
	}
	return nil
}

// Expected returns the projected probability E = b + a·u (§9.1).
func (o Opinion) Expected() float64 { return o.Belief + o.BaseRate*o.Uncertainty }

// FromEvidence maps r positive and s negative observations to an opinion
// using the standard prior weight W = 2.
func FromEvidence(r, s, a float64) (Opinion, error) {
	if r < 0 || s < 0 {
		return Opinion{}, errors.New("trust: evidence counts must be non-negative")
	}
	const w = 2.0
	k := r + s + w
	return Opinion{r / k, s / k, w / k, a}, nil
}

// ErrDogmatic is returned when cumulative fusion would divide by zero because
// both opinions have u = 0: the conflict must be handled explicitly (§9.2).
var ErrDogmatic = errors.New("trust: cumulative fusion of two dogmatic opinions requires explicit conflict handling")

// ErrBaseRateMismatch: the formula assumes a common base rate.
var ErrBaseRateMismatch = errors.New("trust: cumulative fusion requires a common base rate")

// CumulativeFuse combines two INDEPENDENT opinions about the SAME proposition:
//
//	k    = u_x + u_y − u_x·u_y
//	b_xy = (b_x·u_y + b_y·u_x) / k
//	d_xy = (d_x·u_y + d_y·u_x) / k
//	u_xy = (u_x·u_y) / k
func CumulativeFuse(x, y Opinion) (Opinion, error) {
	if err := x.Validate(); err != nil {
		return Opinion{}, err
	}
	if err := y.Validate(); err != nil {
		return Opinion{}, err
	}
	if math.Abs(x.BaseRate-y.BaseRate) > tolerance {
		return Opinion{}, ErrBaseRateMismatch
	}
	k := x.Uncertainty + y.Uncertainty - x.Uncertainty*y.Uncertainty
	if k < tolerance {
		return Opinion{}, ErrDogmatic
	}
	return Opinion{
		Belief:      (x.Belief*y.Uncertainty + y.Belief*x.Uncertainty) / k,
		Disbelief:   (x.Disbelief*y.Uncertainty + y.Disbelief*x.Uncertainty) / k,
		Uncertainty: (x.Uncertainty * y.Uncertainty) / k,
		BaseRate:    x.BaseRate,
	}, nil
}

// AveragingFuse combines DEPENDENT opinions (e.g. reproductions of one study).
// Unlike cumulative fusion it does not reduce uncertainty by repetition.
func AveragingFuse(ops []Opinion) (Opinion, error) {
	if len(ops) == 0 {
		return Opinion{}, errors.New("trust: nothing to fuse")
	}
	var b, d, u, a float64
	for _, o := range ops {
		if err := o.Validate(); err != nil {
			return Opinion{}, err
		}
		b += o.Belief
		d += o.Disbelief
		u += o.Uncertainty
		a += o.BaseRate
	}
	n := float64(len(ops))
	return Opinion{b / n, d / n, u / n, a / n}, nil
}

// Testimony is one opinion attributed to a source, tagged with its independence group.
// Testimonies sharing a group (same primary source, shared data, syndication) are
// treated as dependent. An empty group means "assessed independent".
type Testimony struct {
	SourceID          string  `json:"source_id"`
	IndependenceGroup string  `json:"independence_group"`
	Opinion           Opinion `json:"opinion"`
}

// FusionReport explains how a combined opinion was produced (§8.4 "why?").
type FusionReport struct {
	Result          Opinion  `json:"result"`
	Expected        float64  `json:"expected"`
	GroupsFused     []string `json:"groups_fused"`
	DependentMerged int      `json:"dependent_merged"`
	Assumptions     []string `json:"assumptions"`
}

// Combine averages within each independence group, then cumulatively fuses across groups.
func Combine(ts []Testimony, baseRate float64) (FusionReport, error) {
	rep := FusionReport{Result: Vacuous(baseRate), Assumptions: []string{
		fmt.Sprintf("common base rate a=%.3f", baseRate),
		"testimonies in the same independence group are dependent and averaged",
		"distinct groups are assumed independent and fused cumulatively",
	}}
	groups := map[string][]Opinion{}
	for i, t := range ts {
		g := t.IndependenceGroup
		if g == "" {
			g = fmt.Sprintf("~independent:%s:%d", t.SourceID, i)
		}
		groups[g] = append(groups[g], t.Opinion)
	}
	names := make([]string, 0, len(groups))
	for g := range groups {
		names = append(names, g)
	}
	sort.Strings(names)
	acc := Vacuous(baseRate)
	for _, g := range names {
		ops := groups[g]
		if len(ops) > 1 {
			rep.DependentMerged += len(ops) - 1
		}
		o, err := AveragingFuse(ops)
		if err != nil {
			return rep, err
		}
		o.BaseRate = baseRate
		if acc, err = CumulativeFuse(acc, o); err != nil {
			return rep, fmt.Errorf("group %s: %w", g, err)
		}
		rep.GroupsFused = append(rep.GroupsFused, g)
	}
	rep.Result = acc
	rep.Expected = acc.Expected()
	return rep, nil
}

// Forecast is a resolved probabilistic prediction with preregistered criteria (§9.5).
type Forecast struct {
	Probability float64
	Outcome     bool
}

// Brier returns BS = (1/N)·Σ(p_i − o_i)². Lower is better on the given sample only.
func Brier(fs []Forecast) (float64, error) {
	if len(fs) == 0 {
		return 0, errors.New("trust: Brier score of an empty sample is undefined")
	}
	sum := 0.0
	for _, f := range fs {
		if f.Probability < 0 || f.Probability > 1 {
			return 0, fmt.Errorf("trust: probability %v out of [0,1]", f.Probability)
		}
		o := 0.0
		if f.Outcome {
			o = 1
		}
		sum += (f.Probability - o) * (f.Probability - o)
	}
	return sum / float64(len(fs)), nil
}
