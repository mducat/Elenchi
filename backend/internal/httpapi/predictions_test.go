package httpapi

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
)

type predictionsSeen struct {
	CanAdd      bool `json:"can_add"`
	Predictions []struct {
		ID, Measure, Author string
		SealedAt            *string `json:"sealed_at"`
		Needs               []string
		Separates           bool
		CanChange           bool `json:"can_change"`
		CanForecast         bool `json:"can_forecast"`
		CanObject           bool `json:"can_object"`
		CanSeal             bool `json:"can_seal"`
		CanRead             bool `json:"can_read"`
		CanSettle           bool `json:"can_settle"`
		Forecasts           []struct {
			ID, Side, Author    string
			Why                 *string
			Verdict, Afterwards *string
			Stale               bool
			CanChange           bool `json:"can_change"`
			CanExplain          bool `json:"can_explain"`
		}
		Objections []struct {
			ID, Text string
			ToResult bool `json:"to_result"`
			Reply    *string
			CanReply bool `json:"can_reply"`
		}
		Result *struct {
			Outcome, Reader string
			SettledAt       *string `json:"settled_at"`
		}
	}
}

func TestVerdicts(t *testing.T) {
	at := func(v float64) pgtype.Float8 { return pgtype.Float8{Float64: v, Valid: true} }
	none := pgtype.Float8{}
	for _, c := range []struct {
		low, high pgtype.Float8
		margin    float64
		readings  []float64
		want      api.ForecastVerdict
	}{
		{at(100), none, 5, []float64{120}, api.ForecastHeld},
		{at(100), none, 5, []float64{80}, api.ForecastMissed},
		{at(100), none, 5, []float64{95}, api.ForecastTooClose},
		{at(100), none, 5, []float64{105}, api.ForecastTooClose},
		{at(100), none, 0, []float64{100}, api.ForecastHeld}, // « at least »
		{none, at(100), 0, []float64{100}, api.ForecastHeld},
		{none, at(100), 0, []float64{100.1}, api.ForecastMissed},
		{at(10), at(20), 1, []float64{15}, api.ForecastHeld},
		{at(10), at(20), 1, []float64{20.5}, api.ForecastTooClose},
		{at(10), at(20), 1, []float64{25}, api.ForecastMissed},
		{at(100), none, 5, []float64{120, 80}, api.ForecastAmbiguous},
		{at(100), none, 5, []float64{120, 102}, api.ForecastAmbiguous},
		{at(100), none, 5, []float64{120, 130}, api.ForecastHeld},
	} {
		readings := []api.PredictionReading{}
		for _, v := range c.readings {
			readings = append(readings, api.PredictionReading{Value: v})
		}
		if got := verdictOf(c.low, c.high, c.margin, readings); got != c.want {
			t.Errorf("%v to %v, ±%v, read %v: %s, want %s", c.low, c.high, c.margin, c.readings, got, c.want)
		}
	}
}

