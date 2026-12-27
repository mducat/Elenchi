package httpapi

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"elenchi/analysis/lexicon"
	"elenchi/analysis/shift"
	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/vocabulary"
)

// In a debate of models, a thesis goes on by steps instead of objections to objections. A step answers one
// objection to the thesis, which can be worded again and grant something. What it says is an ordinary
// objection to the thesis that the first one came from, so that two theses face each other and nothing is
// said more than one level below a thesis. Any number of theses can: none is for or against by itself.

// steps are those of a debate, with the thesis that each claim made in one belongs to.
type steps struct {
	rows []db.ListStepsRow
	of   map[string]int // claim said in a step, as it stands -> its row
	find func(string) string
	now  map[uuid.UUID]string // first version of a claim -> the claim as it stands
}

func stepsOf(ctx context.Context, q *db.Queries, debate uuid.UUID, snap *snapshot.Snapshot) (steps, error) {
	s := steps{of: map[string]int{}, find: argumentation.Finder(snap), now: map[uuid.UUID]string{}}
	var err error
	if s.rows, err = q.ListSteps(ctx, debate); err != nil {
		return s, err
	}
	for _, st := range snap.Statements {
		s.now[uuid.MustParse(st.CanonicalID)] = s.find(st.ID)
	}
	for i, r := range s.rows {
		if words := s.now[r.ThesisStep.WordsID]; words != "" {
			s.of[words] = i
		}
	}
	return s, nil
}

// thesis gives the claim that another one belongs to: itself, unless it was said in a step.
func (s steps) thesis(claim string) string {
	if i, ok := s.of[claim]; ok {
		if t := s.now[s.rows[i].ThesisStep.StatementID]; t != "" {
			return t
		}
	}
	return claim
}

// stepOn checks that a reply to an objection can be a step of the thesis it aims at, which it gives as it stands.
func stepOn(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, o openings, objection uuid.NullUUID, step api.LLMStepCreate, mine func(db.LlmProposal) bool, proposals []db.ListLLMProposalsRow) (string, error) {
	at := slices.IndexFunc(snap.Conflicts, func(c snapshot.Conflict) bool { return c.ID == objection.UUID.String() })
	find := argumentation.Finder(snap)
	thesis := ""
	if at >= 0 {
		thesis = find(snap.Conflicts[at].TargetStatementID)
	}
	first := uuid.NullUUID{}
	if st, ok := snap.StatementByID()[thesis]; ok {
		first = pg.UUID(uuid.MustParse(st.CanonicalID))
	}
	means := slices.ContainsFunc(o.concepts, func(c debateConcept) bool { return c.has(thesis) })
	if !first.Valid || means || slices.Contains(argumentation.AnswerIDs(snap), thesis) {
		return "", errUnprocessable("not_a_thesis", "only an objection to a claim that is neither a possible answer nor a definition is answered by a step")
	}
	if !slices.ContainsFunc(proposals, func(p db.ListLLMProposalsRow) bool {
		return p.LlmProposal.StatementID == first && mine(p.LlmProposal)
	}) {
		return "", errForbidden("not_yours", "a thesis is carried on by whoever wrote it")
	}
	if step.Thesis != nil {
		same, err := claimWorded(ctx, q, snap, d, strings.TrimSpace(*step.Thesis))
		if err != nil {
			return "", err
		}
		if same != "" && same != thesis {
			return "", errConflict("already_there", "another claim of the debate already says what the thesis would")
		}
	}
	return thesis, nil
}

// addStep records that a claim just published answers an objection to a thesis, and words the thesis again if asked. It gives the thesis as it is now.
func addStep(ctx context.Context, q *db.Queries, d db.Debate, thesis string, objection uuid.UUID, words db.Statement, step api.LLMStepCreate, actor uuid.UUID) (db.Statement, error) {
	st, err := q.GetStatement(ctx, uuid.MustParse(thesis))
	if err != nil {
		return st, err
	}
	if step.Thesis != nil {
		if text := strings.Join(strings.Fields(*step.Thesis), " "); len([]rune(text)) >= minProposal && text != st.Text {
			if st, err = revise(ctx, q, st, actor, "", func(p *db.CreateStatementParams) { p.Text = text }); err != nil {
				return st, err
			}
		}
	}
	granted := ""
	if step.Granted != nil {
		granted = strings.TrimSpace(*step.Granted)
	}
	return st, q.AddStep(ctx, db.AddStepParams{ID: uuid.New(), DebateID: d.ID, StatementID: st.CanonicalID.UUID, ConflictID: objection,
		WordsID: words.CanonicalID.UUID, VersionID: st.ID, Granted: pg.Text(granted), CreatedBy: actor})
}

