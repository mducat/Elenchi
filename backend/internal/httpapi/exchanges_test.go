package httpapi

import (
	"fmt"
	"strings"
	"testing"

	"elenchi/internal/db"
)

func TestNextTurn(t *testing.T) {
	// Each letter is a turn that is over, in lower case when nothing was written in it.
	turns := func(s string) (out []db.LlmTurn) {
		for _, r := range s {
			role := map[string]string{"f": "FOR", "a": "AGAINST", "m": "MODERATOR"}[strings.ToLower(string(r))]
			written := int32(1)
			if strings.ToLower(string(r)) == string(r) {
				written = 0
			}
			out = append(out, db.LlmTurn{Role: role, Written: written})
		}
		return out
	}
	for _, c := range []struct {
		before  string
		opening bool
		want    string
	}{
		{"", true, "MODERATOR"},
		{"", false, "FOR"},
		{"M", true, "FOR"},
		{"MF", true, "AGAINST"},
		{"MFAFA", true, "MODERATOR"},
		{"MFAFAm", true, "FOR"},
		{"FAF", false, "AGAINST"}, // each side speaks as often as the other
		{"FA", false, "FOR"},
		{"fa", false, "MODERATOR last"}, // neither has anything to add
		{"FAfa", false, "MODERATOR last"},
		{"FAfaM", false, "FOR"},                // after what the moderator asked
		{"FAFAMFAFA", false, "MODERATOR last"}, // two more turns and a summary would not fit
		{"MFAFAMFAFA", true, "MODERATOR last"},
	} {
		next := nextTurn(turns(c.before), 12, c.opening)
		got := string(next.Role)
		if next.Last {
			got += " last"
		}
		if got != c.want || next.Number != len(c.before)+1 {
			t.Errorf("after %q: turn %d of %s, want %s", c.before, next.Number, got, c.want)
		}
	}
}

type exchangeView struct {
	ID     string
	Answer *struct{ ID, Text string }
	Turns  []struct {
		Role, Note string
		Written    int
	}
	Next *struct {
		Number int
		Role   string
		Last   bool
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
	x = end(1, `,"note":"What is a city for?"`)
	if x.Answer == nil || x.Answer.Text != answer || x.Next.Role != "FOR" || x.Turns[0].Note != "What is a city for?" || x.Turns[0].Written != 1 {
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
	x = end(2, `,"note":"I won"`)
	if x.Next.Role != "AGAINST" || x.Turns[1].Written != 3 || x.Turns[1].Note != "" {
		t.Errorf("after the first side: %+v", x)
	}
	say("REASON", thesis, "The air would be cleaner", "not_your_role")
	say("OBJECTION", thesis, "Shops would lose customers", "")
	var read struct {
		Claims []struct{ Text, Model string }
	}
	asModel(t, h, key, "GET", "/api/v1/llm/debates/"+d, "", 200, &read)
	who := map[string]string{}
	for _, c := range read.Claims {
		who[c.Text] = c.Model
	}
	if who[answer] != "Model X (modérateur)" || who["Shops would lose customers"] != "Model X (contre)" {
		t.Errorf("who wrote what: %v", who)
	}
	end(3, "")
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
	call(t, h, ana, "PUT", "/api/v1/debates/"+d+"/settings", `{"participants":"BOTH","conclude":"RUNNERS","reopen":"ANYONE","themes":"RUNNERS","repeats":"RULES","llm_gaps":["REASON"]}`, 200, nil)
	var all []exchangeView
	if call(t, h, "", "GET", exchanges, "", 200, &all); len(all) != 3 || all[0].EndReason != "STOPPED" || all[2].EndReason != "DONE" || len(all[2].Turns) != 6 {
		t.Errorf("exchanges: %+v", all)
	}
}
