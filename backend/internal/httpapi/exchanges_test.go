package httpapi

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"elenchi/internal/db"
)

var forAgainst = sidesOf(db.LlmExchange{}, nil)

func TestNextTurn(t *testing.T) {
	// Each letter is a turn that is over, in lower case when nothing was written in it. D and
	// E are those where each side defines the concepts.
	turns := func(s string) (out []db.LlmTurn) {
		for _, r := range s {
			role := map[string]string{"f": "FOR", "a": "AGAINST", "m": "MODERATOR", "d": "FOR", "e": "AGAINST"}[strings.ToLower(string(r))]
			written := int32(1)
			if strings.ToLower(string(r)) == string(r) {
				written = 0
			}
			out = append(out, db.LlmTurn{Role: role, Written: written, Defining: strings.ContainsRune("dDeE", r)})
		}
		return out
	}
	for _, c := range []struct {
		before string
		want   string
	}{
		{"", "MODERATOR"},
		{"M", "FOR"},
		{"MF", "AGAINST"},
		{"MFAFA", "MODERATOR"},
		{"MFAFAm", "FOR"},
		{"FAF", "AGAINST"}, // each side speaks as often as the other
		{"FA", "FOR"},
		{"fa", "MODERATOR last"}, // neither has anything to add
		{"FAfa", "MODERATOR last"},
		{"FAfaM", "FOR"},                // after what the moderator asked
		{"FAFAMFAFA", "MODERATOR last"}, // two more turns and a summary would not fit
		{"MFAFAMFAFA", "MODERATOR last"},
		{"MDE", "FOR"}, // these turns count like the others
		{"MDEFA", "MODERATOR"},
		{"de", "FOR"}, // nothing to define is not nothing to say
	} {
		next := nextTurn(turns(c.before), forAgainst, 12, false, false)
		got := string(next.Role)
		if next.Last {
			got += " last"
		}
		if got != c.want || next.Number != len(c.before)+1 {
			t.Errorf("after %q: turn %d of %s, want %s", c.before, next.Number, got, c.want)
		}
	}
}

func TestLastWords(t *testing.T) {
	turn := func(role string) db.LlmTurn { return db.LlmTurn{Role: role, Written: 1} }
	var turns []db.LlmTurn
	play := func(limit int, closed bool, want ...string) {
		t.Helper()
		for _, w := range want {
			next := nextTurn(turns, forAgainst, limit, false, closed)
			got := string(next.Role)
			if next.Closing {
				got += " closing"
			}
			if next.Last {
				got += " last"
			}
			if got != w {
				t.Fatalf("turn %d: %s, want %s", next.Number, got, w)
			}
			turns = append(turns, turn(string(next.Role)))
		}
	}
	// The limit comes: nobody could answer a new objection in the last round.
	play(12, false, "MODERATOR", "FOR", "AGAINST", "FOR", "AGAINST", "MODERATOR", "FOR", "AGAINST", "FOR closing", "AGAINST closing", "MODERATOR last")
	turns = nil
	play(4, false, "MODERATOR", "FOR", "AGAINST", "MODERATOR last") // each has to argue first
	turns = nil
	play(24, false, "MODERATOR", "FOR", "AGAINST", "FOR", "AGAINST", "MODERATOR")
	play(24, true, "FOR closing", "AGAINST closing", "MODERATOR last") // the moderator closed it
}

func TestDefiningTurns(t *testing.T) {
	of := func(written ...int32) (out []db.LlmTurn) {
		for i, n := range written {
			out = append(out, db.LlmTurn{Role: []string{"FOR", "AGAINST"}[i%2], Written: n, Defining: true})
		}
		return out
	}
	for _, c := range []struct {
		turns []db.LlmTurn
		limit int
		want  bool
	}{
		{nil, 12, false}, {of(1), 12, false}, {of(1, 1), 12, true}, {of(1, 1), 24, false},
		{of(0, 0), 24, true}, // neither has a word to define
		{of(1, 1, 1, 0), 24, true},
		{append(of(1), db.LlmTurn{Role: "AGAINST", Written: 1}), 12, false},
	} {
		if got := defined(c.turns, 2, c.limit); got != c.want {
			t.Errorf("after %v of %d turns: %v", c.turns, c.limit, got)
		}
	}
	if n := nextTurn(of(1), forAgainst, 12, true, false); n.Role != "AGAINST" || n.Phase != "DEFINE" {
		t.Errorf("while defining: %+v", n)
	}
	if n := nextTurn(nil, forAgainst, 12, true, false); n.Role != "MODERATOR" || n.Phase != "ARGUE" {
		t.Errorf("the opening: %+v", n)
	}
}

