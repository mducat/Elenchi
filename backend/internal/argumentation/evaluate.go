package argumentation

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"

	"elenchi/internal/snapshot"
)

// EngineVersion is recorded with every evaluation (App. E #8).
const EngineVersion = "argeng-0.3.0"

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

const (
	// maxListedMembers bounds the extensions a result lists, in arguments: independent clashes
	// multiply them, and every status is known without the list.
	maxListedMembers = 50_000
	// pivotSearches is how many full extension searches the pivot checks may cost in all.
	pivotSearches = 4
)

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
	Credulous *bool   `json:"credulous,omitempty"` // preferred/stable: in at least one extension; left out when the search stopped before it could tell
	Skeptical *bool   `json:"skeptical,omitempty"` // preferred/stable: in every extension; same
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
	users            map[string][]string // statement -> inference arguments that use it as a premise
}

func premiseArg(stmt string) string  { return "P:" + stmt }
func inferenceArg(inf string) string { return "I:" + inf }

// counts tells whether a conflict is an attack: reviewed, and aimed at what a claim still says.
func counts(c snapshot.Conflict) bool { return c.Status == "VALIDATED" && !c.Answered }

// attacks tells which conflicts are attacks among those that count. One that only limits a claim leaves it standing, except
// when it replies to an objection: the claim objected to is then defended, and the objection is read as a limit in its turn.
// What a side gave up by admitting the objection that it replied to is none.
func attacks(s *snapshot.Snapshot) func(snapshot.Conflict) bool {
	if !slices.ContainsFunc(s.Conflicts, snapshot.Conflict.Limits) {
		return func(c snapshot.Conflict) bool { return counts(c) && !c.GivenUp }
	}
	resolve, _ := resolver(s)
	speaks := map[string]bool{} // for something: a possible answer, or a premise
	for _, id := range s.Answers {
		speaks[resolve(id)] = true
	}
	conclusion := map[string]string{}
	for _, i := range s.Inferences {
		conclusion[i.ID] = i.ConclusionID
		if i.Status == "VALIDATED" {
			for _, p := range i.Premises {
				speaks[resolve(p)] = true
			}
		}
	}
	objects := map[string]bool{}
	for _, c := range s.Conflicts {
		if counts(c) {
			objects[resolve(cmp.Or(c.SourceStatementID, conclusion[c.SourceInferenceID]))] = true
		}
	}
	return func(c snapshot.Conflict) bool {
		to := resolve(c.TargetStatementID)
		return counts(c) && !c.GivenUp && (!c.Limits() || c.TargetInferenceID == "" && objects[to] && !speaks[to])
	}
}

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
	m := &Mapping{Arguments: map[string]Argument{}, argsByConclusion: map[string][]string{}, users: map[string][]string{}}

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

	for aid, ps := range premisesOf {
		for _, p := range ps {
			m.users[p] = append(m.users[p], aid)
		}
	}
	for k := range m.users {
		sort.Strings(m.users[k])
	}

	attack := attacks(s)
	for _, c := range s.Conflicts {
		if !attack(c) {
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
			targets = append(targets, m.superArgs(m.Arguments[t].ConclusionID, map[string]bool{t: true})...)
		case "UNDERMINE":
			st := resolve(c.TargetStatementID)
			if _, ok := m.Arguments[premiseArg(st)]; !ok {
				m.Notes = append(m.Notes, "conflict "+c.ID+": undermined statement is not an ordinary premise; treated as a rebuttal")
			}
			targets = append(targets, m.argsByConclusion[st]...)
			targets = append(targets, m.superArgs(st, map[string]bool{})...)
		default: // REBUT
			st := resolve(c.TargetStatementID)
			targets = append(targets, m.argsByConclusion[st]...)
			targets = append(targets, m.superArgs(st, map[string]bool{})...)
		}
		for _, a := range attackers {
			for _, t := range targets {
				m.Attacks = append(m.Attacks, MappedAttack{ConflictID: c.ID, Kind: c.Kind, From: a, To: t})
			}
		}
	}
	return m
}

