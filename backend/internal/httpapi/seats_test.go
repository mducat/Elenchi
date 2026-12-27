package httpapi

import (
	"slices"
	"strings"
	"testing"

	"elenchi/internal/auth"
)

type seatsView struct {
	exchangeView
	Next *struct {
		Number            int
		Role, Camp, Phase string
		Person, Closing   bool
	}
	Turns []struct {
		Role, Camp string
		Written    int
		Person     bool
	}
	Seats []struct {
		Side *string
		By   string
	}
	CanDefend bool `json:"can_defend"`
	Run       *struct{ State string }
	Camps     []struct{ Name string }
	Checks    []struct {
		Answers []struct {
			Side    string
			Accepts bool
		}
	}
	Issues []struct {
		ID      string
		Stances []struct{ Reason string }
	}
}

type turnBrief struct {
	Side       string
	Answer     *struct{ ID, Text string }
	Asks       []struct{ Text string }
	Objections []struct {
		ID, By string
		Claim  struct{ ID, Text string }
		Thesis struct{ ID, Text string }

		Concept string
	}
	Others []struct {
		By    string
		Claim struct{ ID, Text string }
		Reply *struct{ Text string }
	}
	Mine   []struct{ ID, Text string }
	Checks []struct{ ID, Finding string }
}

