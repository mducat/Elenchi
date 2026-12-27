package documents

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A small part of the formulas of spreadsheets, so that a figure drawn from a table is always calculated here and never by
// whoever asks for it. What cannot be read in one way only is an error, not a guess.

const (
	maxFormula = 300       // bytes
	maxVisited = 5_000_000 // cells, for one formula
	maxValues  = 12        // that VALUES lists
	maxDepth   = 40
)

// FormulaError tells whoever wrote a formula what is wrong with it.
type FormulaError struct{ Why string }

func (e FormulaError) Error() string { return e.Why }

func wrong(format string, args ...any) error { return FormulaError{fmt.Sprintf(format, args...)} }

// Calculated is what a formula gives, with the block that holds all the cells it read.
type Calculated struct {
	Formula string // as it was understood
	Result  string
	Cells   Range
	Left    int // cells with a text that a calculation left out, though it asked for numbers
}

type tokenKind int

const (
	numberToken tokenKind = iota
	textToken
	cellsToken
	nameToken
	signToken
)

type formulaToken struct {
	kind  tokenKind
	text  string
	value float64
	cells Range
}

var (
	numberAt = regexp.MustCompile(`^(\d+(\.\d+)?|\.\d+)`)
	cellsAt  = regexp.MustCompile(`^\$?[A-Za-z]{1,3}\$?[1-9]\d{0,6}(\s*:\s*\$?[A-Za-z]{1,3}\$?[1-9]\d{0,6})?`)
	nameAt   = regexp.MustCompile(`^[A-Za-z]+`)
)

func tokens(s string) ([]formulaToken, error) {
	out := []formulaToken{}
	for {
		s = strings.TrimLeft(s, " \t\n")
		if s == "" {
			return out, nil
		}
		if s[0] == '"' {
			end := strings.IndexByte(s[1:], '"')
			if end < 0 {
				return nil, wrong("a text is not closed")
			}
			out, s = append(out, formulaToken{kind: textToken, text: s[1 : 1+end]}), s[end+2:]
			continue
		}
		if m := numberAt.FindString(s); m != "" {
			v, _ := strconv.ParseFloat(m, 64)
			out, s = append(out, formulaToken{kind: numberToken, text: m, value: v}), s[len(m):]
			continue
		}
		if m := cellsAt.FindString(s); m != "" {
			r, ok := ParseRange(strings.Join(strings.Fields(m), ""))
			if !ok {
				return nil, wrong("%s are no cells", m)
			}
			out, s = append(out, formulaToken{kind: cellsToken, text: r.String(), cells: r}), s[len(m):]
			continue
		}
		if m := nameAt.FindString(s); m != "" {
			out, s = append(out, formulaToken{kind: nameToken, text: strings.ToUpper(m)}), s[len(m):]
			continue
		}
		if !strings.ContainsRune("+-*/(),;%", rune(s[0])) {
			_, n := utf8.DecodeRuneInString(s)
			return nil, wrong("%q is not understood", s[:n])
		}
		out, s = append(out, formulaToken{kind: signToken, text: strings.ReplaceAll(s[:1], ";", ",")}), s[1:]
	}
}

// A Formula is one that was read, and can be calculated from the rows that it needs.
type Formula struct {
	tokens []formulaToken
	Cells  Range // the block that holds all of them
}

// ReadFormula understands a formula that is about a sheet of this size.
func ReadFormula(s string, rows, columns int) (Formula, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "=")
	if s == "" || len(s) > maxFormula {
		return Formula{}, wrong("a formula has 300 characters at most")
	}
	all, err := tokens(s)
	if err != nil {
		return Formula{}, err
	}
	f := Formula{tokens: all}
	for _, t := range all {
		if t.kind != cellsToken {
			continue
		}
		if t.cells.LastRow > rows || t.cells.LastColumn > columns {
			return Formula{}, wrong("%s is out of the sheet, which ends at %s%d", t.text, ColumnName(columns), rows)
		}
		if f.Cells == (Range{}) {
			f.Cells = t.cells
		}
		f.Cells = Range{min(f.Cells.Column, t.cells.Column), min(f.Cells.Row, t.cells.Row), max(f.Cells.LastColumn, t.cells.LastColumn), max(f.Cells.LastRow, t.cells.LastRow)}
	}
	if f.Cells == (Range{}) {
		return Formula{}, wrong("a formula reads at least one cell")
	}
	return f, nil
}