type exchangeView struct {
	ID     string
	Answer *struct{ ID, Text string }
	Turns  []struct {
		Role, Note string
		NotOpened  string `json:"not_opened"`
		Written    int
		Directions []string
		Asks       []struct {
			To, Text string
			Claim    *struct{ ID, Text string }
		}
		Granted []struct{ Text, Said string }
	}
	Next *struct {
		Number  int
		Role    string
		Phase   string
		Last    bool
		Closing bool
	}
	EndReason string `json:"end_reason"`
	CanStop   bool   `json:"can_stop"`
}

func TestExchange(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	h := devServer(t)
	debate := func(participants string) string {
		t.Helper()
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Agents", "question": "Should cities close to cars?", "kind": "DELIBERATION", "language": "fr", "participants": participants}), 201, &d)
		return d.ID
	}
	start := func(d, who string, turns int) (x exchangeView, key string) {
		t.Helper()
		var out struct {
			Exchange exchangeView
			Secret   string
		}
		call(t, h, who, "POST", "/api/v1/debates/"+d+"/exchanges", js(map[string]any{"model": "Model X", "max_turns": turns}), 201, &out)
		return out.Exchange, out.Secret
	}
	body := `{"model":"Model X","max_turns":6}`
	refused(t, h, refusedCase{ana, "POST", "/api/v1/debates/" + debate("BOTH") + "/exchanges", body, 409, "not_among_models"})

	d := debate("MODELS")
	exchanges := "/api/v1/debates/" + d + "/exchanges"
	x, key := start(d, ben, 6)
	if x.Answer != nil || x.Next == nil || x.Next.Role != "MODERATOR" || !x.CanStop {
		t.Fatalf("started: %+v", x)
	}
	refused(t, h, refusedCase{ana, "POST", exchanges, body, 409, "exchange_running"})
	var keys []idOnly
	if call(t, h, ben, "GET", "/api/v1/users/me/llm-keys", "", 200, &keys); len(keys) != 0 {
		t.Error("the key of an exchange is listed with the others")
	}

	say := func(kind, target, text, want string) {
		t.Helper()
		m := map[string]string{"kind": kind, "text": text}
		if target != "" {
			m["target"] = target
		}
		code := map[string]int{"": 201, "not_your_role": 403}[want]
		if code == 0 {
			code = 409
		}
		if got := asModel(t, h, key, "POST", "/api/v1/llm/debates/"+d+"/proposals", js(m), code, nil); got != want {
			t.Errorf("%s %q: %s, want %s", kind, text, got, want)
		}
	}
	end := func(number int, rest string) (x exchangeView) {
		t.Helper()
		asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":%d%s}`, number, rest), 200, &x)
		return x
	}
	answer := "Cities should close to cars"
	say("ANSWER", "", answer, "")
	say("ANSWER", "", "Cities should tax cars", "not_your_role") // one is enough
	x = end(1, `,"note":"What is a city for?","directions":["Who pays?","The shops"]`)
	if x.Answer == nil || x.Answer.Text != answer || x.Next.Role != "FOR" || x.Turns[0].Note != "What is a city for?" || len(x.Turns[0].Directions) != 2 || x.Turns[0].Written != 1 {
		t.Fatalf("after the opening: %+v", x)
	}
	if code := asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", `{"number":1}`, 409, nil); code != "turn_over" {
		t.Errorf("a turn ended twice: %s", code)
	}

	thesis := x.Answer.ID
	say("OBJECTION", thesis, "Shops would lose customers", "not_your_role")
	for i := range maxPerTurn {
		say("REASON", thesis, fmt.Sprintf("Reason %d to close them", i), "")
	}
	say("REASON", thesis, "One reason too many", "turn_full")
	x = end(2, `,"note":"I won","directions":["Mine"],"asks":[{"to":"AGAINST","text":"Give up"}]`)
	if len(x.Turns[1].Asks) != 0 {
		t.Errorf("a side asks: %+v", x.Turns[1].Asks)
	}
	if x.Next.Role != "AGAINST" || x.Turns[1].Written != maxPerTurn || x.Turns[1].Note != "" || len(x.Turns[1].Directions) != 0 {
		t.Errorf("after the first side: %+v", x)
	}
	say("REASON", thesis, "The air would be cleaner", "not_your_role")
	say("OBJECTION", thesis, "Shops would lose customers", "")
	var read struct {
		Claims []struct{ ID, Text, Model string }
	}
	asModel(t, h, key, "GET", "/api/v1/llm/debates/"+d, "", 200, &read)
	who := map[string]string{}
	for _, c := range read.Claims {
		who[c.Text], who["id "+c.Text] = c.Model, c.ID
	}
	if who[answer] != "Model X (modérateur)" || who["Shops would lose customers"] != "Model X (contre)" {
		t.Errorf("who wrote what: %v", who)
	}
	for _, granted := range []string{who["id Shops would lose customers"], thesis} { // its own, and what the moderator wrote
		if code := asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":3,"granted":[%q]}`, granted), 400, nil); code != "not_theirs" {
			t.Errorf("granted %s: %s", granted, code)
		}
	}
	if x = end(3, fmt.Sprintf(`,"granted":[%q]`, who["id Reason 1 to close them"])); len(x.Turns[2].Granted) != 1 || x.Turns[2].Granted[0].Text != "Reason 1 to close them" {
		t.Errorf("granted: %+v", x.Turns[2])
	}
	end(4, "")
	x = end(5, "")
	if x.Next == nil || !x.Next.Last || x.Next.Role != "MODERATOR" {
		t.Fatalf("once both sides are silent: %+v", x)
	}
	x = end(6, `,"note":"It depends on the shops"`)
	if x.Next != nil || x.EndReason != "DONE" {
		t.Errorf("over: %+v", x)
	}
	say("REASON", thesis, "Children could play outside", "exchange_over")
	asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 200, &x) // it can still read how it ended

	// Closed by the moderator, it still leaves each side a last word, then has its summary.
	_, key = start(d, ben, 12)
	if x = end(1, `,"done":true`); x.Next == nil || x.Next.Role != "FOR" || !x.Next.Closing {
		t.Fatalf("once closed: %+v", x)
	}
	end(2, "")
	if x = end(3, ""); x.Next == nil || !x.Next.Last {
		t.Fatalf("after the last words: %+v", x)
	}
	if x = end(4, `,"note":"All in all"`); x.EndReason != "DONE" {
		t.Errorf("summed up: %+v", x)
	}

	// Stopping one: who started it, or who runs the debate.
	x, key = start(d, ben, 6)
	if x.Answer == nil || x.Answer.ID != thesis {
		t.Errorf("the second is about %+v", x.Answer)
	}
	refused(t, h, refusedCase{cleo, "POST", exchanges + "/" + x.ID + "/stop", "", 403, "cannot_stop"})
	call(t, h, ana, "POST", exchanges+"/"+x.ID+"/stop", "", 204, nil)
	say("REASON", thesis, "Children could play outside", "exchange_over")

	// Its key is of no use in another debate, and opening the debate to people stops it.
	_, key = start(d, ben, 6)
	if code := asModel(t, h, key, "POST", "/api/v1/llm/debates/"+debate("MODELS")+"/proposals", `{"kind":"ANSWER","text":"Cities should tax cars"}`, 403, nil); code != "exchange_elsewhere" {
		t.Errorf("elsewhere: %s", code)
	}
	call(t, h, ana, "PUT", "/api/v1/debates/"+d+"/settings", `{"participants":"BOTH","conclude":"RUNNERS","reopen":"ANYONE","themes":"RUNNERS","reword":"RUNNERS","repeats":"RULES","llm_gaps":["REASON"],"defining":false}`, 200, nil)
	var all []exchangeView
	if call(t, h, "", "GET", exchanges, "", 200, &all); len(all) != 4 || all[0].EndReason != "STOPPED" || all[3].EndReason != "DONE" || len(all[3].Turns) != 6 {
		t.Errorf("exchanges: %+v", all)
	}
}

