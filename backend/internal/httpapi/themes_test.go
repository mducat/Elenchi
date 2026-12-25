package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

type themedView struct {
	ID     string
	Themes []string
}

func debatesOn(t *testing.T, h http.Handler, user, theme string) (ids []string) {
	t.Helper()
	var v struct{ Items []themedView }
	call(t, h, user, "GET", "/api/v1/debates?limit=200&theme="+theme, "", 200, &v)
	for _, d := range v.Items {
		if !slices.Contains(d.Themes, theme) {
			t.Errorf("listed under %s with %v", theme, d.Themes)
		}
		ids = append(ids, d.ID)
	}
	return ids
}

func debatesPerTheme(t *testing.T, h http.Handler, user string) map[string]int {
	t.Helper()
	var v []struct {
		Theme   string
		Debates int
	}
	call(t, h, user, "GET", "/api/v1/themes", "", 200, &v)
	out := map[string]int{}
	for i, c := range v {
		if i > 0 && c.Debates > v[i-1].Debates {
			t.Errorf("most first: %+v", v)
		}
		out[c.Theme] = c.Debates
	}
	return out
}

func TestThemesOfADebate(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	before := debatesPerTheme(t, h, "")

	var d themedView
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Harbour","question":"Should the harbour be cleaned?","kind":"DELIBERATION","themes":["ENVIRONMENT","CITIES"]}`, 201, &d)
	if !slices.Equal(d.Themes, []string{"ENVIRONMENT", "CITIES"}) || !slices.Contains(debatesOn(t, h, "", "CITIES"), d.ID) || slices.Contains(debatesOn(t, h, "", "HEALTH"), d.ID) {
		t.Fatalf("filed under %v", d.Themes)
	}

	path := "/api/v1/debates/" + d.ID + "/themes"
	refused(t, h, refusedCase{"", "PUT", path, `{"themes":["HEALTH"]}`, 401, "unauthenticated"},
		refusedCase{ben, "PUT", path, `{"themes":["HEALTH"]}`, 403, "cannot_choose_themes"})
	for _, body := range []string{`{"themes":["HARBOURS"]}`, `{"themes":["HEALTH","HEALTH"]}`, `{"themes":["HEALTH","CITIES","WORLD","SCIENCE"]}`, `{}`} {
		call(t, h, ana, "PUT", path, body, 400, nil)
	}
	call(t, h, "", "GET", "/api/v1/debates?theme=HARBOURS", "", 400, nil)
	call(t, h, ana, "PUT", path, `{"themes":["HEALTH"]}`, 200, &d)
	now := debatesPerTheme(t, h, "")
	if !slices.Equal(d.Themes, []string{"HEALTH"}) || now["HEALTH"] != before["HEALTH"]+1 || now["CITIES"] != before["CITIES"] {
		t.Errorf("then under %v: %v, was %v", d.Themes, now, before)
	}
	call(t, h, ana, "PUT", path, `{"themes":[]}`, 200, &d)
	if len(d.Themes) != 0 {
		t.Errorf("then under none, not %v", d.Themes)
	}
}

// A concluded debate is one that people look for: it can still be filed.
func TestThemesOfAConcludedDebate(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	d, _, argument := newArgument(t, h, ana)
	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, "", d, "").Hash}), 201, nil)
	call(t, h, ana, "PUT", "/api/v1/debates/"+d+"/themes", `{"themes":["ETHICS"]}`, 200, nil)
	if !slices.Contains(debatesOn(t, h, "", "ETHICS"), d) || debateOf(t, h, "", d).ConcludedAt == "" {
		t.Error("it should be filed, and still concluded")
	}

	// A search says as much of it as its page does.
	var is struct{ Title string }
	call(t, h, "", "GET", "/api/v1/debates/"+d, "", 200, &is)
	type inSearch struct {
		themedView
		openView
	}
	var found struct{ Debates []inSearch }
	call(t, h, "", "GET", "/api/v1/search?limit=50&q="+url.QueryEscape(is.Title), "", 200, &found)
	i := slices.IndexFunc(found.Debates, func(x inSearch) bool { return x.ID == d })
	if i < 0 || !slices.Equal(found.Debates[i].Themes, []string{"ETHICS"}) || found.Debates[i].ConcludedAt == "" {
		t.Errorf("found: %+v", found.Debates)
	}
}

// Neither the list nor the numbers say that a private debate exists.
func TestThemesOfAPrivateDebate(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	var g, d idOnly
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Harbour class"}`, 201, &g)
	before, mine := debatesPerTheme(t, h, ben)["WORLD"], debatesPerTheme(t, h, ana)["WORLD"]
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Among us","question":"Should we go abroad?","kind":"DELIBERATION","group_id":"`+g.ID+`","visibility":"PRIVATE","themes":["WORLD"]}`, 201, &d)
	if debatesPerTheme(t, h, ben)["WORLD"] != before || debatesPerTheme(t, h, "")["WORLD"] != before || slices.Contains(debatesOn(t, h, ben, "WORLD"), d.ID) {
		t.Error("told to somebody who cannot read it")
	}
	if debatesPerTheme(t, h, ana)["WORLD"] != mine+1 || !slices.Contains(debatesOn(t, h, ana, "WORLD"), d.ID) {
		t.Error("hidden from a member")
	}
	refused(t, h, refusedCase{ben, "PUT", "/api/v1/debates/" + d.ID + "/themes", `{"themes":["HEALTH"]}`, 404, "not_found"})
}
