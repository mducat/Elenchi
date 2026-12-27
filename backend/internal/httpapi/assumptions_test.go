package httpapi

import (
	"fmt"
	"testing"
)

// What a reason takes for granted counts as a premise: refuting it brings the reason down. And a moderator says whether
// two answers can both be right.
func TestAssumptionsAndExclusions(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	const answer, other = "Cities should close to cars", "Cities should build more roads"
	const air, wind = "The air would be cleaner", "Cars cause most of the pollution"
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Unsaid", "question": "Should cities close to cars?", "kind": "DELIBERATION",
		"participants": "MODELS", "answers": []string{answer, other}}), 201, &d)
	debate, model := "/api/v1/debates/"+d.ID, "/api/v1/llm/debates/"+d.ID
	type claimView struct{ ID, Text, Model string }
	type debateView struct {
		Claims    []claimView
		Arguments []struct {
			Conclusion        string
			Premises, Assumes []string
		}
	}
	id := func(text string) (found claimView) {
		t.Helper()
		var v debateView
		call(t, h, ana, "GET", debate+"/statements", "", 200, &v.Claims)
		for _, c := range v.Claims {
			if c.Text == text {
				found = c
			}
		}
		return found
	}
	var made struct {
		Exchange struct{ ID string }
		Secret   string
	}
	call(t, h, ana, "POST", debate+"/exchanges", fmt.Sprintf(`{"model":"Model X","max_turns":6,"answer":%q}`, id(answer).ID), 201, &made)
	key := made.Secret
	say := func(want int, m map[string]any) string {
		t.Helper()
		return asModel(t, h, key, "POST", model+"/proposals", js(m), want, nil)
	}
	turn := 0
	end := func(want int, more string) string {
		t.Helper()
		if want == 200 {
			turn++
		}
		n := turn
		if want != 200 {
			n++
		}
		return asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":%d%s}`, n, more), want, nil)
	}
	end(200, "")

	if got := say(400, map[string]any{"kind": "OBJECTION", "target": id(other).ID, "text": "Roads bring cars", "assumes": wind}); got != "reason_assumes" {
		t.Errorf("an objection that assumes: %s", got)
	}
	if got := say(422, map[string]any{"kind": "REASON", "target": id(answer).ID, "text": air, "assumes": answer}); got != "assumes_itself" {
		t.Errorf("a circle: %s", got)
	}
	if id(air).ID != "" {
		t.Error("a refused reason was kept")
	}
	reason := map[string]any{"kind": "REASON", "target": id(answer).ID, "text": air, "assumes": wind}
	say(201, reason)
	delete(reason, "assumes")
	if got := say(409, reason); got != "already_there" {
		t.Errorf("the same reason again: %s", got)
	}
	var v debateView
	asModel(t, h, key, "GET", model, "", 200, &v)
	if len(v.Arguments) != 1 || len(v.Arguments[0].Premises) != 1 || v.Arguments[0].Premises[0] != id(air).ID || len(v.Arguments[0].Assumes) != 1 || v.Arguments[0].Assumes[0] != id(wind).ID {
		t.Errorf("arguments = %+v", v.Arguments)
	}
	for _, c := range v.Claims {
		if (c.Text == air || c.Text == wind) && c.Model != "Model X (for)" {
			t.Errorf("%s was written by %q", c.Text, c.Model)
		}
	}

	type supportView struct {
		Answers []struct {
			ID       string `json:"statement_id"`
			Standing string
			Pivots   [][]string
			Links    []struct {
				From, To string
				Assumed  bool
			}
		}
		Relations []struct {
			First, Second, Reason, Model string
			Exclusive                    bool
		}
	}
	support := func() (v supportView) {
		t.Helper()
		call(t, h, ana, "GET", debate+"/support", "", 200, &v)
		return v
	}
	got := support().Answers[0]
	if got.Standing != "ACCEPTED" || len(got.Pivots) != 2 || len(got.Links) != 2 || got.Links[0].Assumed || got.Links[1].From != id(wind).ID || !got.Links[1].Assumed {
		t.Errorf("support = %+v", got)
	}
	var written []struct {
		Turns []struct{ Written int }
	}
	end(200, "")
	call(t, h, ana, "GET", debate+"/exchanges", "", 200, &written)
	if n := written[0].Turns[1].Written; n != 1 {
		t.Errorf("%d claims written, the reason alone counts", n)
	}

	// Refuted, it no longer backs anything.
	say(201, map[string]any{"kind": "OBJECTION", "target": id(wind).ID, "text": "Heating causes most of it"})
	if got := support().Answers[0]; got.Standing == "ACCEPTED" || len(got.Pivots) != 1 {
		t.Errorf("once what it rests on is refuted: %+v", got)
	}
	end(200, "")

	// Its author answers by a step, as for any claim of theirs. The threads tell it with the reason that needs it.
	var objections struct{ Objections []struct{ ID string } }
	asModel(t, h, key, "GET", model, "", 200, &objections)
	say(201, map[string]any{"kind": "REPLY", "target": objections.Objections[0].ID, "text": "Not in the centre", "step": map[string]string{"thesis": "Cars cause most of the pollution of the centre"}})
	if got := support().Answers[0]; got.Standing != "ACCEPTED" || len(got.Links) < 2 || !got.Links[1].Assumed {
		t.Errorf("once it is worded again: %+v", got)
	}
	var theses []struct {
		First string
		About []struct {
			Claim   struct{ Text string }
			Assumed bool
		}
		Steps []struct{ Text string }
	}
	call(t, h, ana, "GET", debate+"/theses", "", 200, &theses)
	told := false
	for _, x := range theses {
		if x.First == wind {
			told = len(x.Steps) == 1 && len(x.About) == 1 && x.About[0].Claim.Text == air && x.About[0].Assumed
		}
	}
	if !told {
		t.Errorf("theses = %+v", theses)
	}
	var x struct {
		Next *struct {
			Number int
			Last   bool
		}
	}
	for {
		asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 200, &x)
		if x.Next == nil {
			t.Fatal("it ended too soon")
		}
		if x.Next.Last {
			break
		}
		end(200, "")
	}

	pair := func(first, second string, exclusive bool, reason string) string {
		return `,"note":"Sums up","exclusions":` + js([]map[string]any{{"first": first, "second": second, "exclusive": exclusive, "reason": reason}})
	}
	for _, second := range []string{id(answer).ID, id(air).ID} {
		if got := end(400, pair(id(answer).ID, second, true, "They clash")); got != "not_answers" {
			t.Errorf("about %s: %s", second, got)
		}
	}
	end(200, pair(id(other).ID, id(answer).ID, true, "One cannot do both"))
	r := support().Relations
	if len(r) != 1 || !r[0].Exclusive || r[0].Reason != "One cannot do both" || r[0].Model != "Model X" {
		t.Errorf("relations = %+v", r)
	}
}
