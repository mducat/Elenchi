package httpapi

import (
	"net/http"
	"testing"
)

type taskView struct {
	ID, Title, Status string
	ClosureCriteria   string `json:"closure_criteria"`
	Outcome           *struct{ Status, Note, Author string }
}

func tasksOf(t *testing.T, h http.Handler, user, debate string) (out []taskView) {
	t.Helper()
	call(t, h, user, "GET", "/api/v1/debates/"+debate+"/tasks", "", 200, &out)
	return out
}

// A research is started on an open question. Anybody ends it, with what it came to, and anybody
// takes it up again.
func TestResearch(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	d, _, _ := newArgument(t, h, ana)
	other, _, _ := newArgument(t, h, ana)
	var cqs []struct {
		ID     string
		TaskID string `json:"task_id"`
	}
	questions := "/api/v1/debates/" + d + "/critical-questions"
	call(t, h, ana, "GET", questions, "", 200, &cqs)
	start := func(debate, title string) string {
		return js(map[string]string{"debate_id": debate, "critical_question_id": cqs[0].ID, "title": title, "closure_criteria": "a table for each month is quoted"})
	}
	refused(t, h, refusedCase{ana, "POST", "/api/v1/tasks", start(d, "    "), 422, "research_incomplete"},
		refusedCase{ana, "POST", "/api/v1/tasks", start(other, "Find the monthly figures"), 422, "debate_mismatch"})
	var task taskView
	call(t, h, ana, "POST", "/api/v1/tasks", start(d, "Find the monthly figures"), 201, &task)
	call(t, h, ben, "GET", questions, "", 200, &cqs)
	if cqs[0].TaskID != task.ID || task.Status != "OPEN" || task.Outcome != nil {
		t.Fatalf("started: %+v, on %+v", task, cqs[0])
	}
	refused(t, h, refusedCase{ben, "POST", "/api/v1/tasks", start(d, "Find them again"), 409, "already_searched"})
	if got := tasksOf(t, h, ben, d); len(got) != 1 {
		t.Fatalf("a refused research was kept: %+v", got)
	}

	told := func() (n int) {
		t.Helper()
		var l notifList
		call(t, h, ana, "GET", "/api/v1/notifications", "", 200, &l)
		for _, x := range l.Items {
			if x.Type == "RESEARCH_ENDED" && x.ActorHandle == ben && x.Text == "Find the monthly figures" && x.SubjectID == task.ID {
				n++
			}
		}
		return n
	}
	is := func(when, status, came, note, by string) {
		t.Helper()
		got := tasksOf(t, h, ben, d)[0]
		if got.Status != status || (got.Outcome == nil) != (came == "") ||
			got.Outcome != nil && (got.Outcome.Status != came || got.Outcome.Note != note || got.Outcome.Author != by) {
			t.Errorf("%s: %+v, %+v", when, got, got.Outcome)
		}
	}
	outcome := "/api/v1/tasks/" + task.ID + "/outcome"
	refused(t, h, refusedCase{ben, "PUT", outcome, `{"status":"DONE","note":"  found    "}`, 422, "outcome_required"},
		refusedCase{ben, "PUT", outcome, `{"status":"OPEN","note":"Nothing to see here"}`, 400, "invalid_request"},
		refusedCase{"", "PUT", outcome, `{"status":"DONE","note":"The agency has them"}`, 401, "unauthenticated"})
	call(t, h, ben, "DELETE", outcome, "", 204, nil) // still open: nothing to take up again
	is("refused", "OPEN", "", "", "")

	call(t, h, ben, "PUT", outcome, `{"status":"DONE","note":" The agency has them since 2019 "}`, 204, nil)
	is("ended", "DONE", "DONE", "The agency has them since 2019", ben)
	if told() != 1 {
		t.Errorf("its author was told %d times", told())
	}
	refused(t, h, refusedCase{ana, "PUT", outcome, `{"status":"ABANDONED","note":"Nobody has them"}`, 409, "research_over"})

	call(t, h, ana, "DELETE", outcome, "", 204, nil)
	is("taken up again", "OPEN", "DONE", "The agency has them since 2019", ben)
	call(t, h, ana, "PUT", outcome, `{"status":"ABANDONED","note":"They stop in 2021"}`, 204, nil)
	is("given up", "ABANDONED", "ABANDONED", "They stop in 2021", ana)
	if told() != 1 {
		t.Error("its author was told what they did themselves")
	}

	var export struct{ Texts []struct{ Kind, Text string } }
	call(t, h, ana, "GET", "/api/v1/users/me/export", "", 200, &export)
	wrote := map[string]string{}
	for _, x := range export.Texts {
		wrote[x.Kind] = x.Text
	}
	if wrote["RESEARCH"] != "Find the monthly figures\na table for each month is quoted" || wrote["OUTCOME"] != "They stop in 2021" {
		t.Errorf("export: %q", wrote)
	}
}

func TestResearchOfAPrivateDebate(t *testing.T) {
	hs := handles("ana", "eve")
	ana, eve := hs[0], hs[1]
	d := newDiscussion(t, ana, nil)
	var g idOnly
	call(t, d.h, ana, "POST", "/api/v1/groups", `{"name":"Conseil","visibility":"PRIVATE"}`, 201, &g)
	secret := newDiscussion(t, ana, map[string]any{"group_id": g.ID, "visibility": "PRIVATE"})
	body := js(map[string]string{"debate_id": secret.debate, "title": "Lire le bail", "closure_criteria": "le loyer est connu"})
	var task taskView
	call(t, secret.h, ana, "POST", "/api/v1/tasks", body, 201, &task)
	outcome := "/api/v1/tasks/" + task.ID + "/outcome"
	refused(t, secret.h, refusedCase{eve, "POST", "/api/v1/tasks", body, 404, "not_found"},
		refusedCase{eve, "PUT", outcome, `{"status":"DONE","note":"Neuf cents euros"}`, 404, "not_found"},
		refusedCase{eve, "DELETE", outcome, "", 404, "not_found"})
	call(t, secret.h, ana, "PUT", outcome, `{"status":"DONE","note":"Neuf cents euros"}`, 204, nil)
}
