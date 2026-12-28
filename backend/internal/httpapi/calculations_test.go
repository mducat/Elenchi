package httpapi

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"elenchi/internal/calc"
)

type calculationSeen struct {
	Shared, First *calc.Model
	Author, Model string
	CanWrite      bool `json:"can_write"`
	CanAdd        bool `json:"can_add"`
	CanCriticize  bool `json:"can_criticize"`
	CanDelete     bool `json:"can_delete"`
	Versions      []struct {
		ID, Name, Author, Answer, Reading string
		FirstAnswer                       string `json:"first_answer"`
		Changes                           []calc.Change
		FirstChanges                      []calc.Change `json:"first_changes"`
		Behind                            []struct{ ID, Why string }
		CanReply                          bool `json:"can_reply"`
		CanDelete                         bool `json:"can_delete"`
	}
	Critiques []struct {
		ID, Kind, Target, Text, Author string
		VersionID                      string `json:"version_id"`
		Was, Would                     *float64
		CanReply                       bool `json:"can_reply"`
		CanDelete                      bool `json:"can_delete"`
		Reply                          *struct {
			Verdict, Text, Author string
			Changes               []calc.Change
			NotApplied            bool `json:"not_applied"`
		}
	}
}

// valueIn reads a value of a calculation.
func valueIn(m *calc.Model, id string) float64 {
	for _, v := range m.Values {
		if v.ID == id {
			return v.Value
		}
	}
	return math.NaN()
}

