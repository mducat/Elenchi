package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

type positionView struct {
	StartingPoints []struct{ ID, Text string } `json:"starting_points"`
	Oppositions    []struct {
		ConflictIDs    []string `json:"conflict_ids"`
		Claim, Against struct{ ID, Text string }
		ArgumentID     string `json:"argument_id"`
		Pending        bool
		Reconciled     bool
	}
	Groups []struct {
		Claims []string
		Named  *struct {
			ID, Name       string
			Shown          bool
			Added, Missing []struct{ Text string }
		}
	}
	FormerSets []struct{ ID, Name string } `json:"former_sets"`
	Complete   bool
	Others     int
}

func positionOf(t *testing.T, h http.Handler, user, debate string) (out positionView) {
	t.Helper()
	call(t, h, user, "GET", "/api/v1/debates/"+debate+"/position", "", 200, &out)
	return out
}

// say reads the groups by the texts of their claims, with their names.
func (p positionView) say() string {
	text := map[string]string{}
	for _, c := range p.StartingPoints {
		text[c.ID] = c.Text
	}
	var out []string
	for _, g := range p.Groups {
		var in []string
		for _, c := range g.Claims {
			in = append(in, text[c])
		}
		s := strings.Join(in, "+")
		if g.Named != nil {
			s = g.Named.Name + ": " + s
		}
		out = append(out, s)
	}
	return strings.Join(out, " | ")
}

func TestPosition(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Position","question":"Un tramway ?","kind":"INQUIRY"}`, 201, &d)
	st := map[string]string{}
	for _, x := range []string{"thèse", "plein", "lent", "cher"} {
		var s idOnly
		call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/statements", js(map[string]string{"text": x, "kind": "FACT", "language": "fr"}), 201, &s)
		st[x] = s.ID
	}
	var inf, k1, k2 idOnly
	call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/inferences", js(map[string]any{"scheme": "consequences",
		"premise_ids": []string{st["plein"], st["lent"]}, "conclusion_id": st["thèse"]}), 201, &inf)
	object := func(from, to string) string {
		return js(map[string]string{"debate_id": d.ID, "kind": "REBUT", "source_statement_id": st[from], "target_statement_id": st[to], "rationale": "La ville est endettée"})
	}
	accept := func(method, kind, id string) {
		t.Helper()
		call(t, h, ben, method, "/api/v1/"+kind+"/"+id+"/acceptance", "", 204, nil)
	}
	is := func(when, want string) positionView {
		t.Helper()
		p := positionOf(t, h, ben, d.ID)
		if got := p.say(); got != want || !p.Complete {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
		return p
	}
	refused(t, h, refusedCase{"", "GET", "/api/v1/debates/" + d.ID + "/position", "", 401, "unauthenticated"})
	is("nothing accepted", "")

	accept("PUT", "inferences", inf.ID)
	accept("PUT", "statements", st["cher"])
	p := is("nothing opposes them", "plein+lent+cher")
	if len(p.Oppositions) != 0 {
		t.Errorf("oppositions: %+v", p.Oppositions)
	}

	// Each side objects to the other: one opposition.
	call(t, h, ana, "POST", "/api/v1/conflicts", object("cher", "thèse"), 201, &k1)
	call(t, h, ana, "POST", "/api/v1/conflicts", object("thèse", "cher"), 201, &k2)
	p = is("opposed", "plein+lent | plein+cher | lent+cher")
	if len(p.Oppositions) != 1 || len(p.Oppositions[0].ConflictIDs) != 2 || !p.Oppositions[0].Pending || p.Oppositions[0].Reconciled {
		t.Fatalf("oppositions: %+v", p.Oppositions)
	}
	if p := positionOf(t, h, ana, d.ID); len(p.StartingPoints)+len(p.Oppositions)+len(p.Groups) != 0 {
		t.Errorf("somebody else sees it: %+v", p)
	}

	// A name follows its group.
	sets := "/api/v1/users/me/claim-sets"
	var set idOnly
	name := func(name string, claims ...string) string {
		return js(map[string]any{"debate_id": d.ID, "name": name, "claims": claims})
	}
	_, _, foreign := newArgument(t, h, ana)
	refused(t, h, refusedCase{ben, "POST", sets, name("  ", st["plein"]), 422, "name_required"},
		refusedCase{ben, "POST", sets, name("Ailleurs", foreign), 422, "not_in_debate"})
	call(t, h, ben, "POST", sets, name("Pour le tramway", st["plein"], st["lent"]), 201, &set)
	is("named", "Pour le tramway: plein+lent | plein+cher | lent+cher")
	refused(t, h, refusedCase{ana, "PUT", sets + "/" + set.ID, `{"name":"À moi"}`, 404, "not_found"},
		refusedCase{ana, "DELETE", sets + "/" + set.ID, "", 404, "not_found"})

	// Both hold: nothing is in the way any more, until one of them says something else.
	for _, k := range []string{k1.ID, k2.ID} {
		call(t, h, ben, "PUT", "/api/v1/users/me/reconciliations/"+k, "", 204, nil)
	}
	p = is("held together", "Pour le tramway: plein+lent+cher")
	if n := p.Groups[0].Named; len(n.Added) != 1 || n.Added[0].Text != "cher" || len(n.Missing) != 0 || !p.Oppositions[0].Reconciled {
		t.Errorf("since it was named: %+v, %+v", n, p.Oppositions)
	}
	call(t, h, ben, "PUT", sets+"/"+set.ID, js(map[string]any{"name": "Tout", "claims": p.Groups[0].Claims}), 204, nil)
	if n := is("named again", "Tout: plein+lent+cher").Groups[0].Named; len(n.Added) != 0 {
		t.Errorf("named again: %+v", n)
	}
	var v2 idOnly
	call(t, h, ana, "POST", "/api/v1/statements/"+st["cher"]+"/revisions", `{"text":"très cher","reason":"plus précis"}`, 201, &v2)
	is("reworded, not accepted yet", "Tout: plein+lent")
	accept("PUT", "statements", v2.ID)
	is("accepted again", "Tout: plein+lent | plein+très cher | lent+très cher")

	var export struct {
		ClaimSets []struct{ Name string } `json:"claim_sets"`
	}
	call(t, h, ben, "GET", "/api/v1/users/me/export", "", 200, &export)
	if len(export.ClaimSets) != 1 || export.ClaimSets[0].Name != "Tout" {
		t.Errorf("export: %+v", export)
	}

	// Without anything of it, a name is left aside.
	accept("DELETE", "inferences", inf.ID)
	accept("DELETE", "statements", v2.ID)
	accept("PUT", "statements", st["thèse"])
	if p = is("something else", "thèse"); len(p.FormerSets) != 1 || p.FormerSets[0].Name != "Tout" {
		t.Errorf("former: %+v", p.FormerSets)
	}
	call(t, h, ben, "DELETE", sets+"/"+set.ID, "", 204, nil)
	if p = is("forgotten", "thèse"); len(p.FormerSets) != 0 {
		t.Errorf("former: %+v", p.FormerSets)
	}

	call(t, h, ben, "POST", sets, name("Une dernière", st["thèse"]), 201, &set)
	call(t, h, ben, "DELETE", "/api/v1/users/me", "", 202, nil)
	refused(t, h, refusedCase{ben, "DELETE", sets + "/" + set.ID, "", 404, "not_found"})
}

