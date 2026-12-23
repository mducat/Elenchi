package extraction

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeServer mimics an OpenAI-compatible /chat/completions endpoint (Ollama, LM Studio…).
func fakeServer(t *testing.T, status int, content string, seen *map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		if seen != nil {
			_ = json.Unmarshal(b, seen)
		}
		w.WriteHeader(status)
		resp, _ := json.Marshal(map[string]any{
			"model":   "qwen2.5:7b-instruct",
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": content}, "finish_reason": "stop"}},
		})
		_, _ = w.Write(resp)
	}))
}

// Typical small-model output: prose around the JSON, wrong offsets, odd ids, a hallucinated quote.
const sloppy = "Here is the extraction:\n```json\n" + `{
  "language": "en", "abstained": false,
  "spans": [
    {"ref": "S1", "implicit": false, "start": 0, "end": 5, "quote": "Sweden has taxed carbon since 1991", "kind": "fact", "confidence": 0.8, "canonical_text": "Sweden has taxed carbon since 1991"},
    {"ref": "span-2", "implicit": false, "quote": "emissions have fallen by a third", "kind": "FACT", "confidence": 1.4, "canonical_text": "Swedish emissions fell by about a third"},
    {"ref": "c", "implicit": false, "quote": "the tax caused the fall", "kind": "FACT", "confidence": 0.5, "canonical_text": "The tax caused the emissions fall"}
  ],
  "inferences": [{"ref": "inf1", "scheme": "causal_reasoning", "premise_refs": ["S1", "span-2"], "conclusion_ref": "c", "reconstructed": false, "confidence": 0.6}],
  "critical_questions": [], "relations": [], "warnings": [], "unprocessed": []
}` + "\n```\nHope this helps!"

