package recheck

import (
	"regexp"
	"slices"
	"strings"
)

// A number, with the word or the sign that follows it. Thousands are apart in French (91 900) and in English (91,900).
var number = regexp.MustCompile(`(\d{1,3}(?:[ ,]\d{3})+(?:[.,]\d+)?|\d+(?:[.,]\d+)?)(\s?%|\s?\p{L}+)?`)

var thousands = regexp.MustCompile(`^\d{1,3}(?:[ ,]\d{3})+`)

var units = map[string]string{
	"%": "%", "pour": "%", "percent": "%", "per": "%",
	"million": "M", "millions": "M", "milliard": "G", "milliards": "G", "billion": "G", "billions": "G",
}

var months = map[string]string{}

func init() {
	for _, names := range []string{
		"janvier février mars avril mai juin juillet août septembre octobre novembre décembre",
		"january february march april may june july august september october november december",
	} {
		for i, m := range strings.Fields(names) {
			months[m] = "/" + string("0123456789"[(i+1)/10]) + string("0123456789"[(i+1)%10])
		}
	}
}

func isYear(n string) bool {
	return len(n) == 4 && (n[0] == '1' && n[1] >= '5' || n[0] == '2' && n[1] == '0')
}

// spaced has the spaces that go in numbers, or before a sign, all alike.
var spaced = strings.NewReplacer("\u00a0", " ", "\u202f", " ", "\u2009", " ")

// Shared gives the figures that two texts have in common. Years do not count: too many facts have the same.
func Shared(a, b []string) []string {
	var out []string
	for _, f := range a {
		if !isYear(f) && slices.Contains(b, f) {
			out = append(out, f)
		}
	}
	return out
}

// Figures gives the figures of a text, each once and written in one way: 3.1M for “3,1 millions”, 88% for “88 %”, 91900 for
// “91 900”, 16/12 for “16 décembre”. A figure of one digit alone says too little and is left out. Years count only where a
// text has nothing else.
func Figures(text string) []string {
	out, years := []string{}, []string{}
	add := func(to *[]string, f string) {
		if !slices.Contains(*to, f) {
			*to = append(*to, f)
		}
	}
	for _, m := range number.FindAllStringSubmatch(spaced.Replace(text), -1) {
		n, after := m[1], strings.ToLower(strings.TrimSpace(m[2]))
		if t := thousands.FindString(n); t != "" {
			n = strings.NewReplacer(" ", "", ",", "").Replace(t) + n[len(t):]
		}
		n = strings.Replace(n, ",", ".", 1)
		if strings.Contains(n, ".") {
			n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
		}
		day := n
		if after == "er" { // 1er janvier
			after = ""
		}
		switch {
		case months[after] != "" && len(day) <= 2:
			add(&out, day+months[after])
		case units[after] != "":
			add(&out, n+units[after])
		case isYear(n):
			add(&years, n)
		case len(n) > 1 && n[0] == '0' && n[1] != '.': // part of a date or of a number to call
		case len(strings.ReplaceAll(n, ".", "")) > 1:
			add(&out, n)
		}
	}
	if len(out) == 0 {
		return years
	}
	return out
}
