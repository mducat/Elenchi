package httpapi

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
)

func TestSituation(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	type view struct {
		exchangeView
		Situation []struct {
			ID, Kind, Text, Caveat, URL, Source string
			Disputes                            []struct{ Side, By, Text string }
		}
		Missing    *[]string `json:"situation_missing"`
		MaySituate bool      `json:"may_situate"`
	}
	type started struct {
		Exchange view
		Secret   string
	}
	open := func(more map[string]any) string {
		t.Helper()
		body := map[string]any{"title": "Trams", "question": "Should trams be free?", "kind": "DELIBERATION", "language": "en", "participants": "MODELS", "answers": []string{"Trams should be free"}}
		for k, v := range more {
			body[k] = v
		}
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(body), 201, &d)
		return d.ID
	}
	start := func(debate string, turns int) (s started) {
		t.Helper()
		call(t, h, ana, "POST", "/api/v1/debates/"+debate+"/exchanges", fmt.Sprintf(`{"model":"Model X","max_turns":%d}`, turns), 201, &s)
		return s
	}
	settings := func(debate, more string) {
		t.Helper()
		call(t, h, ana, "PUT", "/api/v1/debates/"+debate+"/settings", `{"participants":"MODELS","conclude":"RUNNERS","reopen":"ANYONE","themes":"RUNNERS","reword":"RUNNERS","repeats":"RULES","llm_gaps":["REASON","OBJECTION","REPLY"],"defining":false`+more+`}`, 200, nil)
	}
	fact := func(more ...string) map[string]string {
		m := map[string]string{"kind": "SCALE", "text": "In 2025, 38 cities had free trams.", "url": "https://example.org/free", "source": "Transport office, Free trams"}
		for i := 0; i < len(more); i += 2 {
			m[more[i]] = more[i+1]
		}
		return m
	}
	add := func(key, want string, code int, facts ...map[string]string) (x view) {
		t.Helper()
		if facts == nil {
			facts = []map[string]string{}
		}
		if got := asModel(t, h, key, "POST", "/api/v1/llm/exchange/situation", js(map[string]any{"facts": facts, "missing": []string{"What it costs in Tallinn"}}), code, &x); got != want {
			t.Errorf("add: %s, want %s", got, want)
		}
		return x
	}

	d := open(nil)
	s := start(d, 6)
	if x := s.Exchange; !x.MaySituate || x.Missing != nil || x.Situation == nil || len(x.Situation) != 0 {
		t.Fatalf("started: %+v", x)
	}
	add(s.Secret, "not_a_page", 400, fact("url", "http://localhost/x"))
	add(s.Secret, "invalid_request", 400, fact("kind", "OPINION"))
	x := add(s.Secret, "", 200, fact(), fact("kind", "POLICY", "text", "Trams are free in Dunkirk since 2018.", "caveat", "Buses only")) // what was refused left no trace
	if len(x.Situation) != 2 || x.Situation[1].Caveat != "Buses only" || x.Situation[0].URL != "https://example.org/free" || x.Missing == nil || len(*x.Missing) != 1 || x.MaySituate {
		t.Fatalf("added: %+v", x)
	}
	add(s.Secret, "already_looked_up", 409)

	// A side contests a fact once, the moderator does not, and who runs the debate can.
	end := func(key string, number int, fact, text string) string {
		t.Helper()
		x = view{}
		code := 200
		if fact == "" {
			code = 400
			fact = uuid.NewString()
		}
		return asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(map[string]any{"number": number, "disputes": []any{map[string]string{"fact": fact, "text": text}}}), code, &x)
	}
	dunkirk := x.Situation[1].ID
	end(s.Secret, 1, dunkirk, "The moderator has no say")
	if len(x.Situation[1].Disputes) != 0 {
		t.Errorf("the moderator contests: %+v", x.Situation)
	}
	if code := end(s.Secret, 2, "", "No such fact"); code != "not_a_starting_fact" {
		t.Errorf("another fact: %s", code)
	}
	end(s.Secret, 2, dunkirk, "Dunkirk has no tram")
	add(s.Secret, "not_looked_up", 409)
	contest := "/api/v1/debates/" + d + "/situation/" + dunkirk + "/contest"
	refused(t, h, refusedCase{cleo, "POST", contest, `{"text":"I do not think so"}`, 403, "cannot_contest"})
	refused(t, h, refusedCase{ana, "POST", "/api/v1/debates/" + d + "/situation/" + uuid.NewString() + "/contest", `{"text":"No such one"}`, 404, "not_found"})
	call(t, h, ana, "POST", contest, `{"text":"No tram"}`, 204, nil)
	call(t, h, ana, "POST", contest, `{"text":"No tram there"}`, 204, nil)
	asModel(t, h, s.Secret, "GET", "/api/v1/llm/exchange", "", 200, &x)
	if a := x.Situation[1].Disputes; len(a) != 2 || a[0].Side != string(x.Turns[1].Role) || a[0].Text != "Dunkirk has no tram" || a[1].By != ana || a[1].Text != "No tram there" {
		t.Errorf("disputes: %+v", a)
	}

	// A later exchange starts from the same facts.
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/exchanges/"+x.ID+"/stop", "", 204, nil)
	if later := start(d, 6); len(later.Exchange.Situation) != 2 || later.Exchange.MaySituate {
		t.Errorf("a later exchange: %+v", later.Exchange)
	}

	// Never in a private debate, nor where the settings say no.
	_, board := boardOfAgents(t, h, ana, ben, cleo)
	private := start(board, 6)
	if private.Exchange.MaySituate {
		t.Error("a private debate is looked up online")
	}
	add(private.Secret, "not_looked_up", 409, fact())
	for rules, want := range map[string]bool{`,"starting_facts":false`: false, `,"fact_checks":0`: false, `,"fact_checks":0,"starting_facts":true`: true, "": true} {
		d := open(nil)
		settings(d, rules)
		if s := start(d, 6); s.Exchange.MaySituate != want {
			t.Errorf("with %q: %v", rules, s.Exchange.MaySituate)
		}
	}
}
