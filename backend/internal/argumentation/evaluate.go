package argumentation

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"elenchi/internal/snapshot"
)

// EngineVersion is recorded with every evaluation (App. E #8).
const EngineVersion = "argeng-0.1.1"

// Semantics names an acceptability semantics; the API never says "accepted" alone (§7.2).
type Semantics string

const (
	SemGrounded  Semantics = "GROUNDED"
	SemPreferred Semantics = "PREFERRED"
	SemStable    Semantics = "STABLE"
)

// Budget bounds exponential work (§7.6 ComputeBudget / PivotBudget).
type Budget struct {
	ExtensionSteps int `json:"extension_steps"`
	PivotChecks    int `json:"pivot_checks"`
}

func DefaultBudget() Budget { return Budget{ExtensionSteps: 200_000, PivotChecks: 64} }

// Argument is a node of the abstract computation graph, derived from the editorial graph.
type Argument struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"` // PREMISE | INFERENCE
	StatementID  string `json:"statement_id,omitempty"`
	InferenceID  string `json:"inference_id,omitempty"`
	ConclusionID string `json:"conclusion_id"`
}

type ArgumentResult struct {
	Argument
	Label     Label   `json:"label,omitempty"`     // grounded
	Credulous *bool   `json:"credulous,omitempty"` // preferred/stable: in at least one extension
	Skeptical *bool   `json:"skeptical,omitempty"` // preferred/stable: in every extension
	Strength  float64 `json:"strength"`            // h-categorizer (dimension, not a verdict)
}

type StatementResult struct {
	StatementID string   `json:"statement_id"`
	Kind        string   `json:"kind"`
	Editorial   string   `json:"editorial_status"` // provenance state, shown alongside (§7.7)
	Status      string   `json:"dialectical_status"`
	Arguments   []string `json:"arguments"`
}

type MappedAttack struct {
	ConflictID string `json:"conflict_id"`
	Kind       string `json:"kind"`
	From       string `json:"from"`
	To         string `json:"to"`
	Defeat     bool   `json:"defeat"`
	Reason     string `json:"reason"`
}

type Disagreement struct {
	ConflictID string `json:"conflict_id"`
	Type       string `json:"type"` // EMPIRICAL | INFERENTIAL | AXIOLOGICAL | DEFINITIONAL
	Rationale  string `json:"rationale"`
}

type Dependency struct {
	Kind    string   `json:"kind"` // SHARED_INDEPENDENCE_GROUP | CONFIRMED_DUPLICATES | SINGLE_SOURCE
	Members []string `json:"members"`
	Note    string   `json:"note"`
}

type Pivot struct {
	Change      string   `json:"change"` // e.g. "remove validated conflict <id>"
	Affected    []string `json:"affected_statements"`
	Description string   `json:"description"`
}

type Dimensions struct {
	CriticalQuestionsOpen     int `json:"critical_questions_open"`
	CriticalQuestionsAnswered int `json:"critical_questions_answered"`
	CriticalQuestionsConceded int `json:"critical_questions_conceded"`
	// Of the answered questions: judged settled by peers, and not yet assessed.
	// An unassessed answer does not count as coverage (§8.2).
	CriticalQuestionsSettled  int `json:"critical_questions_settled"`
	AnswersAwaitingAssessment int `json:"answers_awaiting_assessment"`
	ValidatedAttacks          int `json:"validated_attacks"`
	ProposedAttacksIgnored    int `json:"proposed_attacks_ignored"`
	DependencyFlags           int `json:"dependency_flags"`
	UnsourcedFacts            int `json:"unsourced_facts"`
}

type Result struct {
	EngineVersion string            `json:"engine_version"`
	SnapshotHash  string            `json:"snapshot_hash"`
	Semantics     Semantics         `json:"semantics"`
	ProfileID     string            `json:"value_profile_id,omitempty"`
	Complete      bool              `json:"complete"`
	Arguments     []ArgumentResult  `json:"arguments"`
	Statements    []StatementResult `json:"statements"`
	Extensions    [][]string        `json:"extensions,omitempty"`
	Attacks       []MappedAttack    `json:"attacks"`
	Disagreements []Disagreement    `json:"disagreements"`
	Dependencies  []Dependency      `json:"dependencies"`
	Pivots        []Pivot           `json:"pivots"`
	Dimensions    Dimensions        `json:"dimensions"`
	Budget        Budget            `json:"budget"`
	StepsUsed     int               `json:"steps_used"`
	Explanation   []string          `json:"explanation"`
}

