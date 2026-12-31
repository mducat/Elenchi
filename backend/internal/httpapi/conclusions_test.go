package httpapi

import (
	"context"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/config"
	"elenchi/internal/store"
)

type conclusionView struct {
	Number      int
	ConcludedBy string `json:"concluded_by"`
	ReopenedBy  string `json:"reopened_by"`
	ReopenedFor string `json:"reopened_for"`
}

type synthesisView struct {
	Hash        string `json:"snapshot_hash"`
	Conclusion  *conclusionView
	Conclusions []conclusionView
	Listed      bool
	Answers     []struct{ Claim, Standing string }
	Questions   []struct{ ID, Claim string }
	Research    []struct{ ID, Title string }
	Counts      struct{ Claims, Arguments, Objections, Pending int }
	People      []string
	Claims      []struct {
		ID, Text string
		Sources  []struct{ ID, Role string }
	}
	Prompts map[string]string
	Sources []struct{ ID, Title string }
}

func (v synthesisView) text(claim string) string {
	for _, c := range v.Claims {
		if c.ID == claim {
			return c.Text
		}
	}
	return ""
}

func synthesisOf(t *testing.T, h http.Handler, user, debate, query string) synthesisView {
	t.Helper()
	var v synthesisView
	call(t, h, user, "GET", "/api/v1/debates/"+debate+"/synthesis"+query, "", 200, &v)
	return v
}

type openView struct {
	ConcludedAt string `json:"concluded_at"`
	CanConclude bool   `json:"can_conclude"`
}

func debateOf(t *testing.T, h http.Handler, user, debate string) (v openView) {
	t.Helper()
	call(t, h, user, "GET", "/api/v1/debates/"+debate, "", 200, &v)
	return v
}

// concludedAt: since when nothing changes in the debate of a claim, as the page of the claim says it.
func concludedAt(t *testing.T, h http.Handler, claim string) string {
	t.Helper()
	var v struct{ Debates []openView }
	call(t, h, "", "GET", "/api/v1/statements/"+claim, "", 200, &v)
	if len(v.Debates) != 1 {
		t.Fatalf("the debates of the claim: %+v", v.Debates)
	}
	return v.Debates[0].ConcludedAt
}

