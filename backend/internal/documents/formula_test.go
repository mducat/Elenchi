package documents

import (
	"strings"
	"testing"
)

func sheetOf(lines ...string) (map[int][]Cell, int, int) {
	rows, columns := map[int][]Cell{}, 0
	for i, l := range lines {
		for _, c := range strings.Split(l, "|") {
			rows[i+1] = append(rows[i+1], Cell{Shown: c})
		}
		columns = max(columns, len(rows[i+1]))
	}
	return rows, len(lines), columns
}

func TestFormula(t *testing.T) {
	rows, n, columns := sheetOf("Year|Members|Present|Rate|Answer", "2019|412|148|35,9 %|Yes", "2020|405|96|23,7 %|no", "2021|1 418|103|7,3 %|yes", "2022|431||n/a|no opinion")
	rows[2][2] = Cell{Shown: "148 people", Value: "148"}
	for formula, want := range map[string]string{
		"=C2/B2":                                  "0.3592",
		"C2 / B2 * 100":                           "35.9223",
		"SUM(B2:B5)":                              "2666",
		"SUM(C2:C5)":                              "347",
		"AVERAGE(C2:C5)":                          "115.6667",
		"MEDIAN(B2:B5)":                           "421.5",
		"MAX(B2:B5) - MIN(B2:B5)":                 "1013",
		"COUNT(C2:C5)":                            "3",
		"COUNTA(E2:E5)":                           "4",
		`COUNTIF(E2:E5; "yes")`:                   "2",
		`COUNTIF(E2:E5,"no*")`:                    "2",
		`COUNTIF(E2:E5,"<>yes")`:                  "2",
		`COUNTIF(A2:A5,">=2020")/COUNT(A2:A5)`:    "0.75",
		`COUNTIFS(A2:A5,">2019",E2:E5,"yes")`:     "1",
		"SUMIF(A2:A5,2019,C2:C5)":                 "148",
		"SUMIF(A2:A5,A3,C2:C5)":                   "96",
		`SUMIFS(B2:B5,E2:E5,"yes",A2:A5,"<2021")`: "412",
		`AVERAGEIF(E2:E5,"yes",D2:D5)`:            "0.216",
		"ROUND(B2/4,0)":                           "103",
		"B2*25%":                                  "103",
		"9440-5000":                               "4440",
		"=(1+1)*3":                                "6",
		"-(B2+$B$3)":                              "-817",
		"ABS(B3-B2)":                              "7",
		"VALUES(E2:E5)":                           "Yes: 2; no: 1; no opinion: 1",
		"sum(c2:c5) / sum( b2 : b4 )":             "0.1553",
	} {
		f, err := ReadFormula(formula, n, columns)
		if err != nil {
			t.Errorf("%s: %v", formula, err)
			continue
		}
		if got, err := f.Calculate(rows); err != nil || got.Result != want {
			t.Errorf("%s gives %q (%v) instead of %q", formula, got.Result, err, want)
		}
	}
	f, _ := ReadFormula(" sum(c2:c5)/b2*-1 + countif(e2:e5;\"yes\")", n, columns)
	if s := f.String(); s != `=SUM(C2:C5) / B2 * -1 + COUNTIF(E2:E5, "yes")` || f.Cells.String() != "B2:E5" {
		t.Errorf("understood as %s, about %s", s, f.Cells)
	}
	f, _ = ReadFormula("SUM(D2:D5)", n, columns)
	if got, err := f.Calculate(rows); err != nil || got.Left != 1 {
		t.Errorf("what is not a number is not told: %+v %v", got, err)
	}
	for _, formula := range []string{"", "1/0", `"yes"`, "1+", "B2:B5", "SUM(B2:B9)", "Z1", "B2/0", "E2", "E2+1", "SUM(B2:B5", "SUM(B2:B5))", "B2 B3", "HYPERLINK(B2)", `WEBSERVICE("http://x")&B2`, "SUMIF(A2:A5,1,B2:B3)",
		"COUNTIF(A2:A5)", `COUNTIFS(A2:A5,1,B2:B4,2)`, "ROUND(B2,99)", "AVERAGE(E2:E5)", "B2 + \"x", strings.Repeat("(", 100) + "B2" + strings.Repeat(")", 100), strings.Repeat("-", 200) + "B2", "ABS(B2:B5)", "ROUND()", "VALUES()", "SUM(", "B0"} {
		f, err := ReadFormula(formula, n, columns)
		if err == nil {
			_, err = f.Calculate(rows)
		}
		if _, ok := err.(FormulaError); !ok {
			t.Errorf("%q is taken (%v)", formula, err)
		}
	}
}

func TestNumbersOfAColumn(t *testing.T) {
	for _, c := range []struct{ cells, want string }{
		{"1,234|2,5", "3.734"}, {"1,234|1,234,567", "1235801"}, {"1,234|12", ""}, {"1.234|2,5", "3.734"}, {"1.234|1.234,5", "2468.5"},
		{"0,125|1", "1.125"}, {"1 234,50 €|1", "1235.5"}, {"−3|1", "-2"}, {"12 %|1", "1.12"}, {"$1,234.50|1,234", "2468.5"}, {"1e5|1", "1"},
	} {
		rows, n, columns := sheetOf(strings.Split(c.cells, "|")...)
		f, _ := ReadFormula("SUM(A1:A2)", n, columns)
		if got, err := f.Calculate(rows); got.Result != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s adds up to %q (%v) instead of %q", c.cells, got.Result, err, c.want)
		}
	}
}

func TestValuesAreNotAListOfNames(t *testing.T) {
	rows, n, columns := sheetOf(strings.Split("ab|cd|ef|gh|ij|kl|mn|op|qr|st|uv|wx|yz", "|")...)
	f, _ := ReadFormula("VALUES(A1:A13)", n, columns)
	if got, err := f.Calculate(rows); err == nil {
		t.Errorf("gives %q", got.Result)
	}
}
