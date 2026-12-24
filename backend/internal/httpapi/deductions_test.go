package httpapi

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/google/uuid"

	"elenchi/internal/db"
	"elenchi/internal/vocabulary"
)

type deductionView struct {
	Key, Text, Kind, Strength string
	Steps                     []string
	From, Proposals, Against  []struct {
		ID       string
		Disputed bool
	}
}

func TestDeductions(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	s, h := platformServer(t, nil)
	ctx := context.Background()
	if err := vocabulary.Sync(ctx, s.Store); err != nil {
		t.Fatal(err)
	}
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Ded","question":"Faut-il un péage ?","kind":"DELIBERATION","language":"fr"}`, 201, &d)
	base := "/api/v1/debates/" + d.ID
	add := func(text, kind string) string {
		t.Helper()
		var st idOnly
		body, _ := json.Marshal(map[string]string{"text": text, "kind": kind, "language": "fr"})
		call(t, h, ana, "POST", base+"/statements", string(body), 201, &st)
		return st.ID
	}
	list := func(who string) map[string]deductionView {
		t.Helper()
		var found []deductionView
		call(t, h, who, "GET", base+"/deductions", "", 200, &found)
		out := map[string]deductionView{}
		for _, x := range found {
			out[x.Key] = x
		}
		return out
	}
	review := func(who, key string, accept bool, text string) (int, string) {
		t.Helper()
		m := map[string]any{"key": key, "accept": accept}
		if text != "" {
			m["text"] = text
		}
		body, _ := json.Marshal(m)
		return status(t, h, who, "POST", base+"/deductions/review", string(body))
	}

	charge := add("Le péage urbain réduit le trafic routier", "FACT")
	traffic := add("Le trafic routier est la principale source de NO2", "FACT")
	demand := add("Il faut un péage urbain", "NORM")
	const key = "quantite− objet=no2 cause=peage-urbain"
	got, ok := list(ben)[key]
	if !ok {
		t.Fatalf("nothing deduced: %+v", list(ben))
	}
	if got.Kind != "FACT" || got.Strength != "LIKELY" || len(got.Steps) == 0 || len(got.From) != 2 || got.From[0].Disputed {
		t.Errorf("deduction: %+v", got)
	}
	if len(got.Proposals) != 1 || got.Proposals[0].ID != demand {
		t.Errorf("proposals: %+v", got.Proposals)
	}
	add("Le péage urbain ne réduit pas le trafic routier", "FACT")
	for _, f := range list(ben)[key].From {
		if f.Disputed != (f.ID == charge) {
			t.Errorf("disputed: %+v", f)
		}
	}

	if code, _ := review("", key, true, ""); code != 401 {
		t.Errorf("anonymous review: %d", code)
	}
	if code, _ := review(ben, "nothing", true, ""); code != 404 {
		t.Errorf("unknown deduction: %d", code)
	}
	if code, _ := review(ben, key, false, ""); code != 200 {
		t.Fatalf("reject: %d", code)
	}
	if _, ok := list(ben)[key]; ok {
		t.Error("still shown to the person who rejected it")
	}
	if _, ok := list(ana)[key]; !ok {
		t.Error("hidden from someone who did not reject it")
	}

	var published struct {
		StatementID uuid.UUID `json:"statement_id"`
		InferenceID uuid.UUID `json:"inference_id"`
	}
	call(t, h, ana, "POST", base+"/deductions/review",
		`{"key":"`+key+`","accept":true,"text":"Un péage urbain fait baisser le NO2"}`, 200, &published)
	if _, ok := list(ana)[key]; ok {
		t.Error("still shown once accepted")
	}
	if code, what := review(ana, key, true, ""); code == 200 {
		t.Errorf("accepted twice: %s", what)
	}
	debate := uuid.MustParse(d.ID)
	statements, err := s.Store.Q.ListDebateStatements(ctx, db.ListDebateStatementsParams{DebateID: debate, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(statements, func(x db.Statement) bool {
		return x.ID == published.StatementID && x.Text == "Un péage urbain fait baisser le NO2" && x.Status == db.EditorialStatusUNVERIFIED
	}) {
		t.Errorf("statement not published: %+v", statements)
	}
	inferences, err := s.Store.Q.ListDebateInferences(ctx, db.ListDebateInferencesParams{DebateID: debate, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(inferences) != 1 || inferences[0].ID != published.InferenceID || inferences[0].ConclusionID != published.StatementID ||
		inferences[0].ReviewStatus != db.ReviewStatusPROPOSED {
		t.Errorf("argument: %+v", inferences)
	}
	rows, err := s.Store.Q.ListDebatePremises(ctx, debate)
	if err != nil {
		t.Fatal(err)
	}
	var premises []string
	for _, p := range rows {
		premises = append(premises, p.StatementID.String())
	}
	if len(premises) != 2 || !slices.Contains(premises, charge) || !slices.Contains(premises, traffic) {
		t.Errorf("premises: %v", premises)
	}
}