// Mapping is the explainable conversion from the editorial graph to the abstract
// framework (§7.1: "every conversion must be explainable and versioned").
type Mapping struct {
	Arguments        map[string]Argument
	Attacks          []MappedAttack
	Notes            []string
	argsByConclusion map[string][]string
}

func premiseArg(stmt string) string  { return "P:" + stmt }
func inferenceArg(inf string) string { return "I:" + inf }

// Build constructs arguments and maps VALIDATED conflicts to attacks.
//
// Construction rules (MVP subset of ASPIC+):
//   - every VALIDATED inference is an argument concluding its conclusion;
//   - every statement that is not the conclusion of a validated inference is an
//     ordinary (defeasible) premise argument;
//   - confirmed DUPLICATE_OF statements are collapsed onto their target before
//     construction, so repetition cannot inflate support (§7.3);
//   - an attack on a statement also hits every argument that uses it as a premise
//     when that premise has a single derivation (sub-argument propagation). With
//     several derivations, propagation is skipped and noted (documented limitation).
func Build(s *snapshot.Snapshot) *Mapping {
	m := &Mapping{Arguments: map[string]Argument{}, argsByConclusion: map[string][]string{}}

	resolve, merged := resolver(s)
	if merged > 0 {
		m.Notes = append(m.Notes, fmt.Sprintf("%d confirmed duplicate(s) collapsed before construction", merged))
	}

	concluded := map[string]bool{}
	premisesOf := map[string][]string{} // inference arg -> premise statements (resolved)
	for _, inf := range s.Inferences {
		if inf.Status != "VALIDATED" {
			continue
		}
		c := resolve(inf.ConclusionID)
		concluded[c] = true
		id := inferenceArg(inf.ID)
		m.Arguments[id] = Argument{ID: id, Kind: "INFERENCE", InferenceID: inf.ID, ConclusionID: c}
		m.argsByConclusion[c] = append(m.argsByConclusion[c], id)
		for _, p := range inf.Premises {
			premisesOf[id] = append(premisesOf[id], resolve(p))
		}
	}
	for _, st := range s.Statements {
		id := resolve(st.ID)
		if id != st.ID || concluded[id] {
			continue
		}
		aid := premiseArg(id)
		if _, ok := m.Arguments[aid]; ok {
			continue
		}
		m.Arguments[aid] = Argument{ID: aid, Kind: "PREMISE", StatementID: id, ConclusionID: id}
		m.argsByConclusion[id] = append(m.argsByConclusion[id], aid)
	}
	for k := range m.argsByConclusion {
		sort.Strings(m.argsByConclusion[k])
	}

	// users[stmt] = inference args that use stmt as a premise.
	users := map[string][]string{}
	for aid, ps := range premisesOf {
		for _, p := range ps {
			users[p] = append(users[p], aid)
		}
	}
	// superArgs returns args transitively depending on statement stmt.
	var superArgs func(stmt string, seen map[string]bool) []string
	superArgs = func(stmt string, seen map[string]bool) []string {
		var out []string
		if len(m.argsByConclusion[stmt]) > 1 {
			if !seen["note:"+stmt] {
				seen["note:"+stmt] = true
				m.Notes = append(m.Notes, "statement "+stmt+" has several derivations; attacks on it are not propagated to super-arguments")
			}
			return nil
		}
		for _, a := range users[stmt] {
			if seen[a] {
				continue
			}
			seen[a] = true
			out = append(out, a)
			out = append(out, superArgs(m.Arguments[a].ConclusionID, seen)...)
		}
		return out
	}

	for _, c := range s.Conflicts {
		if c.Status != "VALIDATED" {
			continue
		}
		var attackers []string
		if c.SourceInferenceID != "" {
			if _, ok := m.Arguments[inferenceArg(c.SourceInferenceID)]; ok {
				attackers = append(attackers, inferenceArg(c.SourceInferenceID))
			}
		}
		if c.SourceStatementID != "" {
			attackers = append(attackers, m.argsByConclusion[resolve(c.SourceStatementID)]...)
		}
		if len(attackers) == 0 {
			m.Notes = append(m.Notes, "conflict "+c.ID+" ignored: attacker is not a validated argument")
			continue
		}
		var targets []string
		switch c.Kind {
		case "UNDERCUT":
			t := inferenceArg(c.TargetInferenceID)
			if _, ok := m.Arguments[t]; !ok {
				m.Notes = append(m.Notes, "conflict "+c.ID+" ignored: undercut target is not a validated inference")
				continue
			}
			targets = append(targets, t)
			targets = append(targets, superArgs(m.Arguments[t].ConclusionID, map[string]bool{t: true})...)
		case "UNDERMINE":
			st := resolve(c.TargetStatementID)
			if _, ok := m.Arguments[premiseArg(st)]; !ok {
				m.Notes = append(m.Notes, "conflict "+c.ID+": undermined statement is not an ordinary premise; treated as a rebuttal")
			}
			targets = append(targets, m.argsByConclusion[st]...)
			targets = append(targets, superArgs(st, map[string]bool{})...)
		default: // REBUT
			st := resolve(c.TargetStatementID)
			targets = append(targets, m.argsByConclusion[st]...)
			targets = append(targets, superArgs(st, map[string]bool{})...)
		}
		for _, a := range attackers {
			for _, t := range targets {
				m.Attacks = append(m.Attacks, MappedAttack{ConflictID: c.ID, Kind: c.Kind, From: a, To: t})
			}
		}
	}
	return m
}

