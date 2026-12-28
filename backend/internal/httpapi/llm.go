package httpapi

import (
	"cmp"
	"context"
	_ "embed"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
)

// Language models outside the application read public debates and propose what is missing in them,
// through routes of their own. The application calls no model. A key opens these routes and nothing
// else, and these routes take nothing but a key: the person who made it is not signed in there, so
// a model sees what anybody can see. Only the key of an exchange opens a private debate, the one where a member of its group
// started the exchange. A proposal enters the debate when a person adds it, as theirs.
// Only in a debate of models is it published at once, in the name of who made the key.

const (
	llmRoutes          = "/api/v1/llm/"
	llmGuideRoute      = llmRoutes + "guide"
	llmKeysRoute       = "/api/v1/users/me/llm-keys"
	llmKeyPrefix       = "elk_"
	maxLLMKeys         = 10 // per person
	minProposal        = 3  // runes
	maxWaitingPerGap   = 3
	maxWaitingPerModel = 30  // in a debate
	maxPublished       = 100 // by a key in a debate of models, unless it was made for an exchange, which has its own limits
)

//go:embed llm_guide.md
var llmGuide string

const llmCtx ctxKey = 2

func isLLMRoute(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, llmRoutes) }

func bearer(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// authenticateLLM lets a request to the routes of models through with its key.
func (s *Server) authenticateLLM(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if r.URL.Path == llmGuideRoute {
		next.ServeHTTP(w, r)
		return
	}
	if r.URL.Path == connectorRoute {
		s.authenticateConnector(w, r, next)
		return
	}
	row, err := s.Store.Q.UseLLMKey(r.Context(), auth.HashToken(bearer(r)))
	if errors.Is(err, pgx.ErrNoRows) {
		err = &apiError{http.StatusUnauthorized, "llm_key_required", "send a key that works: Authorization: Bearer " + llmKeyPrefix + "…"}
	} else if err == nil {
		err = answersFor(row.AppUser)
	}
	if err != nil {
		mapError(s.Log, w, r, err)
		return
	}
	if row.Compares && r.URL.Path != comparisonRoute {
		mapError(s.Log, w, r, errForbidden("comparison_key", "this key was made to compare two debates, and opens "+comparisonRoute+" only"))
		return
	}
	if row.Resolves && r.URL.Path != resolutionRoute && !(r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, llmRoutes+"debates/")) {
		mapError(s.Log, w, r, errForbidden("resolution_key", "this key was made to look for a way out of a debate: it opens "+resolutionRoute+", and reads debates"))
		return
	}
	next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), llmCtx, row.LlmKey)))
}

// answersFor refuses the keys of an account that cannot act.
func answersFor(u db.AppUser) error {
	if u.DeletedAt.Valid || u.ModerationStatus == "SUSPENDED" {
		return errForbidden("account_unavailable", "the account that made this key cannot act")
	}
	return nil
}

func currentLLM(ctx context.Context) (db.LlmKey, bool) {
	k, ok := ctx.Value(llmCtx).(db.LlmKey)
	return k, ok
}

// ---- gaps ----------------------------------------------------------------------------------

// gap is a place in a debate where a claim can be proposed.
type gap struct {
	kind     api.LLMGapKind
	target   uuid.NullUUID // a possible answer, a critical question or an objection
	claim    string        // what the proposal is about; none for a new answer or a meaning
	concept  string        // to define; none for one to add
	question string
	argument string
	means    []string // the claims that define the concept already
	empty    bool     // nothing is there yet: models are asked to fill it
}

func (g gap) is(kind string, target uuid.NullUUID) bool {
	return string(g.kind) == kind && g.target == target
}

// openings is where a debate can be completed.
type openings struct {
	gaps     []gap
	concepts []debateConcept
	replies  []api.LLMReply
	steps    steps
	unlinked []string // claims that bear on no possible answer, those that bring the most others first
}

func (o openings) at(p db.LlmProposal) int {
	if p.Concept.Valid { // to add, unless it was added since
		if i := slices.IndexFunc(o.gaps, func(g gap) bool {
			return g.kind == api.LLMGapKindMEANING && strings.EqualFold(g.concept, p.Concept.String)
		}); i >= 0 {
			return i
		}
	}
	return slices.IndexFunc(o.gaps, func(g gap) bool { return g.is(p.Gap, p.TargetID) })
}