// Only the reasoning is contested: the claim opposes the argument, not what it concludes.
func TestPositionOnReasoning(t *testing.T) {
	hs := handles("ana", "eve")
	ana, eve := hs[0], hs[1]
	h := devServer(t)
	debate, conclusion, inf := newArgument(t, h, ana)
	var o, k idOnly
	call(t, h, ana, "POST", "/api/v1/debates/"+debate+"/statements", `{"text":"Prices rose too","kind":"FACT","language":"en"}`, 201, &o)
	call(t, h, ana, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": debate, "kind": "UNDERCUT", "source_statement_id": o.ID,
		"target_inference_id": inf, "rationale": "Another cause explains it"}), 201, &k)
	call(t, h, ana, "PUT", "/api/v1/statements/"+o.ID+"/acceptance", "", 204, nil)
	call(t, h, ana, "PUT", "/api/v1/statements/"+conclusion+"/acceptance", "", 204, nil)
	if p := positionOf(t, h, ana, debate); len(p.Oppositions) != 0 || len(p.Groups) != 1 {
		t.Errorf("without the argument: %+v", p)
	}
	call(t, h, ana, "PUT", "/api/v1/inferences/"+inf+"/acceptance", "", 204, nil)
	p := positionOf(t, h, ana, debate)
	if len(p.Oppositions) != 1 || p.Oppositions[0].ArgumentID != inf || p.Oppositions[0].Against.ID != conclusion || len(p.Groups) != 3 {
		t.Errorf("with it: %+v", p)
	}

	var g idOnly
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Conseil"}`, 201, &g)
	secret := newDiscussion(t, ana, map[string]any{"group_id": g.ID, "visibility": "PRIVATE"})
	var a, b idOnly
	for _, x := range []*idOnly{&a, &b} {
		call(t, h, ana, "POST", "/api/v1/debates/"+secret.debate+"/statements", `{"text":"Le loyer est cher","kind":"FACT","language":"fr"}`, 201, x)
	}
	call(t, h, ana, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": secret.debate, "kind": "REBUT", "source_statement_id": a.ID,
		"target_statement_id": b.ID, "rationale": "Le bail dit le contraire"}), 201, &k)
	refused(t, h, refusedCase{eve, "GET", "/api/v1/debates/" + secret.debate + "/position", "", 404, "not_found"},
		refusedCase{eve, "PUT", "/api/v1/users/me/reconciliations/" + k.ID, "", 404, "not_found"},
		refusedCase{eve, "POST", "/api/v1/users/me/claim-sets", js(map[string]any{"debate_id": secret.debate, "name": "x", "claims": []string{a.ID}}), 404, "not_found"})
}
