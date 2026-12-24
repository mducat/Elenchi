package extraction

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"elenchi/analysis/argument"
)

// Heuristic proposes the claims of a post and their links, with the rules of the text
// analysis module: a link is proposed when words announce it, with a low confidence (§5.3).
type Heuristic struct {
	// Read breaks a text down. Nil uses the rules without a dictionary: enough for English,
	// less precise in French.
	Read func(text string) argument.Breakdown
}

// HeuristicVersion identifies the rules in the provenance of a proposal.
const HeuristicVersion = "heuristic-v1"

// Bounds of the output contract.
const (
	maxSpans      = 120
	maxInferences = 60
	maxRelations  = 60
	maxCanonical  = 1000
)

var (
	normWords   = regexp.MustCompile(`(?i)\b(should|must|ought|desirable|need to|have to|devrait|doit|faut|souhaitable)\b`)
	modalWords  = regexp.MustCompile(`(?i)\b(may|might|could|probably|likely|possibly|peut-être|pourrait|probablement)\b`)
	defWords    = regexp.MustCompile(`(?i)\b(means|is defined as|refers to|signifie|désigne)\b`)
	qualWords   = regexp.MustCompile(`(?i)^(except|unless|only if|at least|approximately|partly|sauf|à moins que|seulement si)\b`)
	causalWords = regexp.MustCompile(`(?i)\b(works|caused?|causes|because|leads? to|results? in|reduced|fonctionne|entraîne|provoque)\b`)
)

func (h Heuristic) Extract(req Request) ([]byte, error) {
	read := h.Read
	if read == nil {
		read = argument.English().Read
		if strings.HasPrefix(strings.ToLower(req.Language), "fr") {
			read = argument.French(nil).Read
		}
	}
	b := read(req.Text)
	runes := []rune(req.Text)
	out := Output{
		SchemaVersion: OutputSchemaVersion, Extractor: HeuristicVersion,
		Language: req.Language, Spans: []Span{}, Inferences: []Inference{}, CriticalQuestions: []CQ{},
		Relations: []Relation{}, Warnings: []string{"heuristic segmentation: low confidence, review carefully"},
		Unprocessed: []Unprocessed{},
	}
	ref := map[int]string{}
	for i, c := range b.Claims {
		if len(out.Spans) == maxSpans {
			out.Unprocessed = append(out.Unprocessed, Unprocessed{Start: c.Start, End: len(runes), Reason: "too many claims in one post"})
			out.Warnings = append(out.Warnings, fmt.Sprintf("only the first %d claims are proposed: split the post to cover the rest", maxSpans))
			break
		}
		if runeLen(c.Text) > maxCanonical {
			out.Unprocessed = append(out.Unprocessed, Unprocessed{Start: c.Start, End: c.End, Reason: "sentence too long"})
			continue
		}
		ref[i] = fmt.Sprintf("s%d", len(out.Spans)+1)
		start, end := c.Start, c.End
		out.Spans = append(out.Spans, Span{
			Ref: ref[i], Start: &start, End: &end, Quote: string(runes[start:end]), Kind: Classify(c.Text), Reported: c.Reported,
			Confidence: 0.35, CanonicalText: c.Text, MissingInformation: missingInfo(c.Text),
		})
	}
	for _, l := range b.Links {
		to, ok := ref[l.To]
		var from []string
		for _, i := range l.From {
			if r := ref[i]; r != "" {
				from = append(from, r)
			}
		}
		if !ok || len(from) == 0 {
			continue
		}
		if l.Kind == argument.Support {
			if len(out.Inferences) < maxInferences {
				scheme := "consequences"
				if SaysCause(b.Claims[l.To].Text) {
					scheme = "causal_reasoning"
				}
				out.Inferences = append(out.Inferences, Inference{
					Ref: fmt.Sprintf("i%d", len(out.Inferences)+1), Scheme: scheme, PremiseRefs: from, ConclusionRef: to,
					Warrant: "reconstructed from « " + l.Cue + " »", Reconstructed: true, Confidence: 0.3,
				})
			}
			continue
		}
		for _, f := range from {
			if len(out.Relations) == maxRelations {
				break
			}
			r := Relation{Ref: fmt.Sprintf("r%d", len(out.Relations)+1), FromRef: f, ToRef: to, Kind: "REBUT", Confidence: 0.5}
			if l.Implicit {
				r.Confidence = 0.25
			} else {
				r.Rationale = "« " + l.Cue + " »"
			}
			out.Relations = append(out.Relations, r)
		}
	}
	if len(out.Spans) == 0 {
		out.Abstained = true
	}
	return json.Marshal(out)
}

func runeLen(s string) int { return len([]rune(s)) }

// Classify guesses the kind of a claim from its words.
func Classify(s string) string {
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

// SaysCause reports whether a claim states that something brings something else about.
func SaysCause(s string) bool { return causalWords.MatchString(s) }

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
