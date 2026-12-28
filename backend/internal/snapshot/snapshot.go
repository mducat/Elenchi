// Package snapshot defines the immutable, content-addressed view of a debate graph
// that every computation runs on (§7.1, §10.8). A snapshot contains only data that
// the engines are allowed to see: PROPOSED conflicts are kept but flagged so the
// engine can report them as ignored, never silently counted (§4.8).
package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sort"
)

// SchemaVersion of the snapshot document itself.
const SchemaVersion = "1"

type Statement struct {
	ID          string `json:"id"`
	CanonicalID string `json:"canonical_id"`
	Text        string `json:"text"`
	Kind        string `json:"kind"`   // FACT | NORM | DEF | QUAL | MODAL
	Status      string `json:"status"` // editorial status, NOT a truth value
	Version     int    `json:"version"`
}

type Inference struct {
	ID            string   `json:"id"`
	Scheme        string   `json:"scheme"`
	SchemeVersion string   `json:"scheme_version"`
	Premises      []string `json:"premises"`
	ConclusionID  string   `json:"conclusion_id"`
	WarrantID     string   `json:"warrant_id,omitempty"`
	Status        string   `json:"status"` // review status
	Values        []string `json:"values,omitempty"`
	// PremiseSchemes holds the premises that have a scheme of their own. It is how they are
	// read, for exports: not hashed, not seen by the engines.
	PremiseSchemes map[string]string `json:"-"`
	// Assumed lists the premises that its author takes for granted. They count as the others do: not hashed either.
	Assumed []string `json:"-"`
}

// RoleAssumption is the role of a premise that is taken for granted.
const RoleAssumption = "ASSUMPTION"

// Given lists the premises that are put forward, without what is taken for granted.
func (i Inference) Given() []string {
	return slices.DeleteFunc(slices.Clone(i.Premises), func(p string) bool { return slices.Contains(i.Assumed, p) })
}

type Conflict struct {
	ID                string `json:"id"`
	Kind              string `json:"kind"` // REBUT | UNDERCUT | UNDERMINE
	SourceInferenceID string `json:"source_inference_id,omitempty"`
	SourceStatementID string `json:"source_statement_id,omitempty"`
	TargetStatementID string `json:"target_statement_id,omitempty"`
	TargetInferenceID string `json:"target_inference_id,omitempty"`
	Status            string `json:"status"`
	// Answered by a step of the thesis it aims at: it does not count against what the thesis says since.
	// Left out otherwise, so that a debate without steps keeps its hash.
	Answered bool `json:"answered,omitempty"`
	// Type is what it does to what it aims at, once somebody said so: CONTRADICTION, DOUBT or LIMIT. Left out otherwise, for the same reason.
	Type string `json:"type,omitempty"`
	// Admitted by the side whose answer it contradicts. What this side had replied is GivenUp: it does not hold the objection off any more.
	Admitted bool `json:"admitted,omitempty"`
	GivenUp  bool `json:"given_up,omitempty"`
}

// Limits tells whether it only limits what it aims at, which can be held with it.
func (c Conflict) Limits() bool { return c.Type == "LIMIT" }

type CriticalQuestion struct {
	ID                string `json:"id"`
	InferenceID       string `json:"inference_id"`
	Status            string `json:"status"` // OPEN | ANSWERED | CONCEDED
	AnswerStatementID string `json:"answer_statement_id,omitempty"`
	Assessment        string `json:"assessment"`
}

type Relation struct {
	Kind   string `json:"kind"` // DUPLICATE_OF | REFINES
	FromID string `json:"from_id"`
	ToID   string `json:"to_id"`
}

type SourceLink struct {
	StatementID       string `json:"statement_id"`
	SourceID          string `json:"source_id"`
	IndependenceGroup string `json:"independence_group,omitempty"`
	HierarchyLevel    int    `json:"hierarchy_level,omitempty"`
}

// ValueProfile orders value ids, most preferred first. Values absent from the
// list are unranked (no preference over anything).
type ValueProfile struct {
	ID         string   `json:"id"`
	Priorities []string `json:"priorities"`
}

type Snapshot struct {
	SchemaVersion     string             `json:"schema_version"`
	DebateID          string             `json:"debate_id"`
	Statements        []Statement        `json:"statements"`
	Inferences        []Inference        `json:"inferences"`
	Conflicts         []Conflict         `json:"conflicts"`
	CriticalQuestions []CriticalQuestion `json:"critical_questions"`
	Relations         []Relation         `json:"relations"` // validated relations only
	Sources           []SourceLink       `json:"sources"`
	SchemeCatalog     string             `json:"scheme_catalog_version"`
	// Answers are the possible answers to the debate's question: statement ids, in order.
	// Left out when there are none, so that such a debate keeps its hash.
	Answers []string `json:"answers,omitempty"`
}

// Normalize sorts every collection so that equal graphs hash identically. Only the answers
// keep their order, which people chose.
func (s *Snapshot) Normalize() {
	s.SchemaVersion = SchemaVersion
	sort.Slice(s.Statements, func(i, j int) bool { return s.Statements[i].ID < s.Statements[j].ID })
	for i := range s.Inferences {
		sort.Strings(s.Inferences[i].Premises)
		sort.Strings(s.Inferences[i].Values)
	}
	sort.Slice(s.Inferences, func(i, j int) bool { return s.Inferences[i].ID < s.Inferences[j].ID })
	sort.Slice(s.Conflicts, func(i, j int) bool { return s.Conflicts[i].ID < s.Conflicts[j].ID })
	sort.Slice(s.CriticalQuestions, func(i, j int) bool { return s.CriticalQuestions[i].ID < s.CriticalQuestions[j].ID })
	sort.Slice(s.Relations, func(i, j int) bool {
		a, b := s.Relations[i], s.Relations[j]
		if a.FromID != b.FromID {
			return a.FromID < b.FromID
		}
		if a.ToID != b.ToID {
			return a.ToID < b.ToID
		}
		return a.Kind < b.Kind
	})
	sort.Slice(s.Sources, func(i, j int) bool {
		a, b := s.Sources[i], s.Sources[j]
		if a.StatementID != b.StatementID {
			return a.StatementID < b.StatementID
		}
		return a.SourceID < b.SourceID
	})
}

// Hash returns the hex SHA-256 of the normalized JSON encoding.
func (s *Snapshot) Hash() (string, []byte, error) {
	s.Normalize()
	b, err := json.Marshal(s)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), b, nil
}

// StatementByID builds an index; callers must not mutate the snapshot afterwards.
func (s *Snapshot) StatementByID() map[string]Statement {
	m := make(map[string]Statement, len(s.Statements))
	for _, st := range s.Statements {
		m[st.ID] = st
	}
	return m
}