func (f Formula) String() string {
	s := "="
	for i, t := range f.tokens {
		switch {
		case t.kind == textToken:
			s += `"` + t.text + `"`
		case t.text == ",":
			s += ", "
		case t.kind == signToken && strings.Contains("+-*/", t.text) && i > 0 && (f.tokens[i-1].kind != signToken || strings.Contains(")%", f.tokens[i-1].text)):
			s += " " + t.text + " "
		default:
			s += t.text
		}
	}
	return s
}

// Calculate gives the result of a formula. `rows` holds the rows of its cells, by their number.
func (f Formula) Calculate(rows map[int][]Cell) (Calculated, error) {
	c := calculator{tokens: f.tokens, rows: rows, commas: map[int]separators{}}
	v, err := c.sum(0)
	if err == nil && c.at < len(c.tokens) {
		err = wrong("%q was not expected", c.tokens[c.at].text)
	}
	if err != nil {
		return Calculated{}, err
	}
	out := Calculated{Formula: f.String(), Cells: f.Cells, Left: c.left}
	if v.isText {
		out.Result = v.text
	} else if n, err := v.number(); err != nil {
		return Calculated{}, err
	} else {
		out.Result = shownNumber(n)
	}
	return out, nil
}

// shownNumber keeps four decimals, or four figures of a number below 1.
func shownNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	decimals := 4
	if a := math.Abs(v); a < 1 {
		decimals = min(12, 3-int(math.Floor(math.Log10(a))))
	}
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

type value struct {
	isText bool
	text   string
	n      float64
}

func (v value) number() (float64, error) {
	if v.isText {
		return 0, wrong("%q is not a number", cut(v.text, 40))
	}
	if math.IsNaN(v.n) || math.IsInf(v.n, 0) {
		return 0, wrong("the result is not a number")
	}
	return v.n, nil
}

type calculator struct {
	tokens  []formulaToken
	at      int
	rows    map[int][]Cell
	visited int
	left    int
	commas  map[int]separators
}

func (c *calculator) next(sign string) bool {
	if c.at < len(c.tokens) && c.tokens[c.at].kind == signToken && strings.Contains(sign, c.tokens[c.at].text) {
		c.at++
		return true
	}
	return false
}

func (c *calculator) sum(depth int) (value, error) { return c.chain("+-", c.product, depth) }

func (c *calculator) product(depth int) (value, error) { return c.chain("*/", c.factor, depth) }

func (c *calculator) chain(signs string, part func(int) (value, error), depth int) (value, error) {
	v, err := part(depth)
	for err == nil && c.next(signs) {
		sign := c.tokens[c.at-1].text
		var w value
		if w, err = part(depth); err != nil {
			break
		}
		var a, b float64
		if a, err = v.number(); err != nil {
			break
		}
		if b, err = w.number(); err != nil {
			break
		}
		switch sign {
		case "+":
			a += b
		case "-":
			a -= b
		case "*":
			a *= b
		case "/":
			if b == 0 {
				return v, wrong("it divides by zero")
			}
			a /= b
		}
		v = value{n: a}
	}
	return v, err
}

func (c *calculator) factor(depth int) (value, error) {
	if depth > maxDepth {
		return value{}, wrong("too many brackets")
	}
	if c.next("-") {
		v, err := c.factor(depth + 1)
		if err != nil {
			return v, err
		}
		n, err := v.number()
		return value{n: -n}, err
	}
	v, err := c.primary(depth)
	for err == nil && c.next("%") {
		var n float64
		n, err = v.number()
		v = value{n: n / 100}
	}
	return v, err
}

func (c *calculator) primary(depth int) (value, error) {
	if c.at >= len(c.tokens) {
		return value{}, wrong("the formula is not finished")
	}
	t := c.tokens[c.at]
	c.at++
	switch t.kind {
	case numberToken:
		return value{n: t.value}, nil
	case cellsToken:
		if t.cells.Row != t.cells.LastRow || t.cells.Column != t.cells.LastColumn {
			return value{}, wrong("%s has several cells: use a function such as SUM", t.text)
		}
		n, ok, err := c.numberIn(t.cells.Row, t.cells.Column)
		if err == nil && !ok {
			err = wrong("%s is not a number", t.text)
		}
		return value{n: n}, err
	case nameToken:
		if !c.next("(") {
			return value{}, wrong("%s is not understood", t.text)
		}
		return c.function(t.text, depth+1)
	case signToken:
		if t.text == "(" {
			v, err := c.sum(depth + 1)
			if err == nil && !c.next(")") {
				err = wrong("a bracket is not closed")
			}
			return v, err
		}
	}
	return value{}, wrong("%q was not expected", t.text)
}

