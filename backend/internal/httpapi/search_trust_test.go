package httpapi

import (
	"strings"
	"testing"
)

func TestSearchRespectsVisibility(t *testing.T) {
	hs := handles("owner", "stranger")
	owner, stranger := hs[0], hs[1]
	_, h := platformServer(t, nil)
	word := "zorblax" + strings.ToLower(hs[0][len(hs[0])-4:]) // unique per run
	var pub, priv idOnly
	call(t, h, owner, "POST", "/api/v1/debates", `{"title":"Public `+word+`","question":"Is `+word+` useful?","kind":"INQUIRY"}`, 201, &pub)
	call(t, h, owner, "POST", "/api/v1/debates/"+pub.ID+"/statements", `{"text":"The `+word+` index rose last year","kind":"FACT","language":"en"}`, 201, nil)
	var g groupView
	call(t, h, owner, "POST", "/api/v1/groups", `{"name":"Secret club"}`, 201, &g)
	call(t, h, owner, "POST", "/api/v1/debates", `{"title":"Private `+word+`","question":"Hidden?","kind":"INQUIRY","group_id":"`+g.ID+`","visibility":"PRIVATE"}`, 201, &priv)
	var secret idOnly
	call(t, h, owner, "POST", "/api/v1/debates/"+priv.ID+"/statements", `{"text":"The `+word+` index fell last year","kind":"FACT","language":"en"}`, 201, &secret)

	type results struct {
		Debates    []struct{ ID string }
		Statements []struct {
			ID      string
			Debates []struct{ ID string }
		}
	}
	var r results
	call(t, h, owner, "GET", "/api/v1/search?q="+word, "", 200, &r)
	// Earlier runs left similar words behind (trigram matches): look at this run's items.
	has := func(r results, id string) bool {
		for _, d := range r.Debates {
			if d.ID == id {
				return true
			}
		}
		return false
	}
	hasStmt := func(r results, id string) bool {
		for _, s := range r.Statements {
			if s.ID == id {
				return true
			}
		}
		return false
	}
	if !has(r, pub.ID) || !has(r, priv.ID) || !hasStmt(r, secret.ID) {
		t.Fatalf("the owner sees both: %+v", r)
	}
	call(t, h, stranger, "GET", "/api/v1/search?q="+word, "", 200, &r)
	if !has(r, pub.ID) || has(r, priv.ID) || hasStmt(r, secret.ID) {
		t.Fatalf("a stranger sees only the public debate: %+v", r)
	}
	// Wildcards are literal.
	call(t, h, stranger, "GET", "/api/v1/search?q=%25%25", "", 200, &r)
	if len(r.Statements) != 0 {
		t.Fatalf("'%%%%' must not match everything: %d", len(r.Statements))
	}
	// "Similar claims" on a public statement must not reveal the private one.
	var detail struct {
		Similar []struct{ ID string }
		Trust   struct{ Label string }
	}
	pubStmts := []struct{ ID string }{}
	call(t, h, stranger, "GET", "/api/v1/debates/"+pub.ID+"/statements", "", 200, &pubStmts)
	call(t, h, stranger, "GET", "/api/v1/statements/"+pubStmts[0].ID, "", 200, &detail)
	for _, s := range detail.Similar {
		if s.ID == secret.ID {
			t.Fatal("private statement leaked through similar claims")
		}
	}
	if detail.Trust.Label != "UNSOURCED" {
		t.Fatalf("no source yet: %+v", detail.Trust)
	}
}

func TestStatementTrustIndicator(t *testing.T) {
	author := handles("trust")[0]
	_, h := platformServer(t, nil)
	var d, st idOnly
	call(t, h, author, "POST", "/api/v1/debates", `{"title":"Trust","question":"Is it sourced?","kind":"INQUIRY"}`, 201, &d)
	call(t, h, author, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Emissions fell by 10% in 2024","kind":"FACT","language":"en"}`, 201, &st)
	attach := func(title, role string, level int, group string) {
		body := `{"source":{"source_type":"SCIENTIFIC_PUBLICATION","title":"` + title + `","hierarchy_level":` + string(rune('0'+level)) + `},"role":"` + role + `"`
		if group != "" {
			body += `,"independence_group":"` + group + `"`
		}
		call(t, h, author, "POST", "/api/v1/statements/"+st.ID+"/sources", body+"}", 201, nil)
	}
	type trustView struct {
		Label             string
		Belief            float64
		Uncertainty       float64
		Supporting        int
		IndependentGroups int `json:"independent_groups"`
		DependentMerged   int `json:"dependent_merged"`
	}
	var detail struct{ Trust trustView }
	attach("Agency report", "SUPPORTS", 2, "agency")
	attach("Agency report, press version", "SUPPORTS", 4, "agency")
	call(t, h, author, "GET", "/api/v1/statements/"+st.ID, "", 200, &detail)
	if detail.Trust.Supporting != 2 || detail.Trust.IndependentGroups != 1 || detail.Trust.DependentMerged != 1 {
		t.Fatalf("two dependent sources are one line of evidence: %+v", detail.Trust)
	}
	first := detail.Trust
	attach("Independent study", "SUPPORTS", 1, "")
	call(t, h, author, "GET", "/api/v1/statements/"+st.ID, "", 200, &detail)
	if detail.Trust.Label != "SUPPORTED" || detail.Trust.Uncertainty >= first.Uncertainty || detail.Trust.IndependentGroups != 2 {
		t.Fatalf("an independent confirmation reduces uncertainty: %+v then %+v", first, detail.Trust)
	}
	attach("Re-analysis", "CONTESTS", 1, "")
	call(t, h, author, "GET", "/api/v1/statements/"+st.ID, "", 200, &detail)
	if detail.Trust.Label != "MIXED" {
		t.Fatalf("supported and contested: %+v", detail.Trust)
	}
}