// resolver maps a statement to the one that stands for all its confirmed duplicates, and
// counts those replaced. When they repeat a claim that only another debate has, the one with
// the lowest id stands for them, so that none is left without an argument.
func resolver(s *snapshot.Snapshot) (resolve func(id string) string, merged int) {
	canon := map[string]string{}
	for _, r := range s.Relations {
		if r.Kind == "DUPLICATE_OF" {
			canon[r.FromID] = r.ToID
		}
	}
	follow := func(id string) string {
		seen := map[string]bool{}
		for {
			next, ok := canon[id]
			if !ok || seen[id] {
				return id
			}
			seen[id] = true
			id = next
		}
	}
	known := map[string]bool{}
	for _, st := range s.Statements {
		known[st.ID] = true
	}
	here := map[string]string{} // claim of another debate -> the statement of this one that stands for it
	for _, st := range s.Statements {
		if c := follow(st.ID); !known[c] && (here[c] == "" || st.ID < here[c]) {
			here[c] = st.ID
		}
	}
	resolve = func(id string) string {
		id = follow(id)
		if st := here[id]; st != "" {
			return st
		}
		return id
	}
	for _, st := range s.Statements {
		if resolve(st.ID) != st.ID {
			merged++
		}
	}
	return resolve, merged
}

// Framework returns the abstract framework for a mapping, restricted to the given defeats.
func (m *Mapping) framework(defeats []Attack) *Framework {
	ids := make([]string, 0, len(m.Arguments))
	for id := range m.Arguments {
		ids = append(ids, id)
	}
	return NewFramework(ids, defeats)
}

// Evaluate runs the full pipeline of §7.6 on an immutable snapshot.
func Evaluate(ctx context.Context, s *snapshot.Snapshot, sem Semantics, profile Profile, budget Budget) (*Result, error) {
	hash, _, err := s.Hash()
	if err != nil {
		return nil, err
	}
	m := Build(s)
	res := &Result{
		EngineVersion: EngineVersion, SnapshotHash: hash, Semantics: sem, ProfileID: profile.ID,
		Complete: true, Budget: budget, Explanation: append([]string{}, m.Notes...),
	}

	// Values per argument (HAS_VALUE on inferences).
	values := map[string][]string{}
	for _, inf := range s.Inferences {
		if len(inf.Values) > 0 {
			values[inferenceArg(inf.ID)] = inf.Values
		}
	}
	raw := make([]Attack, 0, len(m.Attacks))
	for _, a := range m.Attacks {
		raw = append(raw, Attack{From: a.From, To: a.To})
	}
	defeats, outcomes := ApplyValuePreferences(raw, values, profile)
	for i := range m.Attacks {
		m.Attacks[i].Defeat = outcomes[i].Defeat
		m.Attacks[i].Reason = outcomes[i].Reason
	}
	res.Attacks = m.Attacks
	if res.Attacks == nil {
		res.Attacks = []MappedAttack{}
	}

	f := m.framework(defeats)
	labels, exts, steps, err := computeSemantics(ctx, f, sem, budget)
	res.StepsUsed = steps
	if errors.Is(err, ErrBudgetExhausted) {
		res.Complete = false
		res.Explanation = append(res.Explanation, "extension search budget exhausted: results are PARTIAL")
	} else if err != nil {
		return nil, err
	}
	res.Extensions = exts
	strength := f.HCategorizer(100, 1e-9)

	for _, id := range f.Args {
		ar := ArgumentResult{Argument: m.Arguments[id], Strength: strength[id]}
		if sem == SemGrounded {
			ar.Label = labels[id]
		} else {
			cred, skep := membership(id, exts)
			ar.Credulous, ar.Skeptical = &cred, &skep
		}
		res.Arguments = append(res.Arguments, ar)
	}
	res.Statements = statementStatuses(s, m, labels, exts, sem, res.Complete)
	res.Disagreements = classifyDisagreements(s, m)
	res.Dependencies = detectDependencies(s)
	res.Dimensions = dimensions(s, res)
	res.Explanation = append(res.Explanation,
		fmt.Sprintf("semantics=%s profile=%q engine=%s snapshot=%s", sem, profile.ID, EngineVersion, hash[:12]),
		"dialectical status is a model output for this snapshot, not a verdict on truth (P6)",
	)
	res.Pivots = findPivots(ctx, s, m, sem, profile, budget, res.Statements)
	if res.Pivots == nil {
		res.Pivots = []Pivot{}
	}
	return res, nil
}

