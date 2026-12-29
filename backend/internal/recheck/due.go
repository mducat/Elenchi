package recheck

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	dayFirst   = regexp.MustCompile(`(?i)(?:\b(\d{1,2})(?:er|st|nd|rd|th)?\s+)?(\p{L}+)\.?\s+(20\d\d)\b`)
	monthFirst = regexp.MustCompile(`(?i)\b(\p{L}+)\s+(\d{1,2})(?:st|nd|rd|th)?,\s+(20\d\d)\b`)
	yearAlone  = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:en|dès|from|in|by|until|jusqu['’]en|fin|début|l['’]an|avant|before)\s+(20\d\d)\b`)
)

// Due finds the first day after another that a text names, in French or in English, and the sentence that names it: a vote that
// is planned, a rule that starts. A month stands for its first day, and so does a year.
func Due(text string, after time.Time) (day time.Time, why string) {
	text = spaced.Replace(text)
	keep := func(y, m, d string, at int) {
		year, _ := strconv.Atoi(y)
		month, _ := strconv.Atoi(m)
		date, _ := strconv.Atoi(d)
		t := time.Date(year, time.Month(month), date, 0, 0, 0, 0, time.UTC)
		if int(t.Month()) != month || t.Day() != date || !t.After(after) || (!day.IsZero() && !t.Before(day)) {
			return // no such day, a past one, or a later one
		}
		day, why = t, sentenceAt(text, at)
	}
	for _, m := range dayFirst.FindAllStringSubmatchIndex(text, -1) {
		if month := months[strings.ToLower(text[m[4]:m[5]])]; month != "" {
			d := "1"
			if m[2] >= 0 {
				d = text[m[2]:m[3]]
			}
			keep(text[m[6]:m[7]], month[1:], d, m[0])
		}
	}
	for _, m := range monthFirst.FindAllStringSubmatchIndex(text, -1) {
		if month := months[strings.ToLower(text[m[2]:m[3]])]; month != "" {
			keep(text[m[6]:m[7]], month[1:], text[m[4]:m[5]], m[0])
		}
	}
	for _, m := range yearAlone.FindAllStringSubmatchIndex(text, -1) {
		keep(text[m[2]:m[3]], "1", "1", m[2])
	}
	return day, why
}

// Sentences cuts a text after each full stop that a capital follows.
func Sentences(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		from := 0
		for _, m := range sentenceEnd.FindAllStringSubmatchIndex(line, -1) {
			out = append(out, strings.TrimSpace(line[from:m[3]]))
			from = m[4]
		}
		if last := strings.TrimSpace(line[from:]); last != "" {
			out = append(out, last)
		}
	}
	return out
}

var sentenceEnd = regexp.MustCompile(`([.!?…](?:\s?[»”")])?)\s+([\p{Lu}«“])`)

func sentenceAt(text string, at int) string {
	from := 0
	for _, s := range Sentences(text) {
		i := strings.Index(text[from:], s)
		if i < 0 {
			break
		}
		if from += i + len(s); at < from {
			return s
		}
	}
	return text
}
