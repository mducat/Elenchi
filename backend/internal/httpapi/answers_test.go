package httpapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/vocabulary"
)

type moveView struct {
	ID, Author, State string
	Claims            []struct{ ID, Text string }
}

type answersView struct {
	Answers []struct {
		StatementID          string `json:"statement_id"`
		Text, Kind, Standing string
		Reasons, Objections  []moveView
		Removable            bool
	}
	Unlinked []struct {
		StatementID string `json:"statement_id"`
		Text        string
		With        int
	}
	Suggested []struct {
		StatementID string `json:"statement_id"`
		Text        string
	}
}

type linkView struct {
	StatementID string `json:"statement_id"`
	InferenceID string `json:"inference_id"`
	ConflictID  string `json:"conflict_id"`
}

func TestAnswers(t *testing.T) {
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	s, h := platformServer(t, nil)
	if err := vocabulary.Sync(context.Background(), s.Store); err != nil {
		t.Fatal(err)
	}
	body := func(m map[string]any) string {
		b, _ := json.Marshal(m)
		return string(b)
	}
	const closing, toll = "Il faut fermer le centre aux voitures", "Il faut instaurer un péage"
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", body(map[string]any{"title": "Centre", "question": "Faut-il fermer le centre aux voitures ou instaurer un péage ?",
		"kind": "DELIBERATION", "language": "fr", "answers": []string{closing, toll, "il faut instaurer un péage."}}), 201, &d)
	base := "/api/v1/debates/" + d.ID
	read := func(who string) answersView {
		t.Helper()
		var v answersView
		call(t, h, who, "GET", base+"/answers", "", 200, &v)
		return v
	}
	v := read(ana)
	if len(v.Answers) != 2 || v.Answers[0].Text != closing || v.Answers[1].Text != toll || v.Answers[0].Kind != "NORM" ||
		v.Answers[0].Standing != "UNARGUED" || !v.Answers[0].Removable || len(v.Unlinked)+len(v.Suggested) != 0 {
		t.Fatalf("answers given with the debate: %+v", v)
	}
	if v := read(""); v.Answers[0].Removable {
		t.Error("a visitor may remove an answer")
	}
	first, second := v.Answers[0].StatementID, v.Answers[1].StatementID

	// A claim is a reason for an answer or an objection to it, once someone says so.
	var air idOnly
	call(t, h, ben, "POST", base+"/statements", `{"text":"Le trafic pollue l'air","kind":"FACT","language":"fr"}`, 201, &air)
	if v := read(ben); len(v.Unlinked) != 1 || v.Unlinked[0].StatementID != air.ID {
		t.Fatalf("unlinked: %+v", v.Unlinked)
	}
	var reason, objection linkView
	call(t, h, ben, "POST", base+"/answers/"+first+"/claims", body(map[string]any{"side": "FOR", "statement_id": air.ID}), 201, &reason)
	call(t, h, ben, "POST", base+"/answers/"+first+"/claims", body(map[string]any{"side": "AGAINST", "text": "Les commerces perdraient des clients"}), 201, &objection)
	if reason.StatementID != air.ID || reason.InferenceID == "" || objection.ConflictID == "" {
		t.Fatalf("links: %+v, %+v", reason, objection)
	}
	v = read(ben)
	a := v.Answers[0]
	if len(v.Unlinked) != 0 || len(a.Objections) != 1 || a.Standing != "UNARGUED" || len(a.Reasons) != 1 || a.Reasons[0].State != "PENDING" ||
		a.Reasons[0].Author != ben || a.Reasons[0].Claims[0].Text != "Le trafic pollue l'air" || a.Objections[0].ID != objection.ConflictID || a.Removable {
		t.Fatalf("after linking: %+v", v)
	}

	// Each only counts once someone else has reviewed it.
	call(t, h, cleo, "POST", "/api/v1/inferences/"+reason.InferenceID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	if a := read(ben).Answers[0]; a.Standing != "ACCEPTED" || a.Reasons[0].State != "HOLDS" {
		t.Fatalf("with a reviewed reason: %+v", a)
	}
	call(t, h, cleo, "POST", "/api/v1/conflicts/"+objection.ConflictID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	if a := read(ben).Answers[0]; a.Standing != "REJECTED" || a.Objections[0].State != "HOLDS" {
		t.Fatalf("with a reviewed objection: %+v", a)
	}

	// What the answer rests on, then with its objection supposed refuted.
	support := func(query string) (standing string, claims int, pivots [][]string) {
		t.Helper()
		var v struct {
			Answers []struct {
				StatementID string `json:"statement_id"`
				Standing    string
				Claims      []idOnly
				Pivots      [][]string
			}
		}
		call(t, h, "", "GET", base+"/support"+query, "", 200, &v)
		if len(v.Answers) != 2 || v.Answers[0].StatementID != first || v.Answers[0].Claims[0].ID != first || v.Answers[1].Standing != "UNARGUED" {
			t.Fatalf("support: %+v", v)
		}
		return v.Answers[0].Standing, len(v.Answers[0].Claims), v.Answers[0].Pivots
	}
	if standing, claims, pivots := support(""); standing != "REJECTED" || claims != 3 || len(pivots) != 1 || !slices.Equal(pivots[0], []string{objection.StatementID}) {
		t.Errorf("support: %s, %d claims, %v", standing, claims, pivots)
	}
	if standing, _, pivots := support("?refuted=" + objection.StatementID); standing != "ACCEPTED" || len(pivots) != 1 || !slices.Equal(pivots[0], []string{air.ID}) {
		t.Errorf("without the objection: %s, %v", standing, pivots)
	}

	// The overview and the live feedback start from the answers.
	var sum struct {
		Headline []struct{ Text string }
		Counts   struct{ Answers, Claims int }
	}
	call(t, h, ben, "GET", base+"/summary", "", 200, &sum)
	if len(sum.Headline) == 0 || !strings.HasPrefix(sum.Headline[0].Text, "2 possible answers") || sum.Counts.Answers != 2 || sum.Counts.Claims != 0 {
		t.Errorf("summary: %+v", sum)
	}
	var standing struct {
		Statuses   map[string]string
		MainClaims []string `json:"main_claims"`
		Answers    bool
	}
	call(t, h, ben, "GET", base+"/standing", "", 200, &standing)
	if !standing.Answers || !slices.Equal(standing.MainClaims, []string{first, second}) ||
		standing.Statuses[first] != "REJECTED" || standing.Statuses[second] != "NOT_EVALUATED" {
		t.Errorf("standing: %+v", standing)
	}

	// What is refused.
	var elsewhere, foreign idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Ailleurs","question":"Quelle loi ?","kind":"DELIBERATION","language":"fr"}`, 201, &elsewhere)
	call(t, h, ana, "POST", "/api/v1/debates/"+elsewhere.ID+"/statements", `{"text":"Le train pollue peu","kind":"FACT","language":"fr"}`, 201, &foreign)
	for _, c := range []struct {
		who, path string
		body      map[string]any
		status    int
		code      string
	}{
		{"", "/answers", map[string]any{"text": "Il faut agir"}, 401, "unauthenticated"},
		{ben, "/answers", map[string]any{}, 400, "text_or_statement"},
		{ben, "/answers", map[string]any{"text": closing, "statement_id": air.ID}, 400, "text_or_statement"},
		{ben, "/answers", map[string]any{"text": "IL FAUT FERMER LE CENTRE, aux voitures"}, 409, "already_answer"},
		{ben, "/answers", map[string]any{"statement_id": foreign.ID}, 422, "not_in_debate"},
		{ben, "/answers/" + air.ID + "/claims", map[string]any{"side": "FOR", "text": "Une raison"}, 404, "not_found"},
		{ben, "/answers/" + foreign.ID + "/claims", map[string]any{"side": "FOR", "text": "Une raison"}, 404, "not_found"},
		{ben, "/answers/" + first + "/claims", map[string]any{"side": "FOR", "statement_id": first}, 422, "same_claim"},
		{ben, "/answers/" + first + "/claims", map[string]any{"side": "FOR", "text": "le trafic pollue l’air."}, 409, "already_linked"},
		{ben, "/answers/" + first + "/claims", map[string]any{"side": "AGAINST", "statement_id": objection.StatementID}, 409, "already_linked"},
	} {
		if code, what := status(t, h, c.who, "POST", base+c.path, body(c.body)); code != c.status || what != c.code {
			t.Errorf("POST %s %v: %d %s, want %d %s", c.path, c.body, code, what, c.status, c.code)
		}
	}
	if code, what := status(t, h, ben, "DELETE", base+"/answers/"+first, ""); code != 403 || what != "not_author" {
		t.Errorf("removed by someone else: %d %s", code, what)
	}

	// Rewording an answer keeps it one, and removing it keeps the claim and its arguments.
	var reworded idOnly
	call(t, h, ana, "POST", "/api/v1/statements/"+first+"/revisions", `{"text":"Il faut fermer le centre-ville aux voitures","reason":"plus précis"}`, 201, &reworded)
	if a := read(ana).Answers[0]; a.StatementID != reworded.ID || len(a.Reasons) != 1 || a.Reasons[0].State != "HOLDS" {
		t.Errorf("reworded: %+v", a)
	}
	call(t, h, ana, "DELETE", base+"/answers/"+first, "", 204, nil)
	v = read(ana)
	if len(v.Answers) != 1 || len(v.Unlinked) != 1 || v.Unlinked[0].StatementID != reworded.ID || v.Unlinked[0].With != 2 {
		t.Errorf("removed: %+v", v)
	}
	if code, _ := status(t, h, ana, "DELETE", base+"/answers/"+first, ""); code != 404 {
		t.Errorf("removed twice: %d", code)
	}

	// Two answers found to say the same become one.
	var twin linkView
	call(t, h, ben, "POST", base+"/answers", `{"text":"Il faut faire payer l'entrée du centre"}`, 201, &twin)
	if _, err := s.Store.Q.CreateStatementRelation(context.Background(), db.CreateStatementRelationParams{ID: uuid.New(), Kind: db.StatementRelKindDUPLICATEOF,
		FromID: uuid.MustParse(twin.StatementID), ToID: uuid.MustParse(second), ReviewStatus: db.ReviewStatusVALIDATED, Evidence: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if v := read(ana); len(v.Answers) != 1 {
		t.Errorf("duplicates: %+v", v.Answers)
	}
	call(t, h, ana, "DELETE", base+"/answers/"+twin.StatementID, "", 204, nil)
	if v := read(ana); len(v.Answers) != 0 {
		t.Errorf("both should be gone: %+v", v.Answers)
	}

	for i := range maxAnswers {
		call(t, h, ben, "POST", base+"/answers", body(map[string]any{"text": "Réponse " + string(rune('A'+i))}), 201, nil)
	}
	if code, what := status(t, h, ben, "POST", base+"/answers", `{"text":"Une réponse de trop"}`); code != 422 || what != "too_many_answers" {
		t.Errorf("one too many: %d %s", code, what)
	}
	if v := read(ben); slices.ContainsFunc(v.Unlinked, func(u struct {
		StatementID string `json:"statement_id"`
		Text        string
		With        int
	}) bool {
		return u.Text == "Une réponse de trop"
	}) {
		t.Error("a refused answer left its claim behind")
	}
}

func TestAnswersOfAPrivateDebate(t *testing.T) {
	names := handles("ana", "ben")
	ana, ben := names[0], names[1]
	_, h := platformServer(t, nil)
	var g, d idOnly
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"Quartier"}`, 201, &g)
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Centre","question":"Faut-il fermer le centre ?","kind":"DELIBERATION","language":"fr",
		"answers":["Il faut fermer le centre"],"group_id":"`+g.ID+`","visibility":"PRIVATE"}`, 201, &d)
	all := "/api/v1/debates/" + d.ID + "/answers"
	var v answersView
	call(t, h, ana, "GET", all, "", 200, &v)
	one := all + "/" + v.Answers[0].StatementID
	for _, r := range [][3]string{{"GET", all}, {"POST", all, `{"text":"Il faut agir"}`}, {"DELETE", one}, {"POST", one + "/claims", `{"side":"FOR","text":"Une raison"}`}} {
		if code, what := status(t, h, ben, r[0], r[1], r[2]); code != 404 {
			t.Errorf("%s %s by an outsider: %d %s", r[0], r[1], code, what)
		}
	}
}

func TestSuggestedAnswers(t *testing.T) {
	ana := handles("ana")[0]
	s, h := platformServer(t, nil)
	if err := vocabulary.Sync(context.Background(), s.Store); err != nil {
		t.Fatal(err)
	}
	named := func(body string) []string {
		var out struct{ Answers []string }
		call(t, h, "", "POST", "/api/v1/analysis/answers", body, 200, &out)
		return out.Answers
	}
	if got := named(`{"question":"Faut-il fermer le centre ou instaurer un péage ?"}`); !slices.Equal(got, []string{"Il faut fermer le centre", "Il faut instaurer un péage"}) {
		t.Errorf("French: %q", got)
	}
	if got := named(`{"question":"Should we close the centre?","language":"en"}`); !slices.Equal(got, []string{"We should close the centre"}) {
		t.Errorf("English: %q", got)
	}
	if got := named(`{"question":"Wie geht es?","language":"de"}`); got == nil || len(got) != 0 {
		t.Errorf("no answer: %#v", got)
	}

	// A debate without answers proposes those of its question, in the words of the claim that
	// already says so, then the claims it argues for.
	var d, norm, other, fact, inf idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Centre","question":"Faut-il fermer le centre-ville aux voitures ou réduire la vitesse ?","kind":"DELIBERATION","language":"fr"}`, 201, &d)
	base := "/api/v1/debates/" + d.ID
	add := func(text, kind string, out *idOnly) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"text": text, "kind": kind, "language": "fr"})
		call(t, h, ana, "POST", base+"/statements", string(b), 201, out)
	}
	add("On doit fermer le centre-ville aux voitures", "NORM", &norm)
	add("Il faut agrandir les trottoirs", "NORM", &other)
	add("Les trottoirs sont trop étroits", "FACT", &fact)
	call(t, h, ana, "POST", base+"/inferences", `{"scheme":"consequences","premise_ids":["`+fact.ID+`"],"conclusion_id":"`+other.ID+`"}`, 201, &inf)
	var v answersView
	call(t, h, ana, "GET", base+"/answers", "", 200, &v)
	if len(v.Suggested) != 3 || v.Suggested[0].StatementID != norm.ID || v.Suggested[1].Text != "Il faut réduire la vitesse" ||
		v.Suggested[1].StatementID != "" || v.Suggested[2].StatementID != other.ID {
		t.Fatalf("suggested: %+v", v.Suggested)
	}
	call(t, h, ana, "POST", base+"/answers", `{"statement_id":"`+norm.ID+`"}`, 201, nil)
	call(t, h, ana, "GET", base+"/answers", "", 200, &v)
	if len(v.Answers) != 1 || len(v.Suggested) != 0 {
		t.Fatalf("once it lists answers: %+v", v)
	}

	// As many proposals argued for as the question names answers, in words of their own: they
	// are its answers, even if they compete.
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Usines","question":"Faut-il nationaliser les usines ou les laisser au marché ?","kind":"DELIBERATION","language":"fr"}`, 201, &d)
	base = "/api/v1/debates/" + d.ID
	add("La grande industrie devrait appartenir au public", "NORM", &norm)
	add("La production doit rester privée", "NORM", &other)
	for _, x := range []struct{ reason, claim string }{{"La richesse se concentre", norm.ID}, {"Les prix coordonnent la production", other.ID}} {
		add(x.reason, "FACT", &fact)
		call(t, h, ana, "POST", base+"/inferences", `{"scheme":"consequences","premise_ids":["`+fact.ID+`"],"conclusion_id":"`+x.claim+`"}`, 201, &inf)
	}
	for _, x := range [][2]string{{norm.ID, other.ID}, {other.ID, norm.ID}} {
		call(t, h, ana, "POST", "/api/v1/conflicts", `{"debate_id":"`+d.ID+`","kind":"REBUT","source_statement_id":"`+x[0]+`","target_statement_id":"`+x[1]+`","rationale":"Les deux ne vont pas ensemble"}`, 201, nil)
	}
	call(t, h, ana, "GET", base+"/answers", "", 200, &v)
	if len(v.Suggested) != 2 || v.Suggested[0].StatementID != norm.ID || v.Suggested[1].StatementID != other.ID {
		t.Fatalf("rivals: %+v", v.Suggested)
	}
}