// A person holds a side against an agent: the agent waits, the person answers what is said against them, then passes
// the side on.
func TestPersonHoldsASide(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Voitures","question":"Faut-il fermer le centre aux voitures ?","kind":"DELIBERATION","language":"fr","participants":"MODELS","answers":["Il faut fermer le centre"]}`, 201, &d)
	exchanges := "/api/v1/debates/" + d.ID + "/exchanges"
	var made struct {
		Exchange seatsView
		Secret   string
	}
	refused(t, h, refusedCase{ana, "POST", exchanges, `{"model":"Model X","max_turns":12,"defend":"CAMP"}`, 400, "not_a_side"})
	refused(t, h, refusedCase{ana, "POST", exchanges, `{"model":"Model X","max_turns":12,"defend":"MODERATOR"}`, 400, "not_a_side"})
	call(t, h, ana, "POST", exchanges, `{"model":"Model X","max_turns":12,"defend":"FOR"}`, 201, &made)
	key, at := made.Secret, exchanges+"/"+made.Exchange.ID
	if s := made.Exchange.Seats; len(s) != 1 || *s[0].Side != "FOR" || s[0].By != ana || made.Exchange.Next.Person {
		t.Fatalf("started: %+v", made.Exchange)
	}
	see := func(who string) (x seatsView) {
		t.Helper()
		var all []seatsView
		call(t, h, who, "GET", exchanges, "", 200, &all)
		return all[0]
	}
	end := func(rest map[string]any) {
		t.Helper()
		rest["number"] = len(see(ana).Turns) + 1
		asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(rest), 200, nil)
	}
	propose := func(m map[string]any, code int, want string) {
		t.Helper()
		if got := asModel(t, h, key, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(m), code, nil); got != want {
			t.Errorf("%v: %q, want %q", m, got, want)
		}
	}

	refused(t, h, refusedCase{ana, "GET", at + "/turn", "", 409, "not_your_turn"})
	end(map[string]any{"note": "Allez", "asks": []any{map[string]any{"to": "FOR", "text": "Donnez un cas réel"}}})
	x := see(ana)
	if !x.Next.Person || x.Next.Role != "FOR" || notified(t, h, ana, "YOUR_TURN") != 1 {
		t.Fatalf("it waits for a person: %+v", x.Next)
	}
	var brief turnBrief
	call(t, h, ana, "GET", at+"/turn", "", 200, &brief)
	if brief.Side != "FOR" || brief.Answer == nil || len(brief.Asks) != 1 || len(brief.Others)+len(brief.Objections)+len(brief.Mine) != 0 {
		t.Fatalf("at first: %+v", brief)
	}
	answer := brief.Answer.ID

	// No agent writes meanwhile, nor anybody else.
	propose(map[string]any{"kind": "REASON", "target": answer, "text": "Un agent parle"}, 409, "held_by_person")
	asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", `{"number":2}`, 409, nil)
	refused(t, h, refusedCase{ben, "POST", at + "/turn", `{"number":2}`, 409, "not_your_turn"})
	refused(t, h, refusedCase{ben, "POST", at + "/seat", `{"side":"AGAINST"}`, 403, "cannot_defend"})
	refused(t, h, refusedCase{ana, "POST", at + "/seat", `{"side":"AGAINST"}`, 409, "one_seat"})
	refused(t, h, refusedCase{ana, "POST", at + "/seat", `{"side":"MODERATOR"}`, 400, "not_a_side"})
	refused(t, h, refusedCase{ana, "POST", at + "/turn", `{"number":3}`, 409, "turn_over"})

	// All that is sent is published, or nothing.
	say := func(messages ...any) string {
		return js(map[string]any{"number": len(see(ana).Turns) + 1, "messages": messages})
	}
	air := map[string]any{"kind": "REASON", "target": answer, "text": "L’air du centre serait plus sain"}
	quiet := map[string]any{"kind": "REASON", "target": answer, "text": "Les rues seraient plus calmes"}
	refused(t, h, refusedCase{ana, "POST", at + "/turn", say(air, map[string]any{"kind": "OBJECTION", "target": answer, "text": "Contre moi-même"}), 403, "not_your_role"})
	if n := len(see(ana).Turns); n != 1 {
		t.Fatalf("%d turns after a refusal", n)
	}
	call(t, h, ana, "POST", at+"/turn", say(air, quiet), 200, &x)
	if n := len(x.Turns); n != 2 || !x.Turns[1].Person || x.Turns[1].Written != 2 || x.Next.Role != "AGAINST" || x.Next.Person {
		t.Fatalf("after their turn: %+v", x)
	}

	// The agent sees who said it by its side only. What was written for a turn that is over is refused.
	var read struct {
		Claims []struct{ ID, Text, Model string }
	}
	asModel(t, h, key, "GET", "/api/v1/llm/debates/"+d.ID, "", 200, &read)
	id := map[string]string{}
	for _, c := range read.Claims {
		id[c.Text] = c.ID
		if c.Text == air["text"] && c.Model != "une personne (pour)" {
			t.Errorf("who said it: %q", c.Model)
		}
	}
	propose(map[string]any{"kind": "OBJECTION", "target": id["L’air du centre serait plus sain"], "text": "En retard", "turn": 2}, 409, "turn_over")
	propose(map[string]any{"kind": "OBJECTION", "target": id["L’air du centre serait plus sain"], "text": "Le vent chasse la pollution", "turn": 3}, 201, "")
	propose(map[string]any{"kind": "OBJECTION", "target": id["L’air du centre serait plus sain"], "text": "Le chauffage pollue davantage"}, 201, "")
	propose(map[string]any{"kind": "OBJECTION", "target": answer, "text": "Les commerces perdraient des clients"}, 201, "")
	wrong := map[string]any{"claim": id["L’air du centre serait plus sain"], "fact": "L’air y est plus sain", "verdict": "CONTRADICTED", "finding": "Il ne l’est pas.", "url": "https://example.org/air"}
	asModel(t, h, key, "POST", "/api/v1/llm/exchange/checks", js(map[string]any{"before": 3, "checks": []any{wrong}}), 200, nil)
	end(map[string]any{"granted": []string{id["Les rues seraient plus calmes"]}})

	call(t, h, ana, "GET", at+"/turn", "", 200, &brief)
	if len(brief.Objections) != 2 || brief.Objections[0].By != "AGAINST" || brief.Objections[0].Thesis.Text != air["text"] || len(brief.Mine) != 2 ||
		len(brief.Others) != 1 || brief.Others[0].Claim.Text != "Les commerces perdraient des clients" {
		t.Fatalf("what is said against them: %+v", brief)
	}
	// Two steps of one thesis in a turn keep their order.
	step := func(i int, text, now string) map[string]any {
		return map[string]any{"kind": "REPLY", "target": brief.Objections[i].ID, "text": text, "step": map[string]any{"thesis": now, "granted": "En partie"}}
	}
	if len(brief.Checks) != 1 || brief.Checks[0].Finding != "Il ne l’est pas." {
		t.Fatalf("what a page contradicts: %+v", brief.Checks)
	}
	facts := func(body string) string {
		return strings.TrimSuffix(body, "}") + `,"facts":` + js([]any{map[string]any{"check": brief.Checks[0].ID, "accepts": false, "text": "Cette page parle d’une autre ville"}}) + "}"
	}
	call(t, h, ana, "POST", at+"/turn", facts(say(step(0, "Pas les jours sans vent", "L’air serait plus sain sans vent"), step(1, "Pas en été", "L’air serait plus sain sans vent, l’été"),
		map[string]any{"kind": "OBJECTION", "target": brief.Others[0].Claim.ID, "text": "Les piétons achètent davantage"})), 200, &x)
	if a := x.Checks[0].Answers; len(a) != 1 || a[0].Side != "FOR" || a[0].Accepts {
		t.Errorf("their answer to the check: %+v", a)
	}
	var export struct{ Texts []struct{ Kind, Text string } }
	call(t, h, ana, "GET", "/api/v1/users/me/export", "", 200, &export)
	if !slices.Contains(export.Texts, struct{ Kind, Text string }{"FACT", "Cette page parle d’une autre ville"}) {
		t.Errorf("exported: %+v", export.Texts)
	}
	var theses []struct {
		Text   string
		Person bool
		Steps  []struct {
			Text   string
			Person bool
		}
	}
	call(t, h, ana, "GET", "/api/v1/debates/"+d.ID+"/theses", "", 200, &theses)
	if i := slices.IndexFunc(theses, func(x struct {
		Text   string
		Person bool
		Steps  []struct {
			Text   string
			Person bool
		}
	}) bool {
		return len(x.Steps) == 2
	}); i < 0 || !theses[i].Person || !theses[i].Steps[1].Person || theses[i].Text != "L’air serait plus sain sans vent, l’été" || theses[i].Steps[1].Text != theses[i].Text {
		t.Errorf("their thesis: %+v", theses)
	}

	// They give the side back during their turn; taking it again is for the turn in progress.
	end(map[string]any{})
	end(map[string]any{}) // the moderator
	if x = see(ana); !x.Next.Person || x.Next.Number != 7 {
		t.Fatalf("their third turn: %+v", x.Next)
	}
	x = seatsView{}
	call(t, h, ana, "DELETE", at+"/seat", "", 200, &x)
	if x.Next.Person || len(x.Seats) != 0 {
		t.Fatalf("given back: %+v", x)
	}
	refused(t, h, refusedCase{ana, "DELETE", at + "/seat", "", 409, "no_seat"})
	propose(map[string]any{"kind": "REASON", "target": answer, "text": "L’agent reprend"}, 201, "")
	call(t, h, ana, "POST", at+"/seat", `{"side":"FOR"}`, 200, &x)
	if !x.Next.Person || x.Next.Number != 7 {
		t.Fatalf("taken again: %+v", x)
	}
	x = seatsView{}
	call(t, h, ana, "POST", at+"/turn", `{"number":7,"leave":true}`, 200, &x) // passed, for good
	if len(x.Seats) != 0 || !x.Turns[6].Person || x.Turns[6].Written != 1 || x.Next.Role != "AGAINST" {
		t.Errorf("passed: %+v", x)
	}
}

