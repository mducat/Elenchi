// Package summary writes a plain-language "state of the debate" (§11.5).
//
// It is deterministic and template-based on purpose: every sentence is assembled
// from the debate's own statements, objections and questions, each mention carries
// a reference to its node, and nothing is paraphrased or invented. Computed
// standings come from the grounded semantics and are labelled as such (P6).
package summary

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"elenchi/internal/argumentation"
	"elenchi/internal/snapshot"
)

// Ref points a segment at a node of the debate.
type Ref struct {
	ID   string `json:"id"`
	Type string `json:"type"` // STATEMENT | INFERENCE | CRITICAL_QUESTION | CONFLICT
}

// Segment is a piece of a sentence: plain text, or quoted debate content with a Ref.
type Segment struct {
	Text string `json:"text"`
	Ref  *Ref   `json:"ref,omitempty"`
}

// Item is one sentence.
type Item struct {
	Tone     string    `json:"tone"` // neutral | stands | fails | undecided | agreed | disputed | limit | pending | missing
	Segments []Segment `json:"segments"`
}

type Section struct {
	Key   string `json:"key"` // claims | agreed | disputed | limits | missing
	Title string `json:"title"`
	Items []Item `json:"items"`
	More  int    `json:"more"` // items omitted for brevity
}

type Counts struct {
	Answers           int `json:"answers"` // possible answers to the question
	Claims            int `json:"claims"`  // main claims or, next to answers, those linked to none
	Arguments         int `json:"arguments"`
	ArgumentsPending  int `json:"arguments_pending"`
	Objections        int `json:"objections"`
	ObjectionsPending int `json:"objections_pending"`
	OpenQuestions     int `json:"open_questions"`
	SettledQuestions  int `json:"settled_questions"`
	UnsourcedFacts    int `json:"unsourced_facts"`
}

type Summary struct {
	Question      string    `json:"question"`
	Headline      []Segment `json:"headline"`
	Sections      []Section `json:"sections"`
	Counts        Counts    `json:"counts"`
	Semantics     string    `json:"semantics"`
	SnapshotHash  string    `json:"snapshot_hash"`
	EngineVersion string    `json:"engine_version"`
	GeneratedAt   time.Time `json:"generated_at"`
	Caveat        string    `json:"caveat"`
}

// Input gathers everything the summary may draw on.
type Input struct {
	Question  string
	Snapshot  *snapshot.Snapshot
	Grounded  *argumentation.Result
	Authors   map[string]string // node id → handle
	CQPrompts map[string]string // critical question id → prompt (already localized)
	Lang      string            // "en" (default) or "fr": wording of the connecting text
}

const maxItems = 6