// An argument of a function is a block of cells, or a value.
type argument struct {
	cells *Range
	value value
}

func (c *calculator) arguments(depth int) ([]argument, error) {
	var out []argument
	for {
		if c.at >= len(c.tokens) {
			return nil, wrong("a bracket is not closed")
		}
		t := c.tokens[c.at]
		ends := c.at+1 < len(c.tokens) && c.tokens[c.at+1].kind == signToken && strings.Contains(",)", c.tokens[c.at+1].text)
		switch {
		case t.kind == cellsToken && ends:
			c.at++
			out = append(out, argument{cells: &t.cells})
		case t.kind == textToken:
			c.at++
			out = append(out, argument{value: value{isText: true, text: t.text}})
		default:
			v, err := c.sum(depth)
			if err != nil {
				return nil, err
			}
			out = append(out, argument{value: v})
		}
		if c.next(")") {
			return out, nil
		}
		if !c.next(",") {
			return nil, wrong("a comma or a bracket is missing")
		}
	}
}

func (c *calculator) function(name string, depth int) (value, error) {
	args, err := c.arguments(depth)
	if err != nil {
		return value{}, err
	}
	switch name {
	case "SUM", "AVERAGE", "MEDIAN", "MIN", "MAX", "COUNT":
		var all []float64
		for _, a := range args {
			if a.cells == nil {
				n, err := a.value.number()
				if err != nil {
					return value{}, err
				}
				all = append(all, n)
				continue
			}
			found, err := c.numbers(*a.cells, nil, name != "COUNT")
			if err != nil {
				return value{}, err
			}
			all = append(all, found...)
		}
		return of(name, all)
	case "COUNTA":
		n := 0
		err := c.each(args, 1, func(cell Cell, _, _ int) error {
			if cell.Shown != "" {
				n++
			}
			return nil
		})
		return value{n: float64(n)}, err
	case "COUNTIF", "COUNTIFS":
		if len(args) < 2 {
			return value{}, wrong("%s takes cells and what they have to be", name)
		}
		kept, err := c.where(args)
		return value{n: float64(count(kept))}, err
	case "SUMIF", "AVERAGEIF":
		if len(args) != 3 || args[2].cells == nil {
			return value{}, wrong("%s takes cells, what they have to be, and the cells to add", name)
		}
		return c.those(name, args[2], args[:2])
	case "SUMIFS", "AVERAGEIFS", "MINIFS", "MAXIFS":
		if len(args) < 3 || args[0].cells == nil {
			return value{}, wrong("%s takes the cells to add, then cells and what they have to be", name)
		}
		return c.those(name, args[0], args[1:])
	case "ROUND":
		if len(args) != 2 || args[0].cells != nil && !single(*args[0].cells) || args[1].cells != nil {
			return value{}, wrong("ROUND takes a number and how many decimals to keep")
		}
		x, err := c.one(args[0])
		if err != nil {
			return value{}, err
		}
		d, err := args[1].value.number()
		if err != nil || d != math.Trunc(d) || d < 0 || d > 10 {
			return value{}, wrong("ROUND keeps 0 to 10 decimals")
		}
		p := math.Pow(10, d)
		return value{n: math.Round(x*p) / p}, nil
	case "ABS":
		if len(args) != 1 || args[0].cells != nil && !single(*args[0].cells) {
			return value{}, wrong("ABS takes a number")
		}
		x, err := c.one(args[0])
		return value{n: math.Abs(x)}, err
	case "VALUES":
		return c.values(args)
	}
	return value{}, wrong("there is no function %s here", name)
}

func single(r Range) bool { return r.Row == r.LastRow && r.Column == r.LastColumn }

func (c *calculator) one(a argument) (float64, error) {
	if a.cells == nil {
		return a.value.number()
	}
	n, ok, err := c.numberIn(a.cells.Row, a.cells.Column)
	if err == nil && !ok {
		err = wrong("%s is not a number", a.cells)
	}
	return n, err
}

func of(name string, all []float64) (value, error) {
	if name == "COUNT" {
		return value{n: float64(len(all))}, nil
	}
	total := 0.0
	for _, n := range all {
		total += n
	}
	if name == "SUM" {
		return value{n: total}, nil
	}
	if len(all) == 0 {
		return value{}, wrong("there is no number there")
	}
	switch slices.Sort(all); name {
	case "AVERAGE":
		return value{n: total / float64(len(all))}, nil
	case "MEDIAN":
		return value{n: (all[(len(all)-1)/2] + all[len(all)/2]) / 2}, nil
	case "MIN":
		return value{n: all[0]}, nil
	}
	return value{n: all[len(all)-1]}, nil
}