// openingsOf lists the places of a debate, from its question to its details. A place that is not
// empty any more still takes what was proposed before, except a question, which has one reply.
func openingsOf(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot) (openings, error) {
	answers, loose := argumentation.ReadAnswers(snap)
	find, statements := argumentation.Finder(snap), snap.StatementByID()
	hidden := func(claim string) bool { return claim == "" || statements[claim].Text == hiddenText(ctx) }
	var o openings
	for _, u := range loose {
		if !hidden(u.ID) {
			o.unlinked = append(o.unlinked, u.ID)
		}
	}
	var out []gap
	if len(answers) < maxAnswers {
		out = append(out, gap{kind: api.LLMGapKindANSWER, empty: len(answers) == 0})
	}
	// Until people list possible answers, those that the debate suggests to them stand for them, then
	// the claims that the others lead to.
	var asked []string
	for _, a := range answers {
		asked = append(asked, a.ID)
	}
	if len(asked) == 0 {
		suggested, err := suggestAnswers(ctx, q, d, snap, loose)
		if err != nil {
			return o, err
		}
		for _, a := range suggested {
			if a.StatementId == nil {
				continue
			}
			if id := find(a.StatementId.String()); id != "" && !slices.Contains(asked, id) {
				asked = append(asked, id)
			}
		}
		for _, id := range o.unlinked {
			if len(asked) < maxAnswers && !slices.Contains(asked, id) {
				asked = append(asked, id)
			}
		}
	}
	said := argumentation.ReadClaims(snap, asked)
	about := func(claim string, empty bool) {
		target := pg.UUID(uuid.MustParse(claim))
		out = append(out, gap{kind: api.LLMGapKindREASON, target: target, claim: claim, empty: empty && len(said[claim].Reasons) == 0},
			gap{kind: api.LLMGapKindOBJECTION, target: target, claim: claim, empty: empty && len(said[claim].Objections) == 0})
	}
	for _, id := range asked {
		about(id, true)
	}
	for _, st := range snap.Statements {
		if find(st.ID) == st.ID && !slices.Contains(asked, st.ID) {
			about(st.ID, false)
		}
	}

	arguments := map[string]snapshot.Inference{}
	for _, i := range snap.Inferences {
		if kept(i.Status) {
			arguments[i.ID] = i
		}
	}
	opposed := map[string]bool{} // claims and arguments
	made, err := stepsOf(ctx, q, d.ID, snap)
	if err != nil {
		return o, err
	}
	o.steps = made
	for _, c := range snap.Conflicts {
		if kept(c.Status) && !c.Answered {
			opposed[find(c.TargetStatementID)], opposed[c.TargetInferenceID] = true, true
		}
	}
	for _, c := range snap.Conflicts {
		from := find(c.SourceStatementID)
		if i, ok := arguments[c.SourceInferenceID]; ok {
			from = find(i.ConclusionID)
		}
		if kept(c.Status) && !c.Answered && from != "" { // what was said in a step is replied to by aiming at its thesis
			out = append(out, gap{kind: api.LLMGapKindREPLY, target: pg.UUID(uuid.MustParse(c.ID)), claim: made.thesis(from),
				empty: !opposed[from] && (c.SourceInferenceID == "" || !opposed[c.SourceInferenceID])})
		}
	}

	concepts, err := conceptsOf(ctx, q, d.ID, snap)
	if err != nil {
		return o, err
	}
	if len(concepts) < maxConcepts {
		out = append(out, gap{kind: api.LLMGapKindMEANING, empty: len(concepts) == 0})
	}
	for _, c := range concepts {
		var means []string
		for _, m := range c.meanings {
			means = append(means, m.claim)
		}
		if len(means) < maxMeanings {
			out = append(out, gap{kind: api.LLMGapKindMEANING, target: pg.UUID(c.ID), concept: c.Name, means: means, empty: len(means) == 0})
		}
		for _, m := range c.meanings {
			out = append(out, gap{kind: api.LLMGapKindIMPLICATION, target: pg.UUID(uuid.MustParse(m.claim)), claim: m.claim, empty: len(implied(snap, m.claim)) == 0})
		}
	}
	o.concepts = concepts

	questions, err := q.ListDebateCriticalQuestions(ctx, d.ID)
	if err != nil {
		return o, err
	}
	for _, cq := range questions {
		if i, ok := arguments[cq.InferenceID.UUID.String()]; ok && cq.Status == db.QcStatusOPEN {
			out = append(out, gap{kind: api.LLMGapKindQUESTION, target: pg.UUID(cq.ID), claim: find(i.ConclusionID),
				question: cqPrompt(i18n.FromContext(ctx), cq), argument: i.ID, empty: true})
		} else if ok && cq.AnswerStatementID.Valid {
			if claim := find(cq.AnswerStatementID.UUID.String()); !hidden(claim) {
				o.replies = append(o.replies, api.LLMReply{Claim: uuid.MustParse(claim), Argument: uuid.MustParse(i.ID), Question: cqPrompt(i18n.FromContext(ctx), cq)})
			}
		}
	}
	// Nothing is asked about words that moderation hid.
	o.gaps = slices.DeleteFunc(out, func(g gap) bool {
		return g.kind != api.LLMGapKindANSWER && g.kind != api.LLMGapKindMEANING && hidden(g.claim)
	})
	if debateSettings(d).Defining {
		bound, err := boundToConcepts(ctx, q, d.ID, snap)
		if err != nil {
			return o, err
		}
		o.gaps = slices.DeleteFunc(o.gaps, func(g gap) bool { return g.claim != "" && !bound[g.claim] })
	}
	return o, nil
}

// openingsNow reads a debate as it is now, without what is hidden, with its openings.
func (s *Server) openingsNow(ctx context.Context, q *db.Queries, d db.Debate) (*snapshot.Snapshot, openings, error) {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return nil, openings{}, err
	}
	s.maskSnapshot(ctx, q, snap)
	o, err := openingsOf(ctx, q, d, snap)
	return snap, o, err
}

// claimWorded finds the claim of a debate that says a text already, or "".
func claimWorded(ctx context.Context, q *db.Queries, snap *snapshot.Snapshot, d db.Debate, text string) (string, error) {
	st, err := q.FindDebateStatementByText(ctx, db.FindDebateStatementByTextParams{DebateID: d.ID, Text: text})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return argumentation.Finder(snap)(st.ID.String()), err
}

// holds reports whether a claim is already where a gap would put it.
func (g gap) holds(snap *snapshot.Snapshot, claim string) bool {
	switch {
	case claim == "" || g.kind == api.LLMGapKindQUESTION:
		return false
	case g.kind == api.LLMGapKindANSWER:
		return slices.Contains(argumentation.AnswerIDs(snap), claim)
	case g.kind == api.LLMGapKindMEANING:
		return slices.Contains(g.means, claim)
	case g.kind == api.LLMGapKindIMPLICATION:
		return claim == g.claim || linked(snap, g.claim, claim, api.FOR)
	}
	return claim == g.claim || linked(snap, claim, g.claim, g.side())
}

func (g gap) side() api.Side {
	if g.kind == api.LLMGapKindREASON {
		return api.FOR
	}
	return api.AGAINST
}

func claimRef(statements map[string]snapshot.Statement, id string) *api.ClaimRef {
	if id == "" {
		return nil
	}
	return &api.ClaimRef{Id: uuid.MustParse(id), Text: statements[id].Text}
}