func TestCalculations(t *testing.T) {
	h := devServer(t)
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	raw, err := os.ReadFile("../calc/testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var trial struct {
		Model    calc.Model
		Versions []struct {
			Name, Answer, Reading string
			Changes               []calc.Change
		}
	}
	if err := json.Unmarshal(raw, &trial); err != nil {
		t.Fatal(err)
	}
	type obj = map[string]any
	debate := func(who string, more obj) string {
		var d idOnly
		body := obj{"title": "Médecins", "question": "Comment trouver un médecin ?", "kind": "DELIBERATION", "language": "fr"}
		for k, v := range more {
			body[k] = v
		}
		call(t, h, who, "POST", "/api/v1/debates", js(body), 201, &d)
		return "/api/v1/debates/" + d.ID + "/calculation"
	}
	refuse := func(who, method, path string, body any, want int, code string) {
		t.Helper()
		if got, c := status(t, h, who, method, path, js(body)); got != want || c != code {
			t.Errorf("%s %s: %d %s, want %d %s", method, path, got, c, want, code)
		}
	}
	at := debate(ana, nil)
	read := func(who, method, path string, body any) (c calculationSeen) {
		t.Helper()
		text := ""
		if body != nil {
			text = js(body)
		}
		call(t, h, who, method, path, text, 200, &c)
		return c
	}
	if c := read(ben, "GET", at, nil); c.Shared != nil || !c.CanWrite || c.CanAdd || c.CanCriticize || c.CanDelete {
		t.Errorf("before any calculation: %+v", c)
	}
	camp := trial.Versions[3]
	version := obj{"name": "Nombre", "answer": camp.Answer, "reading": camp.Reading, "changes": camp.Changes}
	refuse(ben, "POST", at+"/versions", version, 404, "not_found")
	broken := trial.Model
	broken.Lines = append([]calc.Line{}, broken.Lines...)
	broken.Lines[0].Formula = "exec(1)"
	refuse(ana, "POST", at, broken, 422, "invalid_calculation")

	if c := read(ana, "POST", at, trial.Model); len(c.Shared.Values) != len(trial.Model.Values) || c.Author != ana || !c.CanWrite || !c.CanAdd || !c.CanCriticize {
		t.Errorf("written: %+v", c)
	}
	refuse(ben, "POST", at, trial.Model, 409, "calculation_exists")
	read(ana, "POST", at, trial.Model) // again, while nothing hangs on it
	c := read(ben, "POST", at+"/versions", version)
	refuse(cleo, "POST", at+"/versions", version, 409, "name_taken")
	refuse(cleo, "POST", at+"/versions", obj{"name": "Autre", "answer": "Rien", "changes": []obj{{"op": "remove", "id": "adultes_depart"}}}, 422, "invalid_calculation")
	refuse(ana, "POST", at, trial.Model, 409, "calculation_exists")
	nombre := c.Versions[0].ID

	// A visitor criticises: what its changes would do is worked out, and nothing changes yet.
	k := obj{"version_id": nombre, "kind": "VALUE", "target": "gain_assistant", "text": "Trop haut", "changes": []obj{{"op": "set", "part": "value", "id": "gain_assistant", "value": 0}}}
	refuse(cleo, "POST", at+"/critiques", obj{"kind": "VALUE", "text": "Trop haut"}, 400, "target_required")
	refuse(cleo, "POST", at+"/critiques", obj{"kind": "VALUE", "text": "Trop haut", "target": "gain_assistant"}, 400, "not_a_target") // only the version has it
	refuse(cleo, "POST", at+"/critiques", obj{"kind": "OMISSION", "text": "Trop haut", "url": "javascript:alert(1)"}, 400, "invalid_url")
	c = read(cleo, "POST", at+"/critiques", k)
	got := c.Critiques[0]
	if got.Was == nil || math.Abs(*got.Was-2.5555658810507156) > 1e-9 || *got.Would <= *got.Was || got.CanReply || !got.CanDelete || len(c.Versions[0].Changes) != len(camp.Changes) {
		t.Errorf("criticised: %+v", got)
	}
	reply := at + "/critiques/" + got.ID + "/reply"
	refuse(ana, "POST", reply, obj{"verdict": "ACCEPT", "text": ""}, 403, "not_yours") // a person wrote it
	refuse(ben, "POST", reply, obj{"verdict": "REFUSE", "text": ""}, 400, "text_required")
	refuse(ben, "POST", reply, obj{"verdict": "REFUSE", "text": "Non", "changes": k["changes"]}, 400, "refused_changes")
	c = read(ben, "POST", reply, obj{"verdict": "PARTLY", "text": "À moitié", "changes": []obj{{"op": "set", "part": "value", "id": "gain_assistant", "value": 0.05}}})
	if v := c.Versions[0]; len(v.Changes) != len(camp.Changes)+1 || len(v.FirstChanges) != len(camp.Changes) || c.Critiques[0].Reply.Verdict != "PARTLY" || c.Critiques[0].CanReply {
		t.Errorf("answered: %+v %+v", v, c.Critiques[0])
	}
	refuse(ben, "POST", reply, obj{"verdict": "ACCEPT", "text": ""}, 409, "answered")
	refuse(cleo, "DELETE", at+"/critiques/"+got.ID, nil, 403, "cannot_delete")

	// What all share is corrected for everybody, unless it breaks a version.
	c = read(ben, "POST", at+"/critiques", obj{"kind": "CALCULATION", "target": "sans_acces", "text": "Une ligne inutile"})
	shared := at + "/critiques/" + c.Critiques[1].ID + "/reply"
	refuse(ben, "POST", shared, obj{"verdict": "ACCEPT", "text": ""}, 403, "not_yours")
	refuse(ana, "POST", shared, obj{"verdict": "ACCEPT", "text": "", "changes": []obj{{"op": "add", "part": "value", "id": "gain_assistant", "name": "Gain", "unit": "part", "kind": "decision", "value": 0}}}, 409, "breaks_version")
	c = read(ana, "POST", shared, obj{"verdict": "ACCEPT", "text": "", "changes": []obj{{"op": "set", "part": "value", "id": "hausse_adultes", "value": 0.004}}})
	if now, first := valueIn(c.Shared, "hausse_adultes"), valueIn(c.First, "hausse_adultes"); now != 0.004 || first != 0.003 {
		t.Errorf("corrected for all: %v, first %v", now, first)
	}

	// Who leaves takes what they wrote along; what others built on stays.
	call(t, h, cleo, "DELETE", "/api/v1/users/me", "", 202, nil)
	if c = read(ben, "GET", at, nil); len(c.Critiques) != 1 {
		t.Errorf("%d critiques left", len(c.Critiques))
	}
	refuse(ben, "DELETE", at, nil, 403, "cannot_delete")
	call(t, h, ben, "DELETE", at+"/versions/"+nombre, "", 204, nil)
	call(t, h, ana, "DELETE", at, "", 204, nil)

	// Where only models argue, visitors criticise all the same, and only whoever runs the debate gives it a calculation.
	at = debate(ana, obj{"participants": "MODELS"})
	refuse(ben, "POST", at, trial.Model, 403, "models_only")
	read(ana, "POST", at, trial.Model)
	refuse(ben, "POST", at+"/versions", version, 403, "models_only")
	if c = read(ben, "POST", at+"/critiques", obj{"kind": "OMISSION", "text": "Les infirmiers manquent"}); len(c.Critiques) != 1 || c.CanAdd || c.CanWrite || !c.Critiques[0].CanDelete {
		t.Errorf("in a debate of models: %+v", c)
	}
	refuse("", "POST", at+"/critiques", obj{"kind": "OMISSION", "text": "Anonyme"}, 401, "unauthenticated")
	var out struct {
		Texts []struct{ Kind, Text string }
	}
	call(t, h, ben, "GET", "/api/v1/users/me/export", "", 200, &out)
	if !strings.Contains(js(out), "Les infirmiers manquent") {
		t.Errorf("not exported: %+v", out)
	}
}
