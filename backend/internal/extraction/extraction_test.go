package extraction

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const martin = "Sweden has taxed carbon since 1991, the rate is now around €120/t, its GDP has grown 90% and emissions have fallen by a third; this shows that a tax works."

func TestHeuristicSwedishExample(t *testing.T) {
	raw, err := Heuristic{}.Extract(context.Background(), Request{Text: martin, Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseAndValidate(raw, martin)
	if err != nil {
		t.Fatalf("heuristic output must pass its own contract: %v\n%s", err, raw)
	}
	if len(out.Spans) != 5 {
		t.Fatalf("want 4 premises + 1 conclusion, got %d spans: %s", len(out.Spans), raw)
	}
	if len(out.Inferences) != 1 || out.Inferences[0].Scheme != "causal_reasoning" || len(out.Inferences[0].PremiseRefs) != 4 {
		t.Fatalf("inferences = %+v", out.Inferences)
	}
	// "this shows" is an inference marker, not part of the conclusion text (§5.4).
	if c := out.Spans[4].CanonicalText; c != "A tax works" {
		t.Fatalf("conclusion canonical = %q", c)
	}
	if cqs := CatalogQuestions(out); len(cqs) != 4 {
		t.Fatalf("want 4 catalog CQs for causal_reasoning, got %d", len(cqs))
	}
}

func TestQuoteMismatchIsRejected(t *testing.T) {
	raw, _ := Heuristic{}.Extract(context.Background(), Request{Text: martin, Language: "en"})
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["spans"].([]any)[0].(map[string]any)["quote"] = "Norway has taxed carbon"
	bad, _ := json.Marshal(m)
	if _, err := ParseAndValidate(bad, martin); !errors.Is(err, ErrInvalidOutput) {
		t.Fatalf("expected invalid output, got %v", err)
	}
}

func TestUnknownReferenceIsRejected(t *testing.T) {
	raw := `{"schema_version":"1.0","model_id":"m","prompt_version":"p","language":"en","abstained":false,
	"spans":[{"ref":"s1","implicit":true,"kind":"FACT","confidence":0.5,"canonical_text":"X"}],
	"inferences":[{"ref":"i1","scheme":"causal_reasoning","premise_refs":["s1"],"conclusion_ref":"s9","reconstructed":true,"confidence":0.5}],
	"critical_questions":[],"relations":[],"warnings":[],"unprocessed":[]}`
	_, err := ParseAndValidate([]byte(raw), "anything")
	if err == nil || !strings.Contains(err.Error(), "unknown conclusion ref") {
		t.Fatalf("err = %v", err)
	}
}

func TestUnknownFieldsAreRejected(t *testing.T) {
	raw := `{"schema_version":"1.0","model_id":"m","prompt_version":"p","language":"en","abstained":true,
	"spans":[],"inferences":[],"critical_questions":[],"relations":[],"warnings":[],"unprocessed":[],"exec":"rm -rf /"}`
	if _, err := ParseAndValidate([]byte(raw), "x"); !errors.Is(err, ErrInvalidOutput) {
		t.Fatalf("err = %v", err)
	}
}

func TestStructuredSchemas(t *testing.T) {
	ok := `{"kind":"FACT","metric":"territorial_emissions","value":-33,"unit":"percent_change","population":"Sweden","period":{"start":"1990","end":"2017"},"status":"UNVERIFIED"}`
	if err := ValidateStructured("FACT", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	bad := `{"kind":"FACT","metric":"x","value":"a lot","unit":"u","population":"p","period":{"start":"1","end":"2"},"status":"UNVERIFIED"}`
	if err := ValidateStructured("FACT", []byte(bad)); err == nil {
		t.Fatal("non-numeric value should fail fact-quantitative.json")
	}
	norm := `{"kind":"NORM","deontic":"DESIRABLE","action":"adopt a carbon tax","agent":"government","conditions":[]}`
	if err := ValidateStructured("NORM", []byte(norm)); err != nil {
		t.Fatal(err)
	}
}

func TestPreprocessKeepsOffsets(t *testing.T) {
	in := "Write to jane.doe@example.org about the tax."
	out, warn, err := Preprocess(in, true)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(out)) != len([]rune(in)) || len(warn) != 1 || strings.Contains(out, "example.org") {
		t.Fatalf("out=%q warn=%v", out, warn)
	}
}

func TestLimitedRespectsContext(t *testing.T) {
	l := NewLimited(Heuristic{}, 1)
	l.sem <- struct{}{} // saturate
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Extract(ctx, Request{Text: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}