// A person waits for the camps to be named, and the connector runs something else while they write.
func TestPersonChoosesACamp(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Esprit","question":"Qu’est-ce que l’esprit ?","kind":"DELIBERATION","language":"fr","participants":"MODELS"}`, 201, &d)
	exchanges := "/api/v1/debates/" + d.ID + "/exchanges"
	var made struct{ Exchange seatsView }
	call(t, h, ana, "POST", exchanges, `{"model":"Model X","max_turns":24,"camps":true,"defend":"CAMP"}`, 201, &made)
	at := exchanges + "/" + made.Exchange.ID

	connector := connectorKeyPrefix + auth.RandomToken()
	call(t, h, ana, "POST", "/api/v1/users/me/llm-connectors", js(map[string]string{"name": "Desk", "key_hash": auth.HashToken(connector)}), 201, nil)
	beat := func(body string) (out connectorAnswer) {
		t.Helper()
		asModel(t, h, connector, "POST", connectorRoute, body, 200, &out)
		return out
	}
	state := func(want string) seatsView {
		t.Helper()
		var all []seatsView
		call(t, h, ana, "GET", exchanges, "", 200, &all)
		if all[0].Run == nil || all[0].Run.State != want {
			t.Fatalf("runs: %+v, want %s", all[0].Run, want)
		}
		return all[0]
	}
	beat(`{"opened":true}`)
	call(t, h, ana, "POST", at+"/run", "", 204, nil)
	got := beat(`{}`).Run
	asModel(t, h, got.Secret, "POST", "/api/v1/llm/exchange/turns", js(map[string]any{"number": 1, "camps": []any{
		map[string]any{"name": "Dualistes", "text": "L’esprit est distinct du corps"}, map[string]any{"name": "Matérialistes", "text": "L’esprit est le cerveau"}}, "issues": []string{"Une machine peut-elle penser ?"}}), 200, nil)
	x := state("WAITING")
	if !x.Next.Person || x.Seats[0].Side != nil {
		t.Fatalf("it waits for a choice: %+v", x)
	}
	refused(t, h, refusedCase{ana, "POST", at + "/turn", `{"number":2}`, 409, "not_your_turn"})
	running := `{"running":"` + made.Exchange.ID + `"}`
	beat(running)
	state("WAITING")
	call(t, h, ana, "POST", at+"/seat", `{"side":"Matérialistes"}`, 200, &x)
	state("ASKED")
	beat(running) // its agents had not left yet
	if x = state("RUNNING"); x.Next.Camp != "Dualistes" || x.Next.Person || *x.Seats[0].Side != "Matérialistes" {
		t.Fatalf("chosen: %+v", x)
	}
	asModel(t, h, got.Secret, "POST", "/api/v1/llm/exchange/turns", `{"number":2}`, 200, nil)
	state("WAITING")
	beat(`{"opened":true}`) // it left, and even closed
	state("WAITING")
	var held struct{ Running, Waiting int }
	if asModel(t, h, connector, "GET", connectorRoute, "", 200, &held); held.Running != 0 || held.Waiting != 1 {
		t.Errorf("while a person writes, in hand: %+v", held)
	}
	var brief turnBrief
	call(t, h, ana, "GET", at+"/turn", "", 200, &brief)
	if brief.Answer == nil || !strings.Contains(brief.Answer.Text, "cerveau") {
		t.Errorf("what they defend: %+v", brief)
	}
	call(t, h, ana, "POST", at+"/turn", js(map[string]any{"number": 3, "messages": []any{map[string]any{"kind": "REASON", "target": brief.Answer.ID, "text": "Une lésion change la personne"}},
		"stances": []any{map[string]any{"issue": x.Issues[0].ID, "holds": true, "reason": "Le cerveau en est une"}}}), 200, nil)
	state("ASKED")
	again := beat(`{}`).Run
	if again == nil || again.Exchange != made.Exchange.ID {
		t.Fatalf("its agents come back: %+v", again)
	}

	// A person defends the camp that they add.
	call(t, h, ana, "DELETE", at+"/seat", "", 200, nil)
	call(t, h, ana, "POST", at+"/camps", `{"camp":{"name":"Idéalistes","text":"Tout est esprit"},"defend":true}`, 200, &made)
	if s := made.Exchange.Seats; len(s) != 1 || *s[0].Side != "Idéalistes" {
		t.Errorf("with their own camp: %+v", s)
	}
	// Once it is over, they can speak for another one that they add.
	refused(t, h, refusedCase{ana, "POST", at + "/camps", `{"camp":{"name":"Mystériens","text":"On ne le saura jamais"},"defend":true}`, 409, "one_seat"})
	leave := made.Exchange.Next.Number
	for x := made.Exchange; x.Next != nil; leave++ {
		x = seatsView{}
		if made.Exchange.Next.Person {
			call(t, h, ana, "POST", at+"/turn", js(map[string]any{"number": leave}), 200, &x)
		} else {
			asModel(t, h, again.Secret, "POST", "/api/v1/llm/exchange/turns", js(map[string]any{"number": leave}), 200, &x)
		}
		made.Exchange = x
	}
	call(t, h, ana, "POST", at+"/camps", `{"camp":{"name":"Mystériens","text":"On ne le saura jamais"},"defend":true}`, 200, &made)
	if s := made.Exchange.Seats; len(s) != 1 || *s[0].Side != "Mystériens" || !made.Exchange.Next.Person {
		t.Errorf("after the end: %+v, %+v", s, made.Exchange.Next)
	}

	// What they said on a point at stake is theirs: exported, then erased with their account.
	var export struct{ Texts []struct{ Kind, Text string } }
	call(t, h, ana, "GET", "/api/v1/users/me/export", "", 200, &export)
	if !slices.Contains(export.Texts, struct{ Kind, Text string }{"STANCE", "Le cerveau en est une"}) {
		t.Errorf("exported: %+v", export.Texts)
	}
	call(t, h, ana, "DELETE", "/api/v1/users/me", "", 202, nil)
	var left []seatsView
	call(t, h, "", "GET", exchanges, "", 200, &left)
	if s := left[0].Issues[0].Stances; len(s) != 1 || s[0].Reason != "" {
		t.Errorf("once they are gone: %+v", s)
	}
}

