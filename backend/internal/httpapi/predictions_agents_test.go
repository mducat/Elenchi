package httpapi

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The moderator names a figure once each camp has argued, then each camp says what it expects, in turns that they have anyway.
func TestAgentsPredict(t *testing.T) {
	h := devServer(t)
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	type obj = map[string]any
	type predicting struct {
		campsView
		MayPredict bool                      `json:"may_predict"`
		Prediction *struct{ Measure string } `json:"prediction"`
	}
	var debate, key string
	var x predicting
	start := func(turns int, camps bool) {
		t.Helper()
		var d idOnly
		call(t, h, ana, "POST", "/api/v1/debates", js(obj{"title": "Rénover", "question": "Comment rénover ?", "kind": "DELIBERATION", "language": "fr", "participants": "MODELS", "answers": []string{"Il faut aider"}}), 201, &d)
		var made struct {
			Exchange predicting
			Secret   string
		}
		body := obj{"model": "Model X", "max_turns": turns, "camps": camps}
		call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/exchanges", js(body), 201, &made)
		debate, key, x = "/api/v1/debates/"+d.ID, made.Secret, made.Exchange
	}
	end := func(more obj, code int) {
		t.Helper()
		if more == nil {
			more = obj{}
		}
		more["number"] = len(x.Turns) + 1
		for _, c := range x.Camps {
			if c.Name == x.Next.Camp && code == 200 {
				asModel(t, h, key, "POST", "/api/v1/llm"+strings.TrimPrefix(debate, "/api/v1")+"/proposals", js(obj{"kind": "REASON", "target": c.Answer.ID, "text": fmt.Sprintf("Raison %d", len(x.Turns))}), 201, nil)
			}
		}
		var after predicting
		asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(more), code, &after)
		if code == 200 {
			x = after
		}
	}
	camps := obj{"camps": []obj{{"name": "Aider", "text": "Il faut aider plus"}, {"name": "Obliger", "text": "Il faut obliger"}}}
	figure := func(days int) obj {
		return obj{"prediction": obj{"past": false, "measure": "Logements rénovés", "unit": "logements", "margin": 0, "due": time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly), "void_if": "On compte autrement"}}
	}

	start(12, true)
	if x.MayPredict {
		t.Fatal("nobody argued yet")
	}
	end(camps, 200)
	end(obj{"forecast": obj{"low": 1, "why": "rien n’est demandé"}}, 200) // ignored
	for x.Next.Role != "MODERATOR" {                                      // each camp speaks twice before it
		end(nil, 200)
	}
	if !x.MayPredict {
		t.Fatalf("the moderator may name a figure: %+v", x)
	}
	end(figure(-2), 400)
	end(figure(300), 200)
	if x.Prediction == nil || x.Prediction.Measure != "Logements rénovés" || x.MayPredict {
		t.Fatalf("a camp is asked what it expects: %+v", x)
	}
	end(obj{"forecast": obj{"why": "sans chiffre"}}, 400)
	end(obj{"forecast": obj{"low": 150000, "why": "Le reste à payer baisse"}}, 200)
	if x.Prediction == nil || x.Next.Camp != "Obliger" {
		t.Fatalf("so is the other: %+v", x)
	}
	end(nil, 200) // it has nothing to say of it yet
	if x.Prediction != nil || x.Next.Camp != "Aider" {
		t.Fatalf("it said so already: %+v", x)
	}
	end(nil, 200)
	if x.Prediction == nil {
		t.Fatal("the other can still say it")
	}
	var seen predictionsSeen
	call(t, h, ana, "GET", debate+"/predictions", "", 200, &seen)
	p := seen.Predictions[0]
	if len(p.Forecasts) != 1 || p.Forecasts[0].Side != "Aider" || p.SealedAt != nil || !p.CanChange || strings.Join(p.Needs, " ") != "PAGE DISAGREEMENT" {
		t.Fatalf("what the agents wrote: %+v", p)
	}
	// A person speaks for a side meanwhile: its agent leaves it.
	call(t, h, ana, "POST", debate+"/predictions/"+p.ID+"/forecasts", js(obj{"side": "Obliger", "high": 90000, "why": "Rien ne bouge seul"}), 200, nil)
	end(obj{"forecast": obj{"high": 5, "why": "trop tard"}}, 200)
	if x.MayPredict {
		t.Fatal("one figure is enough")
	}
	call(t, h, ben, "GET", debate+"/predictions", "", 200, &seen)
	if f := seen.Predictions[0].Forecasts; len(f) != 2 || *f[1].Why != "Rien ne bouge seul" {
		t.Fatalf("the words of a person stay: %+v", f)
	}

	// Two sides, for and against, and an exchange too short for it.
	start(12, false)
	end(nil, 200)
	for x.Next != nil && !x.MayPredict && len(x.Turns) < 6 {
		if x.Next.Role != "MODERATOR" {
			asModel(t, h, key, "POST", "/api/v1/llm"+strings.TrimPrefix(debate, "/api/v1")+"/proposals", js(obj{"kind": map[string]string{"FOR": "REASON", "AGAINST": "OBJECTION"}[x.Next.Role], "target": x.Answer.ID, "text": fmt.Sprintf("Texte %d", len(x.Turns))}), 201, nil)
		}
		end(nil, 200)
	}
	end(figure(300), 200)
	end(obj{"forecast": obj{"low": 10, "why": "cela marche"}}, 200)
	call(t, h, ana, "GET", debate+"/predictions", "", 200, &seen)
	if s := seen.Predictions[0].Forecasts[0].Side; s != "Pour" {
		t.Errorf("a side is named in the language of the debate: %q", s)
	}
	start(8, true)
	end(camps, 200)
	for x.Next != nil && x.Next.Role != "MODERATOR" {
		end(nil, 200)
	}
	if x.MayPredict {
		t.Error("the sides only have their last word after that")
	}
}
