package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

type typedEdge struct {
	ID, Status string
	Type       string `json:"objection_type"`
	Types      []struct {
		SaidBy                 string `json:"said_by"`
		Type, Reason, Side, By string
	}
}

// Whoever objects says what the objection does, whoever wrote the target can recognise it as a limit, and somebody else decides.
func TestObjectionTypesBetweenPeople(t *testing.T) {
	hs := handles("ana", "ben", "cam")
	ana, ben, cam := hs[0], hs[1], hs[2]
	h := devServer(t)
	d, claim, argument := newArgument(t, h, ana)
	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	var other, objection idOnly
	call(t, h, ben, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"The winter was mild","kind":"FACT","language":"en"}`, 201, &other)
	body := map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": other.ID, "target_statement_id": claim, "rationale": "Another cause explains it", "objection_type": "NUANCE"}
	call(t, h, ben, "POST", "/api/v1/conflicts", js(body), 400, nil)
	body["objection_type"] = "DOUBT"
	call(t, h, ben, "POST", "/api/v1/conflicts", js(body), 201, &objection)
	call(t, h, cam, "POST", "/api/v1/conflicts/"+objection.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)

	edge := func() typedEdge {
		t.Helper()
		var g struct{ Edges []typedEdge }
		call(t, h, ana, "GET", "/api/v1/debates/"+d+"/graph", "", 200, &g)
		for _, e := range g.Edges {
			if e.ID == "x:"+objection.ID {
				return e
			}
		}
		t.Fatal("no such objection")
		return typedEdge{}
	}
	holds := func() string {
		t.Helper()
		var v struct {
			Statuses map[string]string
		}
		call(t, h, ana, "GET", "/api/v1/debates/"+d+"/standing", "", 200, &v)
		return v.Statuses[claim]
	}
	say := func(who, kind, reason, want string) {
		t.Helper()
		code, got := status(t, h, who, "POST", "/api/v1/conflicts/"+objection.ID+"/type", js(map[string]string{"type": kind, "reason": reason}))
		if got != want || want == "" && code != 204 {
			t.Errorf("%s says %s: %d %s, want %q", who, kind, code, got, want)
		}
	}
	if e := edge(); e.Type != "DOUBT" || len(e.Types) != 1 || e.Types[0].SaidBy != "AUTHOR" || e.Types[0].By != ben {
		t.Errorf("as written: %+v", e)
	}
	if got := holds(); got != "REJECTED" {
		t.Errorf("under a doubt, the claim is %s", got)
	}
	say(cam, "LIMIT", "It changes little", "not_disputed")
	say(ana, "CONTRADICTION", "It goes further", "only_a_limit")
	say(ana, "LIMIT", "", "reason_required")
	say(ana, "LIMIT", "Only true of the north", "")
	say(ana, "LIMIT", "Only true of the north", "type_settled")
	if e := edge(); e.Type != "DOUBT" || len(e.Types) != 2 || holds() != "REJECTED" {
		t.Errorf("disputed: %+v", e)
	}
	say(cam, "LIMIT", "The rest of the country stays cold", "")
	if e := edge(); e.Type != "LIMIT" || len(e.Types) != 3 || holds() != "ACCEPTED" {
		t.Errorf("decided: %+v, %s", e, holds())
	}
	say(ben, "CONTRADICTION", "", "type_decided")
	say(ana, "LIMIT", "Only true of the north", "type_settled")
	say(ben, "LIMIT", "", "")
}

func TestObjectionTypesBetweenAgents(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	const answer = "Cities should close to cars"
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Types", "question": "Should cities close to cars?", "kind": "DELIBERATION",
		"participants": "MODELS", "answers": []string{answer}}), 201, &d)
	debate, model := "/api/v1/debates/"+d.ID, "/api/v1/llm/debates/"+d.ID
	var made struct{ Secret string }
	call(t, h, ana, "POST", debate+"/exchanges", `{"model":"Model X","max_turns":12}`, 201, &made)
	key := made.Secret
	var v struct {
		Claims     []struct{ ID, Text string }
		Objections []struct {
			ID, Limit string
			From      string `json:"from_claim"`
			Type      string `json:"objection_type"`
		}
	}
	id := func(text string) string {
		t.Helper()
		v.Objections = nil
		asModel(t, h, key, "GET", model, "", 200, &v)
		for _, c := range v.Claims {
			if c.Text == text {
				return c.ID
			}
		}
		return ""
	}
	objection := func(text string) (string, string, string) {
		t.Helper()
		from := id(text)
		for _, o := range v.Objections {
			if o.From == from {
				return o.ID, o.Type, o.Limit
			}
		}
		t.Fatalf("no objection says %s", text)
		return "", "", ""
	}
	say := func(want int, m map[string]any) string {
		t.Helper()
		return asModel(t, h, key, "POST", model+"/proposals", js(m), want, nil)
	}
	var x struct {
		Next *struct {
			Number int
			Role   string
		}
	}
	to := func(role string) {
		t.Helper()
		for {
			asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 200, &x)
			if x.Next == nil {
				t.Fatal("it ended too soon")
			}
			if x.Next.Role == role {
				return
			}
			asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":%d}`, x.Next.Number), 200, nil)
		}
	}
	end := func(want int, objection, kind, reason string) string {
		t.Helper()
		return asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(map[string]any{"number": x.Next.Number, "objection_types": []map[string]string{{"objection": objection, "type": kind, "reason": reason}}}), want, nil)
	}
	standing := func(claim string) string {
		t.Helper()
		var s struct{ Statuses map[string]string }
		call(t, h, ana, "GET", debate+"/standing", "", 200, &s)
		return s.Statuses[claim]
	}

	to("FOR")
	if got := say(400, map[string]any{"kind": "REASON", "target": id(answer), "text": "The air would be cleaner", "objection_type": "LIMIT"}); got != "objection_has_type" {
		t.Errorf("a reason with a type: %s", got)
	}
	say(201, map[string]any{"kind": "REASON", "target": id(answer), "text": "The air would be cleaner"})
	say(201, map[string]any{"kind": "REASON", "target": id(answer), "text": "Streets would be safer"})
	to("AGAINST")
	say(201, map[string]any{"kind": "OBJECTION", "target": id("The air would be cleaner"), "text": "Not next to the ring road", "objection_type": "LIMIT"})
	say(201, map[string]any{"kind": "OBJECTION", "target": id("Streets would be safer"), "text": "Bikes hurt people as well", "objection_type": "CONTRADICTION"})
	if one, other := standing(id("The air would be cleaner")), standing(id("Streets would be safer")); one != "ACCEPTED" || other != "REJECTED" {
		t.Errorf("under a limit: %s, under a contradiction: %s", one, other)
	}
	bikes, kind, _ := objection("Bikes hurt people as well")
	if kind != "CONTRADICTION" {
		t.Errorf("read again as %q", kind)
	}
	if got := end(403, bikes, "LIMIT", "It concerns fewer people"); got != "not_yours" {
		t.Errorf("about its own objection: %s", got)
	}
	to("FOR")
	if got := end(403, bikes, "DOUBT", "It concerns fewer people"); got != "only_a_limit" {
		t.Errorf("a side that doubts: %s", got)
	}
	end(200, bikes, "LIMIT", "It concerns fewer people")
	if _, kind, limit := objection("Bikes hurt people as well"); kind != "CONTRADICTION" || limit != "It concerns fewer people" || standing(id("Streets would be safer")) != "REJECTED" {
		t.Errorf("disputed: %s, %q", kind, limit)
	}
	to("MODERATOR")
	mild, _, _ := objection("Not next to the ring road")
	if got := end(409, mild, "CONTRADICTION", "It is the whole city"); got != "not_disputed" {
		t.Errorf("a moderator about what nobody disputes: %s", got)
	}
	end(200, bikes, "LIMIT", "Streets are still safer on the whole")
	if _, kind, limit := objection("Bikes hurt people as well"); kind != "LIMIT" || limit != "" || standing(id("Streets would be safer")) != "ACCEPTED" {
		t.Errorf("decided: %s, %q", kind, limit)
	}
	var support struct {
		Answers []struct {
			Links []struct {
				From   string
				Limits bool
				Type   string `json:"objection_type"`
			}
		}
	}
	call(t, h, ana, "GET", debate+"/support", "", 200, &support)
	n := 0
	for _, l := range support.Answers[0].Links {
		if l.Limits && l.Type == "LIMIT" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("links = %+v", support.Answers[0].Links)
	}
	w := do(h, req{method: "GET", path: debate + "/summary", header: map[string]string{DevUserHeader: ana}})
	if !strings.Contains(w.Body.String(), "adds a nuance") {
		t.Errorf("summary = %s", w.Body)
	}
}
