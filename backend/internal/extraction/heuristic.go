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
	// Reader applies the rules. Nil goes without a dictionary: enough for English, less
	// precise in French.
	Reader Reader
}

// Reader breaks a text down, alone or as the answer to a claim.
type Reader interface {
	Read(text string) argument.Breakdown
	Reply(text, answered string) argument.Breakdown
}

// HeuristicVersion identifies the rules in the provenance of a proposal.
const HeuristicVersion = "heuristic-v2"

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
	reader := h.Reader
	if reader == nil {
		reader = argument.English()
		if strings.HasPrefix(strings.ToLower(req.Language), "fr") {
			reader = argument.French(nil)
		}
	}
	var b argument.Breakdown
	if req.Answered == "" || runeLen(req.Answered) > maxCanonical {
		b = reader.Read(req.Text)
	} else {
		b = reader.Reply(req.Text, req.Answered)
	}
	runes := []rune(req.Text)
	out := Output{
		SchemaVersion: OutputSchemaVersion, Extractor: HeuristicVersion,
		Language: req.Language, Spans: []Span{}, Inferences: []Inference{}, CriticalQuestions: []CQ{},
		Relations: []Relation{}, Warnings: []string{"heuristic segmentation: low confidence, review carefully"},
		Unprocessed: []Unprocessed{},
	}
	ref, own, said := map[int]string{}, 0, false
	for i, c := range b.Claims {
		if c.Answered {
			ref[i], said = AnsweredRef, c.End > 0
			s := Span{Ref: AnsweredRef, Implicit: !said, Answered: true, Kind: Classify(c.Text), Confidence: 1, CanonicalText: c.Text}
			if said {
				s.Start, s.End, s.Quote = &c.Start, &c.End, string(runes[c.Start:c.End])
			}
			out.Spans = append(out.Spans, s)
			continue
		}
		if len(out.Spans) == maxSpans {
			out.Unprocessed = append(out.Unprocessed, Unprocessed{Start: c.Start, End: len(runes), Reason: "too many claims in one post"})
			out.Warnings = append(out.Warnings, fmt.Sprintf("only the first %d claims are proposed: split the post to cover the rest", own))
			break
		}
		if runeLen(c.Text) > maxCanonical {
			out.Unprocessed = append(out.Unprocessed, Unprocessed{Start: c.Start, End: c.End, Reason: "sentence too long"})
			continue
		}
		own++
		ref[i] = fmt.Sprintf("s%d", own)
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
				scheme := SchemeFor(Classify(b.Claims[l.To].Text), b.Claims[l.To].Text)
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
	out.Abstained = own == 0 && !said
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

// SchemeFor guesses the type of the argument that supports a claim: consequences for what to
// do, causes for what brings something about, a sign of the rest.
func SchemeFor(kind, text string) string {
	switch {
	case kind == "NORM":
		return "consequences"
	case causalWords.MatchString(text):
		return "causal_reasoning"
	}
	return "sign"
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
