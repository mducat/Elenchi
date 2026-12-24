package httpapi

import (
	"strings"
	"testing"

	"elenchi/internal/config"
)

type previewView struct {
	Claims []struct {
		Start, End int
		Text       string
	}
	Links []struct {
		Kind string
		From []int
		To   int
		Cue  string
	}
	Debate  *struct{ ID, Title string }
	Matches []struct {
		Claim       int
		StatementID string `json:"statement_id"`
		Verdict     string
	}
}

func TestPreviewFindsThePublicDebateOnly(t *testing.T) {
	hs := handles("pva", "pvb", "pvm")
	a, reader, mod := hs[0], hs[1], hs[2]
	_, h := platformServer(t, func(cfg *config.Config) { cfg.AdminHandles = []string{mod} })
	add := func(debate, text string) string {
		var st idOnly
		call(t, h, a, "POST", "/api/v1/debates/"+debate+"/statements", `{"text":"`+text+`","kind":"FACT","language":"fr"}`, 201, &st)
		return st.ID
	}
	preview := func(text string) previewView {
		var p previewView
		call(t, h, "", "POST", "/api/v1/analysis/preview", `{"text":"`+text+`"}`, 200, &p)
		return p
	}
	holds := func(p previewView, statement string) bool {
		for _, m := range p.Matches {
			if m.StatementID == statement {
				return true
			}
		}
		return false
	}
	var g groupView
	call(t, h, a, "POST", "/api/v1/groups", `{"name":"Preview"}`, 201, &g)
	var private, public idOnly
	call(t, h, a, "POST", "/api/v1/debates", `{"title":"Preview private","question":"Quelle loi ?","kind":"DELIBERATION","group_id":"`+g.ID+`","visibility":"PRIVATE"}`, 201, &private)
	call(t, h, a, "POST", "/api/v1/debates", `{"title":"Preview public","question":"Quelle loi ?","kind":"DELIBERATION"}`, 201, &public)

	const text = "Le trafic pollue l'air. Il faut fermer le centre-ville aux voitures car les piétons sont en danger."
	secret := add(private.ID, "Le trafic pollue l'air.")
	p := preview(text)
	if holds(p, secret) || p.Debate != nil && p.Debate.ID == private.ID {
		t.Fatalf("a private debate leaked: %+v", p)
	}
	if len(p.Claims) != 3 || len(p.Links) != 1 || p.Links[0].Kind != "support" || p.Links[0].To != 1 || p.Links[0].Cue != "car" {
		t.Fatalf("reading: %+v", p)
	}

	// Offsets count code points, and the latest debate wins over earlier runs of this test.
	open := add(public.ID, "Le trafic pollue l'air.")
	add(public.ID, "Il faut fermer le centre-ville aux voitures.")
	p = preview(text)
	if p.Debate == nil || p.Debate.ID != public.ID || !holds(p, open) || len(p.Matches) != 2 || p.Matches[0].Verdict != "same" {
		t.Fatalf("closest debate: %+v", p)
	}
	last := p.Claims[2]
	if got := string([]rune(text)[last.Start:last.End]); !strings.HasPrefix(got, "les piétons") {
		t.Fatalf("offsets: %q", got)
	}

	// Nobody is sent to write in a debate that is concluded.
	var over, argument idOnly
	call(t, h, a, "POST", "/api/v1/debates", `{"title":"Preview concluded","question":"Quelle loi ?","kind":"DELIBERATION"}`, 201, &over)
	reason, claim := add(over.ID, "Le trafic pollue l'air."), add(over.ID, "Il faut fermer le centre-ville aux voitures.")
	call(t, h, a, "POST", "/api/v1/debates/"+over.ID+"/inferences", js(map[string]any{"scheme": "consequences", "premise_ids": []string{reason}, "conclusion_id": claim}), 201, &argument)
	call(t, h, reader, "POST", "/api/v1/inferences/"+argument.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	if p = preview(text); p.Debate == nil || p.Debate.ID != over.ID {
		t.Fatalf("the latest debate: %+v", p)
	}
	call(t, h, a, "POST", "/api/v1/debates/"+over.ID+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, a, over.ID, "").Hash}), 201, nil)
	if p = preview(text); p.Debate == nil || p.Debate.ID != public.ID {
		t.Fatalf("once it is concluded: %+v", p)
	}

	// Hidden by moderation: no longer shown.
	var report idOnly
	call(t, h, reader, "POST", "/api/v1/reports", `{"target_type":"statement","target_id":"`+open+`","reason":"SPAM"}`, 201, &report)
	call(t, h, mod, "POST", "/api/v1/moderation/reports/"+report.ID+"/actions", `{"action":"HIDE","reason":"off topic"}`, 201, nil)
	if holds(preview(text), open) {
		t.Fatal("a hidden statement is still shown")
	}

	var en previewView
	call(t, h, "", "POST", "/api/v1/analysis/preview", `{"text":"We should close the city centre to cars because traffic pollutes the air.","language":"en"}`, 200, &en)
	if len(en.Claims) != 2 || len(en.Links) != 1 || en.Debate != nil {
		t.Fatalf("English: %+v", en)
	}
	call(t, h, "", "POST", "/api/v1/analysis/preview", `{"text":"`+strings.Repeat("a", 1501)+`"}`, 400, nil)
}