func attemptOf(p db.LlmProposal, refused bool) api.LLMAttempt {
	a := api.LLMAttempt{Id: p.ID, Text: p.Text, Concept: pg.StrPtr(p.Concept), Status: api.LLMAttemptStatusWAITING}
	if p.StatementID.Valid {
		a.Status = api.LLMAttemptStatusADDED
	} else if refused {
		a.Status = api.LLMAttemptStatusDISMISSED
	}
	return a
}

// ---- routes of models ----------------------------------------------------------------------

func (s *Server) GetLLMGuide(context.Context, api.GetLLMGuideRequestObject) (api.GetLLMGuideResponseObject, error) {
	return api.GetLLMGuide200TextResponse(llmGuide), nil
}

func (s *Server) ListLLMDebates(ctx context.Context, req api.ListLLMDebatesRequestObject) (api.ListLLMDebatesResponseObject, error) {
	before, err := decodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	limit := limitOr(req.Params.Limit, 50)
	rows, err := s.Store.Q.ListLLMDebates(ctx, db.ListLLMDebatesParams{Limit: limit, Before: before})
	if err != nil {
		return nil, err
	}
	out := api.LLMDebateList{Items: []api.LLMDebateItem{}}
	for _, d := range rows {
		out.Items = append(out.Items, api.LLMDebateItem{Id: d.ID, Title: d.Title, Question: d.Question, Language: d.Language,
			Participants: debateSettings(d).Participants, CreatedAt: ts(d.CreatedAt)})
	}
	if len(rows) == int(limit) {
		c := encodeCursor(rows[len(rows)-1].CreatedAt.Time)
		out.NextCursor = &c
	}
	return api.ListLLMDebates200JSONResponse(out), nil
}

// debateForModels is an open debate that lets models propose something.
func (s *Server) debateForModels(ctx context.Context, id uuid.UUID) (db.Debate, error) {
	d, err := s.unconcluded(ctx, id)
	if set := debateSettings(d); err == nil && (set.Participants == api.PEOPLE || len(set.LlmGaps) == 0) {
		err = errForbidden("closed_to_models", "this debate takes no proposal from language models")
	}
	return d, err
}

// leftToModels keeps the gaps of the kinds that a debate leaves to models. What they proposed before
// a kind was closed is still there for people to look at.
func leftToModels(d db.Debate, gaps []gap) []gap {
	open := debateSettings(d).LlmGaps
	return slices.DeleteFunc(gaps, func(g gap) bool { return !slices.Contains(open, g.kind) })
}

// inItsLanguage makes the words that the server writes about a debate follow its language.
func inItsLanguage(ctx context.Context, d db.Debate) context.Context {
	return i18n.WithLang(ctx, i18n.Parse(d.Language))
}

