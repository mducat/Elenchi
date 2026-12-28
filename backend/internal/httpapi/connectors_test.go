package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"elenchi/internal/auth"
)

type connectorAnswer struct {
	Run *struct{ Exchange, Model, Secret string }
}

func TestConnector(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	key := connectorKeyPrefix + auth.RandomToken()
	beat := func(body string, want int) connectorAnswer {
		t.Helper()
		var out connectorAnswer
		asModel(t, h, key, "POST", connectorRoute, body, want, &out)
		return out
	}
	start := func(who string) (debate, exchange, secret string) {
		t.Helper()
		var d idOnly
		call(t, h, who, "POST", "/api/v1/debates", `{"title":"Cars","question":"Should we ban cars?","kind":"DELIBERATION","language":"en","participants":"MODELS","answers":["We should ban cars"]}`, 201, &d)
		var made struct {
			Exchange idOnly
			Secret   string
		}
		call(t, h, who, "POST", "/api/v1/debates/"+d.ID+"/exchanges", `{"model":"Claude Opus","max_turns":12}`, 201, &made)
		return d.ID, made.Exchange.ID, made.Secret
	}
	type runView struct {
		State, Reason string
		Open          bool
	}
	view := func(who, debate string) (run *runView, can bool) {
		t.Helper()
		var all []struct {
			Run    *runView
			CanRun bool `json:"can_run"`
		}
		call(t, h, who, "GET", "/api/v1/debates/"+debate+"/exchanges", "", 200, &all)
		return all[0].Run, all[0].CanRun
	}

	beat(`{}`, 401) // not linked yet
	link := js(map[string]string{"name": "Desk", "key_hash": auth.HashToken(key)})
	var c idOnly
	call(t, h, ana, "POST", "/api/v1/users/me/llm-connectors", link, 201, &c)
	refused(t, h, refusedCase{ben, "POST", "/api/v1/users/me/llm-connectors", link, 409, "connector_taken"})
	refused(t, h, refusedCase{ana, "POST", "/api/v1/users/me/llm-connectors", js(map[string]string{"name": "Desk", "key_hash": key}), 400, "invalid_request"})
	d, x, before := start(ana)
	run := "/api/v1/debates/" + d + "/exchanges/" + x + "/run"
	refused(t, h, refusedCase{ana, "POST", run, "", 409, "no_connector"}) // linked, not open

	// Its key opens nothing else.
	asModel(t, h, key, "GET", "/api/v1/llm/debates", "", 401, nil)
	asModel(t, h, key, "GET", "/api/v1/users/me/llm-connectors", "", 403, nil)

	if beat(`{"opened":true}`, 200).Run != nil {
		t.Fatal("something runs that nobody asked for")
	}
	refused(t, h, refusedCase{ben, "POST", run, "", 403, "not_yours"})

	// What it can speak with, which one that is older does not say.
	type offer struct {
		Name           string
		Paid, Searches bool
		Limit          int
	}
	offers := func() *[]offer {
		t.Helper()
		var all []struct{ Models *[]offer }
		call(t, h, ana, "GET", "/api/v1/users/me/llm-connectors", "", 200, &all)
		return all[0].Models
	}
	if got := offers(); got != nil {
		t.Errorf("models that it did not say: %+v", *got)
	}
	beat(`{"opened":true,"models":[{"name":"Other","paid":true,"searches":false,"limit":1000}]}`, 200)
	beat(`{"opened":true}`, 200)
	if got := offers(); got == nil || len(*got) != 1 || (*got)[0] != (offer{"Other", true, false, 1000}) {
		t.Errorf("its models: %+v", got)
	}
	beat(`{"opened":true,"models":[]}`, 200)
	if got := offers(); got == nil || len(*got) != 0 {
		t.Errorf("without any: %+v", got)
	}
	call(t, h, ana, "POST", run, "", 204, nil)
	refused(t, h, refusedCase{ana, "POST", run, "", 409, "already_running"})
	got := beat(`{}`, 200).Run
	if got == nil || got.Exchange != x || got.Model != "Claude Opus" || got.Secret == before {
		t.Fatalf("got %+v", got)
	}
	asModel(t, h, before, "GET", "/api/v1/llm/exchange", "", 401, nil)
	asModel(t, h, got.Secret, "GET", "/api/v1/llm/exchange", "", 200, nil)
	beat(`{"running":"`+x+`"}`, 200)
	var held struct{ Running, Waiting int }
	if asModel(t, h, key, "GET", connectorRoute, "", 200, &held); held.Running != 1 || held.Waiting != 0 {
		t.Errorf("in hand: %+v", held)
	}
	if r, can := view(ana, d); r == nil || r.State != "RUNNING" || !r.Open || can {
		t.Errorf("its owner sees %+v, %v", r, can)
	}
	if r, can := view(ben, d); r != nil || can {
		t.Errorf("others see where it runs: %+v", r)
	}

	// It stopped: nothing goes on by itself, also once the connector is opened again.
	beat(`{"opened":true,"failed":{"exchange":"`+x+`","reason":"The limit is reached"}}`, 200)
	if r, can := view(ana, d); r.State != "HALTED" || r.Reason != "The limit is reached" || !can {
		t.Errorf("after a failure: %+v, %v", r, can)
	}
	call(t, h, ana, "POST", run, "", 204, nil)
	beat(`{"opened":true}`, 200)
	if r, _ := view(ana, d); r.State != "HALTED" || r.Reason != "" {
		t.Errorf("asked before it was opened again: %+v", r)
	}

	// One that waits for an answer gets what is asked meanwhile.
	d2, x2, _ := start(ana)
	taken := make(chan string, 1)
	go func() {
		taken <- do(h, req{method: "POST", path: connectorRoute, body: `{}`, header: map[string]string{"Authorization": "Bearer " + key}}).Body.String()
	}()
	time.Sleep(200 * time.Millisecond)
	call(t, h, ana, "POST", "/api/v1/debates/"+d2+"/exchanges/"+x2+"/run", "", 204, nil)
	body := <-taken
	if !strings.Contains(body, x2) {
		t.Fatalf("it was not told: %s", body)
	}
	secret := llmKeyPrefix + strings.SplitN(strings.SplitN(body, llmKeyPrefix, 2)[1], `"`, 2)[0]
	asModel(t, h, secret, "GET", "/api/v1/llm/exchange", "", 200, nil)

	// Stopped from the site, then unlinked: it has nothing left.
	refused(t, h, refusedCase{ben, "DELETE", "/api/v1/users/me/llm-connectors/" + c.ID, "", 404, "not_found"})
	call(t, h, ana, "DELETE", "/api/v1/users/me/llm-connectors/"+c.ID, "", http.StatusNoContent, nil)
	asModel(t, h, secret, "GET", "/api/v1/llm/exchange", "", 401, nil)
	beat(`{}`, 401)
	refused(t, h, refusedCase{ana, "POST", "/api/v1/users/me/llm-connectors", link, 409, "connector_taken"})
	if r, can := view(ana, d2); r.State != "HALTED" || !can {
		t.Errorf("once unlinked: %+v, %v", r, can)
	}
}
