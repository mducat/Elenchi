// Package match compares the frames of two sentences and says how they are linked, with
// the reasons. Every verdict follows from a rule; there is no score to calibrate.
package match

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"elenchi/analysis/concept"
	"elenchi/analysis/frame"
)

// Verdict is the link between two sentences.
type Verdict string

const (
	Same     Verdict = "same"     // the same idea
	Refines  Verdict = "refines"  // the same idea, one being more specific
	Opposite Verdict = "opposite" // they contradict each other
	Quantity Verdict = "quantity" // the same idea with another figure
	Related  Verdict = "related"  // something in common, not the same claim
	None     Verdict = "none"
)

// Linked reports whether a verdict is worth proposing as a link between two claims.
func (v Verdict) Linked() bool { return v != Related && v != None }

// Result is a verdict with its reasons, in French, for the person who reviews it.
type Result struct {
	Verdict Verdict  `json:"verdict"`
	Reasons []string `json:"reasons,omitempty"`
}

type level int

const (
	equal  level = iota
	scope        // one is more specific, or says more
	figure       // another figure
	opposed
	different
)

type comparer struct {
	g       *concept.Graph
	reasons []string
}

func (c *comparer) note(format string, a ...any) {
	c.reasons = append(c.reasons, fmt.Sprintf(format, a...))
}

// Compare links two frames; either may be nil when a sentence was not understood.
func Compare(g *concept.Graph, a, b *frame.Frame) Result {
	if a == nil || b == nil {
		return Result{Verdict: None, Reasons: []string{"phrase non analysée"}}
	}
	c := &comparer{g: g}
	switch c.claims(a, b) {
	case equal:
		return Result{Same, c.reasons}
	case scope:
		return Result{Refines, c.reasons}
	case figure:
		return Result{Quantity, c.reasons}
	case opposed:
		return Result{Opposite, c.reasons}
	}
	if s := c.defined(a, b); s != "" {
		return Result{Related, append(c.reasons, s)}
	}
	if slices.ContainsFunc(Keys(g, a), func(k string) bool { return slices.Contains(Keys(g, b), k) }) {
		return Result{Related, c.reasons}
	}
	return Result{None, c.reasons}
}

// defined says how the dictionary links what two sentences are about: cars and pollution.
// It never makes them the same claim.
func (c *comparer) defined(a, b *frame.Frame) string {
	words := map[concept.Link]string{concept.UsedFor: "sert à", concept.Does: "fait", concept.Causes: "cause", concept.MadeOf: "est composé de",
		concept.Has: "a", concept.Lacks: "n'a pas", concept.About: "concerne"}
	about := func(f *frame.Frame) []string {
		var ids []string
		for _, r := range f.Roles() {
			if r.Arg != nil && c.g.Concept(r.Arg.Concept) != nil {
				ids = append(ids, r.Arg.Concept)
			}
		}
		return ids
	}
	for _, x := range about(a) {
		for _, y := range about(b) {
			if l, ok := c.g.Linked(x, y); ok {
				return fmt.Sprintf("par définition, « %s » %s « %s »", x, words[l], y)
			}
			if l, ok := c.g.Linked(y, x); ok {
				return fmt.Sprintf("par définition, « %s » %s « %s »", y, words[l], x)
			}
		}
	}
	return ""
}

// claims compares two whole sentences: what each asks for, then what each says.
func (c *comparer) claims(a, b *frame.Frame) level {
	// "On n'a pas besoin de médecins" goes against "il faut des médecins", and agrees with
	// no demand.
	useless := func(f *frame.Frame) bool {
		return f.Process == "necessite" && f.Modality == "" && f.Theme != nil && f.Negated == (f.Direction > 0)
	}
	if useless(b) {
		a, b = b, a
	}
	if useless(a) && b.Modality == "norme" && !b.Negated {
		if c.frames(asked(a), b, false) < figure {
			c.note("l'une dit inutile ce que l'autre demande")
			return opposed
		}
		return different
	}
	// Being for a thing is close to asking for it, being against it goes against asking.
	stance := func(f *frame.Frame) bool {
		return f.Process == "soutien" && f.Modality == "" && !f.Negated && f.Cause == nil && f.Theme != nil
	}
	if stance(b) {
		a, b = b, a
	}
	if stance(a) && b.Modality == "norme" {
		l := c.frames(asked(a), b, false)
		switch {
		case l <= scope && a.Direction > 0:
			c.note("être pour une chose et la demander sont voisins")
			return scope
		case l <= scope:
			c.note("l'une rejette ce que l'autre demande")
			return opposed
		}
		return different
	}
	return c.frames(a, b, false)
}

