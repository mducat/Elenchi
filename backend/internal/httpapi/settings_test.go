package httpapi

import (
	"maps"
	"net/http"
	"testing"

	"elenchi/internal/config"
)

type settledDebate struct {
	CanConclude     bool `json:"can_conclude"`
	CanReopen       bool `json:"can_reopen"`
	CanChooseThemes bool `json:"can_choose_themes"`
	CanSet          bool `json:"can_set"`
	Settings        struct {
		Conclude, Reopen, Themes, Repeats string
		Gaps                              []string `json:"llm_gaps"`
	}
}

func debateRules(change map[string]any) string {
	v := map[string]any{"participants": "BOTH", "defining": false, "conclude": "RUNNERS", "reopen": "ANYONE", "themes": "RUNNERS", "reword": "RUNNERS", "repeats": "RULES",
		"llm_gaps": []string{"ANSWER", "REASON", "OBJECTION", "REPLY", "QUESTION", "MEANING", "IMPLICATION"}}
	maps.Copy(v, change)
	return js(v)
}

func userRules(change map[string]any) string {
	v := map[string]any{"accept_own": false, "reviewed_oppositions": false, "show_named": false, "llm_proposals": true,
		"tell_conclusions": true, "tell_repeats": true, "list_order": "DEVELOPED", "list_length": 8}
	maps.Copy(v, change)
	return js(v)
}

func TestDebateSettings(t *testing.T) {
	hs := handles("ana", "ben", "boss")
	ana, ben, boss := hs[0], hs[1], hs[2]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles = []string{boss} })
	d, _, argument := newArgument(t, h, ana)
	base := "/api/v1/debates/" + d
	path := base + "/settings"
	is := func(who string) (v settledDebate) {
		t.Helper()
		call(t, h, who, "GET", base, "", 200, &v)
		return v
	}
	set := func(who string, change map[string]any) (v settledDebate) {
		t.Helper()
		call(t, h, who, "PUT", path, debateRules(change), 200, &v)
		return v
	}

	v := is(ben)
	if v.CanSet || v.CanConclude || !v.CanReopen || v.CanChooseThemes || v.Settings.Repeats != "RULES" || len(v.Settings.Gaps) != 7 {
		t.Errorf("by default: %+v", v)
	}
	if v := is(""); v.CanSet || v.CanConclude || v.CanReopen || v.CanChooseThemes {
		t.Errorf("without an account: %+v", v)
	}
	refused(t, h, refusedCase{"", "PUT", path, debateRules(nil), 401, "unauthenticated"},
		refusedCase{ben, "PUT", path, debateRules(nil), 403, "cannot_set"},
		refusedCase{ben, "PUT", base + "/themes", `{"themes":["CITIES"]}`, 403, "cannot_choose_themes"})
	call(t, h, ana, "PUT", path, debateRules(map[string]any{"repeats": "NONE"}), 400, nil)
	set(boss, nil)

	if v := set(ana, map[string]any{"conclude": "ANYONE", "reopen": "RUNNERS", "themes": "ANYONE"}); !v.CanSet || !v.CanReopen {
		t.Errorf("who opened it: %+v", v)
	}
	if v := is(ben); v.CanSet || !v.CanConclude || v.CanReopen || !v.CanChooseThemes {
		t.Errorf("once changed: %+v", v)
	}
	if v := is(""); v.CanConclude || v.CanChooseThemes {
		t.Errorf("anyone still has an account: %+v", v)
	}
	call(t, h, ben, "PUT", base+"/themes", `{"themes":["CITIES"]}`, 200, nil)
	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, ben, "POST", base+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ben, d, "").Hash}), 201, nil)
	refused(t, h, refusedCase{ben, "POST", base + "/reopening", `{"reason":"There is a new study"}`, 403, "cannot_reopen"},
		refusedCase{ana, "PUT", path, debateRules(nil), 409, "debate_concluded"})
	call(t, h, ana, "POST", base+"/reopening", `{"reason":"There is a new study"}`, 204, nil)
	set(ana, nil)
	if v := is(ben); v.CanConclude || !v.CanReopen {
		t.Errorf("back to the defaults: %+v", v)
	}
}

