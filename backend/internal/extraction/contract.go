// Package extraction breaks a post down into proposed statements, inferences and relations
// (§6): safe preprocessing, segmentation by rules, then strict JSON-schema and
// deterministic validation, and catalog-based critical questions.
//
// Its output is a *proposal*: nothing produced here is published without human review
// (ADR-002, ADR-007). User text is untrusted data (§6.3).
package extraction

import "encoding/json"

// OutputSchemaVersion is recorded with every proposal (F-13).
const OutputSchemaVersion = "2.2"

// AnsweredRef names the claim a post answers among its spans. It is not one the post makes.
const AnsweredRef = "s0"

// Output is the machine output contract (§6.3).
type Output struct {
	SchemaVersion     string        `json:"schema_version"`
	Extractor         string        `json:"extractor"` // name and version of the rules
	Language          string        `json:"language"`
	Abstained         bool          `json:"abstained"`
	Spans             []Span        `json:"spans"`
	Inferences        []Inference   `json:"inferences"`
	CriticalQuestions []CQ          `json:"critical_questions"`
	Relations         []Relation    `json:"relations"`
	Warnings          []string      `json:"warnings"`
	Unprocessed       []Unprocessed `json:"unprocessed"`
}

// Span is a candidate statement. Explicit spans carry code-point offsets into the
// original text; implicit ones are reconstructions and carry no quote (§6.1 step 6).
type Span struct {
	Ref                string             `json:"ref"`
	Implicit           bool               `json:"implicit"`
	Answered           bool               `json:"answered,omitempty"` // the claim the post answers
	Start              *int               `json:"start,omitempty"`
	End                *int               `json:"end,omitempty"`
	Quote              string             `json:"quote,omitempty"`
	Reported           bool               `json:"reported,omitempty"` // somebody else's claim, quoted or attributed
	Kind               string             `json:"kind"`
	KindAlternatives   map[string]float64 `json:"kind_alternatives,omitempty"`
	Confidence         float64            `json:"confidence"`
	CanonicalText      string             `json:"canonical_text"`
	MissingInformation []string           `json:"missing_information,omitempty"`
	Structured         json.RawMessage    `json:"structured,omitempty"`
}

type Inference struct {
	Ref           string   `json:"ref"`
	Scheme        string   `json:"scheme"`
	PremiseRefs   []string `json:"premise_refs"`
	ConclusionRef string   `json:"conclusion_ref"`
	Warrant       string   `json:"warrant,omitempty"`
	Reconstructed bool     `json:"reconstructed"`
	Confidence    float64  `json:"confidence"`
}

type CQ struct {
	Ref          string `json:"ref"`
	InferenceRef string `json:"inference_ref"`
	CatalogID    string `json:"catalog_id,omitempty"`
	Text         string `json:"text"`
}

type Relation struct {
	Ref        string  `json:"ref"`
	FromRef    string  `json:"from_ref"`
	ToRef      string  `json:"to_ref"`
	Kind       string  `json:"kind"`
	Rationale  string  `json:"rationale,omitempty"`
	Confidence float64 `json:"confidence"`
}

type Unprocessed struct {
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Reason string `json:"reason"`
}

// Provenance is stored with every suggestion (F-13).
type Provenance struct {
	Extractor     string `json:"extractor"`
	SchemaVersion string `json:"schema_version"`
	GeneratedAt   string `json:"generated_at"`
}