// While the moderator has a sub-question debated, nobody waits for the person: their turn comes once it is over.
func TestPersonAfterASubQuestion(t *testing.T) {
	h := devServer(t)
	for _, stopped := range []bool{false, true} {
		ana := handles("ana")[0]
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Voitures","question":"Faut-il fermer le centre ?","kind":"DELIBERATION","language":"fr","participants":"MODELS","answers":["Il faut fermer le centre"]}`, 201, &d)
		exchanges := "/api/v1/debates/" + d.ID + "/exchanges"
		var made struct {
			Exchange seatsView
			Secret   string
		}
		call(t, h, ana, "POST", exchanges, `{"model":"Model X","max_turns":24,"opens_questions":true}`, 201, &made)
		at := exchanges + "/" + made.Exchange.ID
		see := func() seatsView {
			t.Helper()
			var all []seatsView
			call(t, h, ana, "GET", exchanges, "", 200, &all)
			return all[0]
		}
		turn := func(key string, body map[string]any) { // a claim each time, so that nobody has nothing to add
			t.Helper()
			asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(body), 200, nil)
		}
		var brief struct{ Answer *struct{ ID string } }
		asModel(t, h, made.Secret, "GET", "/api/v1/llm/exchange", "", 200, &brief)
		n := 1
		for ; n == 1 || see().Next.Role != "MODERATOR"; n++ {
			if role := see().Next.Role; role != "MODERATOR" {
				kind := map[string]string{"FOR": "REASON", "AGAINST": "OBJECTION"}[role]
				asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": kind, "target": brief.Answer.ID, "text": "Argument numéro " + string(rune('0'+n))}), 201, nil)
			}
			turn(made.Secret, map[string]any{"number": n})
		}
		call(t, h, ana, "POST", at+"/seat", `{"side":"FOR"}`, 200, nil)
		turn(made.Secret, map[string]any{"number": n, "opens": map[string]any{"question": "Qui livrera les commerces ?"}})
		if x := see(); x.Next.Role != "FOR" || x.Next.Person || notified(t, h, ana, "YOUR_TURN") != 0 {
			t.Fatalf("while it waits for the sub-question: %+v", x.Next)
		}
		refused(t, h, refusedCase{ana, "GET", at + "/turn", "", 409, "not_your_turn"})
		refused(t, h, refusedCase{ana, "POST", at + "/turn", js(map[string]any{"number": n + 1}), 409, "not_your_turn"})
		var below struct {
			Exchange seatsView
			Secret   string
		}
		asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/aside", "", 200, &below)
		var subs subsView
		call(t, h, ana, "GET", "/api/v1/debates/"+d.ID+"/subquestions", "", 200, &subs)
		there := "/api/v1/debates/" + subs.Opened[0].ID + "/exchanges/" + below.Exchange.ID
		if below.Exchange.CanDefend {
			t.Error("agents only debate what a moderator asks by itself")
		}
		if stopped {
			call(t, h, ana, "POST", there+"/stop", "", 204, nil)
		} else {
			turn(below.Secret, map[string]any{"number": 1, "camps": []any{map[string]any{"name": "Livreurs", "text": "Les livreurs, à vélo"}, map[string]any{"name": "Clients", "text": "Les clients, à pied"}}})
			refused(t, h, refusedCase{ana, "POST", there + "/camps", `{"camp":{"name":"Commerçants","text":"Eux-mêmes"},"defend":true}`, 409, "cannot_defend"})
			for n := 2; !see().Next.Person && n < 30; n++ { // nobody has anything to add
				turn(below.Secret, map[string]any{"number": n})
			}
		}
		if x := see(); !x.Next.Person || notified(t, h, ana, "YOUR_TURN") != 1 {
			t.Errorf("once it is over (stopped: %v): %+v", stopped, x.Next)
		}
		call(t, h, ana, "GET", at+"/turn", "", 200, nil)
		if !stopped { // it goes on with one more camp: the larger debate waits for it again
			call(t, h, ana, "POST", there+"/camps", `{"camp":{"name":"Commerçants","text":"Les commerçants eux-mêmes"}}`, 200, nil)
			if x := see(); x.Next.Person {
				t.Errorf("once it goes on: %+v", x.Next)
			}
		}
	}
}

