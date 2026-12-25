package httpapi

import (
	"context"
	"testing"

	"elenchi/internal/doi"
)

type shelf map[string]doi.Work

func (s shelf) Find(_ context.Context, id string) (doi.Work, error) {
	if id == "10.1000/late" {
		return doi.Work{}, doi.ErrUnavailable
	}
	w, ok := s[id]
	if !ok {
		return doi.Work{}, doi.ErrUnknown
	}
	return w, nil
}

func TestSourceFromDOI(t *testing.T) {
	books := shelf{
		"10.1000/good": {DOI: "10.1000/good", Title: "Low speed and noise", In: "Transport", Kind: "journal-article", Authors: []string{"Ana Diaz"}, Published: "2021-03"},
		"10.1000/gone": {DOI: "10.1000/gone", Title: "A cure", Kind: "report", Retracted: true},
	}
	h := devServerOf(t, func(s *Server) { s.DOI = books })
	ana := handles("ana")[0]
	const find = "/api/v1/analysis/source"

	var got struct {
		Source struct {
			SourceType  string `json:"source_type"`
			Title, URI  string
			Publisher   string
			PublishedAt string `json:"published_at"`
			Citation    map[string]any
		}
		Retracted bool
	}
	call(t, h, ana, "POST", find, `{"uri":"doi:10.1000/GOOD"}`, 200, &got)
	x := got.Source
	if x.SourceType != "SCIENTIFIC_PUBLICATION" || x.Title != "Low speed and noise" || x.Publisher != "Transport" || x.URI != "https://doi.org/10.1000/good" ||
		x.PublishedAt != "2021-03-01T00:00:00Z" || x.Citation["issued"] != "2021-03" || got.Retracted {
		t.Errorf("found %+v", got)
	}
	call(t, h, ana, "POST", find, `{"uri":"10.1000/gone"}`, 200, &got)
	if !got.Retracted || got.Source.SourceType != "INSTITUTIONAL_DOCUMENT" {
		t.Errorf("retracted: %+v", got)
	}
	for uri, want := range map[string]string{"https://example.org/a": "not_a_doi", "10.1000/none": "doi_unknown", "10.1000/late": "doi_unavailable"} {
		if _, code := status(t, h, ana, "POST", find, js(map[string]string{"uri": uri})); code != want {
			t.Errorf("%s: %s, want %s", uri, code, want)
		}
	}
	if s, _ := status(t, h, "", "POST", find, `{"uri":"10.1000/good"}`); s != 401 {
		t.Errorf("a visitor gets %d", s)
	}

	// Whatever its form, a DOI is kept as an address that opens. A retracted one supports nothing.
	_, claim, _ := newArgument(t, h, ana)
	for uri, want := range map[string]string{"doi:10.1000/good": "UNKNOWN", "10.1000/gone": "RETRACTED", "10.1000/late": "UNKNOWN"} {
		var l struct {
			Source struct {
				URI              string
				CorrectionStatus string `json:"correction_status"`
			}
		}
		call(t, h, ana, "POST", "/api/v1/statements/"+claim+"/sources", js(map[string]any{"role": "SUPPORTS",
			"source": map[string]any{"source_type": "SCIENTIFIC_PUBLICATION", "title": "A title", "uri": uri}}), 201, &l)
		if l.Source.CorrectionStatus != want || l.Source.URI != doi.Address(doi.Parse(uri)) {
			t.Errorf("%s: %+v", uri, l.Source)
		}
	}
	var d struct {
		Trust struct{ Supporting, Retracted int }
	}
	call(t, h, ana, "GET", "/api/v1/statements/"+claim, "", 200, &d)
	if d.Trust.Supporting != 2 || d.Trust.Retracted != 1 {
		t.Errorf("trust %+v", d.Trust)
	}
}
