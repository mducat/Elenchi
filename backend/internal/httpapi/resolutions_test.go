package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"elenchi/internal/auth"
)

type resolutionView struct {
	ID, By   string
	Sides    []string
	HeldSide string `json:"held_side"`
	Mine     bool
	Outdated bool
	CanStop  bool    `json:"can_stop"`
	CanRun   bool    `json:"can_run"`
	MaxTurns int     `json:"max_turns"`
	EndedAt  *string `json:"ended_at"`
	Run      *struct{ State, Reason string }
	Next     *struct {
		Number     int
		Kind, Side string
		Person     bool
	}
	Steps []struct {
		Number     int
		Kind, Side string
		Person     bool
		Content    struct {
			Pivots     []struct{ Point, Kind, Change string }
			Proposal   *struct{ Title string }
			Judgements []struct {
				Proposal      int
				Verdict, Text string
			}
			Conclusion *struct {
				Confidence string
				Weighed    []struct{ Side, Text string }
				LeftOut    []struct{ Measure int } `json:"left_out"`
			}
		}
	}
}

type resolvedView struct {
	Found, Waiting *resolutionView
	CanStart       bool `json:"can_start"`
	Turns          int
}

type obj = map[string]any

func pivots(kinds ...string) obj {
	list := []any{}
	for _, k := range kinds {
		list = append(list, obj{"point": "Les recettes", "kind": k, "change": "Une étude sur dix ans"})
	}
	return obj{"pivots": list}
}

func wayOut(title string, sides ...string) obj {
	losses := []any{}
	for _, s := range sides {
		losses = append(losses, obj{"side": s, "text": "Ce que perd " + s})
	}
	return obj{"proposal": obj{"title": title, "text": "Voici comment", "measures": []string{"Un seuil à 10 millions"}, "conditions": []string{}, "losses": losses, "fails_if": "Les recettes baissent en cinq ans"}}
}

func judge(verdicts ...string) obj {
	list := []any{}
	for i, v := range verdicts {
		j := obj{"proposal": i + 1, "verdict": v}
		if v != "ACCEPT" {
			j["text"] = "À cause du seuil"
		}
		list = append(list, j)
	}
	return obj{"judgements": list}
}

func concluded(confidence string, rest obj) obj {
	c := obj{"text": "Mieux vaut un seuil haut", "confidence": confidence, "because": "Deux camps l’acceptent", "changes": []string{"Une étude contraire"}, "answered": []any{}}
	for k, v := range rest {
		c[k] = v
	}
	return obj{"conclusion": c}
}

// debated has two agents debate to the end.
func debated(t *testing.T, h http.Handler, who string, checks int) (debate string) {
	t.Helper()
	var d idOnly
	call(t, h, who, "POST", "/api/v1/debates", js(obj{"title": "Fortunes", "question": "Faut-il taxer les fortunes ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS", "answers": []string{"Il faut les taxer"}}), 201, &d)
	call(t, h, who, "PUT", "/api/v1/debates/"+d.ID+"/settings", debateRules(map[string]any{"participants": "MODELS", "fact_checks": checks}), 200, nil)
	exchange(t, h, who, d.ID)
	return d.ID
}

