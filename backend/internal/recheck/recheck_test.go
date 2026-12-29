package recheck

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"elenchi/internal/doi"
	"elenchi/internal/webpage"
)

func TestFigures(t *testing.T) {
	for text, want := range map[string]string{
		"3,1 millions de résidences au 1er janvier 2026, soit 10 % du parc et 800 000 de moins": "3.1M 10% 800000",
		"91 900 logements, 41 500 euros, pris en charge à 63 %":                                 "91900 41500 63%",
		"343,000 homes and 3.10 million more":                                                   "343000 3.1M",
		"Le 16 décembre 2026, l'Assemblée a adopté (239 voix contre 54)":                        "16/12 239 54",
		"Interdit depuis 2025, puis en 2028":                                                    "2025 2028",
		"5 % à l'électricité, 6,6 % au gaz":                                                     "5% 6.6%",
		"Il y en a 4, dont 1 grand":                                                             "",
		"12 per cent":                                                                           "12%",
		"rien":                                                                                  "",
	} {
		if got := strings.Join(Figures(text), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestDue(t *testing.T) {
	after := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"Voté le 16 décembre 2026. La règle change au 1er janvier 2027. Elle vaut jusqu'en 2030.": "2027-01-01 La règle change au 1er janvier 2027.",
		"Interdit depuis 2025. Les F le seront en 2028, les E en 2034.":                           "2028-01-01 Les F le seront en 2028, les E en 2034.",
		"The vote is on March 3, 2027, not before.":                                               "2027-03-03 The vote is on March 3, 2027, not before.",
		"A report is planned for 4 June 2027":                                                     "2027-06-04 A report is planned for 4 June 2027",
		"Le guichet rouvre en février 2027.":                                                      "2027-02-01 Le guichet rouvre en février 2027.",
		"Le 31 février 2027, 2050 logements":                                                      "",
		"Voté en 2024":                                                                            "",
	} {
		day, why := Due(text, after)
		got := ""
		if !day.IsZero() {
			got = day.Format(time.DateOnly) + " " + why
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	if got := Sentences("Il y a 3.1 millions de cas. « Oui. » Et cf. annexe !\nFin"); len(got) != 4 {
		t.Errorf("sentences: %q", got)
	}
	if got := Shared(Figures("38 villes en 2025"), Figures("En 2025, 38 cas")); len(got) != 1 {
		t.Errorf("shared: %v", got)
	}
}

type registry map[string]bool

func (r registry) Find(_ context.Context, id string) (doi.Work, error) {
	if _, ok := r[id]; !ok {
		return doi.Work{}, doi.ErrUnknown
	}
	return doi.Work{DOI: id, Retracted: r[id]}, nil
}

func TestRead(t *testing.T) {
	pages, status := map[string]string{}, 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		fmt.Fprintf(w, "<title>x</title><main>%s</main>", text)
	}))
	defer server.Close()
	r := Reader{Pages: webpage.ForTests(), Publications: registry{"10.1000/bad": true, "10.1000/good": false}}
	read := func(w Watch) Reading { t.Helper(); return r.Read(context.Background(), w) }
	w := Watch{Measure: "3,1 millions de logements, dont 88 % par le calcul", URL: server.URL + "/a"}

	pages["/a"] = "<p>Bonjour.</p><p>" + strings.Repeat("mot ", 200) + "Il y a 3,1&nbsp;millions de logements. " + strings.Repeat("suite ", 200) + "</p>"
	first := read(w)
	if first.Outcome != Same || !slices.Equal(first.Figures, []string{"3.1M"}) || !strings.Contains(first.Passage, "3,1 millions") || len([]rune(first.Passage)) > maxPassage+4 {
		t.Fatalf("first: %+v", first)
	}
	w.Before = first.Figures
	if again := read(w); again.Outcome != Same || len(again.Missing) > 0 { // 88 % was never there: not missed
		t.Errorf("again: %+v", again)
	}
	pages["/a"] = "<p>Il y a 2,8 millions de logements.</p>"
	if later := read(w); later.Outcome != Missing || !slices.Equal(later.Missing, []string{"3.1M"}) {
		t.Errorf("later: %+v", later)
	}
	w.Before = nil
	if never := read(w); never.Outcome != Unverifiable || never.Trouble != NotFound {
		t.Errorf("never found: %+v", never)
	}
	if none := read(Watch{Measure: "Un texte sans chiffre", URL: w.URL}); none.Outcome != There {
		t.Errorf("no figure: %+v", none)
	}

	w.URL = server.URL + "/gone"
	if gone := read(w); gone.Outcome != Unverifiable || gone.Trouble != Gone {
		t.Errorf("gone: %+v", gone)
	}
	pages["/new"] = "<p>3,1 millions</p>"
	w.SpareURL = server.URL + "/new"
	if spare := read(w); spare.Outcome != Same || spare.URL != w.SpareURL {
		t.Errorf("spare: %+v", spare)
	}
	status = 403
	if refused := read(w); refused.Trouble != Gone { // what is said is about the address that is cited
		t.Errorf("both: %+v", refused)
	}
	if refused := read(Watch{Measure: "12 %", URL: w.SpareURL}); refused.Trouble != Silent {
		t.Errorf("refused: %+v", refused)
	}
	status = 200
	pages["/doi/full/10.1000/bad"], pages["/doi/10.1000/good"] = "<p>12 %</p>", "<p>12 %</p>"
	if bad := read(Watch{Measure: "12 %", URL: server.URL + "/doi/full/10.1000/bad"}); bad.Outcome != Retracted {
		t.Errorf("retracted: %+v", bad)
	}
	if good := read(Watch{Measure: "12 %", URL: server.URL + "/doi/10.1000/good"}); good.Outcome != Same {
		t.Errorf("not retracted: %+v", good)
	}
	if off := (Reader{}).Read(context.Background(), w); off.Trouble != Silent {
		t.Errorf("off: %+v", off)
	}
}

func TestFind(t *testing.T) {
	page := "<p>En 2030, le parc compte beaucoup de logements anciens.</p><p>En France, 91&nbsp;300 logements ont été rénovés en 2030.</p><p>Tél. 01 02 03 04 05, 12 personnes</p>"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/a" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<title>x</title><main>%s</main>", page)
	}))
	defer server.Close()
	r := Reader{Pages: webpage.ForTests()}
	w := Watch{Measure: "Logements rénovés en France en 2030", URL: server.URL + "/gone", SpareURL: server.URL + "/a"}
	if got := r.Find(context.Background(), w); got.Outcome != There || !strings.Contains(got.Passage, "300 logements ont") || got.URL != w.SpareURL {
		t.Errorf("found: %+v", got)
	}
	w.Measure = "Accidents mortels sur les routes en 2030"
	if got := r.Find(context.Background(), w); got.Outcome != There || got.Passage != "" {
		t.Errorf("about something else: %+v", got)
	}
	w.SpareURL = ""
	if got := r.Find(context.Background(), w); got.Outcome != Unverifiable || got.Trouble != Gone {
		t.Errorf("gone: %+v", got)
	}
}