// Somebody who holds a side of the exchange of another defines words, answers what is said against them, then deletes
// their account: the exchange goes on without them. Its connector, once unlinked, is kept out while a person has to write.
func TestPersonDefinesThenGoes(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Liberté","question":"La liberté suppose-t-elle des lois ?","kind":"DELIBERATION","language":"fr","participants":"MODELS","defining":true,"answers":["La liberté suppose des lois"]}`, 201, &d)
	exchanges := "/api/v1/debates/" + d.ID + "/exchanges"
	var made struct{ Exchange seatsView }
	call(t, h, ben, "POST", exchanges, `{"model":"Model X","max_turns":12}`, 201, &made)
	at := exchanges + "/" + made.Exchange.ID
	call(t, h, ana, "POST", at+"/seat", `{"side":"FOR"}`, 200, nil)

	connector := connectorKeyPrefix + auth.RandomToken()
	var linked idOnly
	call(t, h, ben, "POST", "/api/v1/users/me/llm-connectors", js(map[string]string{"name": "Desk", "key_hash": auth.HashToken(connector)}), 201, &linked)
	asModel(t, h, connector, "POST", connectorRoute, `{"opened":true}`, 200, nil)
	call(t, h, ben, "POST", at+"/run", "", 204, nil)
	secret := ""
	run := func() {
		t.Helper()
		var got connectorAnswer
		asModel(t, h, connector, "POST", connectorRoute, `{}`, 200, &got)
		if got.Run == nil {
			t.Fatal("nothing to run")
		}
		secret = got.Run.Secret
	}
	see := func() seatsView {
		t.Helper()
		var all []seatsView
		call(t, h, ben, "GET", exchanges, "", 200, &all)
		return all[0]
	}
	state := func(want string) {
		t.Helper()
		if x := see(); x.Run == nil || x.Run.State != want {
			t.Errorf("runs: %+v, want %s", x.Run, want)
		}
	}
	end := func() {
		t.Helper()
		asModel(t, h, secret, "POST", "/api/v1/llm/exchange/turns", js(map[string]any{"number": see().Next.Number}), 200, nil)
	}
	say := func(messages ...any) {
		t.Helper()
		call(t, h, ana, "POST", at+"/turn", js(map[string]any{"number": see().Next.Number, "messages": messages}), 200, nil)
	}
	var brief turnBrief
	read := func() turnBrief {
		t.Helper()
		brief = turnBrief{}
		call(t, h, ana, "GET", at+"/turn", "", 200, &brief)
		return brief
	}

	run()
	end()
	say(map[string]any{"kind": "MEANING", "concept": "liberté", "text": "Être libre, c’est obéir à ses propres règles"})
	run()
	var words struct{ Concepts []struct{ Meanings []string } }
	asModel(t, h, secret, "GET", "/api/v1/llm/debates/"+d.ID, "", 200, &words)
	asModel(t, h, secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]any{"kind": "OBJECTION", "target": words.Concepts[0].Meanings[0], "text": "Une règle peut devenir une prison"}), 201, nil)
	end()
	if read(); len(brief.Objections) != 1 || brief.Objections[0].Concept != "liberté" || brief.Objections[0].By != "AGAINST" {
		t.Fatalf("against their definition: %+v", brief.Objections)
	}
	say(map[string]any{"kind": "REPLY", "target": brief.Objections[0].ID, "text": "Pas une règle qu’on peut changer"})
	run()
	for !see().Next.Person {
		end()
	}
	if read(); len(brief.Objections) != 0 {
		t.Errorf("answered already: %+v", brief.Objections)
	}
	state("WAITING")

	call(t, h, ana, "DELETE", "/api/v1/users/me", "", 202, nil)
	if x := see(); x.Next.Person || len(x.Seats) != 0 {
		t.Errorf("once they are gone: %+v", x)
	}
	state("ASKED")
	run()
	call(t, h, ben, "POST", at+"/seat", `{"side":"FOR"}`, 200, nil)
	state("WAITING")
	call(t, h, ben, "DELETE", "/api/v1/users/me/llm-connectors/"+linked.ID, "", 204, nil)
	state("HALTED")
	asModel(t, h, secret, "GET", "/api/v1/llm/exchange", "", 401, nil)
}