// superArgs returns the arguments that depend on statement stmt, directly or not, except those
// already seen.
func (m *Mapping) superArgs(stmt string, seen map[string]bool) []string {
	var out []string
	if len(m.argsByConclusion[stmt]) > 1 {
		if !seen["note:"+stmt] {
			seen["note:"+stmt] = true
			m.Notes = append(m.Notes, "statement "+stmt+" has several derivations; attacks on it are not propagated to super-arguments")
		}
		return nil
	}
	for _, a := range m.users[stmt] {
		if seen[a] {
			continue
		}
		seen[a] = true
		out = append(out, a)
		out = append(out, m.superArgs(m.Arguments[a].ConclusionID, seen)...)
	}
	return out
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
	sol, err := solve(ctx, f, sem, budget.ExtensionSteps)
	if err != nil && !errors.Is(err, ErrBudgetExhausted) {
		return nil, err
	}
	res.StepsUsed = sol.steps
	res.Complete = sol.complete
	if !sol.complete {
		res.Explanation = append(res.Explanation, "extension search budget exhausted: results are PARTIAL")
	}
	if sem != SemGrounded {
		all := true
		res.Extensions, all = sol.list(maxListedMembers)
		if !all {
			res.Explanation = append(res.Explanation, fmt.Sprintf(
				"only the first %d extensions are listed; the statuses take every extension found into account", len(res.Extensions)))
		}
	}
	strength := f.HCategorizer(100, 1e-9)

	for i, id := range f.Args {
		ar := ArgumentResult{Argument: m.Arguments[id], Strength: strength[id]}
		if sem == SemGrounded {
			ar.Label = sol.labels[i]
		} else {
			a := sol.accepted[i]
			if a.credulous || a.settled {
				ar.Credulous = &a.credulous
			}
			if a.skeptical || a.settled {
				ar.Skeptical = &a.skeptical
			}
		}
		res.Arguments = append(res.Arguments, ar)
	}
	res.Statements = statementStatuses(s, m, sol)
	res.Disagreements = classifyDisagreements(s, m)
	res.Dependencies = detectDependencies(s)
	res.Dimensions = dimensions(s, res)
	res.Explanation = append(res.Explanation,
		fmt.Sprintf("semantics=%s profile=%q engine=%s snapshot=%s", sem, profile.ID, EngineVersion, hash[:12]),
		"dialectical status is a model output for this snapshot, not a verdict on truth (P6)",
	)
	res.Pivots = []Pivot{}
	if !res.Complete {
		// Nothing certain to compare with, and each check would exhaust the budget again.
		res.Explanation = append(res.Explanation, "pivots are not searched when the results are PARTIAL")
		return res, nil
	}
	pivots, all := findPivots(ctx, s, m, sem, budget, res.Statements)
	res.Pivots = append(res.Pivots, pivots...)
	if !all {
		res.Explanation = append(res.Explanation, "pivot search budget exhausted: some pivots may be missing")
	}
	return res, nil
}

func statementStatuses(s *snapshot.Snapshot, m *Mapping, sol *solution) []StatementResult {
	var out []StatementResult
	for _, st := range s.Statements {
		args := m.argsByConclusion[st.ID]
		r := StatementResult{StatementID: st.ID, Kind: st.Kind, Editorial: st.Status, Arguments: args}
		if r.Arguments == nil {
			r.Arguments = []string{}
		}
		r.Status = sol.status(args)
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
	out, attack := []Disagreement{}, attacks(s)
	for _, c := range s.Conflicts {
		if !attack(c) {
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
	attack := attacks(s)
	for _, c := range s.Conflicts {
		if c.Answered || counts(c) && !attack(c) {
			continue
		}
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
// Bounded by budget.PivotChecks, and by pivotSearches times the budget of one search for all the
// checks together; reports whether that was enough. Not finding a pivot is not proof of robustness.
func findPivots(ctx context.Context, s *snapshot.Snapshot, m *Mapping, sem Semantics, b Budget, base []StatementResult) ([]Pivot, bool) {
	var out []Pivot
	left := pivotSearches * b.ExtensionSteps
	checks, incomplete, attack := 0, false, attacks(s)
	for _, c := range s.Conflicts {
		if !attack(c) {
			continue
		}
		if checks++; checks > b.PivotChecks {
			break
		}
		// The arguments do not depend on the conflicts: only the attacks change.
		var defeats []Attack
		for _, a := range m.Attacks {
			if a.Defeat && a.ConflictID != c.ID {
				defeats = append(defeats, Attack{From: a.From, To: a.To})
			}
		}
		sol, err := solve(ctx, m.framework(defeats), sem, min(left, b.ExtensionSteps))
		if sem != SemGrounded {
			left -= sol.steps
		}
		if err != nil {
			if left <= 0 || ctx.Err() != nil {
				return out, false
			}
			incomplete = true
			continue
		}
		var affected []string
		for i, r := range statementStatuses(s, m, sol) {
			if base[i].Status != r.Status {
				affected = append(affected, r.StatementID)
			}
		}
		if len(affected) > 0 {
			out = append(out, Pivot{Change: "remove validated conflict " + c.ID, Affected: affected,
				Description: "withdrawing or refuting this " + c.Kind + " changes the status of the listed statements"})
		}
	}
	return out, !incomplete
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
