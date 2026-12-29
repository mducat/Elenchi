package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"elenchi/internal/calc"
)

type calculating struct {
	campsView
	Calculated    bool
	NotCalculated string                       `json:"not_calculated"`
	Step          *struct{ Step, Camp string } `json:"calculation_step"`
}

// step gives what comes next for the calculation, as in "VERSION A".
func (x calculating) step() string {
	if x.Step == nil {
		return ""
	}
	return x.Step.Step + " " + x.Step.Camp
}

// The agents write the calculation once each camp has argued, criticise it before the last words, and reply.
func TestAgentsCalculate(t *testing.T) {
	h := devServer(t)
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	raw, err := os.ReadFile("../calc/testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var trial struct {
		Model    calc.Model
		Versions []struct {
			Answer, Reading string
			Changes         []calc.Change
		}
	}
	if err := json.Unmarshal(raw, &trial); err != nil {
		t.Fatal(err)
	}
	type obj = map[string]any
	type exchange struct {
		debate, key string
		x           calculating
	}
	start := func(turns int, settings string) *exchange {
		t.Helper()
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(obj{"title": "Médecins", "question": "Comment trouver un médecin ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS"}), 201, &d)
		if settings != "" {
			call(t, h, ana, "PUT", "/api/v1/debates/"+d.ID+"/settings", `{"participants":"MODELS","conclude":"RUNNERS","reopen":"ANYONE","themes":"RUNNERS","reword":"RUNNERS","repeats":"RULES","llm_gaps":["ANSWER","REASON","OBJECTION","REPLY"],"defining":false`+settings+`}`, 200, nil)
		}
		var made struct {
			Exchange calculating
			Secret   string
		}
		call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/exchanges", js(obj{"model": "Model X", "max_turns": turns, "camps": true}), 201, &made)
		return &exchange{"/api/v1/debates/" + d.ID, made.Secret, made.Exchange}
	}
	end := func(e *exchange, more obj) {
		t.Helper()
		if more == nil {
			more = obj{}
		}
		more["number"] = len(e.x.Turns) + 1
		for _, c := range e.x.Camps {
			if c.Name == e.x.Next.Camp { // it argues: otherwise the exchange ends
				asModel(t, h, e.key, "POST", "/api/v1/llm"+strings.TrimPrefix(e.debate, "/api/v1")+"/proposals", js(obj{"kind": "REASON", "target": c.Answer.ID, "text": fmt.Sprintf("Raison %d", len(e.x.Turns))}), 201, nil)
			}
		}
		e.x = calculating{}
		asModel(t, h, e.key, "POST", "/api/v1/llm/exchange/turns", js(more), 200, &e.x)
	}
	camps := obj{"camps": []obj{{"name": "Nombre", "text": "Il faut former plus de médecins"}, {"name": "Partage", "text": "Il faut partager les tâches"}}}
	write := func(e *exchange, body obj, want string) *float64 {
		t.Helper()
		code := map[string]int{"": 200, "not_this_step": 409, "invalid_calculation": 422, "own_version": 400, "nothing_written": 400, "not_yours": 403, "not_a_target": 400, "invalid_request": 400, "invalid_not_applied": 400, "invalid_keeps": 400, "not_looked_up": 400}[want]
		var out struct {
			Exchange calculating
			Result   *float64
		}
		if got := asModel(t, h, e.key, "POST", "/api/v1/llm/exchange/calculation", js(body), code, &out); got != want {
			t.Errorf("%v: %q, want %q", body["step"], got, want)
		}
		if want == "" {
			e.x = out.Exchange
		}
		return out.Result
	}
	at := func(e *exchange, want string) {
		t.Helper()
		if got := e.x.step(); got != want {
			t.Fatalf("after %d turns: step %q, want %q", len(e.x.Turns), got, want)
		}
	}

	e := start(12, "")
	end(e, camps)
	end(e, nil)
	at(e, "") // the second camp has yet to argue
	write(e, obj{"step": "SHARED", "shared": trial.Model}, "not_this_step")
	end(e, nil)
	at(e, "SHARED ")
	write(e, obj{"step": "VERSION", "camp": "Nombre", "done": true}, "not_this_step")
	write(e, obj{"step": "SHARED"}, "nothing_written")
	broken := trial.Model
	broken.Lines = []calc.Line{}
	write(e, obj{"step": "SHARED", "shared": broken}, "invalid_calculation")
	first := write(e, obj{"step": "SHARED", "shared": trial.Model, "trial": true}, "")
	if at(e, "SHARED "); first == nil || e.x.Calculated {
		t.Fatalf("a trial: %v, %+v", first, e.x)
	}
	write(e, obj{"step": "SHARED", "shared": trial.Model}, "")
	at(e, "SOURCE ")
	look := func(change obj) obj { return obj{"step": "SOURCE", "update": obj{"changes": []obj{change}}} }
	write(e, look(obj{"op": "set", "part": "line", "id": trial.Model.Lines[0].ID, "formula": "1"}), "not_looked_up")
	write(e, look(obj{"op": "set", "part": "value", "id": trial.Model.Values[1].ID, "kind": "decision"}), "not_looked_up")
	write(e, look(obj{"op": "set", "part": "value", "id": trial.Model.Values[1].ID, "sought": true}), "")
	write(e, obj{"step": "SOURCE", "done": true}, "")
	at(e, "VERSION Nombre")
	if !e.x.Calculated {
		t.Error("it has a calculation")
	}
	version := func(n int) obj {
		v := trial.Versions[n]
		return obj{"name": "ignored", "answer": v.Answer, "reading": v.Reading, "changes": v.Changes}
	}
	with := slices.IndexFunc(trial.Versions, func(v struct {
		Answer, Reading string
		Changes         []calc.Change
	}) bool {
		return len(v.Changes) > 0
	})
	write(e, obj{"step": "VERSION", "camp": "Nombre", "version": version(with)}, "")
	at(e, "VERSION Partage")
	write(e, obj{"step": "VERSION", "camp": "Partage", "done": true, "note": "Rien à changer"}, "")
	at(e, "") // until the last words

	// A visitor criticises what all share meanwhile.
	var seen calculationSeen
	call(t, h, ben, "GET", e.debate+"/calculation", "", 200, &seen)
	if !seen.Shared.Values[1].Sought || !seen.First.Values[1].Sought || seen.Shared.Values[0].Sought {
		t.Errorf("what was looked up: %+v, %+v", seen.Shared.Values[:2], seen.First.Values[:2])
	}
	if len(seen.Versions) != 1 || seen.Versions[0].Name != "Nombre" {
		t.Fatalf("versions: %+v", seen.Versions)
	}
	nombre := seen.Versions[0].ID
	value := trial.Model.Values[0]
	call(t, h, ben, "POST", e.debate+"/calculation/critiques", js(obj{"kind": "VALUE", "target": value.ID, "text": "Ce chiffre est vieux"}), 200, nil)

	for e.x.step() == "" && e.x.Next != nil {
		end(e, nil)
	}
	at(e, "CRITIQUE Nombre")
	if e.x.Next == nil {
		t.Fatal("critiques come before the last words")
	}
	write(e, obj{"step": "CRITIQUE", "camp": "Nombre", "critique": obj{"version_id": nombre, "kind": "OMISSION", "text": "Contre moi"}}, "own_version")
	write(e, obj{"step": "CRITIQUE", "camp": "Nombre", "done": true}, "")
	at(e, "CRITIQUE Partage")
	write(e, obj{"step": "CRITIQUE", "camp": "Partage", "critique": obj{"version_id": nombre, "kind": "VALUE", "target": "nowhere", "text": "Rien"}}, "not_a_target")
	write(e, obj{"step": "CRITIQUE", "camp": "Partage", "critique": obj{"version_id": nombre, "kind": "OMISSION", "text": "Former prend dix ans"}}, "")
	at(e, "CRITIQUE Partage") // until it is done
	write(e, obj{"step": "CRITIQUE", "camp": "Partage", "done": true}, "")
	at(e, "REPLY ")
	call(t, h, ben, "GET", e.debate+"/calculation", "", 200, &seen)
	reply := func() obj { return obj{"verdict": "REFUSE", "text": "Il est de cette année"} }
	write(e, obj{"step": "REPLY", "critique_id": seen.Critiques[1].ID, "reply": reply()}, "not_yours")
	write(e, obj{"step": "REPLY", "critique_id": seen.Critiques[0].ID, "reply": reply(), "done": true}, "")
	at(e, "REPLY Nombre")
	lost := obj{"verdict": "ACCEPT", "text": "Oui, dix ans", "not_applied": true, "changes": []obj{{"op": "set", "part": "value", "id": value.ID, "value": 1}}}
	write(e, obj{"step": "REPLY", "camp": "Nombre", "critique_id": seen.Critiques[1].ID, "reply": lost}, "invalid_not_applied")
	delete(lost, "changes") // what it agrees to is kept, and whoever runs the debate can still answer
	write(e, obj{"step": "REPLY", "camp": "Nombre", "critique_id": seen.Critiques[1].ID, "reply": lost, "done": true}, "")
	call(t, h, ana, "GET", e.debate+"/calculation", "", 200, &seen)
	if k := seen.Critiques[1]; k.Reply == nil || !k.Reply.NotApplied || !k.CanReply || seen.Critiques[0].CanReply {
		t.Errorf("a correction that could not be written: %+v", seen.Critiques)
	}
	answer := e.debate + "/calculation/critiques/" + seen.Critiques[1].ID + "/reply"
	call(t, h, ana, "POST", answer, js(obj{"verdict": "ACCEPT", "text": "", "not_applied": true}), 400, nil)
	call(t, h, ana, "POST", answer, js(reply()), 200, nil)
	seen = calculationSeen{}
	at(e, "READING Nombre") // the other camp has no version
	call(t, h, ben, "POST", e.debate+"/calculation/critiques", js(obj{"kind": "OMISSION", "text": "Et les remplaçants ?"}), 200, nil)
	at(e, "READING Nombre")
	write(e, obj{"step": "READING", "camp": "Nombre", "conclusion": obj{"answer": "  ", "reading": "Rien"}}, "invalid_request")
	write(e, obj{"step": "READING", "camp": "Nombre", "conclusion": obj{"answer": "Former plus, sans tout combler", "reading": "Cela arrive tard"}, "done": true}, "")
	at(e, "")
	call(t, h, ben, "GET", e.debate+"/calculation", "", 200, &seen)
	if v := seen.Versions[0]; v.Answer != "Former plus, sans tout combler" || v.FirstAnswer != trial.Versions[with].Answer || v.Reading != "Cela arrive tard" {
		t.Errorf("what is left of its answer: %+v", v)
	}
	if k := seen.Critiques; len(k) != 3 || k[2].Reply != nil || k[0].Reply == nil || k[1].Reply == nil || k[1].Reply.Verdict != "REFUSE" || k[1].Reply.NotApplied || k[1].CanReply {
		t.Errorf("replies: %+v", k)
	}
	var worked struct {
		Worked []struct {
			VersionID string `json:"version_id"`
			Result    float64
			Weights   []calc.Weight
		}
	}
	asModel(t, h, e.key, "GET", "/api/v1/llm/exchange/calculation", "", 200, &worked)
	if w := worked.Worked; len(w) != 2 || w[0].Result != *first || w[1].VersionID != nombre || len(w[1].Weights) == 0 {
		t.Errorf("worked out: %+v", w)
	}

	// What is corrected for everybody has to reach a version that nobody criticised, where it had put its own.
	e = start(8, "")
	end(e, camps)
	end(e, nil)
	end(e, nil)
	write(e, obj{"step": "SHARED", "shared": trial.Model}, "")
	write(e, obj{"step": "SOURCE", "done": true}, "")
	write(e, obj{"step": "VERSION", "camp": "Nombre", "version": version(with)}, "")
	write(e, obj{"step": "VERSION", "camp": "Partage", "version": version(with)}, "")
	for e.x.step() == "" && e.x.Next != nil {
		end(e, nil)
	}
	own := func(v int, id string) string {
		seen = calculationSeen{}
		call(t, h, ben, "GET", e.debate+"/calculation", "", 200, &seen)
		for _, c := range seen.Versions[v].Changes {
			if c.ID == id && c.Formula != nil {
				return *c.Formula
			}
		}
		return ""
	}
	i := slices.IndexFunc(trial.Model.Lines, func(l calc.Line) bool { return own(0, l.ID) != "" })
	line := trial.Model.Lines[i]
	corrected := func(formula, note string) []obj {
		return []obj{{"op": "set", "part": "line", "id": line.ID, "formula": "0.9 * (" + formula + ")"}, {"op": "set", "part": "value", "id": value.ID, "note": note}}
	}
	write(e, obj{"step": "CRITIQUE", "camp": "Nombre", "critique": obj{"kind": "CALCULATION", "target": line.ID, "text": "Trop haut", "changes": corrected(line.Formula, "")}, "done": true}, "")
	write(e, obj{"step": "CRITIQUE", "camp": "Partage", "done": true}, "")
	at(e, "REPLY ")
	seen = calculationSeen{}
	call(t, h, ben, "GET", e.debate+"/calculation", "", 200, &seen)
	write(e, obj{"step": "REPLY", "critique_id": seen.Critiques[0].ID, "reply": obj{"verdict": "ACCEPT", "text": "Oui", "changes": corrected(line.Formula, "Relu")}, "done": true}, "")
	at(e, "UPDATE Nombre")
	mine := own(0, line.ID)
	for _, v := range seen.Versions {
		if len(v.Behind) != 1 || v.Behind[0].ID != line.ID || v.Behind[0].Why != "" {
			t.Errorf("behind: %+v", v.Behind)
		}
	}
	write(e, obj{"step": "UPDATE", "camp": "Nombre", "update": obj{"keeps": []obj{{"id": value.ID, "why": "Je le garde"}}}}, "invalid_keeps")
	write(e, obj{"step": "UPDATE", "camp": "Nombre", "update": obj{"changes": corrected(mine, "")[:1]}, "done": true}, "")
	at(e, "UPDATE Partage")
	write(e, obj{"step": "UPDATE", "camp": "Partage", "update": obj{"keeps": []obj{{"id": line.ID, "why": "Le mien le compte déjà"}}}}, "")
	at(e, "READING Nombre") // it said why
	seen = calculationSeen{}
	call(t, h, ben, "GET", e.debate+"/calculation", "", 200, &seen)
	if a, b := seen.Versions[0], seen.Versions[1]; len(a.Behind) != 0 || len(b.Behind) != 1 || b.Behind[0].Why != "Le mien le compte déjà" {
		t.Errorf("after the update: %+v, %+v", a.Behind, b.Behind)
	}

	// A question that does not suit it, a debate that wants none, and a camp that a person holds.
	e = start(8, "")
	end(e, camps)
	end(e, nil)
	end(e, nil)
	write(e, obj{"step": "SHARED", "done": true, "note": "Rien ne se compte ici"}, "")
	if at(e, ""); e.x.NotCalculated != "Rien ne se compte ici" || e.x.Calculated {
		t.Errorf("no calculation: %+v", e.x)
	}
	e = start(8, `,"calculation":false`)
	end(e, camps)
	end(e, nil)
	end(e, nil)
	at(e, "")
	asModel(t, h, e.key, "GET", "/api/v1/llm/exchange/calculation", "", 404, nil)
}