// asked is the demand for what f is about: "les médecins" → "il faut des médecins".
func asked(f *frame.Frame) *frame.Frame {
	if in := f.Theme.Frame; in != nil {
		d := *in
		d.Modality = "norme"
		return &d
	}
	d := *f
	d.Process, d.Direction, d.Negated, d.Modality, d.Cause = "quantite", 1, false, "norme", nil
	return &d
}

// frames compares two frames; nested ones stand for a thing inside another frame.
func (c *comparer) frames(a, b *frame.Frame, nested bool) level {
	// Keeping a thing goes against removing it, but does not mean having more of it.
	kept := func(x, y *frame.Frame) bool {
		return x.Process == "maintien" && y.Process == "quantite" && y.Direction < 0
	}
	if kept(a, b) || kept(b, a) {
		a, b = as(a, "quantite"), as(b, "quantite")
	}
	// Favouring a thing aims at having more of it, hindering it at having less.
	if a.Process != b.Process && aims(a) && aims(b) {
		l := c.frames(as(a, "quantite"), as(b, "quantite"), nested)
		if l == equal {
			c.note("« favoriser » et « développer » sont voisins, sans dire la même chose")
			l = scope
		}
		return l
	}
	if a.Process != b.Process {
		c.note("action : « %s » et « %s » sont différentes", a.Process, b.Process)
		return different
	}
	// What cannot be is not: "le bio ne peut pas nourrir la planète" denies "le bio nourrit la planète".
	denies := func(x, y *frame.Frame) bool {
		return x.Modality == "possible" && x.Negated && y.Modality == "" && !y.Negated && x.Direction == y.Direction
	}
	if a.Modality != b.Modality && !denies(a, b) && !denies(b, a) {
		c.note("l'une dit ce qui est, l'autre ce qui doit ou peut être")
		return different
	}
	worst := equal
	ra, rb := a.Roles(), b.Roles()
	shared := false
	duty := a.Modality == "norme" && b.Modality == "norme" // "l'UE doit réduire" says who should act, not why
	if (a.Cause == nil) != (b.Cause == nil) && !c.g.Binary(a.Process) && !duty {
		c.note("l'une énonce une cause, l'autre un simple constat")
		return different
	}
	for i := range ra {
		l := c.args(ra[i].Name, ra[i].Arg, rb[i].Arg)
		if l == opposed && ra[i].Name == "cause" { // opposite causes make another claim, not a contradiction
			c.note("les causes sont contraires")
			return different
		}
		if ra[i].Arg != nil && rb[i].Arg != nil && l != different {
			shared = true
		}
		worst = max(worst, l)
	}
	if len(a.Rest) > 0 && len(b.Rest) > 0 && !slices.ContainsFunc(restKeys(a, a), func(k string) bool { return b.Rest[k] != nil }) {
		c.note("chacune ajoute une précision que l'autre n'a pas")
		return different
	}
	if c.adds(a, b) && c.adds(b, a) {
		c.note("chacune ajoute une précision que l'autre n'a pas")
		return different
	}
	for _, k := range restKeys(a, b) {
		if (k == "sans" || k == "contre" || strings.HasSuffix(k, " que")) && (a.Rest[k] == nil || b.Rest[k] == nil) {
			c.note("une seule dit « %s »", k)
			return different
		}
		l := c.args(k, a.Rest[k], b.Rest[k])
		if nested && l < opposed && a.Rest[k] != nil && b.Rest[k] != nil { // "son utilisation par les États"
			shared = true
		}
		worst = max(worst, l)
	}
	bare := func(f *frame.Frame) bool {
		return len(f.Rest) == 0 && !slices.ContainsFunc(f.Roles(), func(r frame.Role) bool { return r.Arg != nil })
	}
	if nested && bare(a) && bare(b) { // "la taxation est injuste"; but "c'est vrai" says nothing alone
		shared = true
	}
	if worst >= opposed || !shared {
		return different
	}
	switch {
	case a.Extent == nil && b.Extent == nil:
	case a.Extent == nil || b.Extent == nil:
		c.note("une seule précise l'ampleur")
		worst = max(worst, scope)
	default:
		worst = max(worst, c.quantities("ampleur", a.Extent, b.Extent))
	}
	if a.Main != b.Main {
		c.note("une seule dit « principalement »")
		worst = max(worst, scope)
	}
	switch flipped := a.Direction != b.Direction; {
	case a.Negated && b.Negated && flipped:
		c.note("deux négations de sens contraires")
		return different
	case !a.Negated && !b.Negated && flipped:
		c.note("sens contraires : %s et %s", arrow(a), arrow(b))
		return opposed
	case a.Negated != b.Negated && flipped:
		c.note("nier un sens n'affirme pas l'autre")
		return different
	case a.Negated && c.narrower(a.Theme, b.Theme), b.Negated && c.narrower(b.Theme, a.Theme):
		c.note("nier un cas particulier ne contredit pas le cas général")
		return different
	case a.Negated != b.Negated:
		c.note("l'une nie ce que l'autre affirme")
		return opposed
	}
	return worst
}