func TestLocalProviderRepairsSmallModelOutput(t *testing.T) {
	var seen map[string]any
	srv := fakeServer(t, 200, sloppy, &seen)
	defer srv.Close()
	p := &OpenAICompatible{BaseURL: srv.URL + "/v1", Model: "qwen2.5:7b-instruct"}
	raw, err := p.Extract(context.Background(), Request{Text: martin, Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseAndValidate(raw, martin)
	if err != nil {
		t.Fatalf("repaired output must pass the strict contract: %v\n%s", err, raw)
	}
	if out.ModelID != "qwen2.5:7b-instruct" || out.PromptVersion != PromptVersion {
		t.Fatalf("provenance not filled: %+v", out)
	}
	if out.Spans[0].Ref != "s1" || *out.Spans[0].Start != 0 || *out.Spans[0].End != 34 || out.Spans[0].Kind != "FACT" {
		t.Fatalf("span 1 not repaired: %+v", out.Spans[0])
	}
	if out.Spans[1].Start == nil || out.Spans[1].Confidence != 1 {
		t.Fatalf("span 2 offsets/confidence not repaired: %+v", out.Spans[1])
	}
	if !out.Spans[2].Implicit || out.Spans[2].Quote != "" {
		t.Fatalf("a quote absent from the text must become a reconstruction, got %+v", out.Spans[2])
	}
	inf := out.Inferences[0]
	if inf.Ref != "i1" || inf.ConclusionRef != "s3" || strings.Join(inf.PremiseRefs, ",") != "s1,s2" || !inf.Reconstructed {
		t.Fatalf("references not renumbered: %+v", inf)
	}
	// The request asked for constrained JSON output with our schema.
	rf, _ := seen["response_format"].(map[string]any)
	if rf["type"] != "json_schema" {
		t.Fatalf("response_format = %v", seen["response_format"])
	}
	if strings.Contains(string(mustJSON(rf)), `"pattern"`) {
		t.Fatal("regex patterns should be stripped from the schema sent to local servers")
	}
}

func TestLocalProviderObjectModePutsSchemaInPrompt(t *testing.T) {
	var seen map[string]any
	srv := fakeServer(t, 200, `{"language":"en","abstained":true}`, &seen)
	defer srv.Close()
	p := &OpenAICompatible{BaseURL: srv.URL + "/v1", Model: "m", JSONMode: "object"}
	raw, err := p.Extract(context.Background(), Request{Text: "x", Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAndValidate(raw, "x"); err != nil {
		t.Fatalf("abstention must be valid: %v", err)
	}
	sys := seen["messages"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.Contains(sys, "JSON Schema") || seen["response_format"].(map[string]any)["type"] != "json_object" {
		t.Fatal("object mode should send the schema in the prompt and request json_object")
	}
}

func TestLocalProviderErrors(t *testing.T) {
	srv := fakeServer(t, 400, "", nil)
	defer srv.Close()
	_, err := (&OpenAICompatible{BaseURL: srv.URL + "/v1", Model: "m"}).Extract(context.Background(), Request{Text: "x"})
	if !errors.Is(err, ErrPermanent) || !strings.Contains(err.Error(), "JSON_MODE=object") {
		t.Fatalf("400 in schema mode should be permanent with a hint, got %v", err)
	}
	_, err = (&OpenAICompatible{BaseURL: srv.URL + "/wrong", Model: "llama3.1"}).Extract(context.Background(), Request{Text: "x"})
	if !errors.Is(err, ErrPermanent) || !strings.Contains(err.Error(), "ollama pull llama3.1") {
		t.Fatalf("404 should hint at pulling the model, got %v", err)
	}
	_, err = (&OpenAICompatible{BaseURL: "http://127.0.0.1:1/v1", Model: "m"}).Extract(context.Background(), Request{Text: "x"})
	if err == nil || errors.Is(err, ErrPermanent) {
		t.Fatalf("unreachable server should be a retryable error, got %v", err)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestNormalizeResolvesLooseReferences(t *testing.T) {
	text := "Sweden has taxed carbon since 1991. Emissions fell. So the tax works."
	raw := `{"spans":[
	  {"ref":"S1","implicit":false,"quote":"Sweden has taxed carbon since 1991","kind":"FACT","confidence":0.9,"canonical_text":"Sweden has taxed carbon since 1991"},
	  {"ref":"span_2","implicit":false,"quote":"Emissions fell","kind":"FACT","confidence":0.9,"canonical_text":"Swedish emissions fell"},
	  {"ref":"x","implicit":false,"quote":"the tax works","kind":"FACT","confidence":0.9,"canonical_text":"The carbon tax works"}],
	 "inferences":[{"ref":"Inference 1","scheme":"causal_reasoning","premise_refs":["s1","2"],"conclusion_ref":"The carbon tax works","confidence":0.5}],
	 "critical_questions":[{"ref":"Q-1","inference_ref":"inference 1","text":"What else changed?"}]}`
	b, err := Normalize([]byte(raw), text, "en", "m")
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseAndValidate(b, text)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	inf := out.Inferences[0]
	if inf.ConclusionRef != "s3" || strings.Join(inf.PremiseRefs, ",") != "s1,s2" {
		t.Fatalf("inference = %+v", inf)
	}
	if len(out.CriticalQuestions) != 1 || out.CriticalQuestions[0].InferenceRef != "i1" {
		t.Fatalf("questions = %+v", out.CriticalQuestions)
	}
}

// The reported failure: a conclusion that is not among the spans, and a question
// pointing at that inference. The statements must survive; broken links are dropped.
func TestNormalizeDropsUnresolvableLinksInsteadOfFailing(t *testing.T) {
	text := "Sweden has taxed carbon since 1991 and emissions fell."
	raw := `{"spans":[
	  {"ref":"s1","implicit":false,"quote":"Sweden has taxed carbon since 1991","kind":"FACT","confidence":0.9,"canonical_text":"Sweden has taxed carbon since 1991"},
	  {"ref":"s2","implicit":false,"quote":"emissions fell","kind":"FACT","confidence":0.9,"canonical_text":"Swedish emissions fell"}],
	 "inferences":[{"ref":"i1","scheme":"causal_reasoning","premise_refs":["s1"],"conclusion_ref":"c1","confidence":0.5}],
	 "critical_questions":[{"ref":"q1","inference_ref":"i1","text":"What else changed?"}],
	 "relations":[{"ref":"r1","from_ref":"s2","to_ref":"zz","kind":"SUPPORT","confidence":0.5}]}`
	b, err := Normalize([]byte(raw), text, "en", "m")
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseAndValidate(b, text)
	if err != nil {
		t.Fatalf("must not fail the whole proposal: %v\n%s", err, b)
	}
	if len(out.Spans) != 2 || len(out.Inferences) != 0 || len(out.CriticalQuestions) != 0 || len(out.Relations) != 0 {
		t.Fatalf("got %d spans, %d inferences, %d questions, %d relations", len(out.Spans), len(out.Inferences), len(out.CriticalQuestions), len(out.Relations))
	}
	if len(out.Warnings) < 3 {
		t.Fatalf("each dropped link should be explained: %v", out.Warnings)
	}
	// "c1" must not be read as "the first statement".
	if strings.Contains(string(b), `"conclusion_ref":"s1"`) {
		t.Fatal("c1 was wrongly resolved by position")
	}
}
