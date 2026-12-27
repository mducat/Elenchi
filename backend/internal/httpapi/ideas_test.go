package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/config"
)

type ideaMap struct {
	Ideas []struct {
		ID, Name        string
		Claims, Debates int
	}
	Links []struct {
		A, B   string
		Claims int
	}
	Expressions []struct {
		Name            string
		Claims, Debates int
		Like            *struct{ ID, Name string }
	}
}

func ideasOf(t *testing.T, h http.Handler, who string) (m ideaMap) {
	t.Helper()
	call(t, h, who, "GET", "/api/v1/ideas", "", 200, &m)
	return m
}

// expression gives how many claims and debates have one that is proposed, and the idea that it is like.
func (m ideaMap) expression(name string) (claims, debates int, like string) {
	for _, e := range m.Expressions {
		if e.Name == name {
			if e.Like != nil {
				like = e.Like.Name
			}
			return e.Claims, e.Debates, like
		}
	}
	return 0, 0, ""
}

func (m ideaMap) names() (out []string) {
	for _, i := range m.Ideas {
		out = append(out, i.Name)
	}
	return out
}

type ideaClaimView struct {
	ID, Text, Camp string
	DebateID       string `json:"debate_id"`
	Check          *struct{ Verdict string }
}

type ideaPageView struct {
	ID, Name, Definition, Broader string
	OtherNames                    []struct {
		ID, Name  string
		Removable bool
	} `json:"other_names"`
	Claims  int
	Debates []struct {
		ID, Question, State string
		Claims              int
	}
	Neighbours []struct {
		Name     string
		Claims   int
		Examples []ideaClaimView
	}
	Issues []struct {
		Text    string
		Debates []string
		Stances []struct {
			Camp, Reason string
			Holds        bool
		}
	}
	Cases []struct {
		Place  string
		Claims []ideaClaimView
	}
	Agreed []struct {
		Claim ideaClaimView
		By    []struct{ Camp string }
	}
	CanDefine bool `json:"can_define"`
	CanClose  bool `json:"can_close"`
}

// frenchDebate opens a debate with some claims.
func frenchDebate(t *testing.T, h http.Handler, who, question string, more map[string]string, claims ...string) string {
	t.Helper()
	b := map[string]string{"title": question, "question": question, "kind": "DELIBERATION", "language": "fr"}
	for k, v := range more {
		b[k] = v
	}
	var d idOnly
	call(t, h, who, "POST", "/api/v1/debates", js(b), 201, &d)
	for _, c := range claims {
		call(t, h, who, "POST", "/api/v1/debates/"+d.ID+"/statements", js(map[string]string{"text": c, "kind": "FACT", "language": "fr"}), 201, nil)
	}
	return d.ID
}

func made(t *testing.T, h http.Handler, who, path, body string) string {
	t.Helper()
	var x idOnly
	call(t, h, who, "POST", path, body, 201, &x)
	return x.ID
}