func aims(f *frame.Frame) bool { return f.Process == "promotion" || f.Process == "quantite" }

// as returns a copy of f on another process.
func as(f *frame.Frame, process string) *frame.Frame {
	cp := *f
	cp.Process = process
	return &cp
}

// adds reports whether a says something that b leaves out.
func (c *comparer) adds(a, b *frame.Frame) bool {
	if a.Place != nil && b.Place == nil || a.Holder != nil && b.Holder == nil || c.narrower(a.Theme, b.Theme) {
		return true
	}
	return slices.ContainsFunc(restKeys(a, a), func(k string) bool { return b.Rest[k] == nil })
}

// narrower reports whether x is a strict kind of y: "une langue commune" of "une langue".
func (c *comparer) narrower(x, y *frame.Arg) bool {
	if x == nil || y == nil || x.Concept == "" || y.Concept == "" {
		return false
	}
	return c.g.Relate(x.Concept, y.Concept) == concept.Narrower || x.Concept == y.Concept && (len(x.Mods) > len(y.Mods) || x.Of != nil && y.Of == nil)
}

func arrow(f *frame.Frame) string {
	if f.Direction < 0 {
		return f.Process + "−"
	}
	return f.Process + "+"
}

func restKeys(a, b *frame.Frame) []string {
	var ks []string
	for _, m := range []map[string]*frame.Arg{a.Rest, b.Rest} {
		for k := range m {
			if !slices.Contains(ks, k) {
				ks = append(ks, k)
			}
		}
	}
	slices.Sort(ks)
	return ks
}

func (c *comparer) args(role string, a, b *frame.Arg) level {
	switch {
	case a == nil && b == nil:
		return equal
	case a == nil || b == nil:
		one := a
		if one == nil {
			one = b
		}
		c.note("%s : une seule précise « %s »", role, one)
		return scope
	case a.And != nil || b.And != nil:
		return c.lists(role, a, b)
	case a.Frame != nil && b.Frame != nil:
		return c.frames(a.Frame, b.Frame, true)
	case a.Frame != nil || b.Frame != nil:
		c.note("%s : « %s » et « %s » sont différents", role, a, b)
		return different
	}
	l := equal
	rel := c.g.Relate(a.Concept, b.Concept)
	if rel == concept.Narrower && !contains(a.Mods, b.Mods) || rel == concept.Broader && !contains(b.Mods, a.Mods) {
		c.note("%s : « %s » et « %s » sont différents", role, a, b) // "un salaire minimum", "un salaire maximum"
		return different
	}
	switch rel {
	case concept.Narrower:
		c.note("%s : « %s » fait partie de « %s »", role, a.Concept, b.Concept)
		l = scope
	case concept.Broader:
		c.note("%s : « %s » fait partie de « %s »", role, b.Concept, a.Concept)
		l = scope
	case concept.Unrelated:
		c.note("%s : « %s » et « %s » sont différents", role, a, b)
		return different
	}
	switch {
	case slices.Equal(a.Mods, b.Mods):
	case contains(a.Mods, b.Mods) || contains(b.Mods, a.Mods):
		c.note("%s : une seule précise « %s »", role, strings.Join(append(slices.Clone(a.Mods), b.Mods...), ", "))
		l = max(l, scope)
	default:
		c.note("%s : « %s » et « %s » sont différents", role, a, b)
		return different
	}
	if a.Of != nil || b.Of != nil {
		l = max(l, c.args(role, a.Of, b.Of))
	}
	switch {
	case a.Quantity == nil && b.Quantity == nil:
	case a.Quantity == nil || b.Quantity == nil:
		c.note("%s : une seule précise la quantité", role)
		l = max(l, scope)
	default:
		l = max(l, c.quantities(role, a.Quantity, b.Quantity))
	}
	return l
}