func exchange(t *testing.T, h http.Handler, who, debate string) {
	t.Helper()
	var made struct {
		Exchange exchangeView
		Secret   string
	}
	call(t, h, who, "POST", "/api/v1/debates/"+debate+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	for n := 1; ; n++ {
		var x seatsView
		asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", js(obj{"number": n}), 200, &x)
		if x.Next == nil {
			return
		}
	}
}

func TestResolution(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	d := debated(t, h, ana, 3)
	at := "/api/v1/debates/" + d + "/resolutions"
	view := func(who string) (v resolvedView) {
		t.Helper()
		call(t, h, who, "GET", at, "", 200, &v)
		return v
	}
	if v := view(ana); !v.CanStart || v.Turns != 8 || v.Found != nil || v.Waiting != nil {
		t.Fatalf("at first: %+v", v)
	}
	if v := view(ben); v.CanStart {
		t.Error("anybody can start")
	}
	refused(t, h, refusedCase{ben, "POST", at, `{"model":"Claude Opus"}`, 403, "cannot_resolve"})
	refused(t, h, refusedCase{ana, "POST", at, `{"model":"Claude Opus","defend":"CAMP"}`, 400, "not_a_side"})
	var made struct{ ID, Secret string }
	call(t, h, ana, "POST", at, `{"model":"Claude Opus","defend":"AGAINST"}`, 201, &made)
	key, own := made.Secret, at+"/"+made.ID
	refused(t, h, refusedCase{ana, "POST", at, `{"model":"Claude Opus"}`, 409, "resolution_running"})
	if v := view(""); v.Waiting == nil || v.Waiting.HeldSide != "AGAINST" || v.Waiting.Mine || v.Waiting.CanStop || v.CanStart {
		t.Errorf("as others see it: %+v", v.Waiting)
	}
	// Its key opens nothing else but the debate, and no other key opens this.
	if code := asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 403, nil); code != "resolution_key" {
		t.Errorf("another route: %s", code)
	}
	asModel(t, h, key, "GET", "/api/v1/llm/debates/"+d, "", 200, nil)
	if code := asModel(t, h, key, "POST", "/api/v1/llm/debates/"+d+"/proposals", `{"kind":"ANSWER","text":"Une autre"}`, 403, nil); code != "resolution_key" {
		t.Errorf("proposing: %s", code)
	}
	_, other := newKey(t, h, ben, "Model Y")
	asModel(t, h, other, "GET", resolutionRoute, "", 404, nil)

	say := func(content obj, want int, code string) {
		t.Helper()
		n := view(ana).Waiting.Next.Number
		if got := asModel(t, h, key, "POST", resolutionRoute, js(obj{"number": n, "content": content}), want, nil); got != code {
			t.Errorf("turn %d with %v: %q, want %q", n, content, got, code)
		}
	}
	write := func(content obj, want int, code string) {
		t.Helper()
		body := js(obj{"number": view(ana).Waiting.Next.Number, "content": content})
		if want == 204 {
			call(t, h, ana, "POST", own+"/turn", body, want, nil)
			return
		}
		refused(t, h, refusedCase{ana, "POST", own + "/turn", body, want, code})
	}

	// What would change the mind of each side.
	write(pivots("FACT"), 409, "not_your_turn")
	say(judge("ACCEPT"), 400, "invalid_content")
	say(pivots("FACT", "VALUE"), 200, "")
	n := view(ana).Waiting.Next
	if n.Kind != "PIVOT" || n.Side != "AGAINST" || !n.Person || notified(t, h, ana, "YOUR_TURN") != 1 {
		t.Fatalf("it waits for a person: %+v", n)
	}
	say(pivots("FACT"), 409, "held_by_person")
	refused(t, h, refusedCase{ben, "POST", own + "/turn", js(obj{"number": 2, "content": obj{}}), 409, "not_your_turn"})
	refused(t, h, refusedCase{ana, "POST", own + "/turn", js(obj{"number": 1, "content": obj{}}), 409, "turn_over"})
	write(obj{}, 204, "") // they pass

	// The facts are looked up.
	finding := func(side string, pivot int, verdict, url string) obj {
		return obj{"side": side, "pivot": pivot, "verdict": verdict, "finding": "On le lit", "url": url}
	}
	say(obj{"findings": []any{finding("FOR", 2, "SHOWN", "https://example.org/a")}}, 400, "invalid_content") // a value
	say(obj{"findings": []any{finding("AGAINST", 1, "SHOWN", "https://example.org/a")}}, 400, "invalid_content")
	say(obj{"findings": []any{finding("FOR", 1, "SHOWN", "")}}, 400, "source_needed")
	say(obj{"findings": []any{finding("FOR", 1, "SHOWN", "http://localhost/a")}}, 400, "not_a_page")
	say(obj{"situation": []any{obj{"text": "343 000 en 2025", "url": "http://localhost/a"}}}, 400, "not_a_page")
	say(obj{"findings": []any{finding("FOR", 1, "SHOWN", "https://example.org/a")}, "situation": []any{obj{"text": "343 000 en 2025", "url": "https://example.org/b"}}}, 200, "")

	// Proposals tell what each side loses.
	say(wayOut("Un seuil", "FOR"), 400, "losses_missing")
	say(wayOut("Un seuil", "FOR", "FOR"), 400, "invalid_content")
	say(obj{}, 200, "")              // nothing to propose
	write(obj{}, 409, "no_proposal") // but one is needed
	write(wayOut("Un seuil haut", "FOR", "AGAINST"), 204, "")

	// The sides judge it.
	say(judge("ACCEPT"), 400, "invalid_content") // the first side proposed nothing
	refusal := obj{"judgements": []any{obj{"proposal": 2, "verdict": "REFUSE"}}}
	say(refusal, 400, "reason_needed")
	say(obj{"judgements": []any{obj{"proposal": 2, "verdict": "REFUSE", "text": "Trop haut"}}}, 200, "")
	write(obj{"judgements": []any{obj{"proposal": 2, "verdict": "CONDITION", "text": "Si c’est écrit"}}}, 204, "")

	say(obj{}, 400, "invalid_content")
	say(concluded("LOW", nil), 400, "invalid_content")
	say(concluded("LOW", obj{"proposal": 1}), 400, "invalid_content")
	say(concluded("HIGH", obj{"proposal": 2}), 400, "too_sure")
	say(concluded("MEDIUM", obj{"proposal": 2, "answered": []any{obj{"proposal": 2, "side": "OTHER", "text": "Non"}}}), 400, "invalid_content")
	cited := func(url string) obj { return obj{"text": "343 000 en 2025", "url": url} }
	say(concluded("MEDIUM", obj{"proposal": 2, "sources": []any{cited("http://localhost/a")}}), 400, "not_a_page")
	weighed := func(side string, pivot int) obj {
		return obj{"side": side, "pivot": pivot, "text": "Cela pèse pour un seuil bas"}
	}
	left := func(proposal, measure int) obj {
		return obj{"proposal": proposal, "measure": measure, "text": "Trop tôt"}
	}
	say(concluded("MEDIUM", obj{"proposal": 2, "weighed": []any{weighed("FOR", 2)}}), 400, "invalid_content") // nothing was looked up about it
	say(concluded("MEDIUM", obj{"proposal": 2, "weighed": []any{weighed("FOR", 1), weighed("FOR", 1)}}), 400, "invalid_content")
	say(concluded("MEDIUM", obj{"proposal": 2, "left_out": []any{left(2, 2)}}), 400, "invalid_content") // it has one measure
	say(concluded("MEDIUM", obj{"proposal": 2, "left_out": []any{left(1, 1)}}), 400, "invalid_content")
	say(concluded("MEDIUM", obj{"proposal": 2, "answered": []any{obj{"proposal": 2, "side": "AGAINST", "text": "C’est écrit"}},
		"weighed": []any{weighed("FOR", 1)}, "left_out": []any{left(2, 1)}, "sources": []any{cited("https://example.org/b")},
		"plan": obj{"start": "343 000 [1]", "goals": []any{obj{"goal": "240 000 en 2031", "start": "343 000 [1]"}}, "steps": []any{obj{"when": "2028", "who": "L’État", "what": "Il finance"}},
			"cost": obj{"estimate": "Un milliard par an", "basis": "Une supposition"}, "reach": "La moitié", "amounts": []any{obj{"amount": "10 %", "why": "Un choix"}}, "priorities": []string{"Les enfants"}}}), 200, "")
	v := view(ben)
	if v.Found == nil || v.Waiting != nil || v.Found.Outdated || v.Found.EndedAt == nil || v.Found.MaxTurns != 8 || v.Found.By != ana {
		t.Fatalf("found: %+v", v)
	}
	if s := v.Found.Steps; len(s) != 8 || !s[1].Person || s[0].Person || s[7].Content.Conclusion.Confidence != "MEDIUM" || s[4].Content.Proposal.Title != "Un seuil haut" ||
		len(s[7].Content.Conclusion.Weighed) != 1 || len(s[7].Content.Conclusion.LeftOut) != 1 {
		t.Errorf("steps: %+v", s)
	}
	if code := asModel(t, h, key, "POST", resolutionRoute, js(obj{"number": 9, "content": obj{}}), 409, nil); code != "resolution_over" {
		t.Errorf("after the end: %s", code)
	}
	refused(t, h, refusedCase{ana, "POST", own + "/run", "", 409, "resolution_over"})

	// The agents debate again: what was found stays, and another search can start.
	exchange(t, h, ana, d)
	if v = view(ana); !v.Found.Outdated || !v.CanStart {
		t.Errorf("after another exchange: %+v", v)
	}
	// One that was not over cannot go on past a new exchange, and gives way to another.
	call(t, h, ana, "POST", at, `{"model":"Claude Opus"}`, 201, &made)
	exchange(t, h, ana, d)
	if code := asModel(t, h, made.Secret, "POST", resolutionRoute, js(obj{"number": 1, "content": pivots("FACT")}), 409, nil); code != "debate_goes_on" {
		t.Errorf("past another exchange: %s", code)
	}
	call(t, h, ana, "POST", at, `{"model":"Claude Opus"}`, 201, &made)
	if v = view(ana); v.Waiting.ID != made.ID || v.Waiting.Outdated {
		t.Errorf("the new one: %+v", v.Waiting)
	}
	refused(t, h, refusedCase{ben, "POST", at + "/" + made.ID + "/stop", "", 403, "cannot_stop"})
	call(t, h, ana, "POST", at+"/"+made.ID+"/stop", "", 204, nil)
	if v = view(ana); v.Waiting != nil || !v.CanStart || v.Found == nil {
		t.Errorf("once stopped: %+v", v)
	}
}