// What it takes to say that two claims are the same.
func TestRepeatsSetting(t *testing.T) {
	hs := handles("ana", "ben", "rev")
	ana, ben, rev := hs[0], hs[1], hs[2]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles = []string{rev} })
	a := newAlike(t, h, ana)
	rule := func(r string) {
		t.Helper()
		call(t, h, ana, "PUT", a.base+"/settings", debateRules(map[string]any{"repeats": r}), 200, nil)
	}
	old := a.claim(ana, "Les rues seront plus calmes sans voitures")
	mine := a.claim(ben, "On entendra moins de bruit si les autos disparaissent")
	theirs := a.claim(ben, "Le tapage de la circulation cessera")
	third := a.claim(ben, "La rue redeviendra silencieuse")

	rule("TWO")
	if r := a.say(ben, old, mine, true); r.Status != "PROPOSED" {
		t.Errorf("two people, and its author alone: %+v", r)
	}
	rule("RULES")
	if r := a.say(rev, old, theirs, true); r.Status != "PROPOSED" {
		t.Errorf("a reviewer alone, that the rules did not find: %+v", r)
	}
	rule("ONE")
	if r := a.say(rev, old, third, true); r.Status != "VALIDATED" {
		t.Errorf("a reviewer alone: %+v", r)
	}
}

func TestDebateLeavesSomeGapsToPeople(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	d, _, _ := newArgument(t, h, ana)
	_, key := newKey(t, h, ben, "Model X")
	path, settings := "/api/v1/llm/debates/"+d, "/api/v1/debates/"+d+"/settings"
	answer := `{"kind":"ANSWER","text":"The harvest was sold abroad"}`
	propose := func(want int) string { return asModel(t, h, key, "POST", path+"/proposals", answer, want, nil) }
	listed := func() bool {
		var list struct{ Items []idOnly }
		asModel(t, h, key, "GET", "/api/v1/llm/debates?limit=200", "", 200, &list)
		for _, x := range list.Items {
			if x.ID == d {
				return true
			}
		}
		return false
	}
	propose(201)

	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/answers", `{"text":"The war closed the ports"}`, 201, nil)
	call(t, h, ana, "PUT", settings, debateRules(map[string]any{"llm_gaps": []string{"OBJECTION"}}), 200, nil)
	var v llmDebateView
	asModel(t, h, key, "GET", path, "", 200, &v)
	if len(v.Gaps) == 0 || !listed() {
		t.Errorf("objections are still open: %+v", v.Gaps)
	}
	for _, g := range v.Gaps {
		if g.Kind != "OBJECTION" {
			t.Errorf("closed, and asked for: %s", g.Kind)
		}
	}
	if code := propose(409); code == "" {
		t.Error("a closed kind takes no proposal")
	}
	var waiting []modelProposal
	if call(t, h, ana, "GET", "/api/v1/debates/"+d+"/llm-proposals", "", 200, &waiting); len(waiting) != 1 {
		t.Errorf("what was proposed before should wait still: %+v", waiting)
	}

	call(t, h, ana, "PUT", settings, debateRules(map[string]any{"llm_gaps": []string{}}), 200, nil)
	if listed() {
		t.Error("a debate closed to models is listed")
	}
	if code := asModel(t, h, key, "GET", path, "", 403, nil); code != "closed_to_models" {
		t.Error(code)
	}
	propose(403)

	call(t, h, ana, "PUT", "/api/v1/users/me/settings", userRules(map[string]any{"llm_proposals": false}), 200, nil)
	if call(t, h, ana, "GET", "/api/v1/debates/"+d+"/llm-proposals", "", 200, &waiting); len(waiting) != 0 {
		t.Errorf("ana does not want to see them: %+v", waiting)
	}
	if call(t, h, ben, "GET", "/api/v1/debates/"+d+"/llm-proposals", "", 200, &waiting); len(waiting) != 1 {
		t.Errorf("ben still does: %+v", waiting)
	}
}

func setMine(t *testing.T, h http.Handler, who string, change map[string]any) {
	t.Helper()
	call(t, h, who, "PUT", "/api/v1/users/me/settings", userRules(change), 200, nil)
}

