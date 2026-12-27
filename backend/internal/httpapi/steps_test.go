package httpapi

import (
	"fmt"
	"slices"
	"testing"

	api "elenchi/internal/apigen"
)

type thesisView struct {
	ID, Text, First, Model string
	About                  []struct {
		Claim struct{ ID, Text string }
		Side  string
	}
	Steps []struct {
		Objection     objectionView
		Words         struct{ ID, Text string }
		Text, Granted string
	}
	Objections []objectionView
}

type objectionView struct {
	ID     string
	Claim  struct{ ID, Text string }
	Thesis string
	Step   int
	Model  string
}

// Two theses face each other: each answers the last objection of the other, and says itself again.
func TestThesesGoOnBySteps(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	const answer = "Cities should close to cars"
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Steps", "question": "Should cities close to cars?", "kind": "DELIBERATION",
		"participants": "MODELS", "answers": []string{answer}}), 201, &d)
	debate, model := "/api/v1/debates/"+d.ID, "/api/v1/llm/debates/"+d.ID
	var made struct {
		Exchange exchangeView
		Secret   string
	}
	call(t, h, ana, "POST", debate+"/exchanges", `{"model":"Model X","max_turns":12}`, 201, &made)
	key := made.Secret
	say := func(want int, m map[string]any) string {
		t.Helper()
		return asModel(t, h, key, "POST", model+"/proposals", js(m), want, nil)
	}
	step := func(want int, objection, text string, more map[string]string) string {
		t.Helper()
		if more == nil {
			more = map[string]string{}
		}
		return say(want, map[string]any{"kind": "REPLY", "target": objection, "text": text, "step": more})
	}
	turn := 0
	end := func() {
		t.Helper()
		turn++
		asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", fmt.Sprintf(`{"number":%d}`, turn), 200, nil)
	}
	type argumentView struct {
		Conclusion string
		Premises   []string
	}
	type debateView struct {
		Arguments  []argumentView
		Claims     []struct{ ID, Text, Former string }
		Objections []struct {
			ID   string
			From string `json:"from_claim"`
			To   string `json:"against_claim"`
		}
		Steps []struct{ Thesis, Objection, Words, Granted string }
		Gaps  []gapView
	}
	read := func() (v debateView) {
		t.Helper()
		asModel(t, h, key, "GET", model, "", 200, &v)
		return v
	}
	id := func(text string) string {
		t.Helper()
		for _, c := range read().Claims {
			if c.Text == text {
				return c.ID
			}
		}
		t.Fatalf("%q is not in the debate", text)
		return ""
	}
	objection := func(from, to string) string {
		t.Helper()
		for _, o := range read().Objections {
			if o.From == id(from) && o.To == id(to) {
				return o.ID
			}
		}
		t.Fatalf("%q does not object to %q", from, to)
		return ""
	}
	theses := func() (v []thesisView) {
		t.Helper()
		call(t, h, "", "GET", debate+"/theses", "", 200, &v)
		return v
	}
	standing := func(claim string) string {
		t.Helper()
		var v struct{ Statuses map[string]string }
		call(t, h, "", "GET", debate+"/standing", "", 200, &v)
		return v.Statuses[id(claim)]
	}

	const air, shops = "The air would be cleaner", "Shops would lose customers"
	end()
	say(201, map[string]any{"kind": "REASON", "target": made.Exchange.Answer.ID, "text": air})
	end()
	say(201, map[string]any{"kind": "OBJECTION", "target": id(air), "text": shops})
	say(201, map[string]any{"kind": "OBJECTION", "target": made.Exchange.Answer.ID, "text": "Many people need a car"})
	first := objection(shops, air)
	if code := step(403, first, "Pedestrians buy more", nil); code != "not_yours" {
		t.Errorf("a side goes on with the thesis of the other: %s", code)
	}
	if code := step(422, objection("Many people need a car", answer), "Most trips are short", nil); code != "not_a_thesis" {
		t.Errorf("an answer has steps: %s", code)
	}
	if code := say(400, map[string]any{"kind": "OBJECTION", "target": id(air), "text": "Wind matters more", "step": map[string]string{}}); code != "step_is_a_reply" {
		t.Errorf("an objection as a step: %s", code)
	}
	if v := theses(); len(v) != 0 {
		t.Errorf("threads without a step: %+v", v)
	}
	end()

	const limited = "The air would be cleaner where few people drive to shop"
	if code := step(409, first, "Pedestrians buy more", map[string]string{"thesis": shops}); code != "already_there" {
		t.Errorf("a thesis says what the other does: %s", code)
	}
	was := id(air)
	step(201, first, "Pedestrians buy more", map[string]string{"thesis": limited, "granted": "Some shops need cars"})
	if code := step(409, first, "Buses bring customers too", nil); code != "gap_closed" {
		t.Errorf("an objection answered twice: %s", code)
	}
	say(201, map[string]any{"kind": "REASON", "target": was, "text": "Oslo did it"}) // read before the step worded it again
	if v := read(); !slices.ContainsFunc(v.Arguments, func(a argumentView) bool { return a.Conclusion == id(limited) && a.Premises[0] == id("Oslo did it") }) {
		t.Errorf("what supports a thesis worded again: %+v", v.Arguments)
	}
	if a, s := standing(limited), standing(shops); a != "ACCEPTED" || s != "REJECTED" {
		t.Errorf("after the first step: %s, %s", a, s)
	}
	end()

	// The answer aims at the thesis, and not at what its step says.
	step(201, objection("Pedestrians buy more", shops), "They buy less at a time", nil)
	if a, s := standing(limited), standing(shops); a != "REJECTED" || s != "ACCEPTED" {
		t.Errorf("after the second: %s, %s", a, s)
	}
	last := objection("They buy less at a time", limited)
	v := read()
	if len(v.Steps) != 2 || v.Steps[0].Thesis != id(limited) || v.Steps[0].Objection != first || v.Steps[0].Granted != "Some shops need cars" || v.Steps[1].Words != id("They buy less at a time") {
		t.Errorf("the steps as models read them: %+v", v.Steps)
	}
	open := map[string]bool{}
	for _, g := range v.Gaps {
		if g.Kind == "REPLY" {
			open[g.Claim.ID] = true
		}
	}
	if len(open) != 2 || !open[id("Many people need a car")] || !open[id(shops)] { // the last words of the second thesis stand for it
		t.Errorf("what waits for a reply: %v", open)
	}

	threads := theses()
	if len(threads) != 4 {
		t.Fatalf("threads: %+v", threads)
	}
	a, s := threads[0], threads[1]
	if a.First != air || a.Text != limited || a.Model != "Model X (for)" || len(a.About) != 1 || a.About[0].Side != "FOR" || len(a.Steps) != 1 || len(a.Objections) != 1 {
		t.Fatalf("the first thesis: %+v", a)
	}
	if x := a.Steps[0]; x.Text != limited || x.Granted != "Some shops need cars" || x.Words.Text != "Pedestrians buy more" || x.Objection.ID != first || x.Objection.Thesis != s.ID || x.Objection.Step != 0 {
		t.Errorf("its step: %+v", x)
	}
	if o := a.Objections[0]; o.ID != last || o.Thesis != s.ID || o.Step != 1 || o.Claim.Text != "They buy less at a time" || o.Model != "Model X (against)" {
		t.Errorf("what it has to answer: %+v", o)
	}
	if s.First != shops || s.Text != shops || len(s.Steps) != 1 || s.Steps[0].Text != shops || s.Steps[0].Granted != "" || s.Steps[0].Objection.Thesis != a.ID || s.About[0].Side != "AGAINST" || s.About[0].Claim.ID != a.ID || len(s.Objections) != 0 {
		t.Errorf("the other thesis: %+v", s)
	}
}

// Each step says how it moved its thesis from the wording just before it.
func TestShiftsOfSteps(t *testing.T) {
	const first, limited = "Le péage urbain réduit le trafic du centre.", "Le péage urbain réduit le trafic du centre pourvu que les bus soient renforcés."
	steps := []api.ThesisStep{{Text: limited}, {Text: limited}, {Text: hiddenText(t.Context())}, {Text: limited}}
	if err := readShifts(t.Context(), []api.ThesisThread{{First: first, Steps: steps}}); err != nil {
		t.Fatal(err)
	}
	if s := steps[0].Shifts; s == nil || len(*s) != 1 || (*s)[0] != (api.ThesisShift{Kind: api.CONDITION, Words: "pourvu que les bus soient renforcés"}) {
		t.Errorf("a new condition: %+v", s)
	}
	for _, s := range steps[1:] {
		if s.Shifts != nil {
			t.Errorf("a thesis that did not move, or that is hidden: %+v", *s.Shifts)
		}
	}
}
