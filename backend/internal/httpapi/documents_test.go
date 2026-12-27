package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/config"
	"elenchi/internal/documents"
	"elenchi/internal/store"
)

// upload adds a file and gives the status, the code of a refusal and the document.
func upload(t *testing.T, h http.Handler, user, debate, name string, data []byte) (int, string, api.Document) {
	t.Helper()
	r := httptest.NewRequest("POST", "http://app.test/api/v1/debates/"+debate+"/documents?name="+url.QueryEscape(name), bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/octet-stream")
	if user != "" {
		r.Header.Set(DevUserHeader, user)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var e struct{ Code string }
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	var d api.Document
	if w.Code == 201 {
		if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code, e.Code, d
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../documents/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// board is a private debate of ana's group, which ben and cleo joined, with a claim that a public debate has too.
func board(t *testing.T, h http.Handler, ana, ben, cleo, outsider string) (debate, public, claim string) {
	t.Helper()
	var g struct {
		ID         string
		InviteCode string `json:"invite_code"`
	}
	call(t, h, ana, "POST", "/api/v1/groups", `{"name":"The board"}`, 201, &g)
	for _, who := range []string{ben, cleo} {
		call(t, h, who, "POST", "/api/v1/groups/join", `{"code":"`+g.InviteCode+`"}`, 200, nil)
	}
	public, claim, _ = newArgument(t, h, outsider)
	var d, own, argument idOnly
	call(t, h, ana, "POST", "/api/v1/debates", `{"title":"Board","question":"Do we rotate the chair?","kind":"DELIBERATION","group_id":"`+g.ID+`","visibility":"PRIVATE"}`, 201, &d)
	call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"The chair should rotate","kind":"NORM","language":"en"}`, 201, &own)
	call(t, h, ana, "POST", "/api/v1/debates/"+d.ID+"/inferences", `{"scheme":"causal_reasoning","premise_ids":["`+claim+`"],"conclusion_id":"`+own.ID+`"}`, 201, &argument)
	call(t, h, ben, "POST", "/api/v1/inferences/"+argument.ID+"/review", `{"decision":"VALIDATE"}`, 200, nil)
	return d.ID, public, claim
}

func TestDocuments(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "zoe", "admin")
	ana, ben, cleo, zoe, admin := hs[0], hs[1], hs[2], hs[3], hs[4]
	h := devServerWith(t, func(c *config.Config) { c.AdminHandles = []string{admin} })
	debate, public, claim := board(t, h, ana, ben, cleo, zoe)
	base := "/api/v1/debates/" + debate + "/documents"

	code, _, rules := upload(t, h, ben, debate, `C:\boards\Statutes.pdf`, fixture(t, "statutes.pdf"))
	if code != 201 || rules.Name != "Statutes.pdf" || rules.Kind != api.DocumentPDF || rules.Pages == 0 || rules.Passages == 0 || rules.AddedBy != ben || !rules.Removable {
		t.Fatalf("%d %+v", code, rules)
	}
	code, _, table := upload(t, h, ana, debate, "meetings.xlsx", fixture(t, "meetings.xlsx"))
	if code != 201 || len(table.Sheets) == 0 || table.Sheets[0].Rows < 2 || table.Sheets[0].Columns < 2 {
		t.Fatalf("%d %+v", code, table)
	}

	// What is read.
	var part, sheet, found api.DocumentPart
	call(t, h, cleo, "GET", base+"/"+rules.Id.String(), "", 200, &part)
	if len(part.Passages) != rules.Passages || part.Document.Removable {
		t.Errorf("%d passages, removable: %v", len(part.Passages), part.Document.Removable)
	}
	var said api.DocumentPassage
	for _, p := range part.Passages {
		if strings.HasPrefix(p.Text, "Ils sont rééligibles") {
			said = p
		}
	}
	call(t, h, cleo, "GET", base+"/"+rules.Id.String()+"?find="+url.QueryEscape("RÉÉLIGIBLES"), "", 200, &found)
	if len(found.Passages) != 1 || found.Passages[0] != said {
		t.Errorf("found %+v", found.Passages)
	}
	call(t, h, cleo, "GET", base+"/"+table.Id.String()+"?from=2", "", 200, &sheet)
	if len(sheet.Rows) != table.Sheets[0].Rows-1 || sheet.Rows[0].Number != 2 {
		t.Errorf("%+v", sheet.Rows)
	}

	// Quotes.
	cite := func(doc api.Document, body string) (int, string) {
		t.Helper()
		return status(t, h, cleo, "POST", base+"/"+doc.Id.String()+"/citations", body)
	}
	at, _ := json.Marshal(said.Position)
	for range 2 { // said twice, kept once
		if code, what := cite(rules, `{"statement_id":"`+claim+`","position":`+string(at)+`,"quote":"rééligibles  une fois"}`); code != 204 {
			t.Fatal(code, what)
		}
	}
	if code, what := cite(table, `{"statement_id":"`+claim+`","sheet":1,"cells":"b2:a1"}`); code != 204 {
		t.Fatal(code, what)
	}
	for body, want := range map[string]string{
		`{"statement_id":"` + claim + `","position":` + string(at) + `,"quote":"rééligibles deux fois"}`: "not_in_document",
		`{"statement_id":"` + claim + `","position":99999,"quote":"une fois"}`:                           "not_in_document",
		`{"statement_id":"` + claim + `","position":` + string(at) + `}`:                                 "invalid_request",
		`{"statement_id":"` + uuid.NewString() + `","position":` + string(at) + `,"quote":"une fois"}`:   "not_in_debate",
		`{"statement_id":"` + claim + `","sheet":1,"cells":"A1","position":1,"quote":"une fois"}`:        "invalid_request",
		`{"statement_id":"` + claim + `","sheet":1,"cells":"A1"}`:                                        "not_in_document",
	} {
		if _, what := cite(rules, body); what != want {
			t.Errorf("%s: %s, want %s", body, what, want)
		}
	}
	if _, what := cite(table, `{"statement_id":"`+claim+`","sheet":1,"cells":"A1:ZZ9000"}`); what != "not_in_document" {
		t.Error(what)
	}
	quotes := func(user string) []api.DocumentCitation {
		t.Helper()
		var out []api.DocumentCitation
		call(t, h, user, "GET", "/api/v1/statements/"+claim+"/document-citations", "", 200, &out)
		return out
	}
	q := quotes(ben)
	if len(q) != 2 || *q[0].Quote != "rééligibles une fois" || *q[0].Page != said.Page || *q[0].Document != "Statutes.pdf" || q[0].Removable ||
		*q[1].Cells != "A1:B2" || len(*q[1].Values) != 2 || (*q[1].Values)[1][0] != sheet.Rows[0].Cells[0] {
		t.Fatalf("%+v", q)
	}

	// Nobody else learns anything: the claim is public, not what quotes it.
	call(t, h, admin, "GET", "/api/v1/debates/"+debate, "", 200, nil) // which an administrator opens
	for _, who := range []string{"", zoe, admin} {
		if got := quotes(who); len(got) != 0 {
			t.Errorf("%q reads %+v", who, got)
		}
		for _, path := range []string{base, base + "/" + rules.Id.String(), base + "/" + rules.Id.String() + "/file"} {
			if code, _ := status(t, h, who, "GET", path, ""); code != 404 && (who != "" || code != 401) {
				t.Errorf("%q gets %s: %d", who, path, code)
			}
		}
		if code, _, _ := upload(t, h, who, debate, "a.txt", []byte("Hello")); code != 404 && (who != "" || code != 401) {
			t.Errorf("%q adds a document: %d", who, code)
		}
	}
	for _, path := range []string{"/debates/" + public + "/graph", "/debates/" + public + "/export?format=jsonld", "/debates/" + debate + "/export?format=jsonld", "/debates/" + debate + "/feed", "/discover", "/statements/" + claim} {
		w := do(h, req{method: "GET", path: "/api/v1" + path, header: map[string]string{DevUserHeader: ana}})
		if w.Code != 200 || strings.Contains(w.Body.String(), "Statutes") || strings.Contains(w.Body.String(), "une fois") {
			t.Errorf("%s: %d, or it tells about a document", path, w.Code)
		}
	}

	// The file.
	w := do(h, req{method: "GET", path: base + "/" + rules.Id.String() + "/file", header: map[string]string{DevUserHeader: cleo}})
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), fixture(t, "statutes.pdf")) || w.Header().Get("Content-Disposition") != "attachment; filename=Statutes.pdf" || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Errorf("%d %v", w.Code, w.Header())
	}

	// Who removes what. Nothing of a deleted document stays, but that it was quoted.
	refused(t, h,
		refusedCase{ben, "DELETE", "/api/v1/debates/" + debate + "/document-citations/" + q[0].Id.String(), "", 403, "not_your_document"},
		refusedCase{cleo, "DELETE", base + "/" + rules.Id.String(), "", 403, "not_your_document"})
	call(t, h, cleo, "DELETE", "/api/v1/debates/"+debate+"/document-citations/"+q[1].Id.String(), "", 204, nil)
	call(t, h, ana, "DELETE", base+"/"+rules.Id.String(), "", 204, nil) // she runs the group
	if q = quotes(ben); len(q) != 1 || q[0].DocumentId != nil || q[0].Document != nil || q[0].Quote != nil || q[0].Page != nil {
		t.Errorf("%+v", q)
	}
	st, err := store.Open(context.Background(), os.Getenv("ELENCHI_TEST_DATABASE_URL"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var left int
	if err := st.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM document WHERE id = $1) + (SELECT count(*) FROM document_passage WHERE document_id = $1) + (SELECT count(*) FROM document_citation WHERE document_id = $1)`, rules.Id).Scan(&left); err != nil || left != 0 {
		t.Error(left, err)
	}
	refused(t, h, refusedCase{ana, "GET", base + "/" + rules.Id.String(), "", 404, "not_found"})
}

func TestDocumentsRefused(t *testing.T) {
	hs := handles("ana", "ben", "cleo", "zoe")
	ana, ben, cleo, zoe := hs[0], hs[1], hs[2], hs[3]
	h := devServer(t)
	debate, public, _ := board(t, h, ana, ben, cleo, zoe)

	if code, _, _ := upload(t, h, zoe, public, "a.txt", []byte("Hello")); code != 404 {
		t.Errorf("a public debate takes a document: %d", code)
	}
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"scan.pdf", fixture(t, "scan.pdf"), "document_no_text"},
		{"locked.pdf", fixture(t, "locked.pdf"), "document_locked"},
		{"page.html", []byte("<p>Hello</p>"), "document_kind"},
		{"rules.pdf", []byte("Hello"), "document_broken"},
		{"/.txt", []byte("Hello"), "document_name"},
		{"long.txt", make([]byte, documents.MaxBytes+1), "document_too_big"},
	} {
		if code, what, _ := upload(t, h, ana, debate, c.name, c.data); code != 422 || what != c.want {
			t.Errorf("%s: %d %s, want %s", c.name, code, what, c.want)
		}
	}
	// Longer than any other request may be.
	if code, what, _ := upload(t, h, ana, debate, "long.txt", bytes.Repeat([]byte("A line of the minutes.\n\n"), 1<<16)); code != 422 || what != "document_too_big" {
		t.Errorf("%d %s", code, what) // for its passages
	}
	var last api.Document
	for i := range maxDocuments + 1 {
		code, what, d := upload(t, h, ben, debate, "note.txt", []byte("Hello"))
		if want := map[bool]int{true: 201, false: 409}[i < maxDocuments]; code != want {
			t.Fatalf("document %d: %d %s", i+1, code, what)
		} else if code == 201 {
			last = d
		}
	}

	// A concluded debate takes no document, and can still lose one.
	call(t, h, ana, "POST", "/api/v1/debates/"+debate+"/conclusions", js(map[string]string{"snapshot_hash": synthesisOf(t, h, ana, debate, "").Hash}), 201, nil)
	call(t, h, ben, "DELETE", "/api/v1/debates/"+debate+"/documents/"+last.Id.String(), "", 204, nil)
	if code, what, _ := upload(t, h, ben, debate, "note.txt", []byte("Hello")); code != 409 || what != "debate_concluded" {
		t.Errorf("%d %s", code, what)
	}
}
