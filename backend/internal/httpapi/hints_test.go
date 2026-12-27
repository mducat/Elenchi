package httpapi

import "testing"

func TestArgumentHints(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	type hint struct {
		Argument, Conclusion, Kind, Words string
		Premises                          []string
	}
	for _, c := range []struct {
		lang string
		want int
	}{{"fr", 2}, {"en", 0}} {
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Hints", "question": "Faut-il un péage urbain ?", "kind": "DELIBERATION", "language": c.lang}), 201, &d)
		debate := "/api/v1/debates/" + d.ID
		say := func(text string) string {
			t.Helper()
			var s idOnly
			call(t, h, ana, "POST", debate+"/statements", js(map[string]any{"text": text, "kind": "FACT", "language": c.lang}), 201, &s)
			return s.ID
		}
		claim := say("Le péage urbain réduit le trafic automobile du centre.")
		argue := func(reason string) {
			t.Helper()
			call(t, h, ana, "POST", debate+"/inferences", js(map[string]any{"scheme": "sign", "premise_ids": []string{reason}, "conclusion_id": claim}), 201, nil)
		}
		argue(say("Les conducteurs renoncent au trajet quand le péage est cher."))
		argue(say("À Stockholm, le péage a réduit le trafic d'un cinquième."))
		apart := say("Les cantines scolaires servent des repas chauds aux enfants.")
		argue(apart)
		var got []hint
		call(t, h, "", "GET", debate+"/argument-hints", "", 200, &got)
		if len(got) != c.want {
			t.Fatalf("%s: %+v", c.lang, got)
		}
		for _, x := range got {
			fits := x.Kind == "NO_LINK" && x.Words == "" && x.Premises[0] == apart || x.Kind == "EXAMPLE" && x.Words == "À Stockholm" && x.Premises[0] != apart
			if !fits || x.Conclusion != claim || len(x.Premises) != 1 {
				t.Errorf("%s: %+v", c.lang, x)
			}
		}
	}
}