func computeSemantics(ctx context.Context, f *Framework, sem Semantics, b Budget) (map[string]Label, [][]string, int, error) {
	switch sem {
	case SemGrounded:
		return f.Grounded(), nil, len(f.Args), nil
	case SemPreferred, SemStable:
		exts, steps, err := f.Preferred(ctx, b.ExtensionSteps)
		if sem == SemStable {
			exts = f.Stable(exts)
		}
		if exts == nil {
			exts = [][]string{}
		}
		// The grounded labelling is returned too: when the search is cut short it is
		// what can still be said with certainty (see statementStatuses).
		return f.Grounded(), exts, steps, err
	default:
		return nil, nil, 0, fmt.Errorf("unknown semantics %q", sem)
	}
}

func membership(id string, exts [][]string) (cred, skep bool) {
	if len(exts) == 0 {
		return false, false
	}
	skep = true
	for _, e := range exts {
		found := false
		for _, a := range e {
			if a == id {
				found = true
				break
			}
		}
		cred = cred || found
		skep = skep && found
	}
	return
}

func statementStatuses(s *snapshot.Snapshot, m *Mapping, labels map[string]Label, exts [][]string, sem Semantics, complete bool) []StatementResult {
	var out []StatementResult
	for _, st := range s.Statements {
		args := m.argsByConclusion[st.ID]
		r := StatementResult{StatementID: st.ID, Kind: st.Kind, Editorial: st.Status, Arguments: args}
		if r.Arguments == nil {
			r.Arguments = []string{}
		}
		switch {
		case len(args) == 0:
			r.Status = "NOT_EVALUATED"
		case sem == SemGrounded:
			anyIn, allOut := false, true
			for _, a := range args {
				anyIn = anyIn || labels[a] == In
				allOut = allOut && labels[a] == Out
			}
			r.Status = map[bool]string{true: "ACCEPTED", false: map[bool]string{true: "REJECTED", false: "UNDECIDED"}[allOut]}[anyIn]
		case !complete:
			// Search cut short: the extensions found are not all of them, so absence
			// from them proves nothing. Grounded IN is in every preferred extension and
			// grounded OUT in none; an argument found in an admissible set is credulously
			// accepted; anything else is honestly UNDECIDED (never silently REJECTED).
			anyIn, allOut, cred := false, true, false
			for _, a := range args {
				anyIn = anyIn || labels[a] == In
				allOut = allOut && labels[a] == Out
				c, _ := membership(a, exts)
				cred = cred || c
			}
			switch {
			case anyIn:
				r.Status = "SKEPTICALLY_ACCEPTED"
			case allOut:
				r.Status = "REJECTED"
			case cred:
				r.Status = "CREDULOUSLY_ACCEPTED"
			default:
				r.Status = "UNDECIDED"
			}
		default:
			cred, skep := false, false
			for _, a := range args {
				c, sk := membership(a, exts)
				cred, skep = cred || c, skep || sk
			}
			switch {
			case skep:
				r.Status = "SKEPTICALLY_ACCEPTED"
			case cred:
				r.Status = "CREDULOUSLY_ACCEPTED"
			default:
				r.Status = "REJECTED"
			}
		}
		out = append(out, r)
	}
	return out
}

func classifyDisagreements(s *snapshot.Snapshot, m *Mapping) []Disagreement {
	stmts := s.StatementByID()
	valued := map[string]bool{}
	for _, inf := range s.Inferences {
		valued[inf.ID] = len(inf.Values) > 0
	}
	out := []Disagreement{}
	for _, c := range s.Conflicts {
		if c.Status != "VALIDATED" {
			continue
		}
		d := Disagreement{ConflictID: c.ID}
		switch {
		case c.Kind == "UNDERCUT":
			d.Type, d.Rationale = "INFERENTIAL", "the inference link is challenged, not necessarily its premises"
		case stmts[c.TargetStatementID].Kind == "DEF":
			d.Type, d.Rationale = "DEFINITIONAL", "the attacked statement fixes a meaning or scope"
		case stmts[c.TargetStatementID].Kind == "NORM" || valued[c.SourceInferenceID]:
			d.Type, d.Rationale = "AXIOLOGICAL", "the conflict involves practical or value-laden propositions"
		default:
			d.Type, d.Rationale = "EMPIRICAL", "a descriptive proposition is challenged"
		}
		out = append(out, d)
	}
	return out
}

