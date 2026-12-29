package calc

import (
	"cmp"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Model is a calculation that a debate shares, or what a camp made of it.
type Model struct {
	Years   [2]int   `json:"years"` // the first and the last
	Outcome Outcome  `json:"outcome"`
	Values  []Value  `json:"values"`
	Lines   []Line   `json:"lines"`
	Stocks  []Stock  `json:"stocks"`
	LeftOut []string `json:"left_out"` // what it does not count
}

// Outcome is what the calculation is about: a line or a stock, in a year, against a goal.
type Outcome struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Unit      string  `json:"unit"`
	Year      int     `json:"year"`
	Goal      float64 `json:"goal"`
	Direction string  `json:"goal_direction"` // at_least or at_most
	Why       string  `json:"why,omitempty"`
}

type Value struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Unit   string   `json:"unit"`
	Kind   string   `json:"kind"` // decision, sourced, estimated or assumed
	Value  float64  `json:"value"`
	Low    *float64 `json:"low,omitempty"` // what is still plausible, but for a decision
	High   *float64 `json:"high,omitempty"`
	URL    string   `json:"url,omitempty"`
	Quote  string   `json:"quote,omitempty"`
	Note   string   `json:"note,omitempty"`
	Sought bool     `json:"sought,omitempty"` // looked up online, where no page gave it
}

type Line struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Unit    string `json:"unit"`
	Formula string `json:"formula"`
	Note    string `json:"note,omitempty"`
}

// Stock starts from something, then changes every year.
type Stock struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Unit   string `json:"unit"`
	Start  string `json:"start"` // formulas, both
	Change string `json:"change"`
	Note   string `json:"note,omitempty"`
}

// Change is one thing that a camp changes in the calculation: only the fields that it gives.
type Change struct {
	Op      string   `json:"op"`             // set, add or remove
	Part    string   `json:"part,omitempty"` // value, line or stock
	ID      string   `json:"id"`
	Why     string   `json:"why,omitempty"`
	Name    *string  `json:"name,omitempty"`
	Unit    *string  `json:"unit,omitempty"`
	Kind    *string  `json:"kind,omitempty"`
	Value   *float64 `json:"value,omitempty"`
	Low     *float64 `json:"low,omitempty"`
	High    *float64 `json:"high,omitempty"`
	URL     *string  `json:"url,omitempty"`
	Quote   *string  `json:"quote,omitempty"`
	Note    *string  `json:"note,omitempty"`
	Sought  *bool    `json:"sought,omitempty"`
	Formula *string  `json:"formula,omitempty"`
	Start   *string  `json:"start,omitempty"`
	Change  *string  `json:"change,omitempty"`
}

