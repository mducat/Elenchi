package documents

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// roots gives the words of a text without case, accents nor endings: the first six letters tell most of them apart.
func roots(text string) []string {
	bare := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(text))
	all := strings.FieldsFunc(bare, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, w := range all {
		if r := []rune(w); len(r) > 6 {
			all[i] = string(r[:6])
		}
	}
	return slices.DeleteFunc(all, func(w string) bool { return len(w) < 3 && !unicode.IsDigit(rune(w[0])) })
}

// Rank finds the texts that use some words, the ones that use the most of them first. A word that few texts use counts more.
func Rank(texts []string, words string) []int {
	wanted := roots(words)
	slices.Sort(wanted)
	wanted = slices.Compact(wanted)
	has, times := make([][]bool, len(texts)), make([]int, len(wanted))
	for i, t := range texts {
		has[i] = make([]bool, len(wanted))
		for _, w := range roots(t) {
			if j, ok := slices.BinarySearch(wanted, w); ok && !has[i][j] {
				has[i][j] = true
				times[j]++
			}
		}
	}
	score, out := make([]float64, len(texts)), []int{}
	for i := range texts {
		for j, h := range has[i] {
			if h {
				score[i] += math.Log(1 + float64(len(texts))/float64(times[j]))
			}
		}
		if score[i] > 0 {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(score[b], score[a]) })
	return out
}

// HeaderRow finds the row that names the columns of a sheet among its first ones, from 1, or 0 when none looks like it:
// what is in the table itself is not a title.
func HeaderRow(rows [][]Cell) int {
	best, most := 0, 0
	for i, row := range rows {
		filled, figures := 0, 0
		for _, c := range row {
			if c.Shown != "" {
				filled++
				if _, ok := parseNumber(c.Shown, separators{}); ok || c.Value != "" {
					figures++
				}
			}
		}
		if filled > most {
			best, most = i+1, filled
			if figures*2 >= filled {
				best = 0
			}
		}
	}
	return best
}

// Numeric tells whether most of what some rows have in a column, from 1, are numbers.
func Numeric(rows [][]Cell, column int) bool {
	filled, figures := 0, 0
	for _, row := range rows {
		if column <= len(row) && row[column-1].Shown != "" {
			filled++
			if _, ok := parseNumber(row[column-1].Shown, separators{}); ok {
				figures++
			}
		}
	}
	return figures*2 > filled
}
