package frame

import (
	"slices"

	"elenchi/analysis/lexicon"
)

func coordinator(u *unit) bool { return u.norm == "et" || u.norm == "ou" || u.norm == "ni" }

// members cuts a noun phrase at its coordinators: "le bruit, la fumée et les odeurs".
// "La démocratie locale et directe" has one member: an adjective names no other thing. So
// has "le prix du pain et du lait" here: its two members are found inside "du …".
func members(us []unit) (parts [][]unit, or bool) {
	at := -1
	for i := 1; i < len(us)-1; i++ {
		if prepositions[us[i].norm] && us[i].norm != "de" {
			break
		}
		if coordinator(&us[i]) && names(us[:i], us[i+1:]) {
			at = i
			break
		}
	}
	if at < 0 {
		return nil, false
	}
	start := 0
	for i := 1; i < at; i++ {
		if us[i].norm == "," && names(us[start:i], us[i+1:at]) {
			parts = append(parts, us[start:i])
			start = i + 1
		}
	}
	parts = append(parts, us[start:at])
	rest := us[at+1:]
	if more, _ := members(rest); more != nil { // "le bruit et la fumée et les odeurs"
		return append(parts, more...), us[at].norm == "ou"
	}
	return append(parts, rest), us[at].norm == "ou"
}

// names reports whether right names a thing of its own beside left.
func names(left, right []unit) bool {
	if len(right) == 0 {
		return false
	}
	if determiners[right[0].norm] {
		return len(right) > 1
	}
	inside := slices.ContainsFunc(left, func(u unit) bool { return u.norm == "de" })
	r := &right[0]
	return !inside && r.norm != "de" && !prepositions[r.norm] && !r.punct && !r.is(lexicon.Infinitive) &&
		(r.id != "" && r.act == nil || r.proper || r.is(lexicon.Noun) && !r.is(lexicon.Adjective))
}

// enumeration gives the end of the list that starts at i, commas included, or end when
// there is none.
func enumeration(us []unit, i, end int) int {
	last := -1
	for j := i; j < len(us); j++ {
		u := &us[j]
		if prepositions[u.norm] && u.norm != "de" || u.punct && u.norm != "," || u.norm == "que" || connectors[u.norm] && u.norm != "et" {
			break
		}
		if coordinator(u) {
			last = j
		} else if last >= 0 && u.norm == "," {
			break
		}
		if last >= 0 {
			end = max(end, j+1)
		}
	}
	return end
}

// share completes the second of two clauses joined by "et", a comma or "mais" with what it
// leaves unsaid: the subject ("la ville réduit le bruit et améliore l'air"), or all that
// precedes a verb in the infinitive ("il faut réduire le bruit et améliorer l'air").
func share(left, right []unit) []unit {
	i := 0
	for i < len(right) && (right[i].punct || connectors[right[i].norm]) {
		i++
	}
	if i == 0 || i == len(right) {
		return right
	}
	if startsWithInfinitive(right[i:]) {
		if n := lastInfinitive(left); n >= 0 {
			return slices.Concat(left[:n], right[i:])
		}
		return right
	}
	v := findFinite(right)
	if v < i {
		return right
	}
	for j := i; j < v; j++ {
		if n := right[j].norm; subjects[n] || !clitics[n] && !negations[n] && n != "le" && n != "la" && n != "les" ||
			n == "nous" || n == "vous" || n == "ce" || n == "ça" || n == "cela" {
			return right
		}
	}
	n := findFinite(left)
	if n < 0 {
		return right
	}
	for n > 0 && clitics[left[n-1].norm] && !subjects[left[n-1].norm] {
		n--
	}
	if n == 0 {
		return right
	}
	return slices.Concat(left[:n], right[i:])
}

func startsWithInfinitive(us []unit) bool {
	for i := range us {
		if clitics[us[i].norm] || negations[us[i].norm] {
			continue
		}
		return us[i].is(lexicon.Infinitive) && !us[i].is(lexicon.Noun)
	}
	return false
}

func lastInfinitive(us []unit) int {
	for i := len(us) - 1; i >= 0; i-- {
		if us[i].is(lexicon.Infinitive) && !us[i].is(lexicon.Noun) {
			for i > 0 && (clitics[us[i-1].norm] || negations[us[i-1].norm]) {
				i--
			}
			return i
		}
	}
	return -1
}
