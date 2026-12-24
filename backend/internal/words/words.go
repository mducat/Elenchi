// Package words compares texts by their words, whatever their case, spaces and punctuation.
package words

import (
	"slices"
	"strings"
	"unicode"
)

type token struct {
	word       string
	start, end int // in code points
}

// split cuts a text into words. A decimal point and a minus sign belong to their number; other
// symbols (%, €) are words, which change what a figure says.
func split(text string) []token {
	runes := []rune(text)
	digit := func(i int) bool { return i >= 0 && i < len(runes) && unicode.IsDigit(runes[i]) }
	letter := func(i int) bool { return i >= 0 && i < len(runes) && unicode.IsLetter(runes[i]) }
	var out []token
	from := -1
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsSymbol(r), r == '%', r == '/':
			runes[i] = unicode.ToLower(r)
		case (r == '.' || r == ',') && digit(i-1) && digit(i+1):
			runes[i] = '.'
		case r == '-' && digit(i+1) && !digit(i-1) && !letter(i-1):
		default:
			if from >= 0 {
				out = append(out, token{string(runes[from:i]), from, i})
			}
			from = -1
			continue
		}
		if from < 0 {
			from = i
		}
	}
	if from >= 0 {
		out = append(out, token{string(runes[from:]), from, len(runes)})
	}
	return out
}

// Of gives the words of a text.
func Of(text string) []string {
	out := []string{}
	for _, t := range split(text) {
		out = append(out, t.word)
	}
	return out
}

// Key is the same for two texts with the same words.
func Key(text string) string { return strings.Join(Of(text), " ") }

// Same reports whether two texts have the same words.
func Same(a, b string) bool { return Key(a) == Key(b) }

// Find gives where a text says the words of another one in a row, in code points.
func Find(text, said string) (start, end int, ok bool) {
	all, want := split(text), Of(said)
	for i := 0; len(want) > 0 && i+len(want) <= len(all); i++ {
		if slices.EqualFunc(all[i:i+len(want)], want, func(t token, w string) bool { return t.word == w }) {
			return all[i].start, all[i+len(want)-1].end, true
		}
	}
	return 0, 0, false
}
