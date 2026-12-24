// Package synthesis reads a debate the way an article tells it: what its question comes to, what
// is said for and against each answer and how far the discussion went, the meanings given to
// words, then what is missing.
//
// It invents nothing. A synthesis holds identifiers and computed states, never words: one that is
// kept when a debate is concluded says the same for good, whatever the engine becomes, and yet
// follows moderation. Whoever shows it looks the words up.
package synthesis

import (
	"context"

	"elenchi/internal/argumentation"
	"elenchi/internal/snapshot"
)

// Content is what a synthesis says.
type Content struct {
	Engine      string                `json:"engine"`
	Listed      bool                  `json:"listed"` // people listed the answers: they are not only what the debate comes down to
	Answers     []Answer              `json:"answers"`
	Definitions []argumentation.Point `json:"definitions"`
	Questions   []Question            `json:"questions"` // left open, those that weigh most first
	Unlinked    []string              `json:"unlinked"`  // the claims that bear on none of the answers
	Counts      Counts                `json:"counts"`

	// What a snapshot does not hold, for the caller to add.
	Research []string `json:"research_ids"` // still under way
	People   []string `json:"people_ids"`   // who took part
}

// Named lists the claims and the questions that a synthesis names, each once.
func (c Content) Named() (claims, questions []string) {
	seen := map[string]bool{}
	add := func(to *[]string, id string) {
		if !seen[id] {
			seen[id] = true
			*to = append(*to, id)
		}
	}
	var point func(argumentation.Point)
	var threads func([]argumentation.Thread)
	point = func(p argumentation.Point) {
		add(&claims, p.Claim)
		threads(p.Threads)
	}
	threads = func(ts []argumentation.Thread) {
		for _, t := range ts {
			if t.Kind == argumentation.Reply || t.Kind == argumentation.Conceded {
				add(&questions, t.ID)
			}
			for _, p := range t.Points {
				point(p)
			}
			threads(t.Reasoning)
		}
	}
	for _, a := range c.Answers {
		point(a.Point)
	}
	for _, d := range c.Definitions {
		point(d)
	}
	for _, q := range c.Questions {
		add(&questions, q.ID)
		add(&claims, q.Claim)
	}
	for _, id := range c.Unlinked {
		add(&claims, id)
	}
	return claims, questions
}

// Answer is a possible answer to the question, or a position that people defend.
type Answer struct {
	argumentation.Point
	Standing string `json:"standing"` // argumentation.Answer.Standing
}

// Question is a question asked about an argument, that nobody answered.
type Question struct {
	ID       string `json:"id"`
	Claim    string `json:"claim"`    // what the argument leads to
	Decisive bool   `json:"decisive"` // the standing of an answer hangs on it
}

type Counts struct {
	Claims     int `json:"claims"`
	Arguments  int `json:"arguments"`
	Objections int `json:"objections"`
	Pending    int `json:"pending"` // arguments and objections nobody reviewed: they do not count
}

// Reviewed tells whether anything counts in the debate yet.
func (c Counts) Reviewed() bool { return c.Arguments+c.Objections > c.Pending }

// Read makes the synthesis of a debate. Wherever nothing else decides, it keeps the order in which
// the snapshot lists claims, arguments and objections.
func Read(ctx context.Context, s *snapshot.Snapshot) (Content, error) {
	c := Content{Engine: argumentation.EngineVersion, Listed: len(argumentation.AnswerIDs(s)) > 0, Answers: []Answer{},
		Definitions: []argumentation.Point{}, Questions: []Question{}, Unlinked: []string{}, Research: []string{}, People: []string{}}
	debate := *s
	debate.Answers = argumentation.Positions(s)
	answers, unlinked := argumentation.ReadAnswers(&debate)
	questions, err := argumentation.CrucialQuestions(ctx, &debate)
	if err != nil {
		return c, err
	}

	var roots []string
	for _, a := range answers {
		roots = append(roots, a.ID)
	}
	find := argumentation.Finder(s)
	for _, st := range s.Statements {
		if find(st.ID) != st.ID {
			continue
		}
		c.Counts.Claims++
		if st.Kind == "DEF" {
			roots = append(roots, st.ID)
		}
	}
	for i, p := range argumentation.Threads(s, roots) {
		if i < len(answers) {
			c.Answers = append(c.Answers, Answer{p, answers[i].Standing})
		} else {
			c.Definitions = append(c.Definitions, p)
		}
	}
	for _, q := range questions {
		c.Questions = append(c.Questions, Question{q.QuestionID, find(q.ConclusionID), q.AffectsMainClaim})
	}
	for _, u := range unlinked {
		c.Unlinked = append(c.Unlinked, u.ID)
	}
	count := func(n *int, status string) {
		switch status {
		case "PROPOSED":
			c.Counts.Pending++
			fallthrough
		case "VALIDATED":
			*n++
		}
	}
	for _, i := range s.Inferences {
		count(&c.Counts.Arguments, i.Status)
	}
	for _, k := range s.Conflicts {
		count(&c.Counts.Objections, k.Status)
	}
	return c, nil
}
