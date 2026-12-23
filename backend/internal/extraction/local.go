package extraction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"elenchi/internal/domain"
)

// OpenAICompatible runs extraction on a local model served through an
// OpenAI-compatible chat-completions API: Ollama (http://localhost:11434/v1),
// LM Studio (http://localhost:1234/v1), llama.cpp server, vLLM…
//
// Contributions never leave the machine. Output goes through the same strict
// validation as any other provider; before that, deterministic repairs fix the
// mistakes small models commonly make (offsets, reference ids) — never content.
type OpenAICompatible struct {
	BaseURL string // e.g. http://localhost:11434/v1
	Model   string
	APIKey  string // optional; most local servers ignore it
	// JSONMode: "schema" (constrained decoding with the JSON Schema, default),
	// "object" (JSON mode + schema in the prompt) or "none" (prompt only).
	JSONMode    string
	Temperature float64
	MaxTokens   int
	HTTP        *http.Client
}

func (o *OpenAICompatible) Name() string    { return "local" }
func (o *OpenAICompatible) ModelID() string { return o.Model }

// localSchema is the tool schema without regex patterns (ids are renumbered
// afterwards, and some local grammar engines handle patterns poorly).
func localSchema() (map[string]any, error) {
	s, err := toolSchema()
	if err != nil {
		return nil, err
	}
	var strip func(v any)
	strip = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			delete(t, "pattern")
			for _, c := range t {
				strip(c)
			}
		case []any:
			for _, c := range t {
				strip(c)
			}
		}
	}
	strip(s)
	return s, nil
}

