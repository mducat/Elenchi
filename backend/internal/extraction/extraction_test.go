package extraction

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const martin = "Sweden has taxed carbon since 1991, the rate is now around €120/t, its GDP has grown 90% and emissions have fallen by a third; this shows that a tax works."

func TestHeuristicSwedishExample(t *testing.T) {
	raw, err := Heuristic{}.Extract(Request{Text: martin, Language: "en"})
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
	raw, _ := Heuristic{}.Extract(Request{Text: martin, Language: "en"})
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["spans"].([]any)[0].(map[string]any)["quote"] = "Norway has taxed carbon"
	bad, _ := json.Marshal(m)
	if _, err := ParseAndValidate(bad, martin); !errors.Is(err, ErrInvalidOutput) {
		t.Fatalf("expected invalid output, got %v", err)
	}
}

func TestUnknownReferenceIsRejected(t *testing.T) {
	raw := `{"schema_version":"2.2","extractor":"e","language":"en","abstained":false,
	"spans":[{"ref":"s1","implicit":true,"kind":"FACT","confidence":0.5,"canonical_text":"X"}],
	"inferences":[{"ref":"i1","scheme":"causal_reasoning","premise_refs":["s1"],"conclusion_ref":"s9","reconstructed":true,"confidence":0.5}],
	"critical_questions":[],"relations":[],"warnings":[],"unprocessed":[]}`
	_, err := ParseAndValidate([]byte(raw), "anything")
	if err == nil || !strings.Contains(err.Error(), "unknown conclusion ref") {
		t.Fatalf("err = %v", err)
	}
}

func TestUnknownFieldsAreRejected(t *testing.T) {
	raw := `{"schema_version":"2.2","extractor":"e","language":"en","abstained":true,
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

func TestHeuristicObjection(t *testing.T) {
	for _, c := range []struct{ lang, text, from, to string }{
		{"fr", "Martin écrit que « fermer le centre réduit le trafic ». Je n’y crois pas : le trafic se déplace ailleurs.", "Le trafic se déplace ailleurs", "Fermer le centre réduit le trafic"},
		{"en", "Martin writes that \"closing the centre removes traffic\". I don't buy it: the traffic moves to the ring road.", "The traffic moves to the ring road", "Closing the centre removes traffic"},
	} {
		raw, err := Heuristic{}.Extract(Request{Text: c.text, Language: c.lang})
		if err != nil {
			t.Fatal(err)
		}
		out, err := ParseAndValidate(raw, c.text)
		if err != nil {
			t.Fatalf("%v\n%s", err, raw)
		}
		text := map[string]string{}
		for _, s := range out.Spans {
			text[s.Ref] = s.CanonicalText
		}
		if len(out.Relations) != 1 || text[out.Relations[0].FromRef] != c.from || text[out.Relations[0].ToRef] != c.to {
			t.Errorf("%s: relations = %+v in %v", c.lang, out.Relations, text)
		}
	}
}

func TestHeuristicRespectsTheContract(t *testing.T) {
	text := strings.Repeat("Le trafic baisse, donc l’air est meilleur. Il est faux que le bus est vide, car il est plein. ", 60)
	raw, err := Heuristic{}.Extract(Request{Text: text, Language: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseAndValidate(raw, text)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Spans) != maxSpans || len(out.Unprocessed) != 1 || len(out.Warnings) != 2 {
		t.Errorf("%d spans, %v, %v", len(out.Spans), out.Unprocessed, out.Warnings)
	}
}

func TestHeuristicReply(t *testing.T) {
	text := "Non, les livraisons deviendraient impossibles. Il faut un péage."
	raw, err := Heuristic{}.Extract(Request{Text: text, Language: "fr", Answered: "Il faut fermer le centre"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseAndValidate(raw, text)
	if err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	if s := out.Spans[0]; s.Ref != AnsweredRef || !s.Answered || s.CanonicalText != "Il faut fermer le centre" {
		t.Errorf("claim answered = %+v", s)
	}
	if s := out.Spans[1]; s.Ref != "s1" || s.Answered || s.Quote == "" {
		t.Errorf("first claim = %+v", s)
	}
	if len(out.Relations) == 0 || out.Relations[0].FromRef != "s1" || out.Relations[0].ToRef != AnsweredRef {
		t.Errorf("relations = %+v", out.Relations)
	}
	// It says the claim answered: its passage is known, and that alone is something to publish.
	raw, _ = Heuristic{}.Extract(Request{Text: "Oui, il faut fermer le centre !", Language: "fr", Answered: "Il faut fermer le centre"})
	if out, err := ParseAndValidate(raw, "Oui, il faut fermer le centre !"); err != nil || out.Abstained || len(out.Spans) != 1 ||
		out.Spans[0].Implicit || out.Spans[0].Quote != "il faut fermer le centre" {
		t.Errorf("%v %+v", err, out)
	}
	// "Oui" claims nothing.
	raw, _ = Heuristic{}.Extract(Request{Text: "Oui !", Language: "fr", Answered: "Il faut fermer le centre"})
	if out, err := ParseAndValidate(raw, "Oui !"); err != nil || !out.Abstained || len(out.Spans) != 1 {
		t.Errorf("%v %+v", err, out)
	}
}

func TestOnlyTheFirstRefIsAnswered(t *testing.T) {
	raw := `{"schema_version":"2.2","extractor":"e","language":"en","abstained":false,
	"spans":[{"ref":"s1","implicit":true,"answered":true,"kind":"FACT","confidence":0.5,"canonical_text":"X"}],
	"inferences":[],"critical_questions":[],"relations":[],"warnings":[],"unprocessed":[]}`
	if _, err := ParseAndValidate([]byte(raw), "x"); !errors.Is(err, ErrInvalidOutput) {
		t.Fatalf("err = %v", err)
	}
}