const (
	maxParts   = 80   // values, lines and stocks
	maxYears   = 60   // from the first to the last
	maxNodes   = 3000 // in all the formulas
	MaxChanges = 60   // of a camp
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,59}$`)

func put[T any](to *T, v *T) {
	if v != nil {
		*to = *v
	}
}

func (c Change) value(v *Value) {
	put(&v.Name, c.Name)
	put(&v.Unit, c.Unit)
	put(&v.Kind, c.Kind)
	put(&v.Value, c.Value)
	put(&v.URL, c.URL)
	put(&v.Quote, c.Quote)
	put(&v.Note, c.Note)
	put(&v.Sought, c.Sought)
	if c.Low != nil {
		v.Low = c.Low
	}
	if c.High != nil {
		v.High = c.High
	}
	// Whoever only gives another value contests the range that leaves it out as well.
	if now := v.Value; c.Low == nil && v.Low != nil && now < *v.Low {
		v.Low = &now
	} else if c.High == nil && v.High != nil && now > *v.High {
		v.High = &now
	}
}

func (c Change) line(l *Line) {
	put(&l.Name, c.Name)
	put(&l.Unit, c.Unit)
	put(&l.Formula, c.Formula)
	put(&l.Note, c.Note)
}

func (c Change) stock(s *Stock) {
	put(&s.Name, c.Name)
	put(&s.Unit, c.Unit)
	put(&s.Start, c.Start)
	put(&s.Change, c.Change)
	put(&s.Note, c.Note)
}

// Apply gives a calculation with some changes, which it does not check further than that they can be made.
func Apply(m Model, changes []Change) (Model, error) {
	m.Values, m.Lines, m.Stocks = slices.Clone(m.Values), slices.Clone(m.Lines), slices.Clone(m.Stocks)
	for _, c := range changes {
		v := slices.IndexFunc(m.Values, func(x Value) bool { return x.ID == c.ID })
		l := slices.IndexFunc(m.Lines, func(x Line) bool { return x.ID == c.ID })
		s := slices.IndexFunc(m.Stocks, func(x Stock) bool { return x.ID == c.ID })
		at := map[string]int{"value": v, "line": l, "stock": s}
		here, known := at[c.Part]
		switch {
		case c.Op == "remove" && v >= 0:
			m.Values = slices.Delete(m.Values, v, v+1)
		case c.Op == "remove" && l >= 0:
			m.Lines = slices.Delete(m.Lines, l, l+1)
		case c.Op == "remove" && s >= 0:
			m.Stocks = slices.Delete(m.Stocks, s, s+1)
		case c.Op == "remove", c.Op == "set" && known && here < 0:
			return m, &Error{"missing", c.ID, "nothing there has this id to change"}
		case c.Op == "add" && known && max(v, l, s) >= 0:
			return m, &Error{"taken", c.ID, "something has this id already"}
		case c.Op == "set" && c.Part == "value":
			c.value(&m.Values[v])
		case c.Op == "set" && c.Part == "line":
			c.line(&m.Lines[l])
		case c.Op == "set" && c.Part == "stock":
			c.stock(&m.Stocks[s])
		case c.Op == "add" && c.Part == "value":
			x := Value{ID: c.ID}
			c.value(&x)
			m.Values = append(m.Values, x)
		case c.Op == "add" && c.Part == "line":
			x := Line{ID: c.ID}
			c.line(&x)
			m.Lines = append(m.Lines, x)
		case c.Op == "add" && c.Part == "stock":
			x := Stock{ID: c.ID}
			c.stock(&x)
			m.Stocks = append(m.Stocks, x)
		default:
			return m, &Error{"change", c.ID, "a change has an \"op\", that is set, add or remove, and a \"part\", that is value, line or stock"}
		}
	}
	return m, nil
}

type at struct {
	id   string
	year int
}

// Run is a calculation ready to be worked out.
type Run struct {
	m       Model
	values  map[string]float64
	lines   map[string]*node
	starts  map[string]*node
	changes map[string]*node
	done    map[at]float64
	doing   map[at]bool
}

func formulaOf(id, text string, nodes *int) (*node, error) {
	n, size, err := parse(text)
	if e, ok := err.(*Error); ok {
		e.Where = id
		return nil, e
	}
	if *nodes += size; *nodes > maxNodes {
		return nil, &Error{"too_long", id, "the formulas are too long all together"}
	}
	return n, nil
}

// New reads the formulas of a calculation.
func New(m Model) (*Run, error) {
	r := &Run{m: m, values: map[string]float64{}, lines: map[string]*node{}, starts: map[string]*node{}, changes: map[string]*node{}, done: map[at]float64{}, doing: map[at]bool{}}
	if n := len(m.Values) + len(m.Lines) + len(m.Stocks); n > maxParts {
		return nil, wrong("too_many", "%d values, lines and stocks at most", maxParts)
	}
	if y := m.Years; y[0] < 1900 || y[1] > 2300 || y[1] <= y[0] || y[1]-y[0] > maxYears {
		return nil, wrong("years", "the years go from the first to the last, %d years later at most", maxYears)
	}
	ids, nodes := map[string]bool{}, 0
	known := func(id string) error {
		if !idPattern.MatchString(id) || reserved(id) {
			return &Error{"id", id, "an id is made of a to z, 0 to 9 and _, starts with a letter, and is no word of the language"}
		}
		if ids[id] {
			return &Error{"taken", id, "two things have this id"}
		}
		ids[id] = true
		return nil
	}
	for _, v := range m.Values {
		if err := known(v.ID); err != nil {
			return nil, err
		}
		r.values[v.ID] = v.Value
	}
	read := func(to map[string]*node, id, text string) error {
		n, err := formulaOf(id, text, &nodes)
		to[id] = n
		return err
	}
	for _, l := range m.Lines {
		if err := cmp.Or(known(l.ID), read(r.lines, l.ID, l.Formula)); err != nil {
			return nil, err
		}
	}
	for _, s := range m.Stocks {
		if err := cmp.Or(known(s.ID), read(r.starts, s.ID, s.Start), read(r.changes, s.ID, s.Change)); err != nil {
			return nil, err
		}
	}
	for _, formulas := range []map[string]*node{r.lines, r.starts, r.changes} {
		for id, f := range formulas {
			var err error
			f.names(func(n string) {
				if !ids[n] {
					err = &Error{"unknown_name", id, "nothing here is called “" + n + "”"}
				}
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}

// With works out the same calculation with other values.
func (r *Run) With(values map[string]float64) *Run {
	out := *r
	out.values, out.done, out.doing = map[string]float64{}, map[at]float64{}, map[at]bool{}
	for id, v := range r.values {
		out.values[id] = v
	}
	for id, v := range values {
		out.values[id] = v
	}
	return &out
}

// Get works out a value, a line or a stock in a year.
func (r *Run) Get(id string, y int) (float64, error) {
	if v, ok := r.values[id]; ok {
		return v, nil
	}
	k := at{id, y}
	if v, ok := r.done[k]; ok {
		return v, nil
	}
	if r.doing[k] {
		return 0, &Error{"loop", id, "it is worked out from itself"}
	}
	r.doing[k] = true
	defer delete(r.doing, k)
	var v float64
	var err error
	if f, ok := r.lines[id]; ok {
		v, err = r.eval(f, y)
	} else if y <= r.m.Years[0] {
		v, err = r.eval(r.starts[id], r.m.Years[0])
	} else if v, err = r.Get(id, y-1); err == nil {
		var by float64
		by, err = r.eval(r.changes[id], y-1)
		v += by
	}
	if err == nil && (math.IsNaN(v) || math.IsInf(v, 0)) {
		err = &Error{"not_a_number", id, "it does not come to a number"}
	}
	if e, ok := err.(*Error); ok && e.Where == "" {
		e.Where = id
	}
	if err != nil {
		return 0, err
	}
	r.done[k] = v
	return v, nil
}

func (r *Run) eval(n *node, y int) (float64, error) {
	switch n.op {
	case number:
		return n.n, nil
	case year:
		return float64(y), nil
	case name:
		return r.Get(n.name, y)
	case when:
		c, err := r.eval(n.args[0], y)
		if err != nil {
			return 0, err
		}
		if c != 0 {
			return r.eval(n.args[1], y)
		}
		return r.eval(n.args[2], y)
	case delay:
		by, err := r.eval(n.args[1], y)
		if err != nil {
			return 0, err
		}
		if !(by >= 0) {
			return 0, wrong("delay", "a delay looks back, not forward")
		}
		return r.eval(n.args[0], max(r.m.Years[0], y-int(min(by, 1000))))
	}
	args := make([]float64, len(n.args))
	for i, a := range n.args {
		v, err := r.eval(a, y)
		if err != nil {
			return 0, err
		}
		args[i] = v
	}
	is := func(b bool) (float64, error) {
		if b {
			return 1, nil
		}
		return 0, nil
	}
	a, b := args[0], args[len(args)-1]
	switch n.op {
	case add:
		return a + b, nil
	case sub:
		return a - b, nil
	case mul:
		return a * b, nil
	case div:
		if b == 0 {
			return 0, wrong("division", "a division by zero")
		}
		return a / b, nil
	case pow:
		return math.Pow(a, b), nil
	case neg:
		return -a, nil
	case gt:
		return is(a > b)
	case ge:
		return is(a >= b)
	case lt:
		return is(a < b)
	case le:
		return is(a <= b)
	case eq:
		return is(a == b)
	case fmin:
		return slices.Min(args), nil
	default:
		return slices.Max(args), nil
	}
}

// Result gives the outcome in its year.
func (r *Run) Result() (float64, error) { return r.Get(r.m.Outcome.ID, r.m.Outcome.Year) }

// Result works out what a calculation comes to.
func Result(m Model) (float64, error) {
	r, err := New(m)
	if err != nil {
		return 0, err
	}
	return r.Result()
}

// Check tells what is wrong with a calculation, that can be worked out from the first year to the last and be read:
// everything has a name, whatever is not a decision has a range, and what is called sourced has its page.
func Check(m Model) error {
	r, err := New(m)
	if err != nil {
		return err
	}
	named := func(id, name, unit string, texts ...string) error {
		if n := utf8.RuneCountInString(strings.TrimSpace(name)); n == 0 || n > 200 {
			return &Error{"name", id, "it needs a name of 200 characters at most"}
		}
		if utf8.RuneCountInString(unit) > 60 {
			return &Error{"unit", id, "its unit has 60 characters at most"}
		}
		for _, t := range texts {
			if utf8.RuneCountInString(t) > 1500 {
				return &Error{"text", id, "a note or a quote has 1500 characters at most"}
			}
		}
		return nil
	}
	for _, v := range m.Values {
		if err := named(v.ID, v.Name, v.Unit, v.Note, v.Quote); err != nil {
			return err
		}
		if !slices.Contains([]string{"decision", "sourced", "estimated", "assumed"}, v.Kind) {
			return &Error{"kind", v.ID, "a value is a decision, sourced, estimated or assumed"}
		}
		if v.URL != "" {
			if u, err := url.Parse(v.URL); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || len(v.URL) > 2000 {
				return &Error{"url", v.ID, "its page has no address that can be opened"}
			}
		}
		if v.Kind == "sourced" && (v.URL == "" || strings.TrimSpace(v.Quote) == "") {
			return &Error{"source", v.ID, "a sourced value has its page and the sentence that gives it"}
		}
		if v.Kind != "decision" && (v.Low == nil || v.High == nil || !(*v.Low <= v.Value && v.Value <= *v.High)) {
			return &Error{"range", v.ID, "what is not a decision has a low and a high value, with its value between them"}
		}
	}
	for _, l := range m.Lines {
		if err := named(l.ID, l.Name, l.Unit, l.Note); err != nil {
			return err
		}
	}
	for _, s := range m.Stocks {
		if err := named(s.ID, s.Name, s.Unit, s.Note); err != nil {
			return err
		}
	}
	o := m.Outcome
	if _, isValue := r.values[o.ID]; isValue || r.lines[o.ID] == nil && r.starts[o.ID] == nil {
		return &Error{"outcome", o.ID, "the outcome is a line or a stock"}
	}
	if err := named(o.ID, o.Name, o.Unit, o.Why); err != nil {
		return err
	}
	if o.Year < m.Years[0] || o.Year > m.Years[1] || o.Direction != "at_least" && o.Direction != "at_most" {
		return &Error{"outcome", o.ID, "the outcome is read in one of the years, against a goal of at_least or at_most"}
	}
	if len(m.LeftOut) > 20 || slices.ContainsFunc(m.LeftOut, func(t string) bool { return utf8.RuneCountInString(t) > 500 }) {
		return wrong("text", "20 things left out at most, 500 characters each")
	}
	for y := m.Years[0]; y <= m.Years[1]; y++ {
		for id := range r.lines {
			if _, err := r.Get(id, y); err != nil {
				return err
			}
		}
		for id := range r.starts {
			if _, err := r.Get(id, y); err != nil {
				return err
			}
		}
	}
	return nil
}

// Weight is where a value can bring the outcome, from its low to its high.
type Weight struct {
	ID   string  `json:"id"`
	Low  float64 `json:"low"` // what the outcome comes to at each
	High float64 `json:"high"`
}

// Weights gives what each value that is not a decision can do to the outcome, the heaviest first, and lists those that
// it does not depend on. A value whose range breaks the calculation is left out.
func Weights(m Model) ([]Weight, []string, error) {
	r, err := New(m)
	if err != nil {
		return nil, nil, err
	}
	used := r.used()
	out, idle := []Weight{}, []string{}
	for _, v := range m.Values {
		if !used[v.ID] {
			idle = append(idle, v.ID)
			continue
		}
		if v.Kind == "decision" || v.Low == nil || v.High == nil {
			continue
		}
		low, e1 := r.With(map[string]float64{v.ID: *v.Low}).Result()
		high, e2 := r.With(map[string]float64{v.ID: *v.High}).Result()
		if e1 == nil && e2 == nil {
			out = append(out, Weight{v.ID, low, high})
		}
	}
	slices.SortStableFunc(out, func(a, b Weight) int { return cmp.Compare(math.Abs(b.High-b.Low), math.Abs(a.High-a.Low)) })
	return out, idle, nil
}

// used gives all that the outcome is worked out from.
func (r *Run) used() map[string]bool {
	seen, todo := map[string]bool{}, []string{r.m.Outcome.ID}
	for len(todo) > 0 {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, f := range []*node{r.lines[id], r.starts[id], r.changes[id]} {
			if f != nil {
				f.names(func(n string) { todo = append(todo, n) })
			}
		}
	}
	return seen
}

// Has tells whether a value, a line or a stock bears an id.
func (m Model) Has(id string) bool {
	return slices.ContainsFunc(m.Values, func(v Value) bool { return v.ID == id }) || slices.ContainsFunc(m.Lines, func(l Line) bool { return l.ID == id }) ||
		slices.ContainsFunc(m.Stocks, func(s Stock) bool { return s.ID == id })
}

// Reads gives what a value is worth with its range, or the formulas of a line or a stock, to tell whether two of them
// come to the same. It is empty when there is none.
func (m Model) Reads(id string) string {
	end := func(x *float64) any {
		if x == nil {
			return "-"
		}
		return *x
	}
	for _, v := range m.Values {
		if v.ID == id {
			return fmt.Sprint(v.Value, " ", end(v.Low), " ", end(v.High))
		}
	}
	for _, l := range m.Lines {
		if l.ID == id {
			return l.Formula
		}
	}
	for _, s := range m.Stocks {
		if s.ID == id {
			return s.Start + " ; " + s.Change
		}
	}
	return ""
}

// Rewrites tells whether some changes put another figure or formula than what is there, and leave it in.
func Rewrites(changes []Change, id string) bool {
	yes := false
	for _, c := range changes {
		if c.ID == id {
			yes = c.Op == "set" && (yes || c.Value != nil || c.Low != nil || c.High != nil || c.Formula != nil || c.Start != nil || c.Change != nil)
		}
	}
	return yes
}