func (o *OpenAICompatible) Extract(ctx context.Context, req Request) ([]byte, error) {
	schema, err := localSchema()
	if err != nil {
		return nil, err
	}
	system := fmt.Sprintf(systemPrompt, strings.Join(domain.SchemeIDs(), ", "))
	mode := o.JSONMode
	if mode == "" {
		mode = "schema"
	}
	if mode != "schema" {
		sb, _ := json.Marshal(schema)
		system += "\n\nReply with ONE JSON object and nothing else (no prose, no code fence), valid against this JSON Schema:\n" + string(sb)
	}
	body := map[string]any{
		"model":       o.Model,
		"temperature": o.Temperature,
		"stream":      false,
		"messages": []any{
			map[string]any{"role": "system", "content": system},
			map[string]any{"role": "user", "content": "Language hint: " + req.Language + "\n<contribution>\n" +
				strings.ReplaceAll(req.Text, "</contribution>", "</contribution_>") + "\n</contribution>"},
		},
	}
	if o.MaxTokens > 0 {
		body["max_tokens"] = o.MaxTokens
	}
	switch mode {
	case "schema":
		body["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{
			"name": "record_extraction", "strict": true, "schema": schema}}
	case "object":
		body["response_format"] = map[string]any{"type": "json_object"}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(o.BaseURL, "/")
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	if o.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+o.APIKey)
	}
	client := o.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute} // local inference can be slow; the job timeout still applies
	}
	resp, err := client.Do(hreq)
	if err != nil {
		return nil, fmt.Errorf("local LLM at %s unreachable (is the server running?): %w", base, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: HTTP 404 from %s — wrong URL, or model %q not pulled (e.g. `ollama pull %s`)", ErrPermanent, base, o.Model, o.Model)
	case resp.StatusCode == http.StatusBadRequest && mode == "schema":
		return nil, fmt.Errorf("%w: HTTP 400 — the server may not support json_schema output; set ELENCHI_LOCAL_LLM_JSON_MODE=object (%s)", ErrPermanent, snippet(raw))
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusBadRequest:
		return nil, fmt.Errorf("%w: HTTP %d (%s)", ErrPermanent, resp.StatusCode, snippet(raw))
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("local LLM: HTTP %d (%s)", resp.StatusCode, snippet(raw))
	}
	var cr struct {
		Model string `json:"model"`
		Usage struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
		} `json:"usage"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &cr); err != nil || len(cr.Choices) == 0 {
		return nil, fmt.Errorf("%w: unexpected chat-completions response", ErrInvalidOutput)
	}
	recordUsage(ctx, cr.Usage.PromptTokens, cr.Usage.CompletionTokens)
	if cr.Choices[0].FinishReason == "length" {
		return nil, fmt.Errorf("%w: output truncated (raise ELENCHI_LOCAL_LLM_MAX_TOKENS or the server's context length)", ErrInvalidOutput)
	}
	model := cr.Model
	if model == "" {
		model = o.Model
	}
	return Normalize([]byte(cr.Choices[0].Message.Content), req.Text, req.Language, model)
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

// Normalize turns loosely-formed model JSON into the strict contract:
// it strips code fences/prose, fills metadata, renumbers ids consistently and
// repairs span offsets from quotes. Content (texts, kinds, schemes) is never
// invented; anything still wrong is rejected by ParseAndValidate afterwards.
func Normalize(content []byte, text, language, model string) ([]byte, error) {
	s := strings.TrimSpace(string(content))
	if i, j := strings.IndexByte(s, '{'), strings.LastIndexByte(s, '}'); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var out Output
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf("%w: not a JSON object: %v", ErrInvalidOutput, err)
	}
	out.SchemaVersion, out.ModelID, out.PromptVersion = OutputSchemaVersion, model, PromptVersion
	if out.Language == "" {
		out.Language = language
	}
	if out.Spans == nil {
		out.Spans = []Span{}
	}
	if out.Inferences == nil {
		out.Inferences = []Inference{}
	}
	if out.CriticalQuestions == nil {
		out.CriticalQuestions = []CQ{}
	}
	if out.Relations == nil {
		out.Relations = []Relation{}
	}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	if out.Unprocessed == nil {
		out.Unprocessed = []Unprocessed{}
	}

	// Renumber ids (s1, i1, q1, r1…) and resolve every reference against the right
	// kind of object. Links that still cannot be resolved are dropped with a warning
	// rather than failing the whole proposal: claims stay useful on their own, and
	// nothing is ever linked by guesswork beyond the rules in refIndex.resolve.
	warn := func(f string, a ...any) { out.Warnings = append(out.Warnings, fmt.Sprintf(f, a...)) }

	spans := newRefIndex("s", "span", "stmt", "statement", "claim")
	for i := range out.Spans {
		old := out.Spans[i].Ref
		out.Spans[i].Ref = fmt.Sprintf("s%d", i+1)
		spans.add(old, out.Spans[i].Ref, out.Spans[i].CanonicalText, out.Spans[i].Quote)
	}
	spans.finish()

	infs := newRefIndex("i", "inf", "inference", "arg", "argument")
	var keptInf []Inference
	for _, inf := range out.Inferences {
		label := inf.Ref
		concl, ok := spans.resolve(inf.ConclusionRef)
		if !ok {
			warn("inference %q dropped: its conclusion %q is not one of the proposed statements", label, inf.ConclusionRef)
			continue
		}
		var prem []string
		seen := map[string]bool{}
		for _, r := range inf.PremiseRefs {
			p, ok := spans.resolve(r)
			switch {
			case !ok:
				warn("inference %q: premise %q is not one of the proposed statements and was removed", label, r)
			case p == concl || seen[p]:
			default:
				seen[p] = true
				prem = append(prem, p)
			}
		}
		if len(prem) == 0 {
			warn("inference %q dropped: none of its premises could be matched", label)
			continue
		}
		inf.ConclusionRef, inf.PremiseRefs = concl, prem
		inf.Reconstructed = true // links are always reconstructions (§6.1 step 6)
		inf.Confidence = clamp01(inf.Confidence)
		inf.Ref = fmt.Sprintf("i%d", len(keptInf)+1)
		infs.add(label, inf.Ref)
		keptInf = append(keptInf, inf)
	}
	infs.finish()
	out.Inferences = keptInf
	if out.Inferences == nil {
		out.Inferences = []Inference{}
	}

	var keptCQ []CQ
	for _, q := range out.CriticalQuestions {
		r, ok := infs.resolve(q.InferenceRef)
		if !ok {
			warn("critical question %q dropped: its inference %q is not in the proposal", q.Text, q.InferenceRef)
			continue
		}
		q.InferenceRef, q.Ref = r, fmt.Sprintf("q%d", len(keptCQ)+1)
		keptCQ = append(keptCQ, q)
	}
	out.CriticalQuestions = keptCQ
	if out.CriticalQuestions == nil {
		out.CriticalQuestions = []CQ{}
	}

	var keptRel []Relation
	endpoint := func(r string) (string, bool) {
		if v, ok := spans.resolve(r); ok {
			return v, true
		}
		return infs.resolve(r)
	}
	for _, rel := range out.Relations {
		from, ok1 := endpoint(rel.FromRef)
		to, ok2 := endpoint(rel.ToRef)
		if !ok1 || !ok2 {
			warn("relation %s→%s dropped: unknown endpoint", rel.FromRef, rel.ToRef)
			continue
		}
		rel.FromRef, rel.ToRef, rel.Ref = from, to, fmt.Sprintf("r%d", len(keptRel)+1)
		rel.Kind = strings.ToUpper(rel.Kind)
		rel.Confidence = clamp01(rel.Confidence)
		keptRel = append(keptRel, rel)
	}
	out.Relations = keptRel
	if out.Relations == nil {
		out.Relations = []Relation{}
	}

	// Repair span offsets from quotes (code-point offsets into the original text).
	runes := []rune(text)
	for i := range out.Spans {
		sp := &out.Spans[i]
		sp.Kind = strings.ToUpper(strings.TrimSpace(sp.Kind))
		sp.Confidence = clamp01(sp.Confidence)
		if sp.CanonicalText == "" {
			sp.CanonicalText = sp.Quote
		}
		if len(sp.Structured) > 0 && ValidateStructured(sp.Kind, sp.Structured) != nil {
			sp.Structured = nil // optional detail: drop rather than reject the whole proposal
			out.Warnings = append(out.Warnings, sp.Ref+": structured details did not match their schema and were dropped")
		}
		if sp.Implicit {
			sp.Start, sp.End, sp.Quote = nil, nil, ""
			continue
		}
		if sp.Start != nil && sp.End != nil && *sp.Start >= 0 && *sp.End <= len(runes) && *sp.Start < *sp.End {
			if sp.Quote == "" {
				sp.Quote = string(runes[*sp.Start:*sp.End])
			}
			if string(runes[*sp.Start:*sp.End]) == sp.Quote {
				continue
			}
		}
		if q := strings.TrimSpace(sp.Quote); q != "" {
			if b := strings.Index(text, q); b >= 0 {
				st := utf8.RuneCountInString(text[:b])
				en := st + utf8.RuneCountInString(q)
				sp.Start, sp.End, sp.Quote = &st, &en, q
				continue
			}
		}
		// The quote does not occur in the text: keep the unit, but only as a
		// reconstruction — never as a fabricated quotation.
		sp.Implicit, sp.Start, sp.End, sp.Quote = true, nil, nil, ""
		out.Warnings = append(out.Warnings, fmt.Sprintf("%s: quoted text not found in the contribution; kept as a reconstruction", sp.Ref))
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, errors.Join(ErrInvalidOutput, err)
	}
	return b, nil
}

// refIndex resolves the references a model wrote to the ids we assigned, for one
// kind of object (statements or inferences). Resolution order:
//  1. the model's own id, or our new id, compared case- and space-insensitively;
//  2. a bare or prefixed number ("2", "S2", "span_2", "statement 2") → the n-th object,
//     only with no prefix or a prefix naming this kind (not "c1", "premise 2"…:
//     those numbers do not index this list);
//  3. the object's own text (some models reference a statement by quoting it).
type refIndex struct {
	prefix   string
	prefixes map[string]bool
	byKey    map[string]string
	pending  map[string]string // new ids, added after the model's ids so those win
	texts    [][2]string       // {normalised text, id}
	n        int
}

func newRefIndex(prefix string, aliases ...string) *refIndex {
	ps := map[string]bool{prefix: true}
	for _, a := range aliases {
		ps[a] = true
	}
	return &refIndex{prefix: prefix, prefixes: ps, byKey: map[string]string{}, pending: map[string]string{}}
}

func normRef(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.Trim(strings.TrimSpace(s), `"'.`))), " ")
}

