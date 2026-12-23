package extraction

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Heuristic is an offline, deterministic provider used for development, tests and
// as a degraded mode when no LLM is configured. It proposes few units with low
// confidence, exactly as lazy atomization recommends (§5.3). It is labeled as such
// in provenance so nobody mistakes it for a model.
type Heuristic struct{}

func (Heuristic) Name() string    { return "heuristic" }
func (Heuristic) ModelID() string { return "heuristic-v0" }

var (
	sentenceSplit = regexp.MustCompile(`[.;!?]+(\s+|$)`)
	clauseSplit   = regexp.MustCompile(`,\s+|\s+and\s+|\s+et\s+`)
	inferMarker   = regexp.MustCompile(`(?i)^(?:so|thus|hence|therefore|this shows that|this proves that|this shows|this proves|which shows that|donc|cela montre que|cela prouve que)\s+`)
	normWords     = regexp.MustCompile(`(?i)\b(should|must|ought|desirable|need to|have to|devrait|doit|faut|souhaitable)\b`)
	modalWords    = regexp.MustCompile(`(?i)\b(may|might|could|probably|likely|possibly|peut-être|pourrait|probablement)\b`)
	defWords      = regexp.MustCompile(`(?i)\b(means|is defined as|refers to|signifie|désigne)\b`)
	qualWords     = regexp.MustCompile(`(?i)^(except|unless|only if|at least|approximately|partly|sauf|à moins que|seulement si)\b`)
	causalWords   = regexp.MustCompile(`(?i)\b(works|caused?|causes|because|leads? to|results? in|reduced|fonctionne|entraîne|provoque)\b`)
)

type piece struct {
	start, end int // rune offsets
}

func (Heuristic) Extract(_ context.Context, req Request) ([]byte, error) {
	runes := []rune(req.Text)
	text := string(runes)

	// Sentence boundaries on the rune slice (regexp works on bytes; convert).
	byteToRune := make([]int, len(text)+1)
	ri := 0
	for bi := range text {
		byteToRune[bi] = ri
		ri++
	}
	byteToRune[len(text)] = ri

	out := Output{
		SchemaVersion: OutputSchemaVersion, ModelID: Heuristic{}.ModelID(), PromptVersion: "heuristic-0",
		Language: req.Language, Spans: []Span{}, Inferences: []Inference{}, CriticalQuestions: []CQ{},
		Relations: []Relation{}, Warnings: []string{"heuristic segmentation: low confidence, review carefully"},
		Unprocessed: []Unprocessed{},
	}

	var sentences []piece
	prev := 0
	for _, loc := range sentenceSplit.FindAllStringIndex(text, -1) {
		sentences = append(sentences, piece{byteToRune[prev], byteToRune[loc[0]]})
		prev = loc[1]
	}
	if prev < len(text) {
		sentences = append(sentences, piece{byteToRune[prev], len(runes)})
	}

	n := 0
	var premiseRefs []string
	for _, s := range sentences {
		sent := string(runes[s.start:s.end])
		var clauses []piece
		cprev := 0
		for _, loc := range clauseSplit.FindAllStringIndex(sent, -1) {
			clauses = append(clauses, piece{cprev, loc[0]})
			cprev = loc[1]
		}
		clauses = append(clauses, piece{cprev, len(sent)})
		// Only split when every clause is substantial; otherwise keep the sentence whole.
		if len(clauses) > 1 {
			for _, c := range clauses {
				if len(strings.Fields(sent[c.start:c.end])) < 3 {
					clauses = []piece{{0, len(sent)}}
					break
				}
			}
		}
		sb2r := make([]int, len(sent)+1)
		k := 0
		for bi := range sent {
			sb2r[bi] = k
			k++
		}
		sb2r[len(sent)] = k

		for _, c := range clauses {
			start := s.start + sb2r[c.start]
			end := s.start + sb2r[c.end]
			// trim whitespace
			for start < end && unicode.IsSpace(runes[start]) {
				start++
			}
			for end > start && unicode.IsSpace(runes[end-1]) {
				end--
			}
			if end-start < 3 {
				continue
			}
			quote := string(runes[start:end])
			canon := quote
			isConclusion := false
			if m := inferMarker.FindStringIndex(quote); m != nil {
				isConclusion = true
				canon = strings.TrimSpace(quote[m[1]:])
			}
			if canon == "" {
				continue
			}
			n++
			ref := fmt.Sprintf("s%d", n)
			st, en := start, end
			out.Spans = append(out.Spans, Span{
				Ref: ref, Start: &st, End: &en, Quote: quote, Kind: classify(canon),
				Confidence: 0.35, CanonicalText: upperFirst(canon),
				MissingInformation: missingInfo(canon),
			})
			if isConclusion && len(premiseRefs) > 0 {
				scheme := "consequences"
				if causalWords.MatchString(canon) {
					scheme = "causal_reasoning"
				}
				out.Inferences = append(out.Inferences, Inference{
					Ref: fmt.Sprintf("i%d", len(out.Inferences)+1), Scheme: scheme,
					PremiseRefs: append([]string{}, premiseRefs...), ConclusionRef: ref,
					Warrant: "reconstructed from an explicit inference marker", Reconstructed: true, Confidence: 0.3,
				})
				premiseRefs = nil
			} else {
				premiseRefs = append(premiseRefs, ref)
			}
			if n >= 12 {
				break
			}
		}
	}
	if len(out.Spans) == 0 {
		out.Abstained = true
	}
	return json.Marshal(out)
}

func classify(s string) string {
	switch {
	case qualWords.MatchString(s):
		return "QUAL"
	case defWords.MatchString(s):
		return "DEF"
	case normWords.MatchString(s):
		return "NORM"
	case modalWords.MatchString(s):
		return "MODAL"
	default:
		return "FACT"
	}
}

var numberRe = regexp.MustCompile(`\d`)
var yearRe = regexp.MustCompile(`\b(1[89]|20)\d\d\b`)

func missingInfo(s string) []string {
	var m []string
	if numberRe.MatchString(s) {
		if !yearRe.MatchString(s) {
			m = append(m, "period or reference date")
		}
		m = append(m, "source for the figure")
	}
	return m
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
