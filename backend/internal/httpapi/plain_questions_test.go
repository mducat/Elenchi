package httpapi

import (
	"fmt"
	"testing"
)

// Before the summary, and only then, the claims that readers are asked about are said in plain words, which they see with the text.
func TestSayPlainly(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	const answer, air, cleaner = "Cities should close to cars", "The air would be cleaner in the centre", "The centre would have cleaner air"
	const route = "/api/v1/llm/exchange/plain-questions"
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Plain", "question": "Should cities close to cars?", "kind": "DELIBERATION",
		"participants": "MODELS", "answers": []string{answer}}), 201, &d)
	debate := "/api/v1/debates/" + d.ID
	var as answersView
	call(t, h, ana, "GET", debate+"/answers", "", 200, &as)
	target := as.Answers[0].StatementID
	var made struct{ Secret string }
	call(t, h, ana, "POST", debate+"/exchanges", fmt.Sprintf(`{"model":"Model X","max_turns":6,"answer":%q}`, target), 201, &made)
	key := made.Secret
	type toSay struct {
		ID, Text  string
		Supports  *idOnly
		ObjectsTo *idOnly `json:"objects_to"`
	}
	waiting := func() (out []toSay) {
		t.Helper()
		asModel(t, h, key, "GET", route, "", 200, &out)
		return out
	}
	plain := func() string {
		t.Helper()
		var v struct {
			Next   *struct{ Claim string }
			Claims []struct{ ID, Text, Plain string }
		}
		call(t, h, ana, "GET", debate+"/own-view", "", 200, &v)
		for _, c := range v.Claims {
			if v.Next != nil && c.ID == v.Next.Claim {
				return c.Plain
			}
		}
		return "nothing asked"
	}
	turn := 0
	end := func() {
		t.Helper()
		turn++
		asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":%d}`, turn), 200, nil)
	}
	end()
	asModel(t, h, key, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]string{"kind": "REASON", "target": target, "text": air}), 201, nil)
	if got := waiting(); len(got) != 0 {
		t.Errorf("too soon: %+v", got)
	}
	var x struct{ Next *struct{ Last bool } }
	for end(); ; end() {
		if asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 200, &x); x.Next == nil {
			t.Fatal("it ended too soon")
		} else if x.Next.Last {
			break
		}
	}
	got := waiting() // the answer is in the words of a person: it stays as it is
	if len(got) != 1 || got[0].Text != air || got[0].Supports == nil || got[0].Supports.ID != target || got[0].ObjectsTo != nil {
		t.Fatalf("to say plainly: %+v", got)
	}
	asModel(t, h, key, "POST", route, js([]map[string]string{{"claim": target, "text": "No more cars"}, {"claim": got[0].ID, "text": " " + cleaner + "\n"}}), 204, nil)
	asModel(t, h, key, "POST", route, js([]map[string]string{{"claim": got[0].ID, "text": "Something else"}}), 204, nil)
	if left := waiting(); len(left) != 0 || plain() != cleaner {
		t.Errorf("said: %q, left %+v", plain(), left)
	}
	end()
	asModel(t, h, key, "GET", route, "", 409, nil)

	// Once it is open to people, other words of the claim have no plain ones yet.
	call(t, h, ana, "PUT", debate+"/settings", `{"participants":"BOTH","conclude":"RUNNERS","reopen":"ANYONE","themes":"RUNNERS","reword":"RUNNERS","repeats":"RULES","llm_gaps":[],"defining":false}`, 200, nil)
	call(t, h, ana, "POST", "/api/v1/statements/"+got[0].ID+"/revisions", js(map[string]string{"text": "The air would be healthier", "reason": "clearer"}), 201, nil)
	if p := plain(); p != "" {
		t.Errorf("reworded: %q", p)
	}
}
