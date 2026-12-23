package httpapi

import "testing"

// A statement lists the debates it belongs to, so its page can show its connections.
func TestStatementListsItsDebates(t *testing.T) {
	h := devServer(t)
	var d, s idOnly
	call(t, h, "martin", "POST", "/api/v1/debates", `{"title":"Connections test","question":"Does it connect?","kind":"INQUIRY"}`, 201, &d)
	call(t, h, "martin", "POST", "/api/v1/debates/"+d.ID+"/statements", `{"text":"A connected statement","kind":"FACT","language":"en"}`, 201, &s)
	var detail struct {
		Debates []struct{ ID, Title string } `json:"debates"`
	}
	call(t, h, "leroy", "GET", "/api/v1/statements/"+s.ID, "", 200, &detail)
	if len(detail.Debates) != 1 || detail.Debates[0].ID != d.ID || detail.Debates[0].Title != "Connections test" {
		t.Fatalf("debates = %+v", detail.Debates)
	}
	// A revision keeps the link (it goes through any version of the chain).
	var rev idOnly
	call(t, h, "martin", "POST", "/api/v1/statements/"+s.ID+"/revisions", `{"text":"A connected statement, revised","reason":"wording"}`, 201, &rev)
	call(t, h, "leroy", "GET", "/api/v1/statements/"+rev.ID, "", 200, &detail)
	if len(detail.Debates) != 1 || detail.Debates[0].ID != d.ID {
		t.Fatalf("after revision, debates = %+v", detail.Debates)
	}
}
