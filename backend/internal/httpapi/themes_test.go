package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"elenchi/internal/i18n"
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

func languagesOf(t *testing.T, h http.Handler, user string) map[string]int {
	t.Helper()
	var v []struct {
		Language string
		Debates  int
	}
	call(t, h, user, "GET", "/api/v1/languages", "", 200, &v)
	out := map[string]int{}
	for _, c := range v {
		out[c.Language] = c.Debates
	}
	return out
}

func TestDebatesByLanguage(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	before := languagesOf(t, h, "")

	var french, english struct{ ID, Language string }
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Port","question":"Faut-il nettoyer le port ?","kind":"DELIBERATION","language":"fr","themes":["CITIES"]}`, 201, &french)
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Harbour","question":"Should the harbour be cleaned?","kind":"DELIBERATION","themes":["CITIES"]}`, 201, &english)
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Hafen","question":"Soll der Hafen gereinigt werden?","kind":"DELIBERATION","language":"zz"}`, 400, nil)
	for _, language := range i18n.Supported { // the contract and what the server writes name the same languages
		var d struct{ Language string }
		call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Hafen","question":"Soll der Hafen gereinigt werden?","kind":"DELIBERATION","language":"`+language+`"}`, 201, &d)
		if d.Language != language {
			t.Errorf("opened in %s instead of %s", d.Language, language)
		}
	}
	if french.Language != "fr" || english.Language != "en" {
		t.Fatalf("in %s and %s", french.Language, english.Language)
	}
	if now := languagesOf(t, h, ""); now["fr"] != before["fr"]+2 || now["en"] != before["en"]+2 || now["pt"] != before["pt"]+1 {
		t.Errorf("%v, was %v", now, before)
	}
	in := func(language string) (ids []string) {
		var v struct{ Items []struct{ ID string } }
		call(t, h, "", "GET", "/api/v1/debates?limit=200&theme=CITIES&language="+language, "", 200, &v)
		for _, d := range v.Items {
			ids = append(ids, d.ID)
		}
		return ids
	}
	if fr, en := in("fr"), in("en"); !slices.Contains(fr, french.ID) || slices.Contains(fr, english.ID) || !slices.Contains(en, english.ID) || slices.Contains(en, french.ID) {
		t.Errorf("in French %v, in English %v", fr, en)
	}
	call(t, h, "", "GET", "/api/v1/debates?language=French", "", 400, nil)

	// Opened in the wrong language, it is put right by who files it.
	path := "/api/v1/debates/" + english.ID + "/themes"
	refused(t, h, refusedCase{ben, "PUT", path, `{"themes":["CITIES"],"language":"fr"}`, 403, "cannot_choose_themes"})
	call(t, h, ana, "PUT", path, `{"themes":["CITIES"],"language":"zz"}`, 400, nil)
	call(t, h, ana, "PUT", path, `{"themes":["CITIES"],"language":"fr"}`, 200, &english)
	if english.Language != "fr" || !slices.Contains(in("fr"), english.ID) || slices.Contains(in("en"), english.ID) {
		t.Errorf("then in %s", english.Language)
	}
	call(t, h, ana, "PUT", path, `{"themes":["CITIES"]}`, 200, &english)
	if english.Language != "fr" {
		t.Errorf("left out, it changed to %s", english.Language)
	}

	// The themes, and what is new, by language too.
	var themes []struct {
		Theme   string
		Debates int
	}
	call(t, h, "", "GET", "/api/v1/themes?language=fr", "", 200, &themes)
	for _, c := range themes {
		if c.Theme == "CITIES" && c.Debates != len(in("fr")) {
			t.Errorf("%d under CITIES, listed %d", c.Debates, len(in("fr")))
		}
	}
	call(t, h, ana, "POST", "/api/v1/debates/"+french.ID+"/statements", `{"text":"Un port est un abri pour les bateaux","kind":"DEF","language":"fr"}`, 201, nil)
	news := func(language string) bool {
		var items []struct{ Debate struct{ ID string } }
		call(t, h, "", "GET", "/api/v1/discover?order=recent&limit=100&kind=CLARIFICATION&language="+language, "", 200, &items)
		return slices.ContainsFunc(items, func(i struct{ Debate struct{ ID string } }) bool { return i.Debate.ID == french.ID })
	}
	if !news("fr") || news("en") {
		t.Error("the news of a debate in French is for who reads French")
	}
}
