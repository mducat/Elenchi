package httpapi

import (
	"slices"
	"testing"
)

// A side that admits what contradicts its answer cannot defend it with what it says beside: the answer falls until it is worded
// again. A doubt or a limit admitted changes nothing, and somebody else can still hold the objection off.
func TestAdmittedContradiction(t *testing.T) {
	ana := handles("ana")[0]
	h := devServer(t)
	const answer, words = "Cities should close to cars", "Cities should close to cars once buses are there"
	for _, c := range []struct {
		name, kind, reply string // of the objection, and of what its target replies
		after             string // a reply made after it was granted
		falls             bool
	}{
		{"a limit beside", "CONTRADICTION", "LIMIT", "", true},
		{"a former contradiction", "CONTRADICTION", "CONTRADICTION", "", true},
		{"taken back", "CONTRADICTION", "LIMIT", "CONTRADICTION", false},
		{"a limit once more", "CONTRADICTION", "LIMIT", "LIMIT", true},
		{"a doubt", "DOUBT", "LIMIT", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var d idOnly
			call(t, h, ana, "POST", "/api/v1/debates", js(map[string]any{"title": "Admitted", "question": "Should cities close to cars?", "kind": "DELIBERATION",
				"participants": "MODELS", "answers": []string{answer}}), 201, &d)
			debate, model := "/api/v1/debates/"+d.ID, "/api/v1/llm/debates/"+d.ID
			var made struct{ Secret string }
			call(t, h, ana, "POST", debate+"/exchanges", `{"model":"Model X","max_turns":20}`, 201, &made)
			key := made.Secret
			id := func(text string) string {
				t.Helper()
				var v struct{ Claims []struct{ ID, Text string } }
				asModel(t, h, key, "GET", model, "", 200, &v)
				for _, c := range v.Claims {
					if c.Text == text {
						return c.ID
					}
				}
				t.Fatalf("nobody says %q", text)
				return ""
			}
			say := func(kind, target, text, does string) {
				t.Helper()
				m := map[string]any{"kind": kind, "target": id(target), "text": text}
				if does != "" {
					m["objection_type"] = does
				}
				asModel(t, h, key, "POST", model+"/proposals", js(m), 201, nil)
			}
			// to ends the turns of the others with nothing said, until a side speaks.
			to := func(role string) int {
				t.Helper()
				for {
					var x struct {
						Next struct {
							Number int
							Role   string
						}
					}
					asModel(t, h, key, "GET", "/api/v1/llm/exchange", "", 200, &x)
					if x.Next.Role == role {
						return x.Next.Number
					}
					asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(map[string]any{"number": x.Next.Number}), 200, nil)
				}
			}
			end := func(role string, rest map[string]any, code int, want string) {
				t.Helper()
				rest["number"] = to(role)
				if got := asModel(t, h, key, "POST", "/api/v1/llm/exchange/turns", js(rest), code, nil); got != want {
					t.Fatalf("ending with %v: %q, want %q", rest, got, want)
				}
			}
			read := func() (string, bool) {
				t.Helper()
				var a struct {
					Answers []struct {
						Standing   string
						Objections []struct{ Admitted bool }
					}
				}
				call(t, h, ana, "GET", debate+"/answers", "", 200, &a)
				return a.Answers[0].Standing, slices.ContainsFunc(a.Answers[0].Objections, func(o struct{ Admitted bool }) bool { return o.Admitted })
			}
			const objection = "Buses are too few to close them"
			to("FOR")
			say("REASON", answer, "The air would be cleaner", "")
			end("FOR", map[string]any{"answer": words}, 422, "nothing_admitted")
			end("FOR", map[string]any{}, 200, "")
			to("AGAINST")
			say("OBJECTION", answer, objection, c.kind)
			end("AGAINST", map[string]any{}, 200, "")
			to("FOR")
			say("OBJECTION", objection, "Close them where there are buses", c.reply)
			if got, _ := read(); got != "ACCEPTED" {
				t.Fatalf("a reply does not defend the answer: %s", got)
			}
			end("FOR", map[string]any{"granted": []string{id(objection)}}, 200, "")
			want := map[bool]string{true: "REJECTED", false: "ACCEPTED"}
			if got, admitted := read(); c.after == "" && got != want[c.falls] || admitted != (c.kind == "CONTRADICTION") {
				t.Fatalf("once granted: %s, admitted: %v", got, admitted)
			}
			end("AGAINST", map[string]any{}, 200, "")
			to("FOR")
			if c.after != "" {
				say("OBJECTION", objection, "Trams are there already", c.after)
				if got, _ := read(); got != want[c.falls] {
					t.Fatalf("after another reply: %s", got)
				}
			}
			if !c.falls {
				end("FOR", map[string]any{"answer": words}, 422, "nothing_admitted")
				return
			}
			to("FOR")
			say("REASON", answer, "Streets would be quieter", "")
			end("FOR", map[string]any{"answer": "The air would be cleaner"}, 409, "already_there")
			end("FOR", map[string]any{"answer": answer}, 422, "same_words")
			end("FOR", map[string]any{"answer": words}, 200, "")
			if id(words) == "" {
				t.Error("not worded again")
			}
			if got, admitted := read(); got != "ACCEPTED" || !admitted {
				t.Errorf("once worded again: %s, admitted: %v", got, admitted)
			}
			end("FOR", map[string]any{"answer": answer}, 422, "nothing_admitted") // met already
		})
	}
}