func TestExchangeDefinesFirst(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Liberté", "question": "La liberté suppose-t-elle des lois ?", "kind": "DELIBERATION", "language": "fr",
		"participants": "MODELS", "defining": true, "answers": []string{"La liberté suppose des lois"}}), 201, &d)
	var made struct {
		Exchange exchangeView
		Secret   string
	}
	call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	x := made.Exchange
	if x.Next.Phase != "ARGUE" || x.Next.Role != "MODERATOR" {
		t.Fatalf("starts with %+v", x.Next)
	}
	say := func(m map[string]string, code int) (string, idOnly) {
		t.Helper()
		var out idOnly
		return asModel(t, h, made.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(m), code, &out), out
	}
	end := func(n int) (x exchangeView) {
		t.Helper()
		asModel(t, h, made.Secret, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":%d}`, n), 200, &x)
		return x
	}
	if code, _ := say(map[string]string{"kind": "ANSWER", "text": "La liberté se passe de lois"}, 201); code != "" {
		t.Errorf("the moderator adds an answer: %s", code)
	}
	thesis := x.Answer.ID
	if x = end(1); x.Next.Phase != "DEFINE" || x.Next.Role != "FOR" || x.Answer.ID != thesis {
		t.Fatalf("after the directions: %+v", x)
	}
	if code, _ := say(map[string]string{"kind": "REASON", "target": thesis, "text": "Sans loi le plus fort décide"}, 409); code == "" {
		t.Error("it argues before the concepts are defined")
	}
	say(map[string]string{"kind": "MEANING", "concept": "liberté", "text": "Être libre, c’est obéir à des règles qu’on s’est données"}, 201)
	if x = end(2); x.Next.Phase != "DEFINE" || x.Next.Role != "AGAINST" {
		t.Fatalf("then %+v", x.Next)
	}
	var read struct {
		Defining bool
		Concepts []struct {
			ID, Name string
			Meanings []string
		}
	}
	asModel(t, h, made.Secret, "GET", "/api/v1/llm/debates/"+d.ID, "", 200, &read)
	if !read.Defining || len(read.Concepts) != 1 || len(read.Concepts[0].Meanings) != 1 {
		t.Fatalf("the concepts: %+v", read)
	}
	say(map[string]string{"kind": "MEANING", "target": read.Concepts[0].ID, "text": "Être libre, c’est ne pas être contraint par autrui"}, 201)
	say(map[string]string{"kind": "OBJECTION", "target": read.Concepts[0].Meanings[0], "text": "Une règle qu’on s’est donnée peut devenir une prison"}, 201)
	if x = end(3); x.Next.Phase != "ARGUE" || x.Next.Role != "FOR" {
		t.Fatalf("once both have defined: %+v", x.Next)
	}
	say(map[string]string{"kind": "REASON", "target": thesis, "text": "Sans loi le plus fort décide"}, 201)
}

// More requests at once than connections to the database: each has to manage with one.
func TestExchangesStartedAtOnce(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	debates := make([]idOnly, 40)
	for i := range debates {
		call(t, h, ana, "POST", "/api/v1/debates", fmt.Sprintf(`{"title":"Debate %d","question":"Should we %s?","kind":"DELIBERATION","language":"en","participants":"MODELS","answers":["We should do it"]}`, i, uuid.NewString()), 201, &debates[i])
	}
	done := make(chan int, len(debates))
	for i, who := range handles(strings.Split(strings.Repeat("u", len(debates)), "")...) {
		go func() {
			done <- do(h, req{method: "POST", path: "/api/v1/debates/" + debates[i].ID + "/exchanges", header: map[string]string{"X-Elenchi-User": who, "Content-Type": "application/json"}, body: `{"model":"M","max_turns":12}`}).Code
		}()
	}
	for range debates {
		select {
		case code := <-done:
			if code != 201 {
				t.Errorf("started: %d", code)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("they wait for each other")
		}
	}
}
