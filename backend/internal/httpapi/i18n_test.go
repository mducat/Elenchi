package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// Accept-Language localizes server-written text; debate content stays verbatim.
func TestFrenchServerText(t *testing.T) {
	h := devServer(t)
	get := func(path, lang string, out any) {
		t.Helper()
		w := do(h, req{method: "GET", path: path, header: map[string]string{DevUserHeader: "martin", "Accept-Language": lang}})
		if w.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
		}
		if !strings.Contains(w.Header().Get("Vary"), "Accept-Language") {
			t.Fatalf("GET %s: responses must vary on Accept-Language", path)
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}

	var cat struct {
		Schemes []struct{ ID, Name string } `json:"schemes"`
	}
	get("/api/v1/schemes", "fr-FR,fr;q=0.9", &cat)
	for _, sc := range cat.Schemes {
		if sc.ID == "causal_reasoning" && sc.Name != "Argument de la cause à l’effet" {
			t.Fatalf("scheme name = %q", sc.Name)
		}
	}

	var d, p, c idOnly
	call(t, h, "martin", "POST", "/api/v1/debates", `{"title":"Test i18n","question":"La taxe marche-t-elle ?","kind":"INQUIRY","language":"fr"}`, 201, &d)
	call(t, h, "martin", "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Les émissions ont baissé","kind":"FACT","language":"fr"}`, 201, &p)
	call(t, h, "martin", "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"La taxe a réduit les émissions","kind":"FACT","language":"fr"}`, 201, &c)
	call(t, h, "martin", "POST", "/api/v1/debates/"+d.ID+"/inferences",
		`{"scheme":"causal_reasoning","premise_ids":["`+p.ID+`"],"conclusion_id":"`+c.ID+`"}`, 201, nil)

	var cqs []struct {
		CatalogID string `json:"catalog_id"`
		Prompt    string `json:"prompt"`
	}
	get("/api/v1/debates/"+d.ID+"/critical-questions", "fr", &cqs)
	found := false
	for _, q := range cqs {
		if q.CatalogID == "cr_counterfactual" {
			found = true
			if !strings.HasPrefix(q.Prompt, "Quel aurait été le résultat") {
				t.Fatalf("prompt = %q", q.Prompt)
			}
		}
	}
	if !found {
		t.Fatal("catalog question missing")
	}
	get("/api/v1/debates/"+d.ID+"/critical-questions", "en", &cqs)
	for _, q := range cqs {
		if q.CatalogID == "cr_counterfactual" && !strings.HasPrefix(q.Prompt, "What would the outcome") {
			t.Fatalf("English prompt = %q", q.Prompt)
		}
	}

	var sum struct {
		Headline []struct{ Text string } `json:"headline"`
		Sections []struct {
			Key, Title string
		} `json:"sections"`
	}
	get("/api/v1/debates/"+d.ID+"/summary", "fr", &sum)
	if len(sum.Sections) == 0 || sum.Sections[0].Title != "Thèses principales" {
		t.Fatalf("summary sections = %+v", sum.Sections)
	}
	if !strings.HasPrefix(sum.Headline[0].Text, "1 thèse principale") {
		t.Fatalf("headline = %+v", sum.Headline)
	}
}