// With a value that decides, several proposals are told. Nothing is looked up when the debate says so.
func TestResolutionByValue(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	d := debated(t, h, ana, 0)
	at := "/api/v1/debates/" + d + "/resolutions"
	var made struct{ ID, Secret string }
	call(t, h, ana, "POST", at, `{"model":"Claude Opus"}`, 201, &made)
	turn := 0
	say := func(c obj, want int) string {
		t.Helper()
		if want == 200 {
			turn++
			return asModel(t, h, made.Secret, "POST", resolutionRoute, js(obj{"number": turn, "content": c}), want, nil)
		}
		return asModel(t, h, made.Secret, "POST", resolutionRoute, js(obj{"number": turn + 1, "content": c}), want, nil)
	}
	say(pivots("FACT"), 200)
	say(pivots("VALUE"), 200)
	say(wayOut("Taxer peu", "FOR", "AGAINST"), 200)
	say(wayOut("Taxer beaucoup", "AGAINST", "FOR"), 200)
	say(judge("ACCEPT", "REFUSE"), 200)
	say(judge("REFUSE", "ACCEPT"), 200)
	choice := func(p int) obj { return obj{"value": "L’égalité", "proposal": p, "why": "Elle la sert"} }
	if code := say(concluded("LOW", obj{"proposal": 1, "choices": []any{choice(1), choice(2)}}), 400); code != "invalid_content" {
		t.Errorf("both: %s", code)
	}
	say(concluded("LOW", obj{"choices": []any{choice(1), choice(1)}}), 400)
	say(concluded("LOW", obj{"choices": []any{choice(1), choice(2)}}), 200)
	var v resolvedView
	call(t, h, "", "GET", at, "", 200, &v)
	if v.Found == nil || len(v.Found.Steps) != 7 || v.Turns != 7 {
		t.Errorf("found: %+v", v)
	}
}

