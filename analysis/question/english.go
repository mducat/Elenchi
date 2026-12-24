package question

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	askingEN   = set("what which who whom whose how why when where")
	modalsEN   = set("should must can could would will may might shall")
	copulasEN  = set("is are was were")
	doEN       = set("do does did has have had")
	pronounsEN = set("i you he she it we they there this that these those one")
	articlesEN = set("a an the")
	prepositEN = set("of to in on at for from with without by about between under over against into")
	leadingEN  = regexp.MustCompile(`(?i)^(?:(?:and|but|so|then),? )+`)
	yesOrNoEN  = regexp.MustCompile(`(?i),? or not$`)
	negationEN = regexp.MustCompile(`(?i)n['’]t$`)
	// peopleEN are the capitalised words that describe the next one: "French schools".
	peopleEN     = regexp.MustCompile(`(ish|ese|ian|ean|ican|french|dutch|german|greek|swiss)$`)
	wordEN       = regexp.MustCompile(`\S+`)
	alternatives = regexp.MustCompile(`(?i),? or |, `)
)

// English reads English questions, without a dictionary: it knows where the subject ends when
// it is a pronoun or a name, or when a small word says so.
func English(text string) []string {
	q := asked(text)
	before, after := "", q
	if i := strings.LastIndex(q, ": "); i >= 0 {
		before, after = q[:i], q[i+2:]
	}
	for _, part := range []string{after, before} {
		if out := english(part); len(out) > 0 {
			return out
		}
	}
	return nil
}

func english(q string) []string {
	q = yesOrNoEN.ReplaceAllString(leadingEN.ReplaceAllString(strings.Trim(q, " ,;"), ""), "")
	ws := wordEN.FindAllString(q, -1)
	if len(ws) < 2 {
		return nil
	}
	low := make([]string, len(ws))
	for i, w := range ws {
		low[i] = strings.Trim(strings.ToLower(w), ",")
	}
	aux := negationEN.ReplaceAllString(low[0], "")
	either := slices.Contains(low, "or")
	switch {
	case askingEN[low[0]] || prepositEN[low[0]] && askingEN[low[1]]:
		return nil
	case aux == "do" || modalsEN[aux] || copulasEN[aux]:
		n := subjectEN(aux, ws[1:], low[1:])
		if either || n == 0 {
			return nil
		}
		if aux != "do" {
			ws = slices.Insert(ws, n+1, aux)
		}
		return []string{tidy(strings.Join(ws[1:], " "))}
	case either && low[0] != "if" && !prepositEN[low[0]] && !slices.ContainsFunc(low, auxiliaryEN): // "Trains or planes?"
		var out []string
		for _, a := range alternatives.Split(q, -1) {
			out = append(out, tidy(a))
		}
		return out
	}
	return nil
}

func auxiliaryEN(w string) bool { return modalsEN[w] || copulasEN[w] || doEN[w] }

// subjectEN counts the words of the subject that starts a question after its auxiliary, or
// gives 0 when the rules cannot tell.
func subjectEN(aux string, ws, low []string) int {
	if pronounsEN[low[0]] {
		return 1
	}
	if aux == "do" {
		return 0
	}
	if modalsEN[aux] {
		if n := slices.IndexFunc(low, func(w string) bool { return w == "be" || w == "have" || w == "not" }); n > 0 {
			return n
		}
		from := 0
		if low[0] == "the" {
			from = 1
		}
		n := from
		for n < len(ws) && unicode.IsUpper([]rune(ws[n])[0]) {
			n++
		}
		if n == from || n == len(ws) || peopleEN.MatchString(low[n-1]) {
			return 0
		}
		return n
	}
	for i, w := range low {
		if prepositEN[w] {
			return 0
		}
		if i > 1 && articlesEN[w] { // "is nuclear power a solution"
			return i
		}
	}
	if n := len(ws) - 1; n > 1 || !articlesEN[low[0]] {
		return n
	}
	return 0
}
