package trust

import (
	"errors"
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestExpected(t *testing.T) {
	o := Opinion{0.6, 0.1, 0.3, 0.5}
	if !near(o.Expected(), 0.75) {
		t.Fatalf("E = %v", o.Expected())
	}
}

func TestCumulativeFusionReducesUncertainty(t *testing.T) {
	x := Opinion{0.6, 0.1, 0.3, 0.5}
	y := Opinion{0.4, 0.2, 0.4, 0.5}
	f, err := CumulativeFuse(x, y)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	k := 0.3 + 0.4 - 0.12
	if !near(f.Belief, (0.6*0.4+0.4*0.3)/k) || !near(f.Uncertainty, 0.12/k) {
		t.Fatalf("fused = %+v", f)
	}
	if f.Uncertainty >= x.Uncertainty {
		t.Fatal("fusing independent evidence should reduce uncertainty")
	}
}

func TestVacuousIsNeutralElement(t *testing.T) {
	x := Opinion{0.6, 0.1, 0.3, 0.5}
	f, err := CumulativeFuse(Vacuous(0.5), x)
	if err != nil {
		t.Fatal(err)
	}
	if !near(f.Belief, x.Belief) || !near(f.Uncertainty, x.Uncertainty) {
		t.Fatalf("vacuous ⊕ x = %+v, want %+v", f, x)
	}
}

func TestDogmaticFusionRequiresExplicitHandling(t *testing.T) {
	_, err := CumulativeFuse(Opinion{1, 0, 0, 0.5}, Opinion{0, 1, 0, 0.5})
	if !errors.Is(err, ErrDogmatic) {
		t.Fatalf("err = %v, want ErrDogmatic", err)
	}
}

func TestRepetitionDoesNotInflateBelief(t *testing.T) {
	// P5: 100 repetitions of one study are not 100 independent proofs.
	one := Testimony{SourceID: "study", IndependenceGroup: "study-2019", Opinion: Opinion{0.5, 0.1, 0.4, 0.5}}
	var many []Testimony
	for i := 0; i < 100; i++ {
		many = append(many, one)
	}
	a, err := Combine([]Testimony{one}, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Combine(many, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if !near(a.Result.Belief, b.Result.Belief) || b.DependentMerged != 99 {
		t.Fatalf("single=%+v repeated=%+v", a, b)
	}
}

func TestBrier(t *testing.T) {
	bs, err := Brier([]Forecast{{0.9, true}, {0.2, false}})
	if err != nil {
		t.Fatal(err)
	}
	if !near(bs, (0.01+0.04)/2) {
		t.Fatalf("BS = %v", bs)
	}
}