func TestPredictions(t *testing.T) {
	h := devServer(t)
	hs := handles("ana", "ben", "cleo")
	ana, ben, cleo := hs[0], hs[1], hs[2]
	type obj = map[string]any
	pool, err := pgx.Connect(context.Background(), os.Getenv("ELENCHI_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close(context.Background())
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	day := func(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly) }
	var d idOnly
	call(t, h, ana, "POST", "/api/v1/debates", js(obj{"title": "Rénover", "question": "Comment rénover ?", "kind": "DELIBERATION", "language": "fr"}), 201, &d)
	path := "/api/v1/debates/" + d.ID + "/predictions"
	refuse := func(who, method, path string, body any, want int, code string) {
		t.Helper()
		if got, c := status(t, h, who, method, path, js(body)); got != want || c != code {
			t.Fatalf("%s %s: %d %s, want %d %s", method, path, got, c, want, code)
		}
	}
	var x predictionsSeen
	do := func(who, method, path string, body any) {
		t.Helper()
		x = predictionsSeen{}
		call(t, h, who, method, path, js(body), 200, &x)
	}
	look := func(who string) {
		t.Helper()
		x = predictionsSeen{}
		call(t, h, who, "GET", path, "", 200, &x)
	}

	// What it takes to write one.
	measure := obj{"past": false, "measure": "Rénovations d’ampleur aidées en 2027", "unit": "logements", "margin": 5000, "due": day(200), "void_if": "l’aide est supprimée"}
	with := func(more obj) obj {
		out := obj{}
		for k, v := range measure {
			out[k] = v
		}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	refuse("", "POST", path, measure, 401, "unauthenticated")
	refuse(ben, "POST", path, with(obj{"due": day(-3)}), 400, "wrong_date")
	refuse(ben, "POST", path, with(obj{"past": true}), 400, "wrong_date")
	refuse(ben, "POST", path, with(obj{"url": "http://localhost/x"}), 400, "not_a_page")
	refuse(ben, "POST", path, with(obj{"void_if": "     "}), 400, "text_required")
	do(ben, "POST", path, measure)
	p := x.Predictions[0]
	one := path + "/" + p.ID
	if got := strings.Join(p.Needs, " "); got != "PAGE DISAGREEMENT" || !p.CanChange || p.CanSeal || p.Author != ben {
		t.Fatalf("a new prediction: %+v", p)
	}

	// Each side says what it expects.
	refuse(cleo, "POST", one+"/forecasts", obj{"side": "Obliger", "why": "l’obligation suffit"}, 400, "threshold_required")
	refuse(cleo, "POST", one+"/forecasts", obj{"side": "Obliger", "low": 5, "high": 2, "why": "l’obligation suffit"}, 400, "threshold_required")
	do(ben, "POST", one+"/forecasts", obj{"side": "Aider", "low": 150000, "why": "le reste à charge baisse"})
	do(cleo, "POST", one+"/forecasts", obj{"side": "Obliger", "low": 120000, "why": "l’obligation arrive"})
	if x.Predictions[0].Separates {
		t.Fatal("both sides expect more: nothing separates them")
	}
	refuse(cleo, "POST", one+"/forecasts", obj{"side": "aider", "high": 1, "why": "je parle pour eux"}, 409, "side_taken")
	do(cleo, "POST", one+"/forecasts", obj{"side": "Obliger", "high": 90000, "why": "sans obligation, rien ne bouge"})
	if p = x.Predictions[0]; !p.Separates || len(p.Forecasts) != 2 {
		t.Fatalf("forecasts: %+v", p)
	}

	// The measure is argued about, and changed: the others say again what they expect.
	do(cleo, "POST", one+"/objections", obj{"text": "l’aide compte aussi les gestes seuls"})
	objection := x.Predictions[0].Objections[0].ID
	refuse(cleo, "PUT", one, measure, 403, "not_your_prediction")
	do(ben, "PUT", one, with(obj{"url": "https://www.anah.gouv.fr/chiffres"}))
	p = x.Predictions[0]
	if got := strings.Join(p.Needs, " "); got != "REPLIES NEW_FORECASTS" || p.Forecasts[0].Stale || !p.Forecasts[1].Stale {
		t.Fatalf("after a change: %+v", p)
	}
	refuse(cleo, "POST", one+"/objections/"+objection+"/reply", obj{"text": "oui"}, 403, "not_your_prediction")
	do(ben, "POST", one+"/objections/"+objection+"/reply", obj{"text": "seules les rénovations d’ampleur comptent"})
	refuse(ben, "POST", one+"/objections/"+objection+"/reply", obj{"text": "encore"}, 409, "answered")
	refuse(ana, "POST", one+"/seal", obj{}, 409, "not_ready")
	do(cleo, "POST", one+"/forecasts", obj{"side": "Obliger", "high": 90000, "why": "sans obligation, rien ne bouge"})
	refuse(ben, "POST", one+"/seal", obj{}, 403, "not_runner")
	do(ana, "POST", one+"/seal", obj{})

	// Sealed, nothing changes any more, and it outlives the conclusion of the debate.
	if p = x.Predictions[0]; p.SealedAt == nil || p.CanChange || p.CanForecast || p.CanObject || len(p.Needs) != 0 {
		t.Fatalf("sealed: %+v", p)
	}
	refuse(ben, "PUT", one, measure, 409, "sealed")
	refuse(ana, "DELETE", one, obj{}, 409, "sealed")
	refuse(ben, "POST", one+"/forecasts", obj{"side": "Aider", "low": 1, "why": "plus facile"}, 409, "sealed")
	refuse(cleo, "DELETE", one+"/forecasts/"+p.Forecasts[1].ID, obj{}, 409, "sealed")
	refuse(cleo, "POST", one+"/objections", obj{"text": "trop tard"}, 409, "cannot_object")
	do(ben, "POST", path, with(obj{"measure": "Une autre, pas scellée"}))
	other := path + "/" + x.Predictions[1].ID
	exec("UPDATE debate SET concluded_at = now() WHERE id = $1", d.ID)
	refuse(ben, "POST", path, measure, 409, "debate_concluded")
	refuse(ben, "PUT", other, measure, 409, "debate_concluded")
	refuse(ana, "DELETE", other, obj{}, 409, "debate_concluded")

	// Its date comes. Somebody reads the figure, somebody else contests how.
	read := obj{"outcome": "READ", "readings": []obj{{"value": 84000}}, "url": "https://www.anah.gouv.fr/chiffres"}
	refuse(cleo, "POST", one+"/result", read, 409, "too_early")
	exec("UPDATE prediction SET due = $2 WHERE id = $1", p.ID, day(0))
	refuse(cleo, "POST", one+"/result", obj{"outcome": "READ", "url": "https://www.anah.gouv.fr/chiffres"}, 400, "figure_required")
	refuse(cleo, "POST", one+"/result", obj{"outcome": "READ", "readings": []obj{{"value": 84000}}}, 400, "source_needed")
	refuse(cleo, "POST", one+"/result", obj{"outcome": "VOID"}, 400, "text_required")
	do(cleo, "POST", one+"/result", read)
	if f := x.Predictions[0].Forecasts; *f[0].Verdict != "MISSED" || *f[1].Verdict != "HELD" || f[0].CanExplain {
		t.Fatalf("verdicts: %+v", f)
	}
	refuse(ben, "POST", one+"/result", read, 409, "already_read")
	refuse(ana, "POST", one+"/settlement", obj{}, 409, "still_contestable")
	do(ben, "POST", one+"/objections", obj{"text": "le rapport compte autrement"})
	if o := x.Predictions[0].Objections[1]; !o.ToResult || o.CanReply {
		t.Fatalf("an objection to the figure: %+v", o)
	}
	exec("UPDATE prediction SET result_at = result_at - interval '15 days' WHERE id = $1", p.ID)
	refuse(ben, "POST", one+"/settlement", obj{}, 403, "not_runner")
	refuse(ana, "POST", one+"/settlement", obj{}, 400, "text_required")
	refuse(ben, "POST", one+"/forecasts/"+p.Forecasts[0].ID+"/afterwards", obj{"text": "les artisans manquaient"}, 403, "nothing_to_explain")
	do(ana, "POST", one+"/settlement", obj{"why": "le rapport compte les mêmes logements"})
	refuse(cleo, "POST", one+"/result", read, 409, "settled")
	refuse(cleo, "POST", one+"/forecasts/"+p.Forecasts[0].ID+"/afterwards", obj{"text": "ils avaient tort"}, 403, "nothing_to_explain")
	do(ben, "POST", one+"/forecasts/"+p.Forecasts[0].ID+"/afterwards", obj{"text": "les artisans manquaient"})
	if f := x.Predictions[0].Forecasts[0]; f.Afterwards == nil || x.Predictions[0].Result.SettledAt == nil {
		t.Fatalf("afterwards: %+v", x.Predictions[0])
	}
	look("")
	if x.CanAdd || len(x.Predictions) != 2 || x.Predictions[0].CanObject {
		t.Fatalf("a visitor: %+v", x)
	}

	// What is over can be learnt from, with one side only, if its words are dated. Alone, one settles at once.
	var g idOnly
	call(t, h, ana, "POST", "/api/v1/groups", js(obj{"name": "Rénover", "visibility": "PRIVATE"}), 201, &g)
	call(t, h, ana, "POST", "/api/v1/debates", js(obj{"title": "Rénover", "question": "Comment rénover ?", "kind": "DELIBERATION", "language": "fr", "visibility": "PRIVATE", "group_id": g.ID}), 201, &d)
	path = "/api/v1/debates/" + d.ID + "/predictions"
	refuse(ben, "GET", path, nil, 404, "not_found")
	refuse(ben, "POST", path, measure, 404, "not_found")
	do(ana, "POST", path, with(obj{"past": true, "due": "2015-07-31", "margin": 0, "url": "https://www.nao.org.uk/report"}))
	one = path + "/" + x.Predictions[0].ID
	refuse(ana, "PUT", one, with(obj{"due": day(9)}), 400, "other_kind")
	refuse(ana, "POST", one+"/forecasts", obj{"side": "Le ministre", "low": 10000, "why": "l’offre est simple"}, 400, "not_dated")
	refuse(ana, "POST", one+"/forecasts", obj{"side": "Le ministre", "low": 10000, "why": "l’offre est simple", "said_on": "2016-01-01", "said_url": "https://www.gov.uk/x"}, 400, "not_dated")
	do(ana, "POST", one+"/forecasts", obj{"side": "Le ministre", "low": 10000, "why": "l’offre est simple", "said_on": "2013-01-28", "said_url": "https://www.gov.uk/x"})
	do(ana, "POST", one+"/seal", obj{})
	do(ana, "POST", one+"/result", obj{"outcome": "READ", "readings": []obj{{"label": "en cours", "value": 1612}, {"label": "finis", "value": 626}}, "url": "https://www.nao.org.uk/report"})
	do(ana, "POST", one+"/settlement", obj{})
	if f := x.Predictions[0].Forecasts[0]; *f.Verdict != "MISSED" || !f.CanExplain {
		t.Fatalf("a past case: %+v", f)
	}

	// Who leaves takes their words away. What was sealed stays, without their name, but not what nobody else took part in.
	call(t, h, ben, "DELETE", "/api/v1/users/me", "", 202, nil)
	path = strings.TrimSuffix(other, "/"+other[strings.LastIndex(other, "/")+1:])
	look(ana)
	if len(x.Predictions) != 1 || x.Predictions[0].Author != "" || len(x.Predictions[0].Forecasts) != 2 || x.Predictions[0].Forecasts[0].Why != nil || *x.Predictions[0].Forecasts[0].Verdict != "MISSED" {
		t.Fatalf("after an account is deleted: %+v", x)
	}
}