// An expression that comes back is proposed, and somebody makes a page of it, another name, or nothing.
func TestIdeas(t *testing.T) {
	hs := handles("ana", "ben", "admin")
	ana, ben, admin := hs[0], hs[1], hs[2]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	frenchDebate(t, h, ana, "Comment payer les canaux ?", nil,
		"Le péage fluvial rapporte peu en Suède.", "Les péages fluviaux font fuir les bateliers.", "Un péage annuel fluvial suffirait.", "Une écluse automatique coûte cher.")
	if n, _, _ := ideasOf(t, h, "").expression("péage fluvial"); n != 0 {
		t.Fatal("one debate is not enough")
	}
	d := frenchDebate(t, h, ben, "Faut-il un péage fluvial ?", nil,
		"Un péage fluvial finance chaque écluse automatique.", "La Norvège a renoncé à taxer ses bateaux.", "Le péage fluvial pèse sur les ports.")
	if n, in, like := ideasOf(t, h, "").expression("péage fluvial"); n != 4 || in != 2 || like != "" {
		t.Fatalf("proposed: %d claims in %d debates, like %q", n, in, like)
	}

	open := `{"name":" péage  fluvial"}`
	refused(t, h, refusedCase{"", "POST", "/api/v1/ideas", open, 401, "unauthenticated"},
		refusedCase{ana, "POST", "/api/v1/ideas", `{"name":"péage lunaire"}`, 422, "not_discussed"},
		refusedCase{ana, "POST", "/api/v1/ideas", `{"name":"de la"}`, 400, "invalid_name"})
	toll := made(t, h, ana, "/api/v1/ideas", open)
	refused(t, h, refusedCase{ben, "POST", "/api/v1/ideas", `{"name":"Péages fluviaux"}`, 409, "already_exists"})
	lock := made(t, h, ben, "/api/v1/ideas", `{"name":"écluse automatique"}`)
	m := ideasOf(t, h, "")
	if n, _, _ := m.expression("péage fluvial"); n != 0 || !slices.Contains(m.names(), "péage fluvial") {
		t.Fatalf("opened: %+v", m)
	}
	if !slices.ContainsFunc(m.Links, func(l struct {
		A, B   string
		Claims int
	}) bool {
		return l.A+l.B == toll+lock && l.Claims == 1
	}) {
		t.Errorf("one claim talks about both: %+v", m.Links)
	}

	page := func(who string) (p ideaPageView) {
		t.Helper()
		call(t, h, who, "GET", "/api/v1/ideas/"+toll, "", 200, &p)
		return p
	}
	p := page(ana)
	if p.Name != "péage fluvial" || p.Claims != 5 || len(p.Debates) != 2 || p.Debates[0].State != "OPEN" || !p.CanDefine || !p.CanClose || p.Definition != "" ||
		len(p.Neighbours) != 1 || p.Neighbours[0].Name != "écluse automatique" || len(p.Neighbours[0].Examples) != 1 {
		t.Errorf("the page: %+v", p)
	}
	// Norway is a case of the debate about the toll, though the claim does not name it.
	if len(p.Cases) != 2 || !strings.Contains(p.Cases[0].Claims[0].Text+p.Cases[1].Claims[0].Text, "Norvège") {
		t.Errorf("the cases: %+v", p.Cases)
	}
	if q := page(""); q.CanDefine || q.CanClose {
		t.Error("a visitor changes nothing")
	}

	// Another name brings the claims that use it.
	names := "/api/v1/ideas/" + toll + "/names"
	refused(t, h, refusedCase{ben, "POST", names, `{"name":"écluse automatique"}`, 409, "already_exists"},
		refusedCase{ben, "POST", names, `{"name":"taxe céleste"}`, 422, "not_discussed"},
		refusedCase{ben, "POST", "/api/v1/ideas/" + uuid.NewString() + "/names", `{"name":"port"}`, 404, "not_found"})
	taxed := made(t, h, ben, names, `{"name":"taxer ses bateaux"}`)
	if p = page(ben); p.Claims != 6 || len(p.OtherNames) != 1 || !p.OtherNames[0].Removable || p.CanClose {
		t.Errorf("with another name: %+v", p)
	}
	refused(t, h, refusedCase{ana, "DELETE", names + "/" + taxed, "", 403, "not_author"})
	call(t, h, ben, "DELETE", names+"/"+taxed, "", 204, nil)

	// Its definition belongs to who wrote it, and goes with their account.
	define := func(who, text string, code int) {
		t.Helper()
		call(t, h, who, "PUT", "/api/v1/ideas/"+toll, js(map[string]string{"definition": text}), code, nil)
	}
	define(ben, "Ce que paie un bateau pour passer.", 204)
	define(ana, "Autre chose", 403)
	if p = page(ana); p.Definition != "Ce que paie un bateau pour passer." || p.CanDefine {
		t.Errorf("defined: %+v", p)
	}
	call(t, h, ben, "DELETE", "/api/v1/users/me", "", 202, nil)
	if p = page(ana); p.Definition != "" || !p.CanDefine {
		t.Errorf("its author left: %+v", p)
	}

	// A longer name starts at the same words: it is likely another one of the idea.
	frenchDebate(t, h, ana, "Quel prix pour les écluses ?", nil, "Le péage saisonnier fluvial baisse.", "Le péage saisonnier rebute.")
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/statements", js(map[string]string{"text": "Le péage saisonnier marche mieux.", "kind": "FACT", "language": "fr"}), 201, nil)
	if n, in, like := ideasOf(t, h, "").expression("péage saisonnier"); n != 3 || in != 2 || like != "péage fluvial" {
		t.Errorf("like the idea: %d claims in %d debates, like %q", n, in, like)
	}
	gone := made(t, h, ana, "/api/v1/dismissed-expressions", `{"name":"péage saisonnier"}`)
	if n, _, _ := ideasOf(t, h, "").expression("péage saisonnier"); n != 0 {
		t.Error("dismissed, it is still proposed")
	}
	call(t, h, admin, "DELETE", "/api/v1/dismissed-expressions/"+gone, "", 204, nil)
	if n, _, _ := ideasOf(t, h, "").expression("péage saisonnier"); n != 3 {
		t.Error("it is not proposed again")
	}

	other := handles("cleo")[0]
	refused(t, h, refusedCase{other, "DELETE", "/api/v1/ideas/" + toll, "", 403, "not_author"})
	call(t, h, ana, "DELETE", "/api/v1/ideas/"+toll, "", 204, nil)
	call(t, h, admin, "DELETE", "/api/v1/ideas/"+lock, "", 204, nil)
	call(t, h, ana, "GET", "/api/v1/ideas/"+toll, "", 404, nil)
}

