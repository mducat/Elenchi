package httpapi

import (
	"fmt"
	"slices"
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

// Worded again, a reason says what it then takes for granted: the former assumption goes, unless an objection waits on it. What was
// found online of a claim is told with the answers, and changes no state.
func TestAssumptionsFollowTheirReason(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	const answer = "Cities should close to cars"
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Follow", "question": "Should cities close to cars?", "kind": "DELIBERATION",
		"participants": "MODELS", "answers": []string{answer}}), 201, &d)
	debate, model := "/api/v1/debates/"+d.ID, "/api/v1/llm/debates/"+d.ID
	var made struct{ Secret string }
	call(t, h, ana, "POST", debate+"/exchanges", `{"model":"Model X","max_turns":20}`, 201, &made)
	key := made.Secret
	type debateView struct {
		Claims     []struct{ ID, Text string }
		Arguments  []struct{ Premises, Assumes []string }
		Objections []struct {
			ID   string
			From string `json:"from_claim"`
		}
	}
	read := func() (v debateView, texts map[string]string) {
		t.Helper()
		asModel(t, h, key, "GET", model, "", 200, &v)
		texts = map[string]string{}
		for _, c := range v.Claims {
			texts[c.Text] = c.ID
		}
		return v, texts
	}
	say := func(m map[string]any) {
		t.Helper()
		asModel(t, h, key, "POST", model+"/proposals", js(m), 201, nil)
	}
	objection := func(text string) string {
		t.Helper()
		v, texts := read()
		for _, o := range v.Objections {
			if o.From == texts[text] {
				return o.ID
			}
		}
		t.Fatalf("no objection says %q", text)
		return ""
	}
	turn := 0
	to := func(role string) { // on to the next turn of that side
		t.Helper()
		var x struct{ Next struct{ Role string } }
		for first := true; first || x.Next.Role != role; first = false {
			turn++
			asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":%d}`, turn), 200, nil)
			asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 200, &x)
		}
	}
	// round has the other side object to a claim, then its author answer by a step.
	n := 0
	round := func(claim string, step map[string]any) {
		t.Helper()
		n++
		to("AGAINST")
		_, texts := read()
		say(map[string]any{"kind": "OBJECTION", "target": texts[claim], "text": fmt.Sprintf("Objection number %d", n)})
		to("FOR")
		say(map[string]any{"kind": "REPLY", "target": objection(fmt.Sprintf("Objection number %d", n)), "text": fmt.Sprintf("Answer number %d", n), "step": step})
	}
	assumes := func(want ...string) {
		t.Helper()
		v, texts := read()
		var ids []string
		for _, w := range want {
			ids = append(ids, texts[w])
		}
		if got := v.Arguments[0].Assumes; !slices.Equal(got, ids) {
			t.Errorf("it assumes %v, want %v (%v)", got, want, ids)
		}
	}
	to("FOR")
	say(map[string]any{"kind": "REASON", "target": func() string { _, x := read(); return x[answer] }(), "text": "Banks would lend", "assumes": "Owners can borrow"})
	round("Banks would lend", map[string]any{"thesis": "The state would lend"})
	assumes("Owners can borrow") // it did not say
	round("The state would lend", map[string]any{"thesis": "A tax would pay", "assumes": "Owners accept the tax"})
	assumes("Owners accept the tax")
	if _, texts := read(); texts["Owners can borrow"] != "" {
		t.Error("what nothing needs any more is still in the debate")
	}

	// Objected to, it stays until it is answered. What was looked up stays in the debate, to be read.
	asModel(t, h, key, "POST", "/api/v1/llm/exchange/checks", js(map[string]any{"before": turn + 1, "checks": []map[string]string{{"claim": func() string { _, x := read(); return x["Owners accept the tax"] }(),
		"fact": "Owners accepted a tax", "verdict": "CONTRADICTED", "finding": "They voted against it", "url": "https://example.org/tax", "source": "A page"}}}), 200, nil)
	var support struct {
		Answers []struct{ Standing string }
		Checks  []struct {
			Verdict string
			Claim   struct{ Text string }
		}
	}
	call(t, h, ana, "GET", debate+"/support", "", 200, &support)
	if len(support.Checks) != 1 || support.Checks[0].Claim.Text != "Owners accept the tax" || support.Answers[0].Standing != "ACCEPTED" {
		t.Errorf("support = %+v", support)
	}
	to("AGAINST")
	_, texts := read()
	say(map[string]any{"kind": "OBJECTION", "target": texts["Owners accept the tax"], "text": "They would refuse"})
	say(map[string]any{"kind": "OBJECTION", "target": texts["A tax would pay"], "text": "It would not suffice"})
	to("FOR")
	say(map[string]any{"kind": "REPLY", "target": objection("It would not suffice"), "text": "It would for the poorest", "step": map[string]any{"thesis": "A tax would pay for the poorest", "assumes": ""}})
	assumes("Owners accept the tax")
	say(map[string]any{"kind": "REPLY", "target": objection("They would refuse"), "text": "Not a small one", "step": map[string]any{}})
	round("A tax would pay for the poorest", map[string]any{"thesis": "A tax would pay for some", "assumes": ""})
	assumes()
	if _, texts := read(); texts["Owners accept the tax"] == "" {
		t.Error("what was objected to and looked up left the debate")
	}

	// Replaced while an objection waits, it leaves the reason once its author answers, and stays in the debate.
	round("A tax would pay for some", map[string]any{"thesis": "A tax would pay for many", "assumes": "Few would leave"})
	to("AGAINST")
	_, texts = read()
	say(map[string]any{"kind": "OBJECTION", "target": texts["Few would leave"], "text": "Many left before"})
	say(map[string]any{"kind": "OBJECTION", "target": texts["Few would leave"], "text": "Some would hide"})
	say(map[string]any{"kind": "OBJECTION", "target": texts["A tax would pay for many"], "text": "Not in poor towns"})
	to("FOR")
	say(map[string]any{"kind": "REPLY", "target": objection("Not in poor towns"), "text": "The state would share", "step": map[string]any{"thesis": "A shared tax would pay for many", "assumes": "Those who leave would still pay"}})
	assumes("Few would leave", "Those who leave would still pay")
	say(map[string]any{"kind": "REPLY", "target": objection("Many left before"), "text": "The law has changed", "step": map[string]any{"granted": "Some did leave"}})
	assumes("Few would leave", "Those who leave would still pay") // an objection still waits
	say(map[string]any{"kind": "REPLY", "target": objection("Some would hide"), "text": "Houses cannot hide", "step": map[string]any{}})
	assumes("Those who leave would still pay")
	if _, texts := read(); texts["Few would leave"] == "" {
		t.Error("what was argued about left the debate with the reason that needed it")
	}
}