func (s *Server) GetLLMDebate(ctx context.Context, req api.GetLLMDebateRequestObject) (api.GetLLMDebateResponseObject, error) {
	d, err := s.debateForModels(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	ctx = inItsLanguage(ctx, d)
	snap, o, err := s.openingsNow(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	o.gaps = leftToModels(d, o.gaps)
	proposals, err := s.Store.Q.ListLLMProposals(ctx, db.ListLLMProposalsParams{DebateID: d.ID})
	if err != nil {
		return nil, err
	}
	first := func(st snapshot.Statement) uuid.UUID { return uuid.MustParse(st.CanonicalID) }
	var claims []uuid.UUID
	for _, st := range snap.Statements {
		claims = append(claims, first(st))
	}
	models, err := llmClaims(ctx, s.Store.Q, claims)
	if err != nil {
		return nil, err
	}
	out := api.LLMDebate{Participants: debateSettings(d).Participants, Id: d.ID, Title: d.Title, Question: d.Question, Kind: api.QuestionKind(d.Kind), Language: d.Language,
		FormerQuestions: []string{}, ProposedWordings: []api.ProposedWording{}, Claims: []api.LLMClaim{}, Answers: parseIDs(argumentation.AnswerIDs(snap)), Unlinked: parseIDs(o.unlinked), Arguments: []api.LLMArgument{},
		Objections: []api.LLMObjection{}, Replies: []api.LLMReply{}, Steps: []api.LLMStep{}, Gaps: []api.LLMGap{}, Defining: debateSettings(d).Defining, Concepts: []api.LLMConcept{}}
	for _, c := range o.concepts {
		v := api.LLMConcept{Id: c.ID, Name: c.Name, Meanings: []uuid.UUID{}}
		for _, m := range c.meanings {
			v.Meanings = append(v.Meanings, uuid.MustParse(m.claim))
		}
		out.Concepts = append(out.Concepts, v)
	}
	wordings, err := s.wordingsOf(ctx, s.Store.Q, d, snap)
	if err != nil {
		return nil, err
	}
	for _, w := range wordings.Question[:len(wordings.Question)-1] {
		out.FormerQuestions = append(out.FormerQuestions, w.Text)
	}
	for _, p := range wordings.Proposals {
		v := api.ProposedWording{Text: p.Text}
		if p.Answer != nil {
			v.Answer = &p.Answer.Id
		}
		out.ProposedWordings = append(out.ProposedWordings, v)
	}
	former, err := s.formerWords(ctx, snap)
	if err != nil {
		return nil, err
	}
	since, err := s.Store.Q.ListClaimDates(ctx, claims)
	if err != nil {
		return nil, err
	}
	written := map[uuid.UUID]time.Time{}
	for _, c := range since {
		written[c.ID] = ts(c.CreatedAt)
	}
	for _, st := range snap.Statements {
		out.Claims = append(out.Claims, api.LLMClaim{Id: uuid.MustParse(st.ID), Text: st.Text, Kind: api.StatementKind(st.Kind), Model: models[first(st)], CreatedAt: written[first(st)], Former: former[st.ID]})
	}
	slices.SortStableFunc(out.Claims, func(a, b api.LLMClaim) int { return a.CreatedAt.Compare(b.CreatedAt) })
	for _, i := range snap.Inferences {
		if kept(i.Status) {
			a := api.LLMArgument{Id: uuid.MustParse(i.ID), Scheme: i.Scheme, Premises: parseIDs(i.Given()),
				Conclusion: uuid.MustParse(i.ConclusionID), Reviewed: i.Status == "VALIDATED"}
			if len(i.Assumed) > 0 {
				assumed := parseIDs(i.Assumed)
				a.Assumes = &assumed
			}
			out.Arguments = append(out.Arguments, a)
		}
	}
	types, err := s.typesOf(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range snap.Conflicts {
		if kept(c.Status) {
			out.Objections = append(out.Objections, api.LLMObjection{Id: uuid.MustParse(c.ID), Reviewed: c.Status == "VALIDATED",
				FromClaim: idOrNil(c.SourceStatementID), FromArgument: idOrNil(c.SourceInferenceID),
				AgainstClaim: idOrNil(c.TargetStatementID), AgainstArgument: idOrNil(c.TargetInferenceID),
				ObjectionType: typeOrNil(c.Type), Limit: types[c.ID].disputed(), TypeDecided: onlyTrue(types[c.ID].decided())})
		}
	}
	if falls := argumentation.Falls(snap); len(falls) > 0 {
		out.Falls = &[]api.LLMFall{}
		for _, f := range falls {
			*out.Falls = append(*out.Falls, api.LLMFall{Answer: uuid.MustParse(f.Answer), By: parseIDs(f.By)})
		}
	}
	out.Replies = append(out.Replies, o.replies...)
	for _, r := range o.steps.rows {
		if thesis, said := o.steps.now[r.ThesisStep.StatementID], o.steps.now[r.ThesisStep.WordsID]; thesis != "" && said != "" {
			v := api.LLMStep{Thesis: uuid.MustParse(thesis), Objection: r.ThesisStep.ConflictID, Words: uuid.MustParse(said)}
			if snap.StatementByID()[said].Text != hiddenText(ctx) {
				v.Granted = pg.StrPtr(r.ThesisStep.Granted)
			}
			out.Steps = append(out.Steps, v)
		}
	}
	statements := snap.StatementByID()
	for _, g := range o.gaps {
		if !g.empty {
			continue
		}
		v := api.LLMGap{Kind: g.kind, Target: pg.UUIDOrNil(g.target), Claim: claimRef(statements, g.claim), Concept: pg.StrPtr(pg.Text(g.concept)),
			Question: pg.StrPtr(pg.Text(g.question)), Argument: idOrNil(g.argument), Attempts: []api.LLMAttempt{}}
		for _, p := range proposals {
			if g.is(p.LlmProposal.Gap, p.LlmProposal.TargetID) {
				v.Attempts = append(v.Attempts, attemptOf(p.LlmProposal, p.Refused))
			}
		}
		out.Gaps = append(out.Gaps, v)
	}
	return api.GetLLMDebate200JSONResponse(out), nil
}

func idOrNil(id string) *uuid.UUID {
	if id == "" {
		return nil
	}
	u := uuid.MustParse(id)
	return &u
}

func (s *Server) ProposeToDebate(ctx context.Context, req api.ProposeToDebateRequestObject) (api.ProposeToDebateResponseObject, error) {
	key, ok := currentLLM(ctx)
	if !ok {
		return nil, errUnauthenticated()
	}
	d, err := s.debateForModels(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var p db.LlmProposal
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		p, err = s.propose(ctx, q, d, key, *req.Body, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.ProposeToDebate201JSONResponse(attemptOf(p, false)), nil
}

// propose takes a proposal made with a key, for a debate that is locked. `by` is the person who writes it instead of a
// model, for the side that they hold in the exchange of the key.
func (s *Server) propose(ctx context.Context, q *db.Queries, d db.Debate, key db.LlmKey, b api.LLMProposalCreate, by *db.AppUser) (p db.LlmProposal, err error) {
	text, note, target := strings.TrimSpace(b.Text), "", pg.UUIDPtr(b.Target)
	if b.Note != nil {
		note = strings.TrimSpace(*b.Note)
	}
	if len([]rune(text)) < minProposal {
		return p, errBadRequest("invalid_text", "a proposal says something")
	}
	name := ""
	if b.Concept != nil {
		name = strings.Join(strings.Fields(*b.Concept), " ")
	}
	if (name != "") != (b.Kind == api.LLMGapKindMEANING && !target.Valid) {
		return p, errBadRequest("concept_required", "a MEANING without a target names the concept to add, and nothing else does")
	}
	step := b.Step
	if step != nil && (b.Kind != api.LLMGapKindREPLY || !modelsOnly(d)) {
		return p, errBadRequest("step_is_a_reply", "only a REPLY, in a debate of models, is a step of a thesis")
	}
	among := modelsOnly(d)
	assumes := ""
	if b.Assumes != nil {
		if assumes = strings.TrimSpace(*b.Assumes); len([]rune(assumes)) < minProposal || b.Kind != api.LLMGapKindREASON || !among {
			return p, errBadRequest("reason_assumes", "only a REASON, in a debate of models, tells what it takes for granted")
		}
	}
	if b.ObjectionType != nil {
		if !among || b.Kind != api.LLMGapKindOBJECTION && b.Kind != api.LLMGapKindREPLY {
			return p, errBadRequest("objection_has_type", "only an OBJECTION or a REPLY, in a debate of models, has a type")
		}
		if err := knownType(*b.ObjectionType); err != nil {
			return p, err
		}
	}
	facts, err := startingFacts(ctx, q, d, b.Facts)
	if err != nil {
		return p, err
	}
	turn, err := turnOf(ctx, q, key, d)
	if err != nil {
		return p, err
	}
	if turn != nil && b.Turn != nil && *b.Turn != turn.next.Number {
		return p, errTurnOver()
	}
	if turn != nil && turn.next.Person && by == nil {
		return p, errHeld()
	}
	var on []uuid.UUID
	if b.Issues != nil {
		on = *b.Issues
	}
	if err := checkIssues(ctx, q, d, turn, on); err != nil {
		return p, err
	}
	snap, o, err := s.openingsNow(ctx, q, d)
	if err != nil {
		return p, err
	}
	o.gaps = leftToModels(d, o.gaps)
	if _, there := snap.StatementByID()[target.UUID.String()]; target.Valid && !there {
		// It may be read before a step worded it again, in the same turn for instance: what bears on it still does.
		if st, err := q.GetStatement(ctx, target.UUID); err == nil {
			if now := claimNow(st.CanonicalID, snap); now != "" {
				target = pg.UUID(uuid.MustParse(now))
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return p, err
		}
	}
	claim, err := claimWorded(ctx, q, snap, d, text)
	if err != nil {
		return p, err
	}
	if err := turn.may(b.Kind, target, snap); err != nil {
		return p, err
	}
	// A claim that leads nowhere can be linked where there is something already.
	loose := slices.Contains(o.unlinked, claim) && (b.Kind == api.LLMGapKindANSWER || b.Kind == api.LLMGapKindREASON || b.Kind == api.LLMGapKindOBJECTION ||
		b.Kind == api.LLMGapKindIMPLICATION)
	at := o.at(db.LlmProposal{Gap: string(b.Kind), TargetID: target, Concept: pg.Text(name)})
	// Nor is the meaning of a concept ever settled: others can compete.
	if at < 0 || !o.gaps[at].empty && !loose && !among && b.Kind != api.LLMGapKindMEANING {
		return p, errConflict("gap_closed", "this is not, or no longer, a gap of the debate: read it again")
	}
	if o.gaps[at].holds(snap, claim) {
		return p, errConflict("already_there", "the debate already says this here")
	}
	proposals, err := q.ListLLMProposals(ctx, db.ListLLMProposalsParams{DebateID: d.ID})
	if err != nil {
		return p, err
	}
	here, mine, published := 0, 0, 0
	for _, x := range proposals {
		same := x.LlmProposal.Gap == string(b.Kind) && x.LlmProposal.TargetID == target && strings.EqualFold(x.LlmProposal.Concept.String, name)
		if same && strings.EqualFold(x.LlmProposal.Text, text) {
			return p, errConflict("already_proposed", "this was already proposed for this gap")
		}
		if x.LlmProposal.StatementID.Valid && x.LlmProposal.KeyID == key.ID && x.LlmProposal.Gap != gapAssumption {
			published++
		}
		if among || x.Refused || x.LlmProposal.StatementID.Valid || !same && x.LlmProposal.KeyID != key.ID {
			continue
		}
		if at, _, err := s.placeOf(ctx, q, d, snap, o, x.LlmProposal); err != nil {
			return p, err
		} else if at == nil {
			continue // nobody sees it any more
		}
		if same {
			here++
		}
		if x.LlmProposal.KeyID == key.ID {
			mine++
		}
	}
	if here >= maxWaitingPerGap || mine >= maxWaitingPerModel {
		return p, errConflict("too_many_waiting", "enough proposals wait for somebody to read them here")
	}
	if among && turn == nil && published >= maxPublished {
		return p, errConflict("enough_published", "this key wrote enough in this debate: leave it to others")
	}
	thesis := ""
	if step != nil {
		if claim != "" {
			return p, errConflict("already_there", "a step says something new: this is already in the debate")
		}
		mine := func(x db.LlmProposal) bool { return x.KeyID == key.ID }
		if turn != nil {
			mine = func(x db.LlmProposal) bool { return x.Role == turn.stored() && x.Camp == turn.camp() }
		}
		if thesis, err = stepOn(ctx, q, d, snap, o, target, *step, mine, proposals); err != nil {
			return p, err
		}
	}
	author := uuid.NullUUID{}
	if by != nil {
		author = pg.UUID(by.ID)
	}
	var quoted []db.CreateDocumentCitationParams
	if b.Quotes != nil && len(*b.Quotes) > 0 {
		if turn == nil || by != nil || d.Visibility != "PRIVATE" {
			return p, errBadRequest("no_documents", "only the agents of an exchange in a private debate quote its documents")
		}
		if quoted, err = checkQuotes(ctx, q, d, turn, *b.Quotes, key.UserID); err != nil {
			return p, err
		}
	}
	p, err = q.CreateLLMProposal(ctx, db.CreateLLMProposalParams{ID: uuid.New(), DebateID: d.ID, KeyID: key.ID,
		Gap: string(b.Kind), TargetID: target, Text: text, Note: pg.Text(note), Concept: pg.Text(name), Role: turn.stored(), Camp: turn.camp(), AuthorID: author})
	if err != nil || !among {
		return p, err
	}
	if by == nil {
		u, err := q.GetUser(ctx, key.UserID)
		if err != nil {
			return p, err
		}
		by = &u
	}
	u := *by
	var st db.Statement
	var link api.LinkClaimToAnswer201JSONResponse
	if p, st, link, err = s.publish(ctx, q, d, u, p); err != nil {
		return p, err
	}
	if assumes != "" {
		if err := assume(ctx, q, d, u, p, st, *link.InferenceId, assumes); err != nil {
			return p, err
		}
	}
	if b.ObjectionType != nil && link.ConflictId != nil {
		if err := q.SayObjectionType(ctx, db.SayObjectionTypeParams{ID: uuid.New(), ConflictID: *link.ConflictId, SaidBy: string(api.SaidByAUTHOR),
			Type: string(*b.ObjectionType), Side: pg.Text(cmp.Or(turn.camp().String, turn.stored().String)), CreatedBy: pg.UUID(u.ID)}); err != nil {
			return p, err
		}
	}
	for _, c := range quoted {
		c.StatementID = p.StatementID.UUID
		if err := q.CreateDocumentCitation(ctx, c); err != nil {
			return p, err
		}
	}
	if step != nil {
		now, err := addStep(ctx, q, d, thesis, target.UUID, st, *step, u.ID)
		if err == nil && step.Thesis != nil && step.Assumes != nil {
			err = reassume(ctx, q, d, u, p, now, strings.TrimSpace(*step.Assumes))
		}
		if err == nil {
			err = dropReplaced(ctx, q, d, now)
		}
		if err != nil {
			return p, err
		}
	}
	if err := restsOn(ctx, q, d, st.CanonicalID.UUID, facts); err != nil {
		return p, err
	}
	for _, issue := range on {
		if err := q.AddIssueClaim(ctx, db.AddIssueClaimParams{IssueID: issue, StatementID: st.CanonicalID.UUID}); err != nil {
			return p, err
		}
	}
	if turn == nil || turn.exchange.StatementID.Valid || turn.exchange.Camps {
		return p, nil
	}
	return p, q.SetExchangeAnswer(ctx, db.SetExchangeAnswerParams{ID: turn.exchange.ID, StatementID: p.StatementID})
}

// publish puts what a model wrote in a debate of models, in the name of who answers for its key. Its
// link counts at once: nobody else could review it there, and its review says so.
func (s *Server) publish(ctx context.Context, q *db.Queries, d db.Debate, u db.AppUser, p db.LlmProposal) (db.LlmProposal, db.Statement, api.LinkClaimToAnswer201JSONResponse, error) {
	st, link, err := s.addProposal(ctx, q, d, u, p)
	if err != nil {
		return p, st, link, err
	}
	p.StatementID = pg.UUID(st.CanonicalID.UUID)
	if err := q.AcceptLLMProposal(ctx, db.AcceptLLMProposalParams{ID: p.ID, AcceptedBy: pg.UUID(u.ID), StatementID: p.StatementID}); err != nil {
		return p, st, link, err
	}
	why := i18n.Words{
		i18n.EN: "Published without a review, in a debate of language models.", i18n.FR: "Publié sans relecture, dans un débat entre LLMs.",
		i18n.ES: "Publicado sin revisión, en un debate entre modelos de lenguaje.", i18n.DE: "Ohne Prüfung veröffentlicht, in einer Debatte zwischen Sprachmodellen.",
		i18n.IT: "Pubblicato senza revisione, in un dibattito tra modelli linguistici.", i18n.PT: "Publicado sem revisão, em um debate entre modelos de linguagem.",
	}.In(i18n.Parse(d.Language))
	r := db.CreateReviewParams{ID: uuid.New(), DebateID: d.ID, ReviewerID: u.ID, Decision: db.ReviewStatusVALIDATED, Reason: pg.Text(why)}
	var made proposal
	switch {
	case link.InferenceId != nil:
		r.InferenceID, made = pg.UUIDPtr(link.InferenceId), proposal{kind: "inference", id: *link.InferenceId}
	case link.ConflictId != nil:
		r.ConflictID, made = pg.UUIDPtr(link.ConflictId), proposal{kind: "conflict", id: *link.ConflictId}
	default:
		return p, st, link, nil
	}
	if err := q.CreateReview(ctx, r); err != nil {
		return p, st, link, err
	}
	return p, st, link, made.settle(ctx, q)
}

// gapAssumption is what a model publishes along with a reason: no gap of the debate asks for it.
const gapAssumption = "ASSUMPTION"

// reassume changes what a reason takes for granted, once it is worded again. What an objection still waits on stays: its
// author has to answer it.
func reassume(ctx context.Context, q *db.Queries, d db.Debate, u db.AppUser, by db.LlmProposal, reason db.Statement, text string) error {
	if len([]rune(text)) < minProposal {
		text = ""
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	find, statements := argumentation.Finder(snap), snap.StatementByID()
	thesis := find(reason.ID.String())
	dropped := []string{}
	for _, i := range snap.Inferences {
		if from := i.Given(); !kept(i.Status) || len(from) != 1 || find(from[0]) != thesis {
			continue
		}
		there := false
		for _, a := range i.Assumed {
			claim := find(a)
			if strings.EqualFold(statements[claim].Text, text) {
				there = true
			} else if !contested(snap, find, claim) {
				if err := q.DropAssumption(ctx, db.DropAssumptionParams{InferenceID: uuid.MustParse(i.ID), StatementID: uuid.MustParse(a)}); err != nil {
					return err
				}
				dropped = append(dropped, claim)
			}
		}
		if text != "" && !there {
			if err := assume(ctx, q, d, u, by, reason, uuid.MustParse(i.ID), text); err != nil {
				return err
			}
		}
	}
	if len(dropped) == 0 {
		return nil
	}
	// One that nothing else was said of leaves the debate with the words that needed it.
	if snap, err = store.LoadSnapshot(ctx, q, d.ID); err != nil {
		return err
	}
	checks, err := q.ListFactChecks(ctx, d.ID)
	if err != nil {
		return err
	}
	find, statements = argumentation.Finder(snap), snap.StatementByID()
	answers := argumentation.AnswerIDs(snap)
	for _, claim := range dropped {
		is := func(id string) bool { return id != "" && find(id) == claim }
		first := uuid.MustParse(statements[claim].CanonicalID)
		if slices.Contains(answers, claim) ||
			slices.ContainsFunc(snap.Inferences, func(i snapshot.Inference) bool { return is(i.ConclusionID) || slices.ContainsFunc(i.Premises, is) }) ||
			slices.ContainsFunc(snap.Conflicts, func(c snapshot.Conflict) bool { return is(c.SourceStatementID) || is(c.TargetStatementID) }) ||
			slices.ContainsFunc(checks, func(c db.ListFactChecksRow) bool { return c.StatementID == first }) {
			continue
		}
		st, err := q.GetStatement(ctx, uuid.MustParse(claim))
		if err != nil {
			return err
		}
		if held, err := q.ClaimHeld(ctx, db.ClaimHeldParams{Claim: first, Author: u.ID}); err != nil {
			return err
		} else if held { // somebody else makes it too
			continue
		}
		if err := withdrawClaim(ctx, q, st, u.ID, "withdrawn"); err != nil {
			return err
		}
	}
	return nil
}

// contested tells whether an objection to a claim still waits for a step.
func contested(snap *snapshot.Snapshot, find func(string) string, claim string) bool {
	return slices.ContainsFunc(snap.Conflicts, func(c snapshot.Conflict) bool {
		return kept(c.Status) && !c.Answered && find(c.TargetStatementID) == claim
	})
}

// dropReplaced takes a claim away from the reasons that took it for granted and say something else since: it only stayed
// there until its author answered the objections to it. The claim and what was said of it stay in the debate.
func dropReplaced(ctx context.Context, q *db.Queries, d db.Debate, st db.Statement) error {
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	find := argumentation.Finder(snap)
	claim := find(st.ID.String())
	if contested(snap, find, claim) {
		return nil
	}
	proposals, err := q.ListLLMProposals(ctx, db.ListLLMProposalsParams{DebateID: d.ID})
	if err != nil {
		return err
	}
	for _, i := range snap.Inferences {
		from := i.Given()
		at := slices.IndexFunc(i.Assumed, func(a string) bool { return find(a) == claim })
		if at < 0 || len(i.Assumed) < 2 || len(from) != 1 {
			continue
		}
		var last *db.LlmProposal // what the reason said last that it takes for granted
		for _, x := range proposals {
			if p := x.LlmProposal; p.Gap == gapAssumption && p.TargetID.Valid && claimNow(p.TargetID, snap) == find(from[0]) && (last == nil || p.CreatedAt.Time.After(last.CreatedAt.Time)) {
				last = &p
			}
		}
		if last == nil || claimNow(last.StatementID, snap) == claim {
			continue
		}
		if err := q.DropAssumption(ctx, db.DropAssumptionParams{InferenceID: uuid.MustParse(i.ID), StatementID: uuid.MustParse(i.Assumed[at])}); err != nil {
			return err
		}
	}
	return nil
}

// assume adds to a reason what its author takes for granted, in the name of the model that made the proposal `reason`.
func assume(ctx context.Context, q *db.Queries, d db.Debate, u db.AppUser, reason db.LlmProposal, from db.Statement, argument uuid.UUID, text string) error {
	st, err := claimOf(ctx, q, d, u.ID, nil, &text, "")
	if err != nil {
		return err
	}
	snap, err := store.LoadSnapshot(ctx, q, d.ID)
	if err != nil {
		return err
	}
	// Neither the reason itself, nor what the reason is there to show.
	find := argumentation.Finder(snap)
	claim, shown := find(st.ID.String()), []string{find(from.ID.String())}
	for _, i := range snap.Inferences {
		if i.ID == argument.String() {
			shown = append(shown, find(i.ConclusionID))
		}
	}
	for at := 1; at < len(shown); at++ {
		for _, i := range snap.Inferences {
			if to := find(i.ConclusionID); kept(i.Status) && !slices.Contains(shown, to) && slices.ContainsFunc(i.Premises, func(p string) bool { return find(p) == shown[at] }) {
				shown = append(shown, to)
			}
		}
	}
	if slices.Contains(shown, claim) {
		return errUnprocessable("assumes_itself", "a reason cannot take for granted what it is there to show")
	}
	if err := aboutConcepts(ctx, q, d.ID, st.ID); err != nil {
		return err
	}
	if err := q.AddPremise(ctx, db.AddPremiseParams{InferenceID: argument, StatementID: st.ID, PremiseRole: snapshot.RoleAssumption, Ordinal: 1}); err != nil {
		return err
	}
	p, err := q.CreateLLMProposal(ctx, db.CreateLLMProposalParams{ID: uuid.New(), DebateID: d.ID, KeyID: reason.KeyID, Gap: gapAssumption,
		TargetID: from.CanonicalID, Text: text, Role: reason.Role, Camp: reason.Camp, AuthorID: reason.AuthorID})
	if err != nil {
		return err
	}
	return q.AcceptLLMProposal(ctx, db.AcceptLLMProposalParams{ID: p.ID, AcceptedBy: pg.UUID(u.ID), StatementID: pg.UUID(st.CanonicalID.UUID)})
}

// placeOf finds the gap that a proposal is for and the claim of the debate worded like it, if any.
// There is no gap once the debate changed so that the proposal would add nothing.
func (s *Server) placeOf(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, o openings, p db.LlmProposal) (*gap, string, error) {
	at := o.at(p)
	if at < 0 {
		return nil, "", nil
	}
	claim, err := claimWorded(ctx, q, snap, d, p.Text)
	if err != nil || o.gaps[at].holds(snap, claim) {
		return nil, claim, err
	}
	return &o.gaps[at], claim, nil
}

// ---- what people do with the proposals -----------------------------------------------------

func (s *Server) ListLLMProposals(ctx context.Context, req api.ListLLMProposalsRequestObject) (api.ListLLMProposalsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out := api.ListLLMProposals200JSONResponse{}
	if u, ok := currentUser(ctx); ok && !userSettings(u).LlmProposals {
		return out, nil
	}
	rows, err := s.Store.Q.ListLLMProposals(ctx, db.ListLLMProposalsParams{DebateID: d.ID, Viewer: viewerID(ctx)})
	if err != nil || len(rows) == 0 || d.ConcludedAt.Valid || modelsOnly(d) {
		return out, err
	}
	snap, o, err := s.openingsNow(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	statements := snap.StatementByID()
	for _, r := range rows {
		p := r.LlmProposal
		if p.StatementID.Valid || r.RefusedByViewer {
			continue
		}
		g, claim, err := s.placeOf(ctx, s.Store.Q, d, snap, o, p)
		if err != nil {
			return nil, err
		}
		if g == nil {
			continue
		}
		v := api.LLMProposal{Id: p.ID, Kind: g.kind, Claim: claimRef(statements, g.claim), Question: pg.StrPtr(pg.Text(g.question)),
			Concept: pg.StrPtr(p.Concept), Text: p.Text, InDebate: claim != "", Note: pg.StrPtr(p.Note), Model: r.Model, CreatedAt: ts(p.CreatedAt)}
		if v.Concept == nil {
			v.Concept = pg.StrPtr(pg.Text(g.concept))
		}
		if !r.OwnerDeletedAt.Valid {
			v.By = &r.Handle
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Server) ReviewLLMProposal(ctx context.Context, req api.ReviewLLMProposalRequestObject) (api.ReviewLLMProposalResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.openDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var res api.ReviewLLMProposal200JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		p, err := q.LockLLMProposal(ctx, db.LockLLMProposalParams{ID: req.ProposalId, DebateID: d.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound("proposal")
		}
		if err != nil {
			return err
		}
		if p.StatementID.Valid {
			return errConflict("already_added", "somebody already added this proposal to the debate")
		}
		if !req.Body.Accept {
			return q.RefuseLLMProposal(ctx, db.RefuseLLMProposalParams{ProposalID: p.ID, UserID: u.ID})
		}
		if req.Body.Text != nil {
			p.Text = *req.Body.Text
		}
		st, _, err := s.addProposal(ctx, q, d, u, p)
		if err != nil {
			return err
		}
		res.StatementId = &st.ID
		return q.AcceptLLMProposal(ctx, db.AcceptLLMProposalParams{ID: p.ID, AcceptedBy: pg.UUID(u.ID), StatementID: pg.UUID(st.CanonicalID.UUID)})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// addProposal publishes a proposal as if its text had been written by who accepts it, with its link.
func (s *Server) addProposal(ctx context.Context, q *db.Queries, d db.Debate, u db.AppUser, p db.LlmProposal) (db.Statement, api.LinkClaimToAnswer201JSONResponse, error) {
	var link api.LinkClaimToAnswer201JSONResponse
	snap, o, err := s.openingsNow(ctx, q, d)
	if err != nil {
		return db.Statement{}, link, err
	}
	at := o.at(p)
	if at < 0 {
		return db.Statement{}, link, errConflict("gap_closed", "the debate changed: this proposal has no place in it any more")
	}
	g, kind, text := o.gaps[at], "", strings.TrimSpace(p.Text)
	if g.kind == api.LLMGapKindANSWER {
		kind = answerKind(d)
	} else if g.kind == api.LLMGapKindMEANING {
		kind = "DEF"
	}
	st, err := claimOf(ctx, q, d, u.ID, nil, &text, kind)
	if err != nil {
		return st, link, err
	}
	switch g.kind {
	case api.LLMGapKindANSWER:
		added, err := addAnswer(ctx, q, d.ID, st.ID, u.ID)
		if err == nil && !added {
			err = errConflict("already_answer", "this claim is already a possible answer")
		}
		return st, link, err
	case api.LLMGapKindMEANING:
		var c db.DebateConcept
		if g.target.Valid {
			c, err = conceptIn(ctx, q, d.ID, g.target.UUID)
		} else {
			c, err = createConcept(ctx, q, d.ID, p.Concept.String, u.ID)
		}
		if err == nil {
			err = addMeaning(ctx, q, c, st.ID, u.ID)
		}
		return st, link, err
	case api.LLMGapKindIMPLICATION:
		link, err = implies(ctx, q, d, snap, g.claim, st, u.ID)
		return st, link, err
	case api.LLMGapKindQUESTION:
		_, err = answerQuestion(ctx, q, u, p.TargetID.UUID, st.ID)
		return st, link, err
	}
	link, err = linkClaim(ctx, q, d, snap, st, g.claim, g.side(), u.ID, uuid.NullUUID{})
	return st, link, err
}

// llmClaims tells which claims a model proposed, by the first version of each, with its role if it had one. What a
// person wrote for a side of an exchange is among them, as the words of a person: who it is stays with the claim.
func llmClaims(ctx context.Context, q *db.Queries, claims []uuid.UUID) (map[uuid.UUID]*string, error) {
	rows, err := q.ListLLMClaims(ctx, claims)
	out := map[uuid.UUID]*string{}
	for _, r := range rows {
		model := r.Model
		if r.Person {
			model = aPerson(ctx)
		}
		name := inRole(ctx, model, r.Role.String, r.Camp.String)
		out[r.CanonicalID] = &name
	}
	return out, err
}

// ---- keys ----------------------------------------------------------------------------------

func toLLMKey(k db.LlmKey) api.LLMKey {
	return api.LLMKey{Id: k.ID, Model: k.Model, CreatedAt: ts(k.CreatedAt), LastUsedAt: pg.TimePtr(k.LastUsedAt)}
}

func (s *Server) ListLLMKeys(ctx context.Context, _ api.ListLLMKeysRequestObject) (api.ListLLMKeysResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListLLMKeys(ctx, u.ID)
	out := api.ListLLMKeys200JSONResponse{}
	for _, k := range rows {
		out = append(out, toLLMKey(k))
	}
	return out, err
}

func (s *Server) CreateLLMKey(ctx context.Context, req api.CreateLLMKeyRequestObject) (api.CreateLLMKeyResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(req.Body.Model)
	if model == "" {
		return nil, errBadRequest("name_required", "name the model")
	}
	rows, err := s.Store.Q.ListLLMKeys(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) >= maxLLMKeys {
		return nil, errConflict("too_many_keys", "revoke a key first")
	}
	secret := llmKeyPrefix + auth.RandomToken()
	k, err := s.Store.Q.CreateLLMKey(ctx, db.CreateLLMKeyParams{ID: uuid.New(), UserID: u.ID, Model: model, KeyHash: auth.HashToken(secret)})
	if err != nil {
		return nil, err
	}
	return api.CreateLLMKey201JSONResponse{Key: toLLMKey(k), Secret: secret}, nil
}

func (s *Server) RevokeLLMKey(ctx context.Context, req api.RevokeLLMKeyRequestObject) (api.RevokeLLMKeyResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.Store.Q.RevokeLLMKey(ctx, db.RevokeLLMKeyParams{ID: req.KeyId, UserID: u.ID})
	if err == nil && n == 0 {
		err = errNotFound("key")
	}
	if err != nil {
		return nil, err
	}
	return api.RevokeLLMKey204Response{}, nil
}
