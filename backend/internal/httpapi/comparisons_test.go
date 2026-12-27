package httpapi

import (
	"slices"
	"testing"

	"elenchi/internal/auth"
)

type comparedView struct {
	ID     string
	Camps  []string
	Points []struct {
		ID, Kind, Text, By string
		GrantedBy          []string `json:"granted_by"`
		Stances            []struct {
			Camp  string
			Holds bool
		}
	}
}

func (d comparedView) id(t *testing.T, kind, text string) string {
	t.Helper()
	for _, p := range d.Points {
		if p.Text == text {
			if p.Kind != kind {
				t.Errorf("%q is %s, want %s", text, p.Kind, kind)
			}
			return p.ID
		}
	}
	t.Fatalf("%q is not a point of the debate", text)
	return ""
}

type comparisonView struct {
	ID       string
	Mine     bool
	Outdated bool
	CanRun   bool `json:"can_run"`
	Run      *struct{ State, Reason string }
	Matches  []struct {
		Number               int
		Kind, Name, Relation string
		First, Second        []string
		Judged               *bool
	}
}

type besideView struct {
	Debates        []comparedView
	Found, Waiting *comparisonView
}

func TestComparison(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	// A debate between two camps, where the second grants what the first says.
	held := func(claim, issue string, over bool) string {
		t.Helper()
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Fortunes", "question": "Comment limiter les fortunes ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS"}), 201, &d)
		var made struct{ Secret string }
		call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/exchanges", `{"model":"Model X","max_turns":6,"camps":true}`, 201, &made)
		var x campsView
		end := func(body map[string]any) {
			t.Helper()
			body["number"] = len(x.Turns) + 1
			x = campsView{}
			asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", js(body), 200, &x)
		}
		end(map[string]any{"issues": []string{issue}, "camps": []any{map[string]any{"name": "Impôt", "text": "Il faut un impôt : " + issue}, map[string]any{"name": "Marché", "text": "Il faut ouvrir les marchés : " + issue}}})
		var said idOnly
		asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "REASON", "target": x.Camps[0].Answer.ID, "text": claim}), 201, &said)
		end(map[string]any{"stances": []any{map[string]any{"issue": x.Issues[0].ID, "holds": true}}})
		if !over {
			return d.ID
		}
		var read struct{ Claims []struct{ ID, Text string } }
		asModel(t, h, made.Secret, "GET", "/api/v1/llm/debates/"+d.ID, "", 200, &read)
		at := slices.IndexFunc(read.Claims, func(c struct{ ID, Text string }) bool { return c.Text == claim })
		end(map[string]any{"granted": []string{read.Claims[at].ID}, "stances": []any{map[string]any{"issue": x.Issues[0].ID, "holds": false}}})
		for x.Next != nil {
			end(map[string]any{})
		}
		return d.ID
	}
	a := held("En Suisse, un impôt sur la fortune tient depuis longtemps", "Les fortunes partent", true)
	b := held("L’impôt suisse sur la fortune dure", "Les fortunes restent", true)
	going := held("Rien n’est fini", "Les fortunes hésitent", false)

	var list []idOnly
	call(t, h, "", "GET", "/api/v1/debates/"+a+"/comparisons", "", 200, &list)
	ids := []string{}
	for _, d := range list {
		ids = append(ids, d.ID)
	}
	if !slices.Contains(ids, b) || slices.Contains(ids, going) || slices.Contains(ids, a) {
		t.Errorf("a can be compared with %v", ids)
	}
	if call(t, h, ana, "GET", "/api/v1/debates/"+going+"/comparisons", "", 200, &list); len(list) != 0 {
		t.Error("a debate that goes on is compared")
	}
	refused(t, h, refusedCase{ana, "GET", "/api/v1/debates/" + a + "/comparisons/" + going, "", 409, "not_comparable"})
	refused(t, h, refusedCase{ana, "GET", "/api/v1/debates/" + a + "/comparisons/" + a, "", 400, "one_debate"})
	view := func(who string) (v besideView) {
		t.Helper()
		call(t, h, who, "GET", "/api/v1/debates/"+b+"/comparisons/"+a, "", 200, &v)
		return v
	}
	v := view("")
	if v.Debates[0].ID != a || v.Found != nil || len(v.Debates[0].Points) != 4 {
		t.Fatalf("side by side: %+v", v)
	}
	swiss, lasts := v.Debates[0].id(t, "GRANTED", "En Suisse, un impôt sur la fortune tient depuis longtemps"), v.Debates[1].id(t, "GRANTED", "L’impôt suisse sur la fortune dure")
	leave, stay := v.Debates[0].id(t, "ISSUE", "Les fortunes partent"), v.Debates[1].id(t, "ISSUE", "Les fortunes restent")
	v.Debates[0].id(t, "ANSWER", "Il faut un impôt : Les fortunes partent")
	for _, p := range v.Debates[0].Points {
		if p.ID == swiss && (p.By != "Impôt" || !slices.Equal(p.GrantedBy, []string{"Marché"})) || p.ID == leave && (len(p.Stances) != 2 || !p.Stances[0].Holds || p.Stances[1].Holds) {
			t.Errorf("who holds it: %+v", p)
		}
	}

	start := func(who string) (id, secret string) {
		t.Helper()
		var made struct{ ID, Secret string }
		call(t, h, who, "POST", "/api/v1/comparisons", js(map[string]any{"debates": []string{b, a}, "model": "Claude Opus"}), 201, &made)
		return made.ID, made.Secret
	}
	_, old := start(ana)
	id, key := start(ana) // takes its place
	asModel(t, h, old, "GET", comparisonRoute, "", 409, nil)
	if view(ana).Waiting.ID != id || view(ben).Waiting != nil {
		t.Error("only who started it sees that it waits")
	}
	if call(t, h, ana, "GET", "/api/v1/users/me/llm-keys", "", 200, &list); len(list) != 0 {
		t.Error("its key is listed with the others")
	}
	// Its key opens nothing else, and no other key opens this.
	for _, path := range []string{"debates", "debates/" + a, "exchange"} {
		if code := asModel(t, h, key, "GET", "/api/v1/llm/"+path, "", 403, nil); code != "comparison_key" {
			t.Errorf("%s: %s", path, code)
		}
	}
	_, other := newKey(t, h, ben, "Model Y")
	asModel(t, h, other, "GET", comparisonRoute, "", 404, nil)

	// It runs on the connector of who started it.
	run := "/api/v1/comparisons/" + id + "/run"
	connector := connectorKeyPrefix + auth.RandomToken()
	call(t, h, ana, "POST", "/api/v1/users/me/llm-connectors", js(map[string]string{"name": "Desk", "key_hash": auth.HashToken(connector)}), 201, nil)
	refused(t, h, refusedCase{ana, "POST", run, "", 409, "no_connector"})
	beat := func(body string) (got connectorAnswer) {
		t.Helper()
		asModel(t, h, connector, "POST", connectorRoute, body, 200, &got)
		return got
	}
	beat(`{"opened":true}`)
	refused(t, h, refusedCase{ben, "POST", run, "", 403, "not_your_comparison"})
	call(t, h, ana, "POST", run, "", 204, nil)
	refused(t, h, refusedCase{ana, "POST", "/api/v1/comparisons", js(map[string]any{"debates": []string{a, b}, "model": "Claude Opus"}), 409, "comparison_running"})
	order := beat(`{}`).Run
	if order == nil || order.Exchange != id || order.Model != "Claude Opus" || order.Secret == key {
		t.Fatalf("the connector got %+v", order)
	}
	beat(`{"running":"` + id + `"}`)
	if w := view(ana).Waiting; w.Run == nil || w.Run.State != "RUNNING" || w.CanRun {
		t.Errorf("while it runs: %+v", w)
	}
	beat(`{"opened":true,"failed":{"exchange":"` + id + `","reason":"The limit is reached"}}`)
	if w := view(ana).Waiting; w.Run.State != "HALTED" || w.Run.Reason != "The limit is reached" || !w.CanRun {
		t.Errorf("once it failed: %+v", w)
	}
	call(t, h, ana, "POST", run, "", 204, nil)
	key = beat(`{}`).Run.Secret

	give := func(want int, code string, matches ...map[string]any) {
		t.Helper()
		if got := asModel(t, h, key, "POST", comparisonRoute, js(map[string]any{"matches": append([]map[string]any{}, matches...)}), want, nil); got != code {
			t.Errorf("giving %v: %q, want %q", matches, got, code)
		}
	}
	match := func(kind, relation string, first, second []string) map[string]any {
		m := map[string]any{"kind": kind, "first": first, "second": second}
		if relation != "" {
			m["relation"] = relation
		}
		if kind != "POINT" {
			m["name"] = "L’impôt suisse"
		}
		return m
	}
	one := func(id string) []string { return []string{id} }
	give(400, "not_a_point", match("POINT", "SAME", one(lasts), one(swiss)))
	give(400, "invalid_match", match("POINT", "", one(swiss), []string{}))
	give(400, "invalid_match", match("CASE", "", one(swiss), one(lasts)))
	give(400, "invalid_match", match("CASE", "SAME", one(swiss), []string{}))
	give(204, "", match("POINT", "SAME", one(swiss), one(lasts)), match("POINT", "OPPOSITE", one(leave), one(stay)), match("CASE", "CLOSE", one(swiss), one(lasts)), match("MEASURE", "", one(swiss), []string{}))
	give(409, "comparison_over")
	if v = view(ben); v.Found == nil || v.Waiting != nil || v.Found.Mine || v.Found.Outdated || len(v.Found.Matches) != 4 {
		t.Fatalf("found: %+v", v.Found)
	}
	if m := v.Found.Matches; m[0].First[0] != swiss || m[0].Second[0] != lasts || m[1].Relation != "OPPOSITE" || m[2].Name != "L’impôt suisse" || m[3].Relation != "" {
		t.Errorf("matches: %+v", m)
	}
	refused(t, h, refusedCase{ana, "POST", run, "", 409, "comparison_over"})

	// Who asked has the last word on what is the same.
	judge := "/api/v1/comparisons/" + id + "/matches/"
	refused(t, h, refusedCase{ben, "PUT", judge + "3", `{"same":true}`, 403, "not_your_comparison"})
	refused(t, h, refusedCase{ana, "PUT", judge + "4", `{"same":true}`, 404, "not_found"}) // in one debate only
	call(t, h, ana, "PUT", judge+"3", `{"same":true}`, 204, nil)
	call(t, h, ana, "PUT", judge+"1", `{"same":false}`, 204, nil)
	call(t, h, ana, "PUT", judge+"1", `{}`, 204, nil)
	if m := view(ana).Found.Matches; m[2].Judged == nil || !*m[2].Judged || m[0].Judged != nil {
		t.Errorf("judged: %+v", m)
	}

	// Another one waits beside what the last one found.
	start(ana)
	if v = view(ana); v.Waiting == nil || v.Found == nil {
		t.Errorf("compared again: %+v", v)
	}
}