func TestUserSettings(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	type user struct{ Settings map[string]any }
	mine := func() user {
		t.Helper()
		var u user
		call(t, h, ana, "GET", "/api/v1/users/me", "", 200, &u)
		return u
	}
	if s := mine().Settings; s["accept_own"] != false || s["tell_repeats"] != true || s["list_length"] != 8.0 {
		t.Errorf("by default: %v", s)
	}
	refused(t, h, refusedCase{"", "PUT", "/api/v1/users/me/settings", userRules(nil), 401, "unauthenticated"})
	call(t, h, ana, "PUT", "/api/v1/users/me/settings", userRules(map[string]any{"list_length": 9}), 400, nil)

	// What ana writes is accepted, with what it links, and what ben writes is not.
	setMine(t, h, ana, map[string]any{"accept_own": true, "show_named": true})
	if mine().Settings["accept_own"] != true {
		t.Error("not kept")
	}
	d, conclusion, _ := newArgument(t, h, ana)
	p := positionOf(t, h, ana, d)
	if len(p.StartingPoints) != 2 { // both its reasons
		t.Errorf("her argument should be accepted: %+v", p.StartingPoints)
	}
	var c idOnly
	call(t, h, ben, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"The river froze","kind":"FACT","language":"en"}`, 201, &c)
	if p := positionOf(t, h, ben, d); len(p.StartingPoints) != 0 {
		t.Errorf("ben asked for nothing: %+v", p.StartingPoints)
	}

	// Named, her group is shown.
	call(t, h, ana, "POST", "/api/v1/users/me/claim-sets", js(map[string]any{"debate_id": d, "name": "Mine", "claims": []string{p.StartingPoints[0].ID}}), 201, nil)
	if got := shownTo(t, h, ben, d); got == "" {
		t.Error("her group should be shown")
	}

	// An objection that nobody reviewed opposes ben's claims, unless he waits for the review.
	call(t, h, ben, "PUT", "/api/v1/statements/"+c.ID+"/acceptance", "", 204, nil)
	call(t, h, ben, "PUT", "/api/v1/statements/"+conclusion+"/acceptance", "", 204, nil)
	var k idOnly
	call(t, h, ben, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": c.ID,
		"target_statement_id": conclusion, "rationale": "Nothing could grow in it"}), 201, &k)
	opposed := func(want int) {
		t.Helper()
		if n := len(positionOf(t, h, ben, d).Oppositions); n != want {
			t.Errorf("%d oppositions, want %d", n, want)
		}
	}
	opposed(1)
	setMine(t, h, ben, map[string]any{"reviewed_oppositions": true})
	opposed(0)
	call(t, h, ana, "POST", "/api/v1/conflicts/"+k.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	opposed(1)
}

func TestNotificationSettings(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "rev")
	ana, ben, cleo, rev := hs[0], hs[1], hs[2], hs[3]
	_, h := platformServer(t, func(c *config.Config) { c.AdminHandles = []string{rev} })
	a := newAlike(t, h, ana)
	call(t, h, ana, "PUT", a.base+"/settings", debateRules(map[string]any{"repeats": "ONE"}), 200, nil)
	old := a.claim(ana, "Les rues seront plus calmes sans voitures")
	his := a.claim(ben, "On entendra moins de bruit si les autos disparaissent")
	hers := a.claim(cleo, "Le tapage de la circulation cessera")
	setMine(t, h, cleo, map[string]any{"tell_repeats": false, "tell_conclusions": false})
	call(t, h, rev, "POST", "/api/v1/inferences/"+a.argue(ana, old, a.claim(ana, "Il faut fermer le centre-ville aux voitures"))+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	a.say(rev, old, his, true)
	a.say(rev, old, hers, true)
	call(t, h, ana, "POST", a.base+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, a.id, "").Hash}), 201, nil)
	for _, kind := range []string{"CLAIM_REPEATS", "DEBATE_CONCLUDED"} {
		if n := notified(t, h, ben, kind); n != 1 {
			t.Errorf("ben, who changed nothing, has %d %s", n, kind)
		}
		if n := notified(t, h, cleo, kind); n != 0 {
			t.Errorf("cleo, who asked for none, has %d %s", n, kind)
		}
	}
}
