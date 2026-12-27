package argumentation

import (
	"sort"

	"elenchi/internal/snapshot"
)

// Reading a debate as threads: a claim, what is said for it and against it, what is said of
// that, and so on. Each claim is told once, as close to the start as possible, so that a claim
// used twice, or claims that rest on each other in a circle, are not told again and again.

// Point is a claim, with what is said of it.
type Point struct {
	Claim     string   `json:"claim"`
	Threads   []Thread `json:"threads,omitempty"`
	Elsewhere bool     `json:"elsewhere,omitempty"` // what is said of it is told at another place
}

// Thread is one thing said of a claim, or of the reasoning that leads to it.
type Thread struct {
	Kind      ThreadKind `json:"kind"`
	ID        string     `json:"id"` // of the argument, the objection or the question
	State     MoveState  `json:"state"`
	Type      string     `json:"objection_type,omitempty"` // of an objection, once somebody said what it does
	Nature    string     `json:"nature,omitempty"`         // of the disagreement, for an objection
	Points    []Point    `json:"points,omitempty"`         // the claims it is made of
	Reasoning []Thread   `json:"reasoning,omitempty"`      // what is said of how an argument concludes
}

type ThreadKind string

const (
	Reason    ThreadKind = "REASON"
	Objection ThreadKind = "OBJECTION"
	Reply     ThreadKind = "REPLY"    // the answer to a question asked about the reasoning
	Conceded  ThreadKind = "CONCEDED" // a question asked about the reasoning, whose point is granted
)

// Threads reads a debate from some of its claims.
func Threads(s *snapshot.Snapshot, roots []string) []Point {
	r := newThreads(s)
	out := make([]Point, len(roots))
	told := map[string]bool{}
	next := make([]*Point, len(roots))
	for i, id := range roots {
		out[i].Claim, told[id], next[i] = id, true, &out[i]
	}
	var follow func([]Thread)
	follow = func(ts []Thread) {
		for i := range ts {
			for j := range ts[i].Points {
				switch p := &ts[i].Points[j]; {
				case !told[p.Claim]:
					told[p.Claim] = true
					next = append(next, p)
				case r.saidOf(p.Claim):
					p.Elsewhere = true
				}
			}
			follow(ts[i].Reasoning)
		}
	}
	for len(next) > 0 {
		p := next[0]
		next = next[1:]
		p.Threads = r.about(p.Claim)
		follow(p.Threads)
	}
	return out
}

// threads is a debate with what is said of each claim and of each argument.
type threads struct {
	*reading
	reasons    map[string][]snapshot.Inference        // by claim
	objections map[string][]snapshot.Conflict         // by claim or argument
	questions  map[string][]snapshot.CriticalQuestion // by argument: those that got an answer
	nature     map[string]string                      // by objection
}

func newThreads(s *snapshot.Snapshot) *threads {
	t := &threads{reading: read(s), reasons: map[string][]snapshot.Inference{}, objections: map[string][]snapshot.Conflict{},
		questions: map[string][]snapshot.CriticalQuestion{}, nature: map[string]string{}}
	for _, inf := range s.Inferences {
		if live(inf.Status) {
			c := t.conclusion[inf.ID]
			t.reasons[c] = append(t.reasons[c], inf)
		}
	}
	for _, cf := range s.Conflicts {
		if live(cf.Status) {
			to := cf.TargetInferenceID
			if to == "" {
				to = t.find(cf.TargetStatementID)
			}
			t.objections[to] = append(t.objections[to], cf)
		}
	}
	for _, q := range s.CriticalQuestions {
		if q.Status == "CONCEDED" || q.Status == "ANSWERED" && t.find(q.AnswerStatementID) != "" {
			t.questions[q.InferenceID] = append(t.questions[q.InferenceID], q)
		}
	}
	for _, d := range classifyDisagreements(s, t.m) {
		t.nature[d.ConflictID] = d.Type
	}
	return t
}

func (t *threads) saidOf(claim string) bool {
	return len(t.reasons[claim])+len(t.objections[claim]) > 0
}

// about gives what is said of a claim: what counts first.
func (t *threads) about(claim string) []Thread {
	var out []Thread
	for _, inf := range t.reasons[claim] {
		th := thread(Reason, t.reason(inf))
		th.Reasoning = append(t.against(inf.ID), t.answered(inf.ID)...)
		out = append(out, th)
	}
	return byState(append(out, t.against(claim)...))
}

// against gives the objections to a claim, or to the reasoning of an argument.
func (t *threads) against(target string) []Thread {
	var out []Thread
	for _, cf := range t.objections[target] {
		th := thread(Objection, t.objection(cf))
		th.Nature = t.nature[cf.ID]
		out = append(out, th)
	}
	return byState(out)
}

// answered gives the questions asked about an argument that got an answer.
func (t *threads) answered(argument string) []Thread {
	var out []Thread
	for _, q := range t.questions[argument] {
		if q.Status == "CONCEDED" {
			out = append(out, Thread{Kind: Conceded, ID: q.ID, State: Holds})
			continue
		}
		state := map[string]MoveState{"SETTLED": Holds, "PARTLY_SETTLED": Undecided, "DISPUTED": Undecided, "NOT_SETTLED": Defeated}[q.Assessment]
		if state == "" { // nobody judged it
			state = Pending
		}
		out = append(out, thread(Reply, Move{ID: q.ID, Claims: []string{t.find(q.AnswerStatementID)}, State: state}))
	}
	return byState(out)
}

func thread(kind ThreadKind, mv Move) Thread {
	th := Thread{Kind: kind, ID: mv.ID, State: mv.State, Type: mv.Type}
	for _, id := range mv.Claims {
		th.Points = append(th.Points, Point{Claim: id})
	}
	return th
}

func byState(ts []Thread) []Thread {
	sort.SliceStable(ts, func(i, j int) bool { return moveRank(ts[i].State) < moveRank(ts[j].State) })
	return ts
}
