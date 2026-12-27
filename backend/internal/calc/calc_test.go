package calc

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
)

type cases struct {
	Model    Model `json:"model"`
	Versions []struct {
		Name    string    `json:"name"`
		Changes []Change  `json:"changes"`
		Series  []float64 `json:"series"`
	} `json:"versions"`
	Formulas []struct {
		Formula string  `json:"formula"`
		Value   float64 `json:"value"`
		Error   string  `json:"error"`
	} `json:"formulas"`
}

func load(t *testing.T) cases {
	t.Helper()
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c cases
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// small is a calculation whose line “test” holds a formula; in 2027, what grows is at 5.
func small(formula string) Model {
	return Model{Years: [2]int{2025, 2030}, Outcome: Outcome{ID: "test", Name: "Test", Year: 2027, Direction: "at_least"},
		Values: []Value{{ID: "a", Name: "A", Kind: "decision", Value: 2}},
		Lines:  []Line{{ID: "test", Name: "Test", Formula: formula}},
		Stocks: []Stock{{ID: "grows", Name: "Grows", Start: "1", Change: "a"}}}
}

func TestFormulas(t *testing.T) {
	for _, c := range load(t).Formulas {
		got, err := Result(small(c.Formula))
		if code(err) != c.Error || c.Error == "" && (err != nil || math.Abs(got-c.Value) > 1e-9) {
			t.Errorf("%q: %v, %v; want %v %q", c.Formula, got, err, c.Value, c.Error)
		}
	}
}

func TestVersions(t *testing.T) {
	c := load(t)
	for _, v := range c.Versions {
		m, err := Apply(c.Model, v.Changes)
		if err == nil {
			err = Check(m)
		}
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		r, _ := New(m)
		for i, want := range v.Series {
			if got, err := r.Get(m.Outcome.ID, m.Years[0]+i); err != nil || math.Abs(got-want) > 1e-9*max(1, math.Abs(want)) {
				t.Errorf("%s in %d: %v, %v; want %v", v.Name, m.Years[0]+i, got, err, want)
			}
		}
		if w, idle, err := Weights(m); err != nil || len(w) == 0 || len(idle) > 0 && v.Name == "common" {
			t.Errorf("%s: weights %v, idle %v, %v", v.Name, w, idle, err)
		}
	}
}

func p[T any](v T) *T { return &v }

func TestApply(t *testing.T) {
	m := small("a")
	m.Values[0] = Value{ID: "a", Name: "A", Kind: "assumed", Value: 2, Low: p(1.0), High: p(3.0)}
	got, err := Apply(m, []Change{{Op: "set", Part: "value", ID: "a", Value: p(5.0)}, {Op: "add", Part: "line", ID: "b", Name: p("B"), Formula: p("a * 2")}, {Op: "set", Part: "line", ID: "test", Formula: p("b")}})
	if err != nil || Check(got) != nil {
		t.Fatal(err, Check(got))
	}
	if v, _ := Result(got); v != 10 || *got.Values[0].High != 5 || m.Values[0].Value != 2 || *m.Values[0].High != 3 || m.Lines[0].Formula != "a" {
		t.Errorf("got %v, %+v from %+v", v, got.Values[0], m)
	}
	for _, c := range []struct {
		change Change
		want   string
	}{{Change{Op: "set", Part: "value", ID: "none"}, "missing"}, {Change{Op: "set", Part: "line", ID: "a"}, "missing"}, {Change{Op: "remove", ID: "none"}, "missing"},
		{Change{Op: "add", Part: "value", ID: "test"}, "taken"}, {Change{Op: "add", Part: "code", ID: "x"}, "change"}, {Change{Op: "run", Part: "value", ID: "a"}, "change"}} {
		if _, err := Apply(m, []Change{c.change}); code(err) != c.want {
			t.Errorf("%+v: %v, want %s", c.change, err, c.want)
		}
	}
	if out, _ := Apply(m, []Change{{Op: "remove", ID: "a"}}); code(Check(out)) != "unknown_name" {
		t.Error("what is used was removed without a word")
	}
}

func TestCheck(t *testing.T) {
	for want, change := range map[string]func(*Model){
		"":         func(*Model) {},
		"years":    func(m *Model) { m.Years[1] = 2200 },
		"range":    func(m *Model) { m.Values[0].Kind = "estimated" },
		"kind":     func(m *Model) { m.Values[0].Kind = "certain" },
		"source":   func(m *Model) { m.Values[0].Kind = "sourced" },
		"url":      func(m *Model) { m.Values[0].URL = "javascript:alert(1)" },
		"name":     func(m *Model) { m.Lines[0].Name = " " },
		"outcome":  func(m *Model) { m.Outcome.ID = "a" },
		"id":       func(m *Model) { m.Values[0].ID = "year" },
		"taken":    func(m *Model) { m.Values = append(m.Values, m.Values[0]) },
		"text":     func(m *Model) { m.Values[0].Note = strings.Repeat("é", 1501) },
		"loop":     func(m *Model) { m.Stocks[0].Start = "test"; m.Lines[0].Formula = "grows" },
		"division": func(m *Model) { m.Lines[0].Formula = "1 / (year - 2030)" }, // in the last year only
		"too_many": func(m *Model) { m.Lines = make([]Line, 100) },
		"too_long": func(m *Model) {
			m.Lines = nil
			for _, id := range strings.Split("abcdefghijklmno", "") {
				m.Lines = append(m.Lines, Line{ID: id + "x", Name: "X", Formula: "1" + strings.Repeat("+1", 400)})
			}
		},
	} {
		m := small("a + grows")
		change(&m)
		if got := code(Check(m)); got != want {
			t.Errorf("%q: got %q, %v", want, got, Check(m))
		}
	}
}
