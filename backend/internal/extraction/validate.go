package extraction

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"elenchi/internal/domain"
	"elenchi/schemas"
)

var (
	compileOnce sync.Once
	compiled    map[string]*jsonschema.Schema
	compileErr  error
)

// Schema returns a compiled embedded JSON Schema by file name (e.g. "norm.json").
func Schema(name string) (*jsonschema.Schema, error) {
	compileOnce.Do(func() {
		compiled = map[string]*jsonschema.Schema{}
		c := jsonschema.NewCompiler()
		entries, err := fs.ReadDir(schemas.FS, ".")
		if err != nil {
			compileErr = err
			return
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			b, err := schemas.FS.ReadFile(e.Name())
			if err != nil {
				compileErr = err
				return
			}
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
			if err != nil {
				compileErr = fmt.Errorf("%s: %w", e.Name(), err)
				return
			}
			if err := c.AddResource("https://elenchi.invalid/schemas/"+e.Name(), doc); err != nil {
				compileErr = err
				return
			}
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			s, err := c.Compile("https://elenchi.invalid/schemas/" + e.Name())
			if err != nil {
				compileErr = fmt.Errorf("%s: %w", e.Name(), err)
				return
			}
			compiled[e.Name()] = s
		}
	})
	if compileErr != nil {
		return nil, compileErr
	}
	s, ok := compiled[name]
	if !ok {
		return nil, fmt.Errorf("unknown schema %q", name)
	}
	return s, nil
}

// ValidateAgainst validates raw JSON against an embedded schema.
func ValidateAgainst(name string, raw []byte) error {
	s, err := Schema(name)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return s.Validate(inst)
}

// StructuredSchemaFor picks the schema for a statement's structured payload (§4.3–4.6).
// It returns "" when no schema applies (free-form structured data is then rejected
// unless empty, to avoid uncontrolled proliferation of types).
func StructuredSchemaFor(kind string, structured map[string]any) string {
	switch kind {
	case "FACT":
		if _, ok := structured["cause"]; ok {
			return "fact-causal.json"
		}
		if _, ok := structured["metric"]; ok {
			return "fact-quantitative.json"
		}
	case "NORM":
		return "norm.json"
	case "QUAL":
		return "qualifier.json"
	}
	return ""
}

// ValidateStructured validates a statement's structured payload. Empty is always valid.
func ValidateStructured(kind string, raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "{}" || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("structured must be a JSON object: %w", err)
	}
	name := StructuredSchemaFor(kind, m)
	if name == "" {
		return fmt.Errorf("no structured schema applies to kind %s with these fields", kind)
	}
	return ValidateAgainst(name, raw)
}

// ErrInvalidOutput wraps every reason to quarantine/retry model output.
var ErrInvalidOutput = errors.New("extraction: invalid output")

// ParseAndValidate applies §6.1 step 10: JSON Schema, then deterministic checks
// (offsets, quotes, unique and resolvable references, catalog schemes).
// Any failure rejects the whole output so it is retried or quarantined.
func ParseAndValidate(raw []byte, text string) (*Output, error) {
	if err := ValidateAgainst("extraction-output.json", raw); err != nil {
		return nil, fmt.Errorf("%w: schema: %v", ErrInvalidOutput, err)
	}
	var out Output
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: decode: %v", ErrInvalidOutput, err)
	}
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	runes := []rune(text)
	refs := map[string]string{} // ref -> kind of object
	for _, s := range out.Spans {
		if _, dup := refs[s.Ref]; dup {
			fail("duplicate ref %s", s.Ref)
		}
		refs[s.Ref] = "span"
		if s.Answered != (s.Ref == AnsweredRef) || s.Answered && !s.Implicit {
			fail("span %s: the claim answered is %s, and not a passage of the post", s.Ref, AnsweredRef)
		}
		if s.Implicit {
			if s.Start != nil || s.End != nil || s.Quote != "" {
				fail("span %s: implicit spans must not carry offsets or quotes", s.Ref)
			}
		} else {
			if s.Start == nil || s.End == nil {
				fail("span %s: explicit span needs start and end", s.Ref)
				continue
			}
			if *s.Start < 0 || *s.End > len(runes) || *s.Start >= *s.End {
				fail("span %s: offsets [%d,%d) out of range (len %d)", s.Ref, *s.Start, *s.End, len(runes))
				continue
			}
			if got := string(runes[*s.Start:*s.End]); got != s.Quote {
				fail("span %s: quote does not match text at offsets", s.Ref)
			}
		}
		if len(s.Structured) > 0 {
			if err := ValidateStructured(s.Kind, s.Structured); err != nil {
				fail("span %s: structured: %v", s.Ref, err)
			}
		}
	}
	for _, inf := range out.Inferences {
		if _, dup := refs[inf.Ref]; dup {
			fail("duplicate ref %s", inf.Ref)
		}
		refs[inf.Ref] = "inference"
		if _, ok := domain.Catalog[inf.Scheme]; !ok {
			fail("inference %s: scheme %q not in catalog %s", inf.Ref, inf.Scheme, domain.CatalogVersion)
		}
		if refs[inf.ConclusionRef] != "span" {
			fail("inference %s: unknown conclusion ref %s", inf.Ref, inf.ConclusionRef)
		}
		for _, p := range inf.PremiseRefs {
			if refs[p] != "span" {
				fail("inference %s: unknown premise ref %s", inf.Ref, p)
			}
			if p == inf.ConclusionRef {
				fail("inference %s: premise equals conclusion", inf.Ref)
			}
		}
	}
	for _, q := range out.CriticalQuestions {
		if _, dup := refs[q.Ref]; dup {
			fail("duplicate ref %s", q.Ref)
		}
		refs[q.Ref] = "cq"
		if refs[q.InferenceRef] != "inference" {
			fail("critical question %s: unknown inference ref %s", q.Ref, q.InferenceRef)
		}
	}
	for _, r := range out.Relations {
		if _, dup := refs[r.Ref]; dup {
			fail("duplicate ref %s", r.Ref)
		}
		refs[r.Ref] = "relation"
		if refs[r.FromRef] == "" || refs[r.ToRef] == "" {
			fail("relation %s: unknown endpoint", r.Ref)
		}
	}
	for _, u := range out.Unprocessed {
		if u.Start > u.End || u.End > len(runes) {
			fail("unprocessed range [%d,%d) out of bounds", u.Start, u.End)
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%w: %v", ErrInvalidOutput, errors.Join(errs...))
	}
	return &out, nil
}

// CatalogQuestions returns the approved critical questions for an inference's scheme
// that the model did not already cover (§6.1 step 7: "select from an approved catalog").
func CatalogQuestions(out *Output) []CQ {
	covered := map[string]bool{}
	next := 0
	for _, q := range out.CriticalQuestions {
		covered[q.InferenceRef+"/"+q.CatalogID] = true
		var n int
		if _, err := fmt.Sscanf(q.Ref, "q%d", &n); err == nil && n >= next {
			next = n + 1
		}
	}
	var add []CQ
	for _, inf := range out.Inferences {
		sch, ok := domain.Catalog[inf.Scheme]
		if !ok {
			continue
		}
		for _, tpl := range sch.Questions {
			if covered[inf.Ref+"/"+tpl.ID] {
				continue
			}
			add = append(add, CQ{Ref: fmt.Sprintf("q%d", next), InferenceRef: inf.Ref, CatalogID: tpl.ID, Text: tpl.Prompt})
			next++
		}
	}
	return add
}
