// Package calc works out the calculation that a debate argues about: values, formulas and stocks, year by year.
// Formulas come from visitors and from agents. They are read here, by a small language of its own, and never run as
// code: it only knows numbers, names, a few operations and four functions, and everything in it is bounded.
// frontend/src/lib/calc.ts reads the same language in the browser; testdata/cases.json holds both to the same results.
package calc

import (
	"fmt"
	"math"
	"strconv"
)

// Error tells what is wrong with a calculation. Code is stable; Where is the id of what holds it, if any.
type Error struct {
	Code  string
	Where string
	What  string
}

func (e *Error) Error() string {
	if e.Where != "" {
		return e.Where + ": " + e.What
	}
	return e.What
}

func wrong(code, format string, args ...any) *Error {
	return &Error{Code: code, What: fmt.Sprintf(format, args...)}
}

const (
	maxFormula = 1000 // characters
	maxDepth   = 40   // of parentheses, functions and signs within one another
	maxArgs    = 10
)

type op int

const (
	number op = iota
	name
	year
	add
	sub
	mul
	div
	pow
	neg
	gt
	ge
	lt
	le
	eq
	fmin
	fmax
	when
	delay
)

type node struct {
	op   op
	n    float64
	name string
	args []*node
}

var (
	functions = map[string]struct {
		op   op
		args int // 0 for one or more
	}{"min": {fmin, 0}, "max": {fmax, 0}, "when": {when, 3}, "delay": {delay, 2}}
	comparisons = map[string]op{">": gt, ">=": ge, "<": lt, "<=": le, "==": eq}
)

// reserved tells whether a name means something in the language, so that nothing else can bear it.
func reserved(s string) bool { _, f := functions[s]; return f || s == "year" }

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
func digit(c byte) bool  { return c >= '0' && c <= '9' }

// tokens cuts a formula into numbers, names and signs.
func tokens(s string) ([]string, error) {
	var out []string
	for i := 0; i < len(s); {
		c, from := s[i], i
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
			continue
		case digit(c) || c == '.' && i+1 < len(s) && digit(s[i+1]):
			for i < len(s) && digit(s[i]) {
				i++
			}
			if i < len(s) && s[i] == '.' {
				for i++; i < len(s) && digit(s[i]); i++ {
				}
			}
		case letter(c):
			for i < len(s) && (letter(s[i]) || digit(s[i])) {
				i++
			}
		case i+1 < len(s) && (s[i:i+2] == "**" || s[i:i+2] == ">=" || s[i:i+2] == "<=" || s[i:i+2] == "=="):
			i += 2
		default:
			switch c {
			case '+', '-', '*', '/', '(', ')', ',', '<', '>':
				i++
			default:
				for _, r := range s[i:] {
					return nil, wrong("unexpected", "unexpected “%c”", r)
				}
			}
		}
		out = append(out, s[from:i])
	}
	return out, nil
}

type parser struct {
	tokens []string
	at     int
	depth  int
	nodes  int
}

// parse reads a formula, and gives how many nodes it has.
func parse(s string) (*node, int, error) {
	if len(s) > maxFormula {
		return nil, 0, wrong("too_long", "a formula has %d characters at most", maxFormula)
	}
	t, err := tokens(s)
	if err != nil {
		return nil, 0, err
	}
	p := &parser{tokens: t}
	n, err := p.comparison()
	if err == nil && p.at < len(t) {
		err = wrong("unexpected", "unexpected “%s”", t[p.at])
	}
	return n, p.nodes, err
}

func (p *parser) next() string {
	if p.at < len(p.tokens) {
		return p.tokens[p.at]
	}
	return ""
}

func (p *parser) take(s string) bool {
	if p.next() != s {
		return false
	}
	p.at++
	return true
}

func (p *parser) make(o op, args ...*node) *node {
	p.nodes++
	return &node{op: o, args: args}
}

func (p *parser) comparison() (*node, error) {
	a, err := p.sum()
	if err != nil {
		return nil, err
	}
	if o, ok := comparisons[p.next()]; ok {
		p.at++
		b, err := p.sum()
		if err != nil {
			return nil, err
		}
		a = p.make(o, a, b)
	}
	return a, nil
}

func (p *parser) sum() (*node, error) {
	return p.chain(p.product, map[string]op{"+": add, "-": sub})
}

func (p *parser) product() (*node, error) {
	return p.chain(p.signed, map[string]op{"*": mul, "/": div})
}

func (p *parser) chain(part func() (*node, error), ops map[string]op) (*node, error) {
	a, err := part()
	for err == nil {
		o, ok := ops[p.next()]
		if !ok {
			return a, nil
		}
		p.at++
		var b *node
		if b, err = part(); err == nil {
			a = p.make(o, a, b)
		}
	}
	return nil, err
}

// signed reads a sign, which comes after a power: -2 ** 2 is -4.
func (p *parser) signed() (*node, error) {
	if p.depth++; p.depth > maxDepth {
		return nil, wrong("too_deep", "too many things within one another")
	}
	defer func() { p.depth-- }()
	if p.take("-") {
		a, err := p.signed()
		if err != nil {
			return nil, err
		}
		return p.make(neg, a), nil
	}
	a, err := p.atom()
	if err != nil {
		return nil, err
	}
	if p.take("**") {
		b, err := p.signed()
		if err != nil {
			return nil, err
		}
		return p.make(pow, a, b), nil
	}
	return a, nil
}

func (p *parser) atom() (*node, error) {
	t := p.next()
	if t == "" {
		return nil, wrong("incomplete", "the formula is not complete")
	}
	p.at++
	switch {
	case t == "(":
		a, err := p.comparison()
		if err != nil {
			return nil, err
		}
		return a, p.close()
	case digit(t[0]) || t[0] == '.':
		v, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsInf(v, 0) {
			return nil, wrong("number", "“%s” is too large", t)
		}
		n := p.make(number)
		n.n = v
		return n, nil
	case letter(t[0]):
		if !p.take("(") {
			if t == "year" {
				return p.make(year), nil
			}
			n := p.make(name)
			n.name = t
			return n, nil
		}
		f, ok := functions[t]
		if !ok {
			return nil, wrong("unknown_function", "there is no function “%s”", t)
		}
		n := p.make(f.op)
		for {
			a, err := p.comparison()
			if err != nil {
				return nil, err
			}
			n.args = append(n.args, a)
			if !p.take(",") {
				break
			}
		}
		if f.args > 0 && len(n.args) != f.args || len(n.args) > maxArgs {
			return nil, wrong("arguments", "“%s” does not take %d things", t, len(n.args))
		}
		return n, p.close()
	}
	return nil, wrong("unexpected", "unexpected “%s”", t)
}

func (p *parser) close() error {
	if p.take(")") {
		return nil
	}
	if t := p.next(); t != "" {
		return wrong("parenthesis", "a “)” is missing before “%s”", t)
	}
	return wrong("parenthesis", "a “)” is missing at the end")
}

// names lists what a formula uses.
func (n *node) names(add func(string)) {
	if n.op == name {
		add(n.name)
	}
	for _, a := range n.args {
		a.names(add)
	}
}