func (s *Server) ListTheses(ctx context.Context, req api.ListThesesRequestObject) (api.ListThesesResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	if rows, err := s.Store.Q.ListSteps(ctx, d.ID); err != nil || len(rows) == 0 {
		return api.ListTheses200JSONResponse{}, err
	}
	out, err := s.thesesOf(ctx, d)
	if !slices.ContainsFunc(out, func(x api.ThesisThread) bool { return len(x.Steps) > 0 }) {
		out = nil
	}
	return append(api.ListTheses200JSONResponse{}, out...), err
}

// thesesOf reads the threads of a debate, oldest first, even while none has a step.
func (s *Server) thesesOf(ctx context.Context, d db.Debate) ([]api.ThesisThread, error) {
	out := []api.ThesisThread{}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	made, err := stepsOf(ctx, s.Store.Q, d.ID, snap)
	if err != nil {
		return nil, err
	}
	concepts, err := conceptsOf(ctx, s.Store.Q, d.ID, snap)
	if err != nil {
		return nil, err
	}

	// What the theses said: at first, then from each step on.
	var firsts, versions []uuid.UUID
	for first := range made.now {
		firsts = append(firsts, first)
	}
	for _, r := range made.rows {
		versions = append(versions, r.ThesisStep.VersionID)
	}
	words, err := s.Store.Q.ListStatementWords(ctx, firsts)
	if err != nil {
		return nil, err
	}
	hidden := s.hiddenSet(ctx, s.Store.Q, "statement", append(versions, firsts...))
	atFirst := map[uuid.UUID]string{}
	for _, w := range words {
		if atFirst[w.ID] = w.Text; hidden[w.ID] {
			atFirst[w.ID] = hiddenText(ctx)
		}
	}
	models, err := llmClaims(ctx, s.Store.Q, firsts)
	if err != nil {
		return nil, err
	}
	persons, err := personClaims(ctx, s.Store.Q, firsts)
	if err != nil {
		return nil, err
	}
	dates, err := s.Store.Q.ListClaimDates(ctx, firsts)
	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(dates, func(a, b db.ListClaimDatesRow) int { return a.CreatedAt.Time.Compare(b.CreatedAt.Time) })
	written, err := s.Store.Q.ListDebateAuthorship(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	oldestFirst(snap, written)

	statements, answers := snap.StatementByID(), argumentation.AnswerIDs(snap)
	first := func(claim string) uuid.UUID { return uuid.MustParse(statements[claim].CanonicalID) }
	at := map[string]int{} // claim -> its thread
	for _, c := range dates {
		claim := made.now[c.ID]
		_, said := made.of[claim]
		_, twice := at[claim]
		if claim == "" || said || twice || slices.Contains(answers, claim) || slices.ContainsFunc(concepts, func(c debateConcept) bool { return c.has(claim) }) {
			continue
		}
		at[claim] = len(out)
		out = append(out, api.ThesisThread{Id: uuid.MustParse(claim), Text: statements[claim].Text, First: atFirst[first(claim)], Model: models[first(claim)], Person: persons[first(claim)],
			About: []api.ThesisAbout{}, Steps: []api.ThesisStep{}, Objections: []api.ThesisObjection{}, CreatedAt: ts(c.CreatedAt)})
	}
	about := func(claim, to string, side api.Side, assumed bool) {
		i, ok := at[claim]
		if !ok || to == "" || to == claim {
			return
		}
		if ref := *claimRef(statements, to); !slices.ContainsFunc(out[i].About, func(a api.ThesisAbout) bool { return a.Claim == ref }) {
			out[i].About = append(out[i].About, api.ThesisAbout{Claim: ref, Side: side, Assumed: onlyTrue(assumed)})
		}
	}
	concludes := map[string]string{}
	for _, inf := range snap.Inferences {
		if kept(inf.Status) {
			concludes[inf.ID] = made.find(inf.ConclusionID)
			from := inf.Given()
			for _, p := range from {
				about(made.find(p), concludes[inf.ID], api.FOR, false)
			}
			for _, p := range inf.Assumed { // it is read with the reason that needs it
				if len(from) > 0 {
					about(made.find(p), made.find(from[0]), api.FOR, true)
				}
			}
		}
	}
	number, count := map[int]int{}, map[uuid.UUID]int{} // of each step in its thesis, from 1
	for i, r := range made.rows {
		if made.now[r.ThesisStep.WordsID] != "" { // it was not withdrawn
			count[r.ThesisStep.StatementID]++
			number[i] = count[r.ThesisStep.StatementID]
		}
	}
	objections := map[string]api.ThesisObjection{}
	for _, c := range snap.Conflicts {
		from, to := made.find(c.SourceStatementID), made.find(c.TargetStatementID)
		if from == "" {
			from = concludes[c.SourceInferenceID]
		}
		if to == "" {
			to = concludes[c.TargetInferenceID]
		}
		if !kept(c.Status) || from == "" || to == "" {
			continue
		}
		o := api.ThesisObjection{Id: uuid.MustParse(c.ID), Claim: *claimRef(statements, from), Thesis: uuid.MustParse(made.thesis(from)), Model: models[first(from)], Person: persons[first(from)], ObjectionType: typeOrNil(c.Type)}
		if i, ok := made.of[from]; ok {
			n := number[i]
			o.Step = &n
		}
		about(from, to, api.AGAINST, false)
		if objections[c.ID] = o; !c.Answered {
			if i, ok := at[to]; ok {
				out[i].Objections = append(out[i].Objections, o)
			}
		}
	}
	for _, r := range made.rows {
		i, ok := at[made.now[r.ThesisStep.StatementID]]
		o, there := objections[r.ThesisStep.ConflictID.String()]
		said := made.now[r.ThesisStep.WordsID]
		if !ok || !there || said == "" {
			continue
		}
		v := api.ThesisStep{Objection: o, Words: *claimRef(statements, said), Text: r.Thesis, Granted: pg.StrPtr(r.ThesisStep.Granted), Person: persons[r.ThesisStep.WordsID], CreatedAt: ts(r.ThesisStep.CreatedAt)}
		if i := slices.IndexFunc(snap.Conflicts, func(c snapshot.Conflict) bool {
			return kept(c.Status) && made.find(c.SourceStatementID) == said && made.find(c.TargetStatementID) == o.Thesis.String()
		}); i >= 0 {
			v.ReplyType = typeOrNil(snap.Conflicts[i].Type)
		}
		if hidden[r.ThesisStep.VersionID] {
			v.Text = hiddenText(ctx)
		}
		if v.Granted != nil && v.Words.Text == hiddenText(ctx) {
			v.Granted = nil
		}
		out[i].Steps = append(out[i].Steps, v)
	}
	if vocabulary.Supports(d.Language) {
		if err := readShifts(ctx, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// readShifts tells how each step moved its thesis, when its words show it.
func readShifts(ctx context.Context, theses []api.ThesisThread) error {
	lex, err := lexicon.French()
	if err != nil {
		return err
	}
	for _, t := range theses {
		was := t.First
		for i := range t.Steps {
			step := &t.Steps[i]
			if step.Text != was && step.Text != hiddenText(ctx) && was != hiddenText(ctx) {
				var moves []api.ThesisShift
				for _, m := range shift.Compare(lex, was, step.Text) {
					moves = append(moves, api.ThesisShift{Kind: api.ThesisShiftKind(strings.ToUpper(string(m.Kind))), Words: m.Words})
				}
				if len(moves) > 0 {
					step.Shifts = &moves
				}
			}
			was = step.Text
		}
	}
	return nil
}
