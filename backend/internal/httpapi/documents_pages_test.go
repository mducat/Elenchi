package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "elenchi/internal/apigen"
	"elenchi/internal/webpage"
)

func TestPageIsCopied(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/guide":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<title>Guide / 2026</title><main><h1>Composing a board</h1><p>We advise to keep some elected members.</p></main><script>steal()</script>"))
		case "/files/statutes.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(fixture(t, "statutes.pdf"))
		case "/app":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<div id=root></div>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	var pages Pages = webpage.ForTests()
	h := devServerOf(t, func(s *Server) { s.Pages = pages })
	hs := handles("ana", "ben", "cleo", "zoe")
	ana, ben, cleo, zoe := hs[0], hs[1], hs[2], hs[3]
	debate, public, claim := board(t, h, ana, ben, cleo, zoe)
	base := "/api/v1/debates/" + debate + "/documents"
	at := func(p string) string { return `{"url":"` + site.URL + p + `"}` }

	var d api.Document
	call(t, h, ben, "POST", base+"/page", at("/guide"), 201, &d)
	if d.Kind != api.DocumentSITE || d.Name != "Guide / 2026" || d.Url == nil || *d.Url != site.URL+"/guide" || d.Passages != 2 || d.ForAgents {
		t.Fatalf("%+v", d)
	}
	var part api.DocumentPart
	call(t, h, cleo, "GET", base+"/"+d.Id.String(), "", 200, &part)
	if len(part.Passages) != 2 || !part.Passages[0].Title || part.Passages[1].Text != "We advise to keep some elected members." {
		t.Fatalf("%+v", part.Passages)
	}
	call(t, h, ben, "POST", base+"/"+d.Id.String()+"/citations", `{"statement_id":"`+claim+`","position":2,"quote":"keep some elected members"}`, 204, nil)
	w := do(h, req{method: "GET", path: base + "/" + d.Id.String() + "/file", header: map[string]string{DevUserHeader: cleo}})
	if got := w.Header(); got.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(got.Get("Content-Disposition"), "attachment") || !strings.Contains(got.Get("Content-Disposition"), "2026.html") {
		t.Errorf("a page is downloaded, never opened: %v", got)
	}

	// Agents know where it is from and how it begins, and that none of them opened it.
	_, theirs := boardOfAgents(t, h, ana, ben, cleo)
	call(t, h, ben, "POST", "/api/v1/debates/"+theirs+"/documents/page", at("/guide"), 201, &d)
	call(t, h, ben, "PUT", "/api/v1/debates/"+theirs+"/documents/"+d.Id.String()+"/agents", `{"allowed":true}`, 200, nil)
	var made struct{ Secret string }
	call(t, h, ben, "POST", "/api/v1/debates/"+theirs+"/exchanges", `{"model":"Model X","max_turns":6}`, 201, &made)
	var have api.AgentDocuments
	asModel(t, h, made.Secret, "GET", "/api/v1/llm/documents", "", 200, &have)
	if p := have.Documents[0].Page; p == nil || p.Url != site.URL+"/guide" || p.Beginning != "We advise to keep some elected members." || have.Documents[0].Opened {
		t.Errorf("%+v", have.Documents[0])
	}

	call(t, h, ben, "POST", base+"/page", at("/files/statutes.pdf"), 201, &d)
	if d.Kind != api.DocumentPDF || d.Name != "statutes.pdf" || d.Pages != 3 || d.Url == nil {
		t.Errorf("%+v", d)
	}

	refused(t, h,
		refusedCase{ben, "POST", base + "/page", at("/none"), 422, "page_unreachable"},
		refusedCase{ben, "POST", base + "/page", at("/app"), 422, "page_no_text"},
		refusedCase{zoe, "POST", base + "/page", at("/guide"), 404, "not_found"},
		refusedCase{zoe, "POST", "/api/v1/debates/" + public + "/documents/page", at("/guide"), 404, "not_found"})

	// What a real server does: neither this machine nor its network.
	pages = webpage.New()
	h = devServerOf(t, func(s *Server) { s.Pages = pages })
	refused(t, h,
		refusedCase{ben, "POST", base + "/page", at("/guide"), 422, "page_address"},
		refusedCase{ben, "POST", base + "/page", `{"url":"http://localhost/"}`, 422, "page_unreachable"},
		refusedCase{ben, "POST", base + "/page", `{"url":"file:///etc/passwd"}`, 422, "page_address"})
	h = devServerOf(t, func(*Server) {})
	refused(t, h, refusedCase{ben, "POST", base + "/page", at("/guide"), 503, "pages_off"})
}