// lists compares enumerations: each member of the shorter one needs its like in the other.
func (c *comparer) lists(role string, a, b *frame.Arg) level {
	members := func(x *frame.Arg) []*frame.Arg {
		if x.And != nil {
			return x.And
		}
		return []*frame.Arg{x}
	}
	short, long := members(a), slices.Clone(members(b))
	if len(short) > len(long) {
		short, long = members(b), slices.Clone(members(a))
	}
	if len(short) == len(long) && a.Or != b.Or {
		c.note("%s : « et » n'est pas « ou »", role)
		return different
	}
	worst := equal
	if len(short) < len(long) {
		worst = scope
	}
	kept := c.reasons
	for _, x := range short {
		best, at := different, -1
		for i, y := range long {
			if l := c.args(role, x, y); l < best {
				best, at = l, i
			}
		}
		if at < 0 || best == opposed {
			c.reasons = kept
			c.note("%s : « %s » et « %s » sont différents", role, a, b)
			return different
		}
		long = slices.Delete(long, at, at+1)
		worst = max(worst, best)
	}
	c.reasons = kept
	if worst != equal {
		c.note("%s : « %s » et « %s » se recoupent", role, a, b)
	}
	return worst
}

func contains(all, some []string) bool {
	return !slices.ContainsFunc(some, func(s string) bool { return !slices.Contains(all, s) })
}

func (c *comparer) quantities(role string, a, b *frame.Quantity) level {
	near := func(x, y float64) bool { return math.Abs(x-y) < .005 }
	switch {
	case a.Share != b.Share:
		c.note("%s : « %s » et « %s » ne se comparent pas", role, a, b)
		return different
	case near(a.Low, b.Low) && near(a.High, b.High):
		return equal
	case a.Low >= b.Low && a.High <= b.High, b.Low >= a.Low && b.High <= a.High:
		c.note("%s : « %s » et « %s » sont compatibles", role, a, b)
		return scope
	}
	c.note("%s : « %s » et « %s » sont des quantités différentes", role, a, b)
	return figure
}

// Keys lists the concepts and processes of a frame with their broader concepts. Two
// sentences without a common key cannot be linked, so a database can index these keys to
// find candidates.
func Keys(g *concept.Graph, f *frame.Frame) []string {
	var ks []string
	add := func(k string) {
		if k != "" && !slices.Contains(ks, k) {
			ks = append(ks, k)
		}
	}
	var arg func(a *frame.Arg)
	var walk func(f *frame.Frame)
	arg = func(a *frame.Arg) {
		if a == nil {
			return
		}
		if a.Concept != "" {
			for _, k := range g.Ancestors(a.Concept) {
				add(k)
			}
		}
		arg(a.Of)
		for _, b := range a.And {
			arg(b)
		}
		walk(a.Frame)
	}
	walk = func(f *frame.Frame) {
		if f == nil {
			return
		}
		add("action:" + f.Process)
		for _, r := range f.Roles() {
			arg(r.Arg)
		}
		for _, k := range restKeys(f, f) {
			arg(f.Rest[k])
		}
	}
	walk(f)
	return ks
}