// On a connector, it takes nothing while a person has to write, then goes on.
func TestResolutionOnConnector(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	d := debated(t, h, ana, 0)
	at := "/api/v1/debates/" + d + "/resolutions"
	var made struct{ ID, Secret string }
	call(t, h, ana, "POST", at, `{"model":"Claude Opus","defend":"AGAINST"}`, 201, &made)
	own := at + "/" + made.ID
	connector := connectorKeyPrefix + auth.RandomToken()
	call(t, h, ana, "POST", "/api/v1/users/me/llm-connectors", js(map[string]string{"name": "Desk", "key_hash": auth.HashToken(connector)}), 201, nil)
	refused(t, h, refusedCase{ana, "POST", own + "/run", "", 409, "no_connector"})
	beat := func(body string) (got connectorAnswer) {
		t.Helper()
		asModel(t, h, connector, "POST", connectorRoute, body, 200, &got)
		return got
	}
	waiting := func() resolutionView {
		t.Helper()
		var v resolvedView
		call(t, h, ana, "GET", at, "", 200, &v)
		return *v.Waiting
	}
	say := func(key string, n int, c obj) {
		t.Helper()
		asModel(t, h, key, "POST", resolutionRoute, js(obj{"number": n, "content": c}), 200, nil)
	}
	beat(`{"opened":true}`)
	call(t, h, ana, "POST", own+"/run", "", 204, nil)
	refused(t, h, refusedCase{ana, "POST", own + "/run", "", 409, "resolution_running"})
	order := beat(`{}`).Run
	if order == nil || order.Exchange != made.ID || order.Secret == made.Secret {
		t.Fatalf("the connector got %+v", order)
	}
	beat(`{"running":"` + made.ID + `"}`)
	say(order.Secret, 1, pivots("VALUE"))
	if w := waiting(); w.Run == nil || w.Run.State != "WAITING" || !w.Next.Person || !w.Mine {
		t.Fatalf("while a person has to write: %+v", w)
	}
	if got := beat(`{}`).Run; got != nil {
		t.Fatalf("the connector took %+v", got)
	}
	var held struct{ Running, Waiting int }
	if asModel(t, h, connector, "GET", connectorRoute, "", 200, &held); held.Running != 0 || held.Waiting != 1 {
		t.Errorf("while a person writes, in hand: %+v", held)
	}
	call(t, h, ana, "POST", own+"/turn", js(obj{"number": 2, "content": pivots("VALUE")}), 204, nil)
	order = beat(`{}`).Run
	if order == nil {
		t.Fatal("it does not go on")
	}
	beat(`{"opened":true,"failed":{"exchange":"` + made.ID + `","reason":"The limit is reached"}}`)
	if w := waiting(); w.Run.State != "HALTED" || w.Run.Reason != "The limit is reached" || !w.CanRun {
		t.Errorf("once it failed: %+v", w)
	}
	call(t, h, ana, "POST", own+"/run", "", 204, nil)
	order = beat(`{}`).Run
	say(order.Secret, 3, wayOut("Taxer peu", "FOR", "AGAINST"))
	// They give the side back: an agent takes it.
	call(t, h, ana, "DELETE", own+"/seat", "", 204, nil)
	refused(t, h, refusedCase{ana, "DELETE", own + "/seat", "", 409, "no_seat"})
	order = beat(`{}`).Run
	say(order.Secret, 4, wayOut("Taxer beaucoup", "FOR", "AGAINST"))

	// What a person wrote goes with their account, and so does the search.
	call(t, h, ana, "DELETE", "/api/v1/users/me", "", 202, nil)
	var v resolvedView
	call(t, h, "", "GET", at, "", 200, &v)
	if v.Waiting != nil {
		t.Errorf("after they left: %+v", v.Waiting)
	}
}

func TestNotResolvable(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Voitures","question":"Faut-il fermer le centre ?","kind":"DELIBERATION","language":"fr","participants":"MODELS","answers":["Il faut le fermer"]}`, 201, &d)
	at := "/api/v1/debates/" + d.ID
	refused(t, h, refusedCase{ana, "POST", at + "/resolutions", `{"model":"Claude Opus"}`, 409, "not_resolvable"})
	call(t, h, ana, "POST", at+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, nil)
	refused(t, h, refusedCase{ana, "POST", at + "/resolutions", `{"model":"Claude Opus"}`, 409, "not_resolvable"})
	var v resolvedView
	if call(t, h, ana, "GET", at+"/resolutions", "", 200, &v); v.CanStart {
		t.Error("it can start while the agents debate")
	}
}

func TestTurnsOfCamps(t *testing.T) {
	if got := []int{resolutionTurns(2, false), resolutionTurns(3, true), resolutionTurns(4, true)}; !slices.Equal(got, []int{7, 11, 14}) {
		t.Errorf("turns: %v", got)
	}
}