func Build(in Input) Summary {
	s := in.Snapshot
	g := in.Grounded
	p := phrasesFor(in.Lang)
	stmts := s.StatementByID()
	status := map[string]string{}
	for _, r := range g.Statements {
		status[r.StatementID] = r.Status
	}
	disagreement := map[string]string{}
	for _, d := range g.Disagreements {
		disagreement[d.ConflictID] = d.Type
	}
	sourced := map[string]bool{}
	for _, l := range s.Sources {
		sourced[l.StatementID] = true
	}

	stmt := func(id string) Segment {
		t := stmts[id].Text
		if t == "" {
			t = p.placeholder
		}
		return Segment{Text: p.open + truncate(t, 160) + p.close, Ref: &Ref{ID: id, Type: "STATEMENT"}}
	}
	who := func(id, fallback string) string {
		h := in.Authors[id]
		if h == "" || strings.HasPrefix(h, "deleted-") {
			return fallback
		}
		return h
	}
	txt := func(t string) Segment { return Segment{Text: t} }

	// --- structure -----------------------------------------------------------------
	conclusionOf := map[string]string{}
	infByID := map[string]snapshot.Inference{}
	premise := map[string]bool{}
	argsFor := map[string][]snapshot.Inference{}
	var c Counts
	for _, inf := range s.Inferences {
		if inf.Status == "REJECTED" || inf.Status == "RETRACTED" {
			continue
		}
		infByID[inf.ID] = inf
		conclusionOf[inf.ID] = inf.ConclusionID
		argsFor[inf.ConclusionID] = append(argsFor[inf.ConclusionID], inf)
		for _, p := range inf.Premises {
			premise[p] = true
		}
		c.Arguments++
		if inf.Status == "PROPOSED" {
			c.ArgumentsPending++
		}
	}
	objectionSource := map[string]bool{}
	attacked := map[string]bool{} // statements or inferences targeted by a live objection
	var liveConflicts []snapshot.Conflict
	for _, cf := range s.Conflicts {
		if cf.Status != "VALIDATED" && cf.Status != "PROPOSED" {
			continue
		}
		c.Objections++
		if cf.Answered || cf.GivenUp && !cf.Limits() { // no longer disputed
			objectionSource[cf.SourceStatementID] = true
			continue
		}
		liveConflicts = append(liveConflicts, cf)
		if cf.TargetStatementID != "" {
			attacked[cf.TargetStatementID] = true
		}
		if cf.TargetInferenceID != "" {
			attacked[cf.TargetInferenceID] = true
		}
		if cf.Status == "PROPOSED" {
			c.ObjectionsPending++
		}
	}
	for _, cf := range liveConflicts {
		if cf.SourceStatementID != "" {
			objectionSource[cf.SourceStatementID] = true
		}
	}

	// The possible answers say what the debate is about, and are read on their own. Without
	// them, the main claims do: conclusions not used as a premise elsewhere, most-supported first.
	answers, unlinked := argumentation.ReadAnswers(s)
	c.Answers = len(answers)
	var claims []string
	if len(answers) > 0 {
		for _, u := range unlinked {
			if len(argsFor[u.ID]) > 0 {
				claims = append(claims, u.ID)
			}
		}
	} else {
		for concl := range argsFor {
			if !premise[concl] {
				claims = append(claims, concl)
			}
		}
	}
	sort.Slice(claims, func(i, j int) bool {
		a, b := claims[i], claims[j]
		if len(argsFor[a]) != len(argsFor[b]) {
			return len(argsFor[a]) > len(argsFor[b])
		}
		return a < b
	})
	c.Claims = len(claims)

	// --- main claims -------------------------------------------------------------------
	claimsSec := Section{Key: "claims", Title: p.titleClaims}
	if len(answers) > 0 {
		claimsSec.Title = p.titleOtherClaims
	}
	for _, id := range claims {
		for _, inf := range argsFor[id] {
			segs := []Segment{txt(who(inf.ID, p.someone) + p.argues), stmt(id)}
			if len(inf.Premises) > 0 {
				segs = append(segs, txt(p.because))
				for i, prem := range inf.Premises {
					if i > 0 {
						segs = append(segs, txt(map[bool]string{true: p.and, false: p.comma}[i == len(inf.Premises)-1]))
					}
					segs = append(segs, stmt(prem))
				}
			}
			tone := "neutral"
			switch {
			case inf.Status == "PROPOSED":
				segs = append(segs, txt(p.awaitsReview))
				tone = "pending"
			case status[id] == "ACCEPTED":
				segs = append(segs, txt(p.stands))
				tone = "stands"
			case status[id] == "REJECTED":
				segs = append(segs, txt(p.fails))
				tone = "fails"
			default:
				segs = append(segs, txt(p.undecided))
				tone = "undecided"
			}
			claimsSec.Items = append(claimsSec.Items, Item{Tone: tone, Segments: segs})
		}
	}
	for _, st := range s.Statements { // proposals stated without an argument yet
		if len(answers) == 0 && st.Kind == "NORM" && len(argsFor[st.ID]) == 0 && !premise[st.ID] && !objectionSource[st.ID] {
			claimsSec.Items = append(claimsSec.Items, Item{Tone: "missing", Segments: []Segment{
				txt(who(st.ID, p.someone) + p.proposes), stmt(st.ID), txt(p.noArgumentYet)}})
		}
	}
	claimsSec = capped(claimsSec)

	// --- common ground -------------------------------------------------------------------
	// What a word means here is one sense among others: nobody objecting to it is no agreement.
	sense := map[string]bool{}
	for _, inf := range s.Inferences {
		if inf.Scheme == "definition" {
			for _, prem := range inf.Premises {
				sense[prem] = true
			}
		}
	}
	agreed := Section{Key: "agreed", Title: p.titleAgreed}
	for _, st := range s.Statements {
		if !premise[st.ID] || sense[st.ID] || attacked[st.ID] || status[st.ID] != "ACCEPTED" {
			continue
		}
		segs := []Segment{txt(p.nobodyDisputes), stmt(st.ID)}
		if st.Kind == "FACT" && !sourced[st.ID] {
			segs = append(segs, txt(p.noSourceYet))
		} else {
			segs = append(segs, txt("."))
		}
		agreed.Items = append(agreed.Items, Item{Tone: "agreed", Segments: segs})
	}
	agreed = capped(agreed)

	// --- disputes -------------------------------------------------------------------------
	disputed, limits := Section{Key: "disputed", Title: p.titleDisputed}, Section{Key: "limits", Title: p.titleLimits}
	for _, cf := range liveConflicts {
		var segs []Segment
		by := who(cf.ID, p.someone)
		var source []Segment
		if cf.SourceStatementID != "" {
			source = []Segment{stmt(cf.SourceStatementID)}
		} else if cf.SourceInferenceID != "" {
			source = []Segment{txt(p.theArgumentFor), stmt(conclusionOf[cf.SourceInferenceID])}
		}
		switch {
		case cf.Limits():
			verb, target := p.limits, cf.TargetStatementID
			if target == "" {
				verb, target = p.limitsReasoning, conclusionOf[cf.TargetInferenceID]
			}
			segs = []Segment{txt(by + verb), stmt(target), txt(p.colon)}
		case cf.Kind == "UNDERCUT":
			segs = []Segment{txt(by + p.questionsReasoning), stmt(conclusionOf[cf.TargetInferenceID]), txt(p.colon)}
		case cf.Type == "DOUBT":
			segs = []Segment{txt(by + p.doubts), stmt(cf.TargetStatementID), txt(p.colon)}
		case cf.Kind == "UNDERMINE":
			segs = []Segment{txt(by + p.disputesPremise), stmt(cf.TargetStatementID), txt(p.colon)}
		default:
			segs = []Segment{txt(by + p.contradicts), stmt(cf.TargetStatementID), txt(p.colon)}
		}
		segs = append(segs, source...)
		if cf.Limits() && cf.Status != "PROPOSED" { // both can be held
			limits.Items = append(limits.Items, Item{Tone: "limit", Segments: append(segs, txt("."))})
			continue
		}
		if cf.Status == "PROPOSED" {
			segs = append(segs, txt(p.objectionAwaitsReview))
			disputed.Items = append(disputed.Items, Item{Tone: "pending", Segments: segs})
			continue
		}
		if n := p.nature[disagreement[cf.ID]]; n != "" {
			segs = append(segs, txt(fmt.Sprintf(p.thisIs, n)))
		} else {
			segs = append(segs, txt("."))
		}
		disputed.Items = append(disputed.Items, Item{Tone: "disputed", Segments: segs})
	}
	sort.SliceStable(disputed.Items, func(i, j int) bool { // validated before pending
		return disputed.Items[i].Tone == "disputed" && disputed.Items[j].Tone != "disputed"
	})
	disputed, limits = capped(disputed), capped(limits)

	// --- missing ----------------------------------------------------------------------------
	missing := Section{Key: "missing", Title: p.titleMissing}
	mainClaim := map[string]bool{}
	for _, id := range argumentation.MainClaims(s) {
		mainClaim[id] = true
	}
	var openQs, awaiting []snapshot.CriticalQuestion
	for _, q := range s.CriticalQuestions {
		switch {
		case q.Status == "OPEN":
			openQs = append(openQs, q)
			c.OpenQuestions++
		case q.Status == "ANSWERED" && q.Assessment == "SETTLED":
			c.SettledQuestions++
		case q.Status == "ANSWERED" && (q.Assessment == "UNASSESSED" || q.Assessment == "" || q.Assessment == "DISPUTED"):
			awaiting = append(awaiting, q)
		}
	}
	// Questions about main claims first: they matter most for the debate's outcome.
	sort.SliceStable(openQs, func(i, j int) bool {
		return mainClaim[conclusionOf[openQs[i].InferenceID]] && !mainClaim[conclusionOf[openQs[j].InferenceID]]
	})
	for _, q := range openQs {
		// The same question may be asked of several arguments for one claim: the premise tells which.
		about := []Segment{txt(p.openQuestionAbout)}
		if from := infByID[q.InferenceID].Premises; len(from) > 0 {
			about = []Segment{txt(p.openQuestionOn), stmt(from[0]), txt(p.inSupportOf)}
		}
		segs := append(about, stmt(conclusionOf[q.InferenceID]), txt(p.colon),
			Segment{Text: in.CQPrompts[q.ID], Ref: &Ref{ID: q.ID, Type: "CRITICAL_QUESTION"}})
		missing.Items = append(missing.Items, Item{Tone: "missing", Segments: segs})
	}
	for _, q := range awaiting {
		word := p.awaitsAssessment
		if q.Assessment == "DISPUTED" {
			word = p.isDisputed
		}
		missing.Items = append(missing.Items, Item{Tone: "pending", Segments: []Segment{
			txt(p.answerTo), {Text: p.open + in.CQPrompts[q.ID] + p.close, Ref: &Ref{ID: q.ID, Type: "CRITICAL_QUESTION"}}, txt(word)}})
	}
	var unsourced []string
	for _, st := range s.Statements {
		if st.Kind == "FACT" && !sourced[st.ID] && (premise[st.ID] || mainClaim[st.ID]) {
			unsourced = append(unsourced, st.ID)
		}
	}
	c.UnsourcedFacts = len(unsourced)
	if len(unsourced) > 0 {
		segs := []Segment{txt(p.unsourced(len(unsourced))), stmt(unsourced[0]), txt(".")}
		missing.Items = append(missing.Items, Item{Tone: "missing", Segments: segs})
	}
	missing = capped(missing)

	// --- headline ---------------------------------------------------------------------------
	head := []Segment{txt(p.headClaims(c.Claims))}
	if len(answers) > 0 {
		head = []Segment{txt(p.headAnswers(len(answers)))}
	}
	if c.Objections > 0 {
		head = append(head, txt(p.facing(c.Objections)))
		if c.ObjectionsPending > 0 {
			head = append(head, txt(p.awaiting(c.ObjectionsPending)))
		}
	} else if c.Arguments > 0 {
		head = append(head, txt(p.noObjectionYet))
	}
	if c.OpenQuestions > 0 {
		head = append(head, txt(p.openQuestions(c.OpenQuestions)))
	}
	head = append(head, txt("."))
	if len(s.Statements) == 0 {
		head = []Segment{txt(p.nothingYet)}
	}
	if len(answers) > 0 {
		head = append(head, standing(answers, p, stmt)...)
	}

	var sections []Section
	for _, sec := range []Section{claimsSec, agreed, disputed, limits, missing} {
		if len(sec.Items) > 0 {
			sections = append(sections, sec)
		}
	}
	if sections == nil {
		sections = []Section{}
	}
	return Summary{
		Question: in.Question, Headline: head, Sections: sections, Counts: c,
		Semantics: string(g.Semantics), SnapshotHash: g.SnapshotHash, EngineVersion: g.EngineVersion,
		GeneratedAt: time.Now().UTC(),
		Caveat:      p.caveat,
	}
}