// Nobody learns from an idea what a private debate says, nor that there is one.
func TestIdeasOfPrivateDebates(t *testing.T) {
	hs := handles("owner", "outsider", "admin")
	owner, outsider, admin := hs[0], hs[1], hs[2]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	var g groupView
	call(t, h, owner, "POST", "/api/v1/groups", `{"name":"Jardiniers","description":"Entre nous"}`, 201, &g)
	private := map[string]string{"group_id": g.ID, "visibility": "PRIVATE"}
	frenchDebate(t, h, owner, "Que planter en Islande ?", private, "Le potager suspendu résiste au vent d’Islande.", "Un potager suspendu et une serre enterrée se complètent.")
	frenchDebate(t, h, owner, "Que planter ailleurs ?", private, "Le potager suspendu coûte cher.", "La serre enterrée garde la chaleur.")
	if n, in, _ := ideasOf(t, h, owner).expression("potager suspendu"); n != 3 || in != 2 {
		t.Fatalf("for a member: %d claims in %d debates", n, in)
	}
	for _, who := range []string{"", outsider} {
		if n, _, _ := ideasOf(t, h, who).expression("potager suspendu"); n != 0 {
			t.Errorf("%q is told of a private expression", who)
		}
	}
	refused(t, h, refusedCase{outsider, "POST", "/api/v1/ideas", `{"name":"potager suspendu"}`, 422, "not_discussed"},
		refusedCase{outsider, "POST", "/api/v1/dismissed-expressions", `{"name":"potager suspendu"}`, 422, "not_discussed"})

	garden := made(t, h, owner, "/api/v1/ideas", `{"name":"potager suspendu"}`)
	made(t, h, owner, "/api/v1/ideas/"+garden+"/names", `{"name":"serre enterrée"}`)
	call(t, h, owner, "PUT", "/api/v1/ideas/"+garden, `{"definition":"Le projet du groupe."}`, 204, nil)
	path := "/api/v1/ideas/" + garden
	// The refusal is the same as for a page that does not exist, and as for a name that nothing uses.
	refused(t, h, refusedCase{outsider, "GET", path, "", 404, "not_found"}, refusedCase{"", "GET", path, "", 404, "not_found"},
		refusedCase{outsider, "DELETE", path, "", 404, "not_found"}, refusedCase{outsider, "PUT", path, `{"definition":"x"}`, 404, "not_found"},
		refusedCase{outsider, "POST", path + "/names", `{"name":"potager"}`, 404, "not_found"},
		refusedCase{outsider, "POST", "/api/v1/ideas", `{"name":"potager suspendu"}`, 422, "not_discussed"})
	if slices.Contains(ideasOf(t, h, outsider).names(), "potager suspendu") {
		t.Error("the map shows a private idea")
	}

	// Once a public debate uses its other name, the idea shows under that name, with what is public only.
	open := frenchDebate(t, h, outsider, "Comment garder la chaleur ?", nil, "Une serre enterrée suffit en Irlande.", "La serre enterrée est humide.")
	var p, q ideaPageView
	call(t, h, outsider, "GET", path, "", 200, &p)
	if p.Name != "serre enterrée" || p.Claims != 2 || len(p.OtherNames) != 0 || p.Definition != "" || p.CanDefine || len(p.Debates) != 1 || p.Debates[0].ID != open ||
		len(p.Cases) != 1 || p.Cases[0].Place != "Irlande" {
		t.Errorf("the outsider sees %+v", p)
	}
	call(t, h, owner, "GET", path, "", 200, &q)
	if q.Name != "potager suspendu" || q.Claims != 6 || len(q.Debates) != 3 || q.Definition == "" || len(q.Cases) != 2 {
		t.Errorf("the owner sees %+v", q)
	}
	if m := ideasOf(t, h, outsider); !slices.Contains(m.names(), "serre enterrée") || slices.Contains(m.names(), "potager suspendu") {
		t.Errorf("the map of the outsider: %v", m.names())
	}

	// What moderators hide leaves the page.
	for _, id := range statementsOf(t, h, open) {
		report := made(t, h, owner, "/api/v1/reports", js(map[string]string{"target_type": "statement", "target_id": id, "reason": "SPAM"}))
		call(t, h, admin, "POST", "/api/v1/moderation/reports/"+report+"/actions", `{"action":"HIDE","reason":"off topic"}`, 201, nil)
	}
	refused(t, h, refusedCase{outsider, "GET", path, "", 404, "not_found"})
	call(t, h, owner, "GET", path, "", 200, &q)
	if q.Claims != 4 {
		t.Errorf("hidden claims count: %d", q.Claims)
	}
	call(t, h, owner, "DELETE", path, "", 204, nil)
}

