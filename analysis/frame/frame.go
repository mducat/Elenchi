// Package frame turns a French sentence into a small structure: an action on a process, in
// a direction, with its object, place, cause and quantities. It uses a dictionary of word
// forms, a graph of concepts and hand-written grammar rules, nothing learned.
//
// The grammar is partial on purpose. What it does not understand keeps its own word as
// concept (written "~mot"), so it can still equal itself but never something else.
package frame

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Frame is the meaning kept from one clause.
type Frame struct {
	Process   string    `json:"process"`
	Direction int       `json:"direction"`
	Negated   bool      `json:"negated,omitempty"`
	Modality  string    `json:"modality,omitempty"` // norme | possible | souhait | futur
	Main      bool      `json:"main,omitempty"`     // "principale", "surtout"
	Theme     *Arg      `json:"theme,omitempty"`    // what the action applies to
	Place     *Arg      `json:"place,omitempty"`
	Cause     *Arg      `json:"cause,omitempty"` // who or what acts
	Holder    *Arg      `json:"holder,omitempty"`
	Extent    *Quantity `json:"extent,omitempty"` // "de 30 %"
	// Rest holds complements without a role, by preposition.
	Rest map[string]*Arg `json:"rest,omitempty"`
}

// Arg is a participant: a concept, or a whole frame ("la fermeture du centre").
type Arg struct {
	Concept  string    `json:"concept,omitempty"`
	Mods     []string  `json:"mods,omitempty"`
	Of       *Arg      `json:"of,omitempty"` // "la santé des habitants"
	Quantity *Quantity `json:"quantity,omitempty"`
	Frame    *Frame    `json:"frame,omitempty"`
	// And lists the members of "le bruit et la pollution"; the other fields are then empty.
	And []*Arg `json:"and,omitempty"`
	Or  bool   `json:"or,omitempty"` // "le train ou le bus"

	place *Arg // place found inside the noun phrase, moved up to the frame
	main  bool
	noun  bool // English: read from a noun, not a verb
}

// Quantity is an interval: a share between 0 and 1 when Share is set, a count otherwise.
type Quantity struct {
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	Share bool    `json:"share,omitempty"`
}

func (q *Quantity) String() string {
	if q == nil {
		return ""
	}
	f := func(x float64) string {
		if q.Share {
			return fmt.Sprintf("%.3g %%", x*100)
		}
		return fmt.Sprintf("%.4g", x)
	}
	if q.Low == q.High {
		return f(q.Low)
	}
	return f(q.Low) + " à " + f(q.High)
}

func (a *Arg) String() string {
	if a == nil {
		return ""
	}
	if a.Frame != nil {
		return "[" + a.Frame.String() + "]"
	}
	if a.And != nil {
		sep := " & "
		if a.Or {
			sep = " | "
		}
		var parts []string
		for _, b := range a.And {
			parts = append(parts, b.String())
		}
		return "(" + strings.Join(parts, sep) + ")"
	}
	s := a.Concept
	if len(a.Mods) > 0 {
		s += "+" + strings.Join(a.Mods, "+")
	}
	if a.Of != nil {
		s += " de " + a.Of.String()
	}
	if a.Quantity != nil {
		s += " (" + a.Quantity.String() + ")"
	}
	return s
}

// String writes a frame on one line, for people: "acces− objet=voiture lieu=ville".
func (f *Frame) String() string {
	if f == nil {
		return "?"
	}
	var b strings.Builder
	if f.Modality != "" {
		b.WriteString(f.Modality + ": ")
	}
	if f.Negated {
		b.WriteString("NON ")
	}
	b.WriteString(f.Process)
	if f.Direction < 0 {
		b.WriteString("−")
	} else {
		b.WriteString("+")
	}
	if f.Main {
		b.WriteString(" (principalement)")
	}
	for _, r := range f.Roles() {
		if r.Arg != nil {
			b.WriteString(" " + r.Name + "=" + r.Arg.String())
		}
	}
	if f.Extent != nil {
		b.WriteString(" ampleur=" + f.Extent.String())
	}
	for _, k := range slices.Sorted(maps.Keys(f.Rest)) {
		b.WriteString(" " + k + "=" + f.Rest[k].String())
	}
	return b.String()
}

// Role is a named participant of a frame.
type Role struct {
	Name string
	Arg  *Arg
}

// Roles lists the four roles in a fixed order, empty ones included.
func (f *Frame) Roles() []Role {
	return []Role{{"objet", f.Theme}, {"lieu", f.Place}, {"cause", f.Cause}, {"pour", f.Holder}}
}