// standing says which of the possible answers hold.
func standing(answers []argumentation.Answer, p phrases, quote func(id string) Segment) []Segment {
	holding, argued := []string{}, false
	for _, a := range answers {
		if a.Standing == "ACCEPTED" {
			holding = append(holding, a.ID)
		}
		argued = argued || a.Standing != argumentation.Unargued
	}
	alone := func(text string) []Segment { return []Segment{{Text: " "}, quote(answers[0].ID), {Text: text}} }
	switch n := len(answers); {
	case len(holding) == 1:
		return []Segment{{Text: " "}, quote(holding[0]), {Text: p.holds}}
	case len(holding) > 1:
		return []Segment{{Text: " " + fmt.Sprintf(p.severalHold, len(holding))}}
	case !argued && n == 1:
		return alone(p.unargued)
	case !argued:
		return []Segment{{Text: " " + p.noneArgued}}
	case n == 1 && answers[0].Standing == "UNDECIDED":
		return alone(p.isUndecided)
	case n == 1:
		return alone(p.doesNotHold)
	}
	return []Segment{{Text: " " + p.noneHolds}}
}

func capped(s Section) Section {
	if len(s.Items) > maxItems {
		s.More = len(s.Items) - maxItems
		s.Items = s.Items[:maxItems]
	}
	return s
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
