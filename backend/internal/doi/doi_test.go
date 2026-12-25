package doi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{
		"10.1177/1758835920922055":                   "10.1177/1758835920922055",
		" doi:10.1038/S41586-020-2649-2. ":           "10.1038/s41586-020-2649-2",
		"DOI: 10.1000/182":                           "10.1000/182",
		"https://doi.org/10.1000/182":                "10.1000/182",
		"http://dx.doi.org/10.1002/(sici)1%3C2%3E":   "10.1002/(sici)1<2>",
		"https://doi.org.example.com/10.1000/182":    "",
		"https://journal.example.com/doi/10.1000/18": "",
		"https://example.com/10.1000/182":            "",
		"10.1000":                                    "",
		"10.1000/a b":                                "",
		"doi:":                                       "",
		"urn:isbn:123":                               "",
		"":                                           "",
	} {
		if got := Parse(in); got != want {
			t.Errorf("Parse(%q) = %q, want %q", in, got, want)
		}
	}
	if doi := "10.1002/(sici)1<2>?#%"; Parse(Address(doi)) != doi {
		t.Errorf("address %s", Address(doi))
	}
}

func TestFind(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		switch strings.TrimPrefix(r.URL.EscapedPath(), "/v1/works/") {
		case "10.1000%2Fgood":
			_, _ = w.Write([]byte(`{"status":"ok","message":{"title":["Effects of <i>low</i>\n speed &amp; noise"],"container-title":["Transport"],
				"publisher":"A Press","type":"journal-article","author":[{"given":"Ana","family":"Diaz"},{"name":"WHO"},{"family":"Li"}],
				"issued":{"date-parts":[[2021,3]]},"updated-by":[{"type":"correction"}]}}`))
		case "10.1000%2Fgone":
			_, _ = w.Write([]byte(`{"message":{"title":["Cures"],"container-title":[],"publisher":"A Press","type":"journal-article",
				"issued":{"date-parts":[[null]]},"updated-by":[{"type":"retraction","source":"retraction-watch"}]}}`))
		case "10.1000%2Fbusy":
			w.WriteHeader(http.StatusTooManyRequests)
		case "10.1000%2Faway":
			http.Redirect(w, r, "/v1/works/10.1000%2Fgood", http.StatusFound)
		case "10.1000%2Fbroken":
			_, _ = w.Write([]byte(`<html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	r := at(srv.URL)
	ctx := context.Background()

	want := Work{DOI: "10.1000/good", Title: "Effects of low speed & noise", In: "Transport", Kind: "journal-article",
		Authors: []string{"Ana Diaz", "WHO", "Li"}, Published: "2021-03"}
	for range 2 {
		if got, err := r.Find(ctx, "10.1000/good"); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, %v", got, err)
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times", asked)
	}
	if got, err := r.Find(ctx, "10.1000/gone"); err != nil || !got.Retracted || got.In != "A Press" || got.Published != "" {
		t.Errorf("retracted: %+v, %v", got, err)
	}
	for doi, want := range map[string]error{"10.1000/none": ErrUnknown, "10.1000/busy": ErrUnavailable, "10.1000/away": ErrUnavailable, "10.1000/broken": ErrUnavailable} {
		if _, err := r.Find(ctx, doi); !errors.Is(err, want) {
			t.Errorf("%s: %v", doi, err)
		}
	}
	srv.Close()
	if _, err := r.Find(ctx, "10.1000/other"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no answer: %v", err)
	}
}