// A debate is concluded on its synthesis, which stays as it was on that day.
func TestConclusion(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "dan", "admin")
	ana, ben, cleo, dan, admin := hs[0], hs[1], hs[2], hs[3], hs[4]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	d, claim, argument := newArgument(t, h, ana)
	conclude, reopen := "/api/v1/debates/"+d+"/conclusions", "/api/v1/debates/"+d+"/reopening"
	on := func(v synthesisView) string { return js(map[string]string{"snapshot_hash": v.Hash}) }

	draft := synthesisOf(t, h, "", d, "")
	if draft.Conclusion != nil || len(draft.Conclusions) != 0 || draft.Listed || len(draft.Answers) != 1 || draft.Answers[0].Claim != claim || draft.Counts.Pending != 1 {
		t.Fatalf("before anything is reviewed: %+v", draft)
	}
	if a, b, c := debateOf(t, h, ana, d), debateOf(t, h, cleo, d), debateOf(t, h, admin, d); !a.CanConclude || b.CanConclude || !c.CanConclude || a.ConcludedAt != "" {
		t.Errorf("who can conclude: its author %+v, a passer-by %+v, an administrator %+v", a, b, c)
	}
	refused(t, h, refusedCase{ana, "POST", conclude, on(draft), 422, "nothing_to_conclude"},
		refusedCase{cleo, "POST", conclude, on(draft), 403, "cannot_conclude"},
		refusedCase{"", "POST", conclude, on(draft), 401, "unauthenticated"},
		refusedCase{ben, "POST", reopen, `{"reason":"Nothing to reopen"}`, 409, "not_concluded"})

	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	call(t, h, dan, "POST", "/api/v1/statements/"+claim+"/sources", `{"role":"SUPPORTS","source":{"source_type":"INSTITUTIONAL_DOCUMENT","title":"The yearly report"}}`, 201, nil)
	var other idOnly
	call(t, h, ben, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"The winter was mild","kind":"FACT","language":"en"}`, 201, &other)
	call(t, h, ben, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": other.ID, "target_statement_id": claim, "rationale": "Another cause explains it"}), 201, nil)
	call(t, h, ben, "POST", "/api/v1/tasks", js(map[string]string{"debate_id": d, "title": "Find the temperatures", "closure_criteria": "a table is quoted"}), 201, nil)
	refused(t, h, refusedCase{ana, "POST", conclude, on(draft), 409, "debate_changed"})
	if n := awaiting(t, h, ana, d); n != 1 {
		t.Errorf("%d proposals await ana", n)
	}

	read := synthesisOf(t, h, ana, d, "")
	var n struct{ Number int }
	call(t, h, ana, "POST", conclude, on(read), 201, &n)
	first := synthesisOf(t, h, "", d, "")
	if n.Number != 1 || first.Conclusion == nil || first.Conclusion.Number != 1 || first.Conclusion.ConcludedBy != ana || first.Hash != read.Hash {
		t.Fatalf("concluded: %+v, then %+v", n, first.Conclusion)
	}
	if first.Answers[0].Standing != "ACCEPTED" || first.Counts.Arguments != 1 || first.Counts.Objections != 1 || first.Counts.Pending != 1 ||
		!slices.Equal(first.People, []string{ana, ben, dan}) || len(first.Research) != 1 || first.Research[0].Title != "Find the temperatures" ||
		len(first.Sources) != 1 || first.Sources[0].Title != "The yearly report" || len(first.Questions) == 0 || first.Prompts[first.Questions[0].ID] == "" {
		t.Errorf("the synthesis: %+v", first)
	}
	if at := debateOf(t, h, "", d).ConcludedAt; at == "" || concludedAt(t, h, claim) != at || awaiting(t, h, ana, d) != 0 {
		t.Error("the debate and its claims should say it is concluded, and nothing await a review")
	}
	refused(t, h, refusedCase{ana, "POST", conclude, on(read), 409, "debate_concluded"},
		refusedCase{ben, "POST", reopen, `{"reason":"  new    "}`, 422, "reason_required"},
		refusedCase{"", "POST", reopen, `{"reason":"Somebody found the figures"}`, 401, "unauthenticated"})
	told := func(who, what string) (count int) {
		var l notifList
		call(t, h, who, "GET", "/api/v1/notifications", "", 200, &l)
		for _, x := range l.Items {
			if x.Type == what && x.SubjectID == d && x.Text == "Feature test" {
				count++
			}
		}
		return count
	}
	if a, b, c, d := told(ana, "DEBATE_CONCLUDED"), told(ben, "DEBATE_CONCLUDED"), told(cleo, "DEBATE_CONCLUDED"), told(dan, "DEBATE_CONCLUDED"); a != 0 || b != 1 || c != 0 || d != 1 {
		t.Errorf("told that it is concluded: its author %d, two participants %d and %d, a passer-by %d", a, b, d, c)
	}

	// Reopened, the debate goes on; the synthesis of that day does not.
	call(t, h, ben, "POST", reopen, `{"reason":" Somebody found the figures "}`, 204, nil)
	refused(t, h, refusedCase{ben, "POST", reopen, `{"reason":"Somebody found the figures"}`, 409, "not_concluded"})
	if told(ana, "DEBATE_REOPENED") != 1 || debateOf(t, h, "", d).ConcludedAt != "" || concludedAt(t, h, claim) != "" || awaiting(t, h, ana, d) != 1 {
		t.Error("the debate should be open again, and its participants told")
	}
	call(t, h, ana, "PUT", "/api/v1/inferences/"+argument+"/withdrawal", "", 204, nil)
	if kept := synthesisOf(t, h, "", d, "?number=1"); len(kept.Prompts) != len(first.Prompts) || kept.Counts.Arguments != 1 {
		t.Errorf("without the argument, the synthesis of that day: %+v", kept)
	}
	call(t, h, ana, "DELETE", "/api/v1/inferences/"+argument+"/withdrawal", "", 204, nil)
	call(t, h, ana, "POST", "/api/v1/statements/"+claim+"/revisions", `{"text":"The measure cut emissions","reason":"plainer"}`, 201, nil)
	call(t, h, ben, "POST", "/api/v1/statements/"+claim+"/sources", `{"role":"CONTESTS","source":{"source_type":"INSTITUTIONAL_DOCUMENT","title":"A later report"}}`, 201, nil)
	now := synthesisOf(t, h, "", d, "")
	if now.Conclusion != nil || now.Answers[0].Claim == claim || now.text(now.Answers[0].Claim) != "The measure cut emissions" || len(now.Sources) != 2 {
		t.Errorf("the debate now: %+v", now)
	}
	if len(now.Conclusions) != 1 || now.Conclusions[0].ReopenedBy != ben || now.Conclusions[0].ReopenedFor != "Somebody found the figures" {
		t.Errorf("its conclusions: %+v", now.Conclusions)
	}
	if kept := synthesisOf(t, h, "", d, "?number=1"); kept.Hash != first.Hash || kept.text(claim) != "The measure reduced emissions" || len(kept.Sources) != 1 {
		t.Errorf("the synthesis of that day: %+v", kept)
	}

	call(t, h, ana, "POST", conclude, on(now), 201, &n)
	if last := synthesisOf(t, h, "", d, ""); n.Number != 2 || last.Conclusion.Number != 2 || len(last.Conclusions) != 2 || last.Conclusions[0].Number != 2 {
		t.Errorf("concluded again: %d, %+v", n.Number, last.Conclusions)
	}
	refused(t, h, refusedCase{"", "GET", "/api/v1/debates/" + d + "/synthesis?number=3", "", 404, "not_found"})

	// Moderation still hides words, and the reason to reopen belongs to whoever wrote it.
	var report idOnly
	call(t, h, ben, "POST", "/api/v1/reports", js(map[string]string{"target_type": "statement", "target_id": claim, "reason": "SPAM"}), 201, &report)
	call(t, h, admin, "POST", "/api/v1/moderation/reports/"+report.ID+"/actions", `{"action":"HIDE","reason":"not a claim"}`, 201, nil)
	if got := synthesisOf(t, h, "", d, "?number=1").text(claim); got != "[Hidden by moderation]" {
		t.Errorf("a hidden claim reads %q", got)
	}
	var export struct {
		Texts []struct{ Kind, About, Text string }
	}
	call(t, h, ben, "GET", "/api/v1/users/me/export", "", 200, &export)
	if !slices.ContainsFunc(export.Texts, func(x struct{ Kind, About, Text string }) bool {
		return x.Kind == "REOPENING" && x.About == d && x.Text == "Somebody found the figures"
	}) {
		t.Errorf("the export of ben: %+v", export.Texts)
	}
	call(t, h, ben, "DELETE", "/api/v1/users/me", "", 202, nil)
	if after := synthesisOf(t, h, "", d, ""); !slices.Equal(after.People, []string{ana, dan}) {
		t.Errorf("who took part, once one of them left: %v", after.People)
	}
}

// Whatever would change something in a concluded debate is refused, whichever way it comes.
func TestConcludedDebateStays(t *testing.T) {
	hs := handles("ana", "ben", "admin")
	ana, ben, admin := hs[0], hs[1], hs[2]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	d, claim, argument := newArgument(t, h, ana)
	call(t, h, ben, "POST", "/api/v1/inferences/"+argument+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	var other, objection, task idOnly
	call(t, h, ben, "POST", "/api/v1/debates/"+d+"/statements", `{"text":"The winter was mild","kind":"FACT","language":"en"}`, 201, &other)
	call(t, h, ben, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": other.ID, "target_statement_id": claim, "rationale": "Another cause explains it"}), 201, &objection)
	call(t, h, ben, "POST", "/api/v1/tasks", js(map[string]string{"debate_id": d, "title": "Find the temperatures", "closure_criteria": "a table is quoted"}), 201, &task)
	var post struct {
		ID string `json:"contribution_id"`
	}
	call(t, h, ben, "POST", "/api/v1/debates/"+d+"/contributions", `{"text":"The winter was mild that year.","language":"en"}`, 202, &post)
	var questions []idOnly
	call(t, h, ana, "GET", "/api/v1/debates/"+d+"/critical-questions", "", 200, &questions)
	call(t, h, ana, "POST", "/api/v1/debates/"+d+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, d, "").Hash}), 201, nil)

	ids := map[string]string{"debateId": d, "statementId": claim, "inferenceId": argument, "conflictId": objection.ID,
		"contributionId": post.ID, "cqId": questions[0].ID, "taskId": task.ID, "labelId": uuid.NewString(), "proposalId": uuid.NewString(), "otherId": other.ID, "exchangeId": uuid.NewString(), "checkId": uuid.NewString(), "resolutionId": uuid.NewString(), "pointId": claim, "predictionId": uuid.NewString(), "forecastId": uuid.NewString(), "objectionId": uuid.NewString(), "watchId": uuid.NewString()}
	bodies := map[string]string{
		"/conflicts":                                          js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": claim, "target_statement_id": other.ID, "rationale": "It was not that mild"}),
		"/debates/{debateId}/settings":                        `{"participants":"BOTH","conclude":"RUNNERS","reopen":"ANYONE","themes":"RUNNERS","reword":"RUNNERS","repeats":"RULES","llm_gaps":[]}`,
		"/debates/{debateId}/exchanges":                       `{"model":"Model X","max_turns":6}`,
		"/debates/{debateId}/checks/{checkId}/contest":        `{"text":"The page says otherwise"}`,
		"/debates/{debateId}/situation/{factId}/contest":      `{"text":"The page says otherwise"}`,
		"/debates/{debateId}/resolutions":                     `{"model":"Model X"}`,
		"/debates/{debateId}/resolutions/{resolutionId}/turn": `{"number":1,"content":{}}`,
		"/tasks": js(map[string]string{"debate_id": d, "title": "Find the wind too", "closure_criteria": "a table is quoted"}),
	}
	// These change nothing in a debate, or open and conclude it. Models are refused in TestLLMAccess. What a conclusion stops of a
	// prediction, whose date can come later, is in TestPredictions.
	allowed := strings.Fields(`moderateDebate createDebate concludeDebate reopenDebate previewAnalysis readAnswers findSimilarDebates findSource acceptStatement unacceptStatement
		acceptInference unacceptInference setOwnView deleteOwnView deleteMySide visitDebate choosePointView createEvaluation createValueProfile createReport markNotificationsRead actOnReport
		appealModerationAction decideAppeal setUserRole createGroup joinGroup rotateGroupInvite setGroupMemberRole removeGroupMember
		dismissIntegritySignal deleteMe deleteDocument letAgentsRead reconcile unreconcile nameClaims changeClaimSet deleteClaimSet
		createLLMKey revokeLLMKey linkConnector unlinkConnector useConnector proposeToDebate endTurn addFactChecks addFindings addSituation sayPlainly writeMyCalculation readForAgent calculateForAgent takeAside startComparison runComparison judgeMatch endComparison endResolutionTurn setDebateThemes setMySettings
		readPagesAgain addPageReading setFactUse ruleOnFact followPages openIdea defineIdea closeIdea nameIdea removeIdeaName dismissExpression proposeExpressionAgain
		addPrediction changePrediction deletePrediction setForecast deleteForecast explainForecast objectToPrediction replyToPredictionObjection sealPrediction openPredictionPage setPredictionResult settlePrediction`)
	spec, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`\{(\w+)\}`)
	refusesAll := func(but []string, code string) {
		t.Helper()
		tried := 0
		for path, item := range spec.Paths.Map() {
			for method, op := range item.Operations() {
				if method == "GET" || slices.ContainsFunc(but, func(id string) bool { return strings.EqualFold(id, op.OperationID) }) {
					continue
				}
				tried++
				to := param.ReplaceAllStringFunc(path, func(p string) string { return ids[strings.Trim(p, "{}")] })
				refused(t, h, refusedCase{ana, method, "/api/v1" + to, bodies[path], 409, code})
			}
		}
		if tried < 30 {
			t.Errorf("only %d operations tried", tried)
		}
	}
	refusesAll(allowed, "debate_concluded")

	// What they make of it is theirs alone.
	call(t, h, ana, "PUT", "/api/v1/statements/"+claim+"/acceptance", "", 204, nil)
	call(t, h, ana, "PUT", "/api/v1/users/me/reconciliations/"+objection.ID, "", 204, nil)
	call(t, h, ana, "POST", "/api/v1/users/me/claim-sets", js(map[string]any{"debate_id": d, "name": "Lessons", "claims": []string{claim}}), 201, nil)
	// A claim that an open debate has too can change there.
	e, _, _ := newArgument(t, h, ana)
	call(t, h, ana, "POST", "/api/v1/debates/"+e+"/inferences", js(map[string]any{"scheme": "causal_reasoning", "premise_ids": []string{claim}, "conclusion_id": statementsOf(t, h, e)[0]}), 201, nil)

	// Once it is archived, it is not concluded again, nor reopened, and what could still come after a conclusion does not.
	call(t, h, admin, "POST", "/api/v1/debates/"+e+"/moderation", `{"action":"ARCHIVE","reason":"A test"}`, 201, nil)
	call(t, h, admin, "POST", "/api/v1/debates/"+d+"/moderation", `{"action":"ARCHIVE","reason":"A test"}`, 201, nil)
	later := strings.Fields(`concludeDebate reopenDebate setDebateThemes readPagesAgain addPageReading setFactUse ruleOnFact followPages addPrediction changePrediction
		deletePrediction setForecast deleteForecast explainForecast objectToPrediction replyToPredictionObjection sealPrediction openPredictionPage setPredictionResult settlePrediction`)
	refusesAll(slices.DeleteFunc(allowed, func(id string) bool { return slices.Contains(later, id) }), "debate_archived")
	call(t, h, ana, "DELETE", "/api/v1/statements/"+claim+"/acceptance", "", 204, nil)
}

func statementsOf(t *testing.T, h http.Handler, debate string) (ids []string) {
	t.Helper()
	var list []idOnly
	call(t, h, "", "GET", "/api/v1/debates/"+debate+"/statements", "", 200, &list)
	for _, s := range list {
		ids = append(ids, s.ID)
	}
	return ids
}

// The members of a group conclude and reopen its debates among themselves.
func TestConclusionInAGroup(t *testing.T) {
	hs := handles("owner", "member", "outsider")
	owner, member, outsider := hs[0], hs[1], hs[2]
	h := devServer(t)
	var g groupView
	call(t, h, owner, "POST", "/api/v1/groups", `{"name":"Class 4B","description":"Civics"}`, 201, &g)
	call(t, h, member, "POST", "/api/v1/groups/join", js(map[string]string{"code": g.InviteCode}), 200, nil)
	var d, reason, answer, argument idOnly
	call(t, h, member, "POST", "/api/v1/debates", js(map[string]string{"title": "Homework", "question": "Should homework be optional?", "kind": "DELIBERATION", "group_id": g.ID, "visibility": "PRIVATE"}), 201, &d)
	base := "/api/v1/debates/" + d.ID
	call(t, h, member, "POST", base+"/statements", `{"text":"Homework widens inequalities","kind":"FACT","language":"en"}`, 201, &reason)
	call(t, h, member, "POST", base+"/statements", `{"text":"Homework should be optional","kind":"NORM","language":"en"}`, 201, &answer)
	call(t, h, member, "POST", base+"/inferences", js(map[string]any{"scheme": "consequences", "premise_ids": []string{reason.ID}, "conclusion_id": answer.ID}), 201, &argument)
	call(t, h, owner, "POST", "/api/v1/inferences/"+argument.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	hash := js(map[string]string{"snapshot_hash": synthesisOf(t, h, member, d.ID, "").Hash})
	unseen := func() {
		t.Helper()
		refused(t, h, refusedCase{outsider, "GET", base + "/synthesis", "", 404, "not_found"},
			refusedCase{outsider, "POST", base + "/conclusions", hash, 404, "not_found"},
			refusedCase{outsider, "POST", base + "/reopening", `{"reason":"Let me in this debate"}`, 404, "not_found"},
			refusedCase{outsider, "POST", base + "/statements", `{"text":"Homework is fine","kind":"FACT","language":"en"}`, 404, "not_found"},
			refusedCase{outsider, "POST", "/api/v1/inferences/" + argument.ID + "/review", `{"decision":"VALIDATE"}`, 404, "not_found"})
	}
	unseen()
	call(t, h, owner, "POST", base+"/conclusions", hash, 201, nil) // who did not open it, but moderates the group
	unseen()
}

// What was attached to a claim before it was reworded is still its own.
func TestSynthesisOfRewordedClaims(t *testing.T) {
	hs := handles("ana", "ben")
	ana, ben := hs[0], hs[1]
	h := devServer(t)
	d, claim, _ := newArgument(t, h, ana)
	base := "/api/v1/debates/" + d
	say := func(text string) (st idOnly) {
		call(t, h, ben, "POST", base+"/statements", js(map[string]string{"text": text, "kind": "FACT", "language": "en"}), 201, &st)
		return st
	}
	reword := func(id, text string) (st idOnly) {
		call(t, h, ben, "POST", "/api/v1/statements/"+id+"/revisions", js(map[string]string{"text": text, "reason": "plainer"}), 201, &st)
		return st
	}
	sourced, answer := say("The winter was mild"), say("The figures come from the agency")
	call(t, h, ben, "POST", "/api/v1/statements/"+sourced.ID+"/sources", `{"role":"SUPPORTS","source":{"source_type":"INSTITUTIONAL_DOCUMENT","title":"The yearly report"}}`, 201, nil)
	var questions []idOnly
	call(t, h, ana, "GET", base+"/critical-questions", "", 200, &questions)
	call(t, h, ben, "POST", "/api/v1/critical-questions/"+questions[0].ID+"/answers", js(map[string]string{"mode": "ANSWER", "answer_statement_id": answer.ID}), 200, nil)
	sourced, answer = reword(sourced.ID, "It was a mild winter"), reword(answer.ID, "The agency published the figures")
	call(t, h, ben, "POST", "/api/v1/conflicts", js(map[string]string{"debate_id": d, "kind": "REBUT", "source_statement_id": sourced.ID, "target_statement_id": claim, "rationale": "Another cause explains it"}), 201, nil)

	v := synthesisOf(t, h, "", d, "")
	if v.text(sourced.ID) != "It was a mild winter" || len(v.Sources) != 1 {
		t.Errorf("the source given for the former words: %+v", v.Sources)
	}
	if v.text(answer.ID) != "The agency published the figures" || v.Prompts[questions[0].ID] == "" {
		t.Errorf("the answer to the question: %+v", v.Claims)
	}
}

// Past the size that is read, the latest claims are left out with their arguments, and the
// synthesis still reads.
func TestSynthesisBeyondTheSizeRead(t *testing.T) {
	h := devServer(t)
	d, _, _ := newArgument(t, h, handles("ana")[0])
	st, err := store.Open(context.Background(), os.Getenv("ELENCHI_TEST_DATABASE_URL"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Pool.Exec(context.Background(), `WITH made AS (
		INSERT INTO statement (id, text, kind, language, granularity, created_at)
		SELECT gen_random_uuid(), 'Claim number ' || i, 'FACT', 'en', (SELECT granularity FROM statement LIMIT 1), now() - interval '1 day'
		FROM generate_series(1, $2::int) i RETURNING id)
		INSERT INTO debate_statement (debate_id, statement_id) SELECT $1::uuid, id FROM made`, d, store.MaxSnapshotRows); err != nil {
		t.Fatal(err)
	}
	if v := synthesisOf(t, h, "", d, ""); v.Counts.Arguments != 0 || v.Counts.Claims != store.MaxSnapshotRows {
		t.Fatalf("counts = %+v", v.Counts)
	}
}
