package httpapi

import (
	"testing"

	"elenchi/internal/config"
)

func TestWhatIfFeedProfileAndSignals(t *testing.T) {
	hs := handles("wa", "wb", "wc", "wd", "mod")
	a, b, c, dd, mod := hs[0], hs[1], hs[2], hs[3], hs[4]
	_, h := platformServer(t, func(cfg *config.Config) { cfg.AdminHandles = []string{mod} })

	var d, p, concl, obj idOnly
	call(t, h, a, "POST", "/api/v1/debates", `{"title":"What if","question":"Should we?","kind":"DELIBERATION"}`, 201, &d)
	call(t, h, a, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"Lanes reduce injuries","kind":"FACT","language":"en"}`, 201, &p)
	call(t, h, a, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"The city should build lanes","kind":"NORM","language":"en"}`, 201, &concl)
	call(t, h, b, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"The injury data is from one city only","kind":"FACT","language":"en"}`, 201, &obj)
	var inf idOnly
	call(t, h, a, "POST", "/api/v1/debates/"+d.ID+"/inferences", `{"scheme":"practical_reasoning","premise_ids":["`+p.ID+`"],"conclusion_id":"`+concl.ID+`"}`, 201, &inf)
	call(t, h, b, "POST", "/api/v1/inferences/"+inf.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	var k idOnly
	call(t, h, b, "POST", "/api/v1/conflicts", `{"debate_id":"`+d.ID+`","kind":"UNDERCUT","source_statement_id":"`+obj.ID+`","target_inference_id":"`+inf.ID+`","rationale":"Too narrow a sample to generalise"}`, 201, &k)
	call(t, h, a, "POST", "/api/v1/conflicts/"+k.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)

	// What would change the conclusion: refuting the objection, alone.
	var w struct {
		CurrentStatus string `json:"current_status"`
		Complete      bool
		Sets          []struct {
			NewStatus string `json:"new_status"`
			Changes   []struct {
				Type     string
				TargetID string `json:"target_id"`
			}
		}
	}
	call(t, h, c, "GET", "/api/v1/debates/"+d.ID+"/what-if?statement="+concl.ID, "", 200, &w)
	if w.CurrentStatus != "REJECTED" || len(w.Sets) == 0 || !w.Complete {
		t.Fatalf("what-if: %+v", w)
	}
	refute := false
	for _, s := range w.Sets {
		if len(s.Changes) == 1 && s.Changes[0].Type == "REFUTE_OBJECTION" && s.Changes[0].TargetID == k.ID && s.NewStatus == "ACCEPTED" {
			refute = true
		}
	}
	if !refute {
		t.Fatalf("refuting the objection should restore the conclusion: %+v", w.Sets)
	}
	call(t, h, c, "GET", "/api/v1/debates/"+d.ID+"/what-if?statement=00000000-0000-0000-0000-000000000001", "", 404, nil)

	// Discovery feed: the validated objection on a link, and a first source.
	call(t, h, c, "POST", "/api/v1/statements/"+p.ID+"/sources", `{"source":{"source_type":"SCIENTIFIC_PUBLICATION","title":"Injury study","hierarchy_level":2},"role":"SUPPORTS"}`, 201, nil)
	var feed []struct {
		Kind        string
		StatementID string `json:"statement_id"`
		Reasons     []string
		Debate      struct{ ID string }
	}
	kinds := map[string]bool{}
	for _, kind := range []string{"INDEPENDENT_SOURCE", "CENTRAL_OBJECTION"} {
		call(t, h, dd, "GET", "/api/v1/discover?order=recent&kind="+kind, "", 200, &feed)
		for _, it := range feed {
			if it.Debate.ID == d.ID {
				kinds[it.Kind] = true
			}
		}
	}
	if !kinds["INDEPENDENT_SOURCE"] || !kinds["CENTRAL_OBJECTION"] {
		t.Fatalf("feed kinds for the debate: %v", kinds)
	}

	// An answered question comes with its question and its answer.
	var cqs []struct{ ID, Prompt string }
	call(t, h, b, "GET", "/api/v1/debates/"+d.ID+"/critical-questions", "", 200, &cqs)
	call(t, h, b, "POST", "/api/v1/critical-questions/"+cqs[0].ID+"/answers", `{"mode":"ANSWER","answer_statement_id":"`+p.ID+`"}`, 200, nil)
	var answered []struct {
		Question, Detail string
		Debate           struct{ ID string }
	}
	call(t, h, dd, "GET", "/api/v1/discover?order=recent&kind=QUESTION_ANSWERED", "", 200, &answered)
	found := false
	for _, it := range answered {
		if it.Debate.ID == d.ID {
			found = it.Question == cqs[0].Prompt && it.Detail == "Lanes reduce injuries"
		}
	}
	if !found {
		t.Fatalf("the answered question should be told with its answer: %+v", answered)
	}

	// Profile: b's objection validated by a, b reviewed a's argument.
	var prof struct {
		Handle     string
		Reputation []struct {
			Task, Domain                         string
			Proposed, Accepted, Rejected, Pending int
		}
	}
	call(t, h, dd, "GET", "/api/v1/users/"+b+"/profile", "", 200, &prof)
	got := map[string][2]int{}
	for _, r := range prof.Reputation {
		got[r.Task+"/"+r.Domain] = [2]int{r.Proposed, r.Accepted}
	}
	if got["OBJECTIONS/NORMATIVE"] != [2]int{1, 1} || got["REVIEWS/NORMATIVE"] != [2]int{1, 1} {
		t.Fatalf("reputation of %s: %+v", b, prof.Reputation)
	}
	call(t, h, dd, "GET", "/api/v1/users/nobody-"+a+"/profile", "", 404, nil)

	// Anomaly signals: reciprocal validation needs two each way; repeated text needs two accounts.
	run := a[len(a)-6:] // texts unique to this run
	call(t, h, c, "POST", "/api/v1/debates/"+d.ID+"/contributions", `{"text":"Bike lanes are a scam by council `+run+`!!","language":"en"}`, 202, nil)
	call(t, h, dd, "POST", "/api/v1/debates/"+d.ID+"/contributions", `{"text":"bike lanes are a SCAM by council `+run+`","language":"en"}`, 202, nil)
	call(t, h, c, "GET", "/api/v1/moderation/signals", "", 403, nil)
	var sigs []struct {
		Key      string
		Kind     string
		Accounts []string
	}
	call(t, h, mod, "GET", "/api/v1/moderation/signals", "", 200, &sigs)
	key := ""
	for _, s := range sigs {
		if s.Kind == "REPEATED_TEXT" && len(s.Accounts) == 2 && contains(s.Accounts, c) && contains(s.Accounts, dd) {
			key = s.Key
		}
	}
	if key == "" {
		t.Fatalf("repeated text not signalled: %+v", sigs)
	}
	call(t, h, mod, "POST", "/api/v1/moderation/signals/"+key+"/dismiss", `{"reason":"Same slogan, two real people"}`, 204, nil)
	call(t, h, mod, "GET", "/api/v1/moderation/signals", "", 200, &sigs)
	for _, s := range sigs {
		if s.Key == key {
			t.Fatal("a dismissed pattern is not shown again")
		}
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
