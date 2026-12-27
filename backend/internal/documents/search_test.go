package documents

import (
	"slices"
	"testing"
)

func TestRank(t *testing.T) {
	texts := []string{"Le conseil se réunit chaque mois.", "Les administrateurs sont élus par l’assemblée générale.", "Une ASSEMBLEE modifie les statuts si un quart des membres est présent.", "Annexe"}
	if got := Rank(texts, "assemblées, élection des administrateurs"); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("got %v", got)
	}
	if got := Rank(texts, "budget"); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestHeaderRow(t *testing.T) {
	rows := func(lines ...[]string) (out [][]Cell) {
		for _, l := range lines {
			var row []Cell
			for _, c := range l {
				row = append(row, Cell{Shown: c})
			}
			out = append(out, row)
		}
		return out
	}
	with := rows([]string{"Meetings"}, nil, []string{"Year", "Members", "Town"}, []string{"2019", "412", "Lyon"}, []string{"2020", "405", "Lyon"})
	if got := HeaderRow(with); got != 3 {
		t.Errorf("header in row %d", got)
	}
	if !Numeric(with[3:], 2) || Numeric(with[3:], 3) {
		t.Error("columns are not told apart")
	}
	if got := HeaderRow(rows([]string{"2019", "412"}, []string{"2020", "405"})); got != 0 {
		t.Errorf("figures taken for titles in row %d", got)
	}
}