// each goes through the cells of arguments that are all blocks.
func (c *calculator) each(args []argument, least int, f func(cell Cell, row, column int) error) error {
	if len(args) < least {
		return wrong("cells are missing")
	}
	for _, a := range args {
		if a.cells == nil {
			return wrong("it takes cells")
		}
		r := *a.cells
		if c.visited += (r.LastRow - r.Row + 1) * (r.LastColumn - r.Column + 1); c.visited > maxVisited {
			return wrong("it reads too many cells")
		}
		for row := r.Row; row <= r.LastRow; row++ {
			for column := r.Column; column <= r.LastColumn; column++ {
				if err := f(c.cell(row, column), row, column); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (c *calculator) cell(row, column int) Cell {
	if cells := c.rows[row]; column <= len(cells) {
		return cells[column-1]
	}
	return Cell{}
}

// numbers gives those of a block, or of the cells of it that are kept, by their order in the block.
func (c *calculator) numbers(r Range, kept []bool, counts bool) ([]float64, error) {
	var out []float64
	i := -1
	err := c.each([]argument{{cells: &r}}, 1, func(cell Cell, row, column int) error {
		if i++; kept != nil && !kept[i] {
			return nil
		}
		n, ok, err := c.numberIn(row, column)
		if err != nil {
			return err
		}
		if ok {
			out = append(out, n)
		} else if counts && cell.Shown != "" {
			c.left++
		}
		return nil
	})
	return out, err
}

func count(kept []bool) int {
	n := 0
	for _, k := range kept {
		if k {
			n++
		}
	}
	return n
}

func (c *calculator) those(name string, of_ argument, conditions []argument) (value, error) {
	kept, err := c.where(conditions)
	if err != nil {
		return value{}, err
	}
	r := *of_.cells
	if (r.LastRow-r.Row+1)*(r.LastColumn-r.Column+1) != len(kept) {
		return value{}, wrong("%s has not as many cells as the others", r)
	}
	all, err := c.numbers(r, kept, true)
	if err != nil {
		return value{}, err
	}
	return of(strings.TrimSuffix(strings.TrimSuffix(name, "S"), "IF"), all)
}

// where tells which cells of blocks of the same shape are as asked, all together.
func (c *calculator) where(args []argument) ([]bool, error) {
	if len(args)%2 != 0 {
		return nil, wrong("each block goes with what its cells have to be")
	}
	var kept []bool
	var shape Range
	for i := 0; i < len(args); i += 2 {
		r := args[i].cells
		if r == nil {
			return nil, wrong("cells come first, then what they have to be")
		}
		wanted := args[i+1].value
		if b := args[i+1].cells; b != nil {
			if !single(*b) {
				return nil, wrong("%s has several cells", b)
			}
			wanted = value{isText: true, text: "=" + c.cell(b.Row, b.Column).Shown}
			if n, ok, err := c.numberIn(b.Row, b.Column); err == nil && ok {
				wanted = value{n: n}
			}
		}
		is := condition(wanted)
		size := Range{0, 0, r.LastColumn - r.Column, r.LastRow - r.Row}
		if kept == nil {
			kept, shape = make([]bool, (size.LastRow+1)*(size.LastColumn+1)), size
			for j := range kept {
				kept[j] = true
			}
		} else if size != shape {
			return nil, wrong("%s has not as many cells as the others", r)
		}
		j := -1
		err := c.each(args[i:i+1], 1, func(cell Cell, row, column int) error {
			j++
			n, ok, err := c.numberIn(row, column)
			kept[j] = kept[j] && is(cell.Shown, n, ok)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return kept, nil
}

// condition reads what a cell has to be: a number, a text whatever its case, with * for anything, or a comparison like ">=10".
func condition(v value) func(shown string, n float64, isNumber bool) bool {
	if !v.isText {
		return func(_ string, n float64, isNumber bool) bool { return isNumber && n == v.n }
	}
	sign, rest := "=", v.text
	for _, s := range []string{">=", "<=", "<>", ">", "<", "="} {
		if strings.HasPrefix(rest, s) {
			sign, rest = s, strings.TrimSpace(rest[len(s):])
			break
		}
	}
	wanted, isNumber := parseNumber(rest, separators{})
	parts := strings.Split(strings.ToLower(rest), "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	like := regexp.MustCompile(`(?s)^` + strings.Join(parts, ".*") + `$`)
	return func(shown string, n float64, ok bool) bool {
		if sign == "=" || sign == "<>" {
			same := ok && isNumber && n == wanted || !(ok && isNumber) && like.MatchString(strings.ToLower(shown))
			return same == (sign == "=")
		}
		if !ok || !isNumber {
			return false
		}
		switch sign {
		case ">":
			return n > wanted
		case "<":
			return n < wanted
		case ">=":
			return n >= wanted
		}
		return n <= wanted
	}
}

// values lists what the cells of a block say, with how many say it. Not when there are many: it would copy the table, names
// included, instead of counting in it.
func (c *calculator) values(args []argument) (value, error) {
	times, shown := map[string]int{}, map[string]string{}
	var order []string
	err := c.each(args, 1, func(cell Cell, _, _ int) error {
		if cell.Shown == "" {
			return nil
		}
		key := strings.ToLower(cell.Shown)
		if times[key]++; times[key] == 1 {
			order, shown[key] = append(order, key), cut(cell.Shown, 60)
		}
		if len(order) > maxValues {
			return wrong("these cells have more than %d different values: count some of them with COUNTIF", maxValues)
		}
		return nil
	})
	if err != nil {
		return value{}, err
	}
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(times[b], times[a]) })
	var out []string
	for _, key := range order {
		out = append(out, fmt.Sprintf("%s: %d", shown[key], times[key]))
	}
	return value{isText: true, text: strings.Join(out, "; ")}, nil
}

// ---- numbers of a cell -------------------------------------------------------------------------

// separators is what a comma and a point are in a column, as far as its cells tell.
type separators struct{ commaDecimal, commaThousands, pointThousands bool }

var (
	thousandsOnce = regexp.MustCompile(`^[1-9]\d{0,2}[.,]\d{3}$`)
	money         = strings.NewReplacer("€", "", "$", "", "£", "", "\u00a0", "", "\u202f", "", "\u2009", "", " ", "", "−", "-", "'", "", "’", "", "EUR", "", "CHF", "")
)

// numberIn reads a number in a cell. When a file only has what it shows, 1,234 is one thing in English and another in French:
// the other cells that are read in the column tell, or else it is an error.
func (c *calculator) numberIn(row, column int) (float64, bool, error) {
	cell := c.cell(row, column)
	if cell.Value != "" {
		n, err := strconv.ParseFloat(cell.Value, 64)
		return n, err == nil, nil
	}
	s, known := c.commas[column]
	if !known {
		for _, cells := range c.rows {
			if column <= len(cells) && cells[column-1].Value == "" {
				s = s.or(separatorsIn(cells[column-1].Shown))
			}
		}
		c.commas[column] = s
	}
	bare := strings.TrimLeft(strings.TrimSuffix(money.Replace(cell.Shown), "%"), "+-")
	if thousandsOnce.MatchString(bare) && strings.Contains(bare, ",") && s.commaDecimal == s.commaThousands {
		return 0, false, wrong("%s%d says %s, which can be read in two ways: a thousand or a decimal", ColumnName(column), row, cell.Shown)
	}
	n, ok := parseNumber(cell.Shown, s)
	return n, ok, nil
}

func (s separators) or(t separators) separators {
	return separators{s.commaDecimal || t.commaDecimal, s.commaThousands || t.commaThousands, s.pointThousands || t.pointThousands}
}

func separatorsIn(shown string) (s separators) {
	shown = strings.TrimLeft(strings.TrimSuffix(money.Replace(shown), "%"), "+-")
	if shown == "" || strings.Trim(shown, "0123456789.,") != "" || thousandsOnce.MatchString(shown) {
		return s
	}
	comma, point := strings.LastIndexByte(shown, ','), strings.LastIndexByte(shown, '.')
	s.commaThousands = strings.Count(shown, ",") > 1 || comma >= 0 && point > comma
	s.commaDecimal = comma >= 0 && !s.commaThousands
	s.pointThousands = strings.Count(shown, ".") > 1 || point >= 0 && comma > point
	return s
}

func parseNumber(shown string, s separators) (float64, bool) {
	text := money.Replace(strings.TrimSpace(shown))
	per := 1.0
	if strings.HasSuffix(text, "%") {
		text, per = strings.TrimSuffix(text, "%"), 100
	}
	if text == "" || strings.Trim(text, "+-0123456789.,") != "" {
		return 0, false
	}
	s = s.or(separatorsIn(text))
	if s.pointThousands {
		text = strings.ReplaceAll(text, ".", "")
	}
	if s.commaThousands && !s.commaDecimal {
		text = strings.ReplaceAll(text, ",", "")
	}
	n, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
	return n / per, err == nil
}