func (x *refIndex) add(old, id string, texts ...string) {
	x.n++
	if k := normRef(old); k != "" {
		if _, dup := x.byKey[k]; !dup {
			x.byKey[k] = id
		}
	}
	x.pending[id] = id
	for _, t := range texts {
		if k := normRef(t); len(k) >= 8 {
			x.texts = append(x.texts, [2]string{k, id})
		}
	}
}

func (x *refIndex) finish() {
	for k, v := range x.pending {
		if _, taken := x.byKey[k]; !taken {
			x.byKey[k] = v
		}
	}
}

func (x *refIndex) resolve(ref string) (string, bool) {
	k := normRef(ref)
	if k == "" {
		return "", false
	}
	if v, ok := x.byKey[k]; ok {
		return v, true
	}
	// "s2", "span_2", "statement 2", "#2", "2"
	i := len(k)
	for i > 0 && k[i-1] >= '0' && k[i-1] <= '9' {
		i--
	}
	if i < len(k) {
		var n int
		fmt.Sscanf(k[i:], "%d", &n)
		p := strings.TrimRight(k[:i], " _-#:")
		if (p == "" || x.prefixes[p]) && n >= 1 && n <= x.n {
			return fmt.Sprintf("%s%d", x.prefix, n), true
		}
	}
	if len(k) >= 8 {
		for _, t := range x.texts {
			if t[0] == k {
				return t[1], true
			}
		}
		for _, t := range x.texts {
			if strings.Contains(t[0], k) || strings.Contains(k, t[0]) {
				return t[1], true
			}
		}
	}
	return "", false
}

func clamp01(f float64) float64 {
	switch {
	case f < 0:
		return 0
	case f > 1:
		return 1
	}
	return f
}