// What camps dispute, grant and cite is gathered from their exchanges.
func TestIdeaOfCamps(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	debate := func(question, issue string) string {
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Moulins", "question": question, "kind": "DELIBERATION", "language": "fr",
			"participants": "MODELS", "answers": []string{"Il faut un moulin communal partout"}}), 201, &d)
		var x struct {
			Exchange campsView
			Secret   string
		}
		call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/exchanges", `{"model":"Model X","max_turns":12,"camps":true}`, 201, &x)
		end := func(rest map[string]any) {
			t.Helper()
			rest["number"] = len(x.Exchange.Turns) + 1
			v := campsView{}
			asModel(t, h, x.Secret, "POST", "/api/v1/llm/exchange/turns", js(rest), 200, &v)
			x.Exchange = v
		}
		say := func(kind, target, text string) string {
			t.Helper()
			asModel(t, h, x.Secret, "POST", "/api/v1/llm/debates/"+d.ID+"/proposals", js(map[string]string{"kind": kind, "target": target, "text": text}), 201, nil)
			var said []struct{ ID, Text string }
			call(t, h, ana, "GET", "/api/v1/debates/"+d.ID+"/statements", "", 200, &said)
			for _, s := range said {
				if s.Text == text {
					return s.ID
				}
			}
			t.Fatalf("nobody says %q", text)
			return ""
		}
		end(map[string]any{"issues": []string{issue, "Personne ne veut travailler la nuit"},
			"camps": []any{map[string]any{"name": "Meuniers", "text": "Il faut un moulin communal partout"}, map[string]any{"name": "Boulangers", "text": "Chacun peut acheter sa farine"}}})
		at, other := x.Exchange.Issues[0].ID, x.Exchange.Issues[1].ID
		reason := say("REASON", x.Exchange.Camps[0].Answer.ID, "Le moulin communal du Danemark nourrit la vallée "+question)
		stance := func(holds bool, why string) map[string]any {
			return map[string]any{"stances": []any{map[string]any{"issue": at, "holds": holds, "reason": why}, map[string]any{"issue": other, "holds": true}}}
		}
		end(stance(true, "La farine locale coûte moins"))
		granting := stance(false, "Le vent manque souvent")
		granting["granted"] = []string{reason}
		asModel(t, h, x.Secret, "POST", "/api/v1/llm/exchange/checks", js(map[string]any{"before": 3, "checks": []any{map[string]string{"claim": reason, "fact": "Un moulin nourrit la vallée",
			"verdict": "CONFIRMED", "finding": "C’est écrit", "url": "https://www.example.org/moulin"}}}), 200, nil)
		end(granting)
		return d.ID
	}
	d := debate("Faut-il moudre ici ?", "Un moulin communal annuel rapporte beaucoup de farine aux grandes vallées")
	e := debate("Que vaut un moulin communal ?", "Un moulin communal hydraulique rapporte beaucoup de farine aux grandes vallées")
	idea := made(t, h, ana, "/api/v1/ideas", `{"name":"moulin communal"}`)
	var p ideaPageView
	call(t, h, "", "GET", "/api/v1/ideas/"+idea, "", 200, &p)
	if len(p.Issues) != 1 || len(p.Issues[0].Debates) != 2 || len(p.Issues[0].Stances) != 4 || p.Issues[0].Stances[0].Reason != "La farine locale coûte moins" {
		t.Errorf("the same issue in both, and none that all agree on: %+v", p.Issues)
	}
	if len(p.Agreed) != 2 || p.Agreed[0].By[0].Camp != "Boulangers" || p.Agreed[0].Claim.Camp != "Meuniers" || p.Agreed[0].Claim.Check == nil {
		t.Errorf("granted: %+v", p.Agreed)
	}
	if len(p.Cases) != 1 || p.Cases[0].Place != "Danemark" || len(p.Cases[0].Claims) != 2 || p.Cases[0].Claims[0].Check == nil || p.Cases[0].Claims[0].Check.Verdict != "CONFIRMED" {
		t.Errorf("cited: %+v", p.Cases)
	}
	if len(p.Debates) != 2 || p.Debates[0].State != "RUNNING" || p.Debates[0].ID == p.Debates[1].ID || !strings.Contains(d+e, p.Debates[0].ID) {
		t.Errorf("the debates: %+v", p.Debates)
	}
	call(t, h, ana, "DELETE", "/api/v1/ideas/"+idea, "", 204, nil)
}