func detectDependencies(s *snapshot.Snapshot) []Dependency {
	out := []Dependency{}
	groups := map[string]map[string]bool{}
	sourcesPer := map[string]map[string]bool{}
	for _, l := range s.Sources {
		if sourcesPer[l.StatementID] == nil {
			sourcesPer[l.StatementID] = map[string]bool{}
		}
		sourcesPer[l.StatementID][l.SourceID] = true
		if l.IndependenceGroup != "" {
			if groups[l.IndependenceGroup] == nil {
				groups[l.IndependenceGroup] = map[string]bool{}
			}
			groups[l.IndependenceGroup][l.SourceID] = true
		}
	}
	for g, members := range groups {
		if len(members) > 1 {
			out = append(out, Dependency{Kind: "SHARED_INDEPENDENCE_GROUP", Members: keys(members),
				Note: "sources in group '" + g + "' are not independent; count them once"})
		}
	}
	for _, st := range s.Statements {
		if st.Kind == "FACT" && len(sourcesPer[st.ID]) == 1 {
			out = append(out, Dependency{Kind: "SINGLE_SOURCE", Members: []string{st.ID},
				Note: "factual statement relies on a single source"})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return fmt.Sprint(out[i].Members) < fmt.Sprint(out[j].Members)
	})
	return out
}

func dimensions(s *snapshot.Snapshot, r *Result) Dimensions {
	d := Dimensions{DependencyFlags: len(r.Dependencies)}
	for _, q := range s.CriticalQuestions {
		switch q.Status {
		case "OPEN":
			d.CriticalQuestionsOpen++
		case "ANSWERED":
			d.CriticalQuestionsAnswered++
			switch q.Assessment {
			case "SETTLED":
				d.CriticalQuestionsSettled++
			case "UNASSESSED", "":
				d.AnswersAwaitingAssessment++
			}
		case "CONCEDED":
			d.CriticalQuestionsConceded++
		}
	}
	for _, c := range s.Conflicts {
		switch c.Status {
		case "VALIDATED":
			d.ValidatedAttacks++
		case "PROPOSED":
			d.ProposedAttacksIgnored++
		}
	}
	sourced := map[string]bool{}
	for _, l := range s.Sources {
		sourced[l.StatementID] = true
	}
	for _, st := range s.Statements {
		if st.Kind == "FACT" && !sourced[st.ID] {
			d.UnsourcedFacts++
		}
	}
	return d
}

// findPivots searches single-change pivots (§7.5): removing one validated conflict.
// Bounded by budget.PivotChecks; not finding a pivot is not proof of robustness.
func findPivots(ctx context.Context, s *snapshot.Snapshot, m *Mapping, sem Semantics, p Profile, b Budget, base []StatementResult) []Pivot {
	baseStatus := map[string]string{}
	for _, r := range base {
		baseStatus[r.StatementID] = r.Status
	}
	var out []Pivot
	checks := 0
	for i, c := range s.Conflicts {
		if c.Status != "VALIDATED" || checks >= b.PivotChecks || ctx.Err() != nil {
			continue
		}
		checks++
		alt := *s
		alt.Conflicts = append(append([]snapshot.Conflict{}, s.Conflicts[:i]...), s.Conflicts[i+1:]...)
		am := Build(&alt)
		values := map[string][]string{}
		for _, inf := range alt.Inferences {
			values[inferenceArg(inf.ID)] = inf.Values
		}
		raw := make([]Attack, 0, len(am.Attacks))
		for _, a := range am.Attacks {
			raw = append(raw, Attack{From: a.From, To: a.To})
		}
		defeats, _ := ApplyValuePreferences(raw, values, p)
		f := am.framework(defeats)
		labels, exts, _, err := computeSemantics(ctx, f, sem, b)
		if err != nil {
			continue
		}
		var affected []string
		for _, r := range statementStatuses(&alt, am, labels, exts, sem, true) { // err == nil: complete
			if baseStatus[r.StatementID] != r.Status {
				affected = append(affected, r.StatementID)
			}
		}
		if len(affected) > 0 {
			out = append(out, Pivot{Change: "remove validated conflict " + c.ID, Affected: affected,
				Description: "withdrawing or refuting this " + c.Kind + " changes the status of the listed statements"})
		}
	}
	return out
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
