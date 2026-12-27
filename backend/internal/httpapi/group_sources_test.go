package httpapi

import (
	"strings"
	"testing"
)

// A claim that a public debate shares with a private one keeps there the sources that the group adds to it.
func TestGroupSourcesStayInTheGroup(t *testing.T) {
	hs := handles("ana", "ben", "zoe")
	ana, ben, zoe := hs[0], hs[1], hs[2]
	h := devServer(t)
	public, claim, _ := newArgument(t, h, zoe)
	var g struct {
		ID         string
		InviteCode string `json:"invite_code"`
	}
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"The board"}`, 201, &g)
	call(t, h, ben, "POST", "/api/v1/groups/join", `{"code":"`+g.InviteCode+`"}`, 200, nil)

	attach := func(user, title string) {
		t.Helper()
		call(t, h, user, "POST", "/api/v1/statements/"+claim+"/sources", `{"role":"SUPPORTS","source":{"source_type":"INSTITUTIONAL_DOCUMENT","title":"`+title+`"}}`, 201, nil)
	}
	attach(ana, "Before the group") // a public claim still

	var private idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Board","question":"What do we do?","kind":"DELIBERATION","group_id":"`+g.ID+`","visibility":"PRIVATE"}`, 201, &private)
	var own idOnly
	call(t, h, ana, "POST", "/api/v1/debates/"+private.ID+"/statements", `{"text":"We should do it here","kind":"NORM","language":"en"}`, 201, &own)
	call(t, h, ana, "POST", "/api/v1/debates/"+private.ID+"/inferences", `{"scheme":"causal_reasoning","premise_ids":["`+claim+`"],"conclusion_id":"`+own.ID+`"}`, 201, nil)
	attach(ana, "Minutes of the board")
	attach(zoe, "Added by an outsider")

	titles := func(user string) string {
		t.Helper()
		var v struct {
			Sources []struct {
				OnlyGroup string `json:"only_group"`
				Source    struct{ Title string }
			}
		}
		call(t, h, user, "GET", "/api/v1/statements/"+claim, "", 200, &v)
		var out []string
		for _, s := range v.Sources {
			if (s.OnlyGroup != "") != (s.Source.Title == "Minutes of the board") {
				t.Errorf("%s stays in %q", s.Source.Title, s.OnlyGroup)
			}
			out = append(out, s.Source.Title)
		}
		return strings.Join(out, ", ")
	}
	for _, user := range []string{"", zoe} {
		if got := titles(user); got != "Before the group, Added by an outsider" {
			t.Errorf("%q sees %s", user, got)
		}
	}
	if got := titles(ben); got != "Before the group, Minutes of the board, Added by an outsider" {
		t.Errorf("a member sees %s", got)
	}
	// What a debate has does not depend on who reads it.
	for _, x := range []struct {
		debate, path string
		has          bool
	}{{public, "/graph", false}, {public, "/export?format=jsonld", false}, {private.ID, "/graph", true}, {private.ID, "/export?format=jsonld", true}} {
		w := do(h, req{method: "GET", path: "/api/v1/debates/" + x.debate + x.path, header: map[string]string{DevUserHeader: ana}})
		if w.Code != 200 || strings.Contains(w.Body.String(), "Minutes of the board") != x.has {
			t.Errorf("%s of %s: %d, has the source: %v", x.path, x.debate, w.Code, !x.has)
		}
	}
	if w := do(h, req{method: "GET", path: "/api/v1/discover", header: map[string]string{DevUserHeader: zoe}}); w.Code != 200 || strings.Contains(w.Body.String(), "Minutes of the board") {
		t.Error("the feed tells an outsider about the source")
	}
}
