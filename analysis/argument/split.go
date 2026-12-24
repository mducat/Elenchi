package argument

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// span is a range of code points.
type span struct{ start, end int }

type sentence struct {
	span
	paragraph int
	question  bool
	heading   bool // a title: it names a subject and claims nothing
	item      bool // opens an item of a list
	quoted    bool // in a block quotation ("> …"): somebody else's words
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// quotes lists what is between quotation marks in a range, without the marks.
func quotes(t []rune, p span) []span {
	var out []span
	open, closer := -1, rune(0)
	for i := p.start; i < p.end; i++ {
		switch c := t[i]; {
		case open >= 0 && c == closer:
			q := span{open, i}
			for q.start < q.end && unicode.IsSpace(t[q.start]) {
				q.start++
			}
			for q.end > q.start && unicode.IsSpace(t[q.end-1]) {
				q.end--
			}
			out = append(out, q)
			open = -1
		case open < 0 && closing[c] != 0:
			open, closer = i+1, closing[c]
		}
	}
	return out
}

var closing = map[rune]rune{'«': '»', '“': '”', '"': '"'}

// inQuotes marks the code points between quotation marks, marks included. A quotation left
// open does not count: it would swallow the rest of the text.
func inQuotes(t []rune) []bool {
	in := make([]bool, len(t))
	for start := 0; start <= len(t); { // a quotation stays inside its paragraph
		end := start
		for end < len(t) && t[end] != '\n' {
			end++
		}
		for i := start; i < end; i++ {
			c := closing[t[i]]
			if c == 0 {
				continue
			}
			for j := i + 1; j < end; j++ {
				if t[j] == c {
					for k := i; k <= j; k++ {
						in[k] = true
					}
					i = j
					break
				}
			}
		}
		start = end + 1
	}
	return in
}

// abbreviations end with a full stop that does not end the sentence.
var abbreviations = map[string]bool{"m": true, "mm": true, "mr": true, "mrs": true, "ms": true, "dr": true, "st": true, "p": true, "pp": true,
	"cf": true, "ex": true, "env": true, "art": true, "vs": true, "e.g": true, "i.e": true, "fig": true, "no": true, "vol": true, "av": true}

func sentences(t []rune) []sentence {
	var out []sentence
	quoted := inQuotes(t)
	start, paragraph := 0, 0
	var line sentence // what the start of the line says
	flush := func(end int, question bool) {
		if s := strings.TrimSpace(string(t[start:end])); s != "" {
			out = append(out, sentence{span{start, end}, paragraph, question, line.heading, line.item, line.quoted})
			line.item = false
		}
		start = end
	}
	for i := 0; i < len(t); i++ {
		c := t[i]
		if i == 0 || t[i-1] == '\n' {
			var n int
			line, n = lineStart(t, i)
			start = i + n
			if line.heading {
				paragraph++
			}
			i += n
			if i >= len(t) {
				break
			}
			c = t[i]
		}
		if c == '\n' {
			flush(i, false)
			start = i + 1
			if i+1 < len(t) && blankLine(t, i+1) || line.heading {
				paragraph++
			}
			continue
		}
		if line.heading {
			continue
		}
		if !strings.ContainsRune(".!?;…", c) {
			continue
		}
		end := i + 1
		for end < len(t) && strings.ContainsRune(".!?…", t[end]) {
			end++
		}
		question := strings.ContainsRune(string(t[i:end]), '?')
		if quoted[i] {
			// « Phrase entière. » Suite: the sentence ends with the quotation.
			j := end
			for j < len(t) && t[j] == ' ' {
				j++
			}
			if j >= len(t) || !quoted[j] || closing[t[j]] != 0 && t[j] != '"' || !strings.ContainsRune("»”\"", t[j]) || !startsSentence(t, j+1) {
				continue
			}
			end, question = j+1, false
		} else if end < len(t) && !unicode.IsSpace(t[end]) {
			continue // "3.5", "example.org"
		} else if c == '.' && end == i+1 && !endsSentence(t, start, i) {
			continue
		}
		flush(end, question)
		i = end - 1
	}
	flush(len(t), false)
	return out
}

var itemRe = regexp.MustCompile(`^(?:[-•*–—]|\d{1,2}[.)]|[a-z]\))[ ]+`)

// lineStart reads the marks at the start of a line and tells how many code points they take.
func lineStart(t []rune, i int) (sentence, int) {
	end := i
	for end < len(t) && t[end] != '\n' {
		end++
	}
	text := string(t[i:end])
	body := strings.TrimLeft(text, " ")
	n := len(text) - len(body) // spaces: one byte each
	switch {
	case strings.HasPrefix(body, "#"):
		return sentence{heading: true}, n
	case strings.HasPrefix(body, ">"):
		return sentence{quoted: true}, n + 1
	}
	if m := itemRe.FindString(body); m != "" {
		return sentence{item: true}, n + runeLen(m)
	}
	// A short line without a final mark, alone between blank lines, with text after it.
	words := len(strings.Fields(body))
	alone := (i == 0 || i >= 2 && blankLine(t, prevLine(t, i))) && end+1 < len(t) && blankLine(t, end+1) && strings.TrimSpace(string(t[end:])) != ""
	if words > 0 && words <= 12 && alone && !strings.ContainsAny(body[len(body)-1:], ".!?:;,\"") && !strings.HasSuffix(body, "»") && !strings.HasSuffix(body, "…") {
		return sentence{heading: true}, n
	}
	return sentence{}, n
}

// prevLine is where the line before the one starting at i starts.
func prevLine(t []rune, i int) int {
	for i--; i > 0 && t[i-1] != '\n'; i-- {
	}
	return i
}

func blankLine(t []rune, i int) bool {
	for ; i < len(t) && t[i] != '\n'; i++ {
		if !unicode.IsSpace(t[i]) {
			return false
		}
	}
	return true
}

func startsSentence(t []rune, i int) bool {
	if i < len(t) && t[i] == '\n' {
		return true
	}
	for i < len(t) && t[i] == ' ' {
		i++
	}
	return i >= len(t) || unicode.IsUpper(t[i]) || closing[t[i]] != 0
}

// endsSentence tells a full stop from the dot of "M. Dupont", "J. Martin" or "2. ".
func endsSentence(t []rune, start, dot int) bool {
	i := dot
	for i > start && !unicode.IsSpace(t[i-1]) && t[i-1] != '(' {
		i--
	}
	word := string(t[i:dot])
	if abbreviations[strings.ToLower(word)] || dot-i == 1 && unicode.IsUpper(t[i]) {
		return false
	}
	return strings.TrimSpace(string(t[start:i])) != "" || strings.ContainsFunc(word, func(c rune) bool { return !unicode.IsDigit(c) })
}

type joint int

const (
	plain     joint = iota
	contrasts       // "mais"
	because         // "car"
	so              // ", donc"
	colon
)

// clause is a piece of a sentence with what ties it to the piece before.
type clause struct {
	span
	joint joint
	word  string
	label bool // words before a colon, without a verb
	opens bool // "Parce que …" opens the sentence: it explains the one before
}

// clauses cuts a sentence at the words and marks that join two claims, when there is a
// claim on both sides.
func (r *Reader) clauses(t []rune, s span) []clause {
	quoted := inQuotes(t[s.start:s.end])
	text := string(t[s.start:s.end])
	out := []clause{{span: s}}
	for _, loc := range r.cues.joints.FindAllStringSubmatchIndex(text, -1) {
		from, to := s.start+runeLen(text[:loc[0]]), s.start+runeLen(text[:loc[1]])
		if quoted[from-s.start] {
			continue
		}
		last := &out[len(out)-1]
		if from <= last.start {
			continue
		}
		word := strings.ToLower(strings.Trim(text[loc[0]:loc[1]], " ,;"))
		left, right := string(t[last.start:from]), string(t[to:s.end])
		next := clause{span: span{to, s.end}, word: word}
		if r.cues.elliptic.MatchString(right) {
			continue // "…, mais pas que …": no claim of its own
		}
		switch {
		case word == ":":
			next.joint = colon
			if !r.verb(left) && !strings.ContainsAny(left, "«“\"") {
				last.label = true
			}
		case r.cues.contrastWord[word]:
			next.joint = contrasts
		case r.cues.becauseWord[word]:
			next.joint = because
		case r.cues.soWord[word]:
			next.joint = so
		case word == "" && (r.cues.resumes.MatchString(right) || r.cues.trailing.MatchString(right)):
			// "le vélo, c'est de la triche", "dans les immeubles, là où personne ne passe"
			continue
		case !strings.Contains(left, ",") && r.cues.subordinate.MatchString(strings.TrimSpace(left)) || !r.cues.subject.MatchString(right):
			continue // "si le trafic baisse, l'air s'améliore", "des vélos et des bus"
		}
		if next.joint != colon && (!r.verb(left) || !r.verb(r.head(right))) {
			continue
		}
		if next.joint == so {
			next.start = from // the marker belongs to the conclusion
			for next.start < to && !unicode.IsLetter(t[next.start]) {
				next.start++
			}
		}
		last.end = from
		out = append(out, next)
	}
	return out
}

// head is the text up to the next joint: the verb must be on this side of it.
func (r *Reader) head(s string) string {
	for _, loc := range r.cues.joints.FindAllStringIndex(s, -1) {
		if r.verb(s[:loc[0]]) || !r.cues.subordinate.MatchString(s) {
			return s[:loc[0]]
		}
	}
	return s
}
