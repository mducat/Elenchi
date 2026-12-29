package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/argumentation"
	"elenchi/internal/db"
	"elenchi/internal/events"
	"elenchi/internal/pg"
	"elenchi/internal/snapshot"
	"elenchi/internal/store"
	"elenchi/internal/vocabulary"
)

// People who argue about freedom may not talk about the same thing. A debate lists the notions it
// rests on, and the meanings people give them, which compete like any other claims. What a meaning
// implies is argued from it, so it falls with it. A debate can start with that step alone: until
// somebody ends it, nothing is argued but what bears on a meaning.

const (
	maxConcepts = 20 // per debate
	maxMeanings = 12 // per concept
)

func errDefineFirst() error {
	return errConflict("define_first", "this debate defines its concepts first: argue about what they mean, or end that step")
}

// ---- reading -------------------------------------------------------------------------------

type meaning struct {
	claim  string // its current version, or the one it repeats
	first  uuid.UUID
	author uuid.NullUUID // who gave it to the concept
}

type debateConcept struct {
	db.ListConceptsRow
	meanings []meaning
}

func (c debateConcept) has(claim string) bool {
	return slices.ContainsFunc(c.meanings, func(m meaning) bool { return m.claim == claim })
}

func conceptsOf(ctx context.Context, q *db.Queries, debate uuid.UUID, snap *snapshot.Snapshot) ([]debateConcept, error) {
	rows, err := q.ListConcepts(ctx, debate)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	meanings, err := q.ListMeanings(ctx, debate)
	if err != nil {
		return nil, err
	}
	find := argumentation.Finder(snap)
	out := make([]debateConcept, len(rows))
	for i, r := range rows {
		out[i].ListConceptsRow = r
		for _, m := range meanings {
			if id := find(m.CurrentID.String()); m.ConceptID == r.ID && id != "" && !out[i].has(id) {
				out[i].meanings = append(out[i].meanings, meaning{claim: id, first: m.StatementID, author: m.CreatedBy})
			}
		}
	}
	return out, nil
}

// implied lists the arguments that start from a claim and nothing else.
func implied(snap *snapshot.Snapshot, claim string) []snapshot.Inference {
	find := argumentation.Finder(snap)
	var out []snapshot.Inference
	for _, i := range snap.Inferences {
		if kept(i.Status) && len(i.Premises) == 1 && find(i.Premises[0]) == claim {
			out = append(out, i)
		}
	}
	return out
}

// sense is what a claim takes a concept to mean.
type sense struct {
	meaning string
	said    bool // by somebody; otherwise the claim follows from that meaning and from no other
	by      uuid.NullUUID
}

// sensesOf tells in which sense the claims of a debate take a concept, where it is known.
func sensesOf(snap *snapshot.Snapshot, c debateConcept, uses []db.ConceptUse) map[string]sense {
	find := argumentation.Finder(snap)
	current := map[string]string{} // by first version
	for _, st := range snap.Statements {
		current[st.CanonicalID] = find(st.ID)
	}
	out, twice := map[string]sense{}, map[string]bool{}
	for _, m := range c.meanings {
		for _, i := range implied(snap, m.claim) {
			to := find(i.ConclusionID)
			twice[to] = twice[to] || out[to].meaning != "" && out[to].meaning != m.claim
			out[to] = sense{meaning: m.claim}
		}
	}
	for id := range twice {
		if twice[id] {
			delete(out, id)
		}
	}
	for _, u := range uses {
		claim, means := current[u.StatementID.String()], current[u.MeaningID.String()]
		if u.ConceptID == c.ID && claim != "" && c.has(means) {
			out[claim] = sense{meaning: means, said: true, by: u.CreatedBy}
		}
	}
	for _, m := range c.meanings { // whatever was said of it
		out[m.claim] = sense{meaning: m.claim}
	}
	return out
}

// clashesOf lists the arguments and the objections whose two sides take a concept in different senses.
func clashesOf(snap *snapshot.Snapshot, c debateConcept, senses map[string]sense) []api.ConceptClash {
	find, statements := argumentation.Finder(snap), snap.StatementByID()
	conclusion := map[string]string{}
	out := []api.ConceptClash{}
	add := func(kind api.ConceptClashKind, id, from, to string) {
		// Two meanings that compete are meant to differ.
		if a, b := senses[from], senses[to]; a.meaning != "" && b.meaning != "" && a.meaning != b.meaning && !(c.has(from) && c.has(to)) {
			out = append(out, api.ConceptClash{ConceptId: c.ID, Kind: kind, Id: uuid.MustParse(id), From: *claimRef(statements, from), To: *claimRef(statements, to),
				FromMeaning: uuid.MustParse(a.meaning), ToMeaning: uuid.MustParse(b.meaning)})
		}
	}
	for _, i := range snap.Inferences {
		if !kept(i.Status) {
			continue
		}
		conclusion[i.ID] = find(i.ConclusionID)
		for _, p := range i.Premises {
			add(api.ConceptClashKindARGUMENT, i.ID, find(p), conclusion[i.ID])
		}
	}
	for _, k := range snap.Conflicts {
		if !kept(k.Status) {
			continue
		}
		from, to := find(k.SourceStatementID), find(k.TargetStatementID)
		if from == "" {
			from = conclusion[k.SourceInferenceID]
		}
		if to == "" {
			to = conclusion[k.TargetInferenceID]
		}
		add(api.ConceptClashKindOBJECTION, k.ID, from, to)
	}
	return out
}

// supposed adds to the senses that are known those that the authors of claims gave the concept, for the claims that use
// it. Somebody who gave it several meanings may be using any of them.
func supposed(c debateConcept, senses map[string]sense, uses []string, by func(claim string) string) map[string]sense {
	own := map[string][]string{}
	for _, m := range c.meanings {
		if who := by(m.claim); who != "" {
			own[who] = append(own[who], m.claim)
		}
	}
	out := maps.Clone(senses)
	for _, claim := range uses {
		if given := own[by(claim)]; out[claim].meaning == "" && len(given) == 1 {
			out[claim] = sense{meaning: given[0]}
		}
	}
	return out
}

// mentions returns what tells whether a text uses a word, in a language.
func mentions(ctx context.Context, q *db.Queries, d db.Debate) (func(text string) func(name string) bool, error) {
	if vocabulary.Supports(d.Language) {
		a, err := vocabulary.Analyzer(ctx, q, d.ID)
		if err != nil {
			return nil, err
		}
		return a.Mentions, nil
	}
	words := func(text string) []string {
		ws := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		for i, w := range ws {
			if len(w) > 3 && !strings.HasSuffix(w, "ss") {
				ws[i] = strings.TrimSuffix(w, "s")
			}
		}
		return ws
	}
	return func(text string) func(string) bool {
		said := words(text)
		return func(name string) bool {
			wanted := words(name)
			return len(wanted) > 0 && !slices.ContainsFunc(wanted, func(w string) bool { return !slices.Contains(said, w) })
		}
	}, nil
}

// ListDebateConcepts reads the notions of a debate.
func (s *Server) ListDebateConcepts(ctx context.Context, req api.ListDebateConceptsRequestObject) (api.ListDebateConceptsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	snap, err := store.LoadSnapshot(ctx, s.Store.Q, d.ID)
	if err != nil {
		return nil, err
	}
	s.maskSnapshot(ctx, s.Store.Q, snap)
	concepts, err := conceptsOf(ctx, s.Store.Q, d.ID, snap)
	if err != nil {
		return nil, err
	}
	u, signedIn := currentUser(ctx)
	runs := s.debateView(ctx, d).CanSet
	defined := slices.ContainsFunc(concepts, func(c debateConcept) bool { return len(c.meanings) > 0 })
	out := api.DebateConcepts{Concepts: []api.Concept{}, Clashes: []api.ConceptClash{}, LikelyClashes: []api.ConceptClash{}, Suggested: []api.SuggestedConcept{}}
	set := debateSettings(d)
	out.CanStartArguing = set.Defining && !d.ConcludedAt.Valid && (runs || signedIn && defined && set.Participants != api.MODELS)

	if vocabulary.Supports(d.Language) {
		a, err := frenchAnalyzer()
		if err != nil {
			return nil, err
		}
		for _, n := range a.Notions(d.Question) {
			if !slices.ContainsFunc(concepts, func(c debateConcept) bool { return strings.EqualFold(c.Name, n.Name) }) {
				out.Suggested = append(out.Suggested, api.SuggestedConcept{Name: n.Name, Definition: pg.StrPtr(pg.Text(n.Definition))})
			}
		}
	}
	if len(concepts) == 0 {
		return api.ListDebateConcepts200JSONResponse(out), nil
	}

	written, err := s.Store.Q.ListDebateAuthorship(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	author := authorsOf(written)
	oldestFirst(snap, written)
	statements, find := snap.StatementByID(), argumentation.Finder(snap)
	uses, err := s.Store.Q.ListConceptUses(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	reviews := false
	if signedIn {
		if reviews, _, err = s.canReview(ctx, s.Store.Q, u); err != nil {
			return nil, err
		}
	}
	var asked []string
	var firsts []uuid.UUID
	for _, c := range concepts {
		for _, m := range c.meanings {
			asked, firsts = append(asked, m.claim), append(firsts, m.first)
		}
	}
	said := argumentation.ReadClaims(snap, asked)
	reads, err := mentions(ctx, s.Store.Q, d)
	if err != nil {
		return nil, err
	}
	hidden := hiddenText(ctx)
	uttered := make([]func(string) bool, len(snap.Statements)) // each text is read once for all the concepts
	for i, st := range snap.Statements[:min(len(snap.Statements), maxDeducible)] {
		if find(st.ID) == st.ID && st.Text != hidden {
			uttered[i] = reads(st.Text)
			firsts = append(firsts, uuid.MustParse(st.CanonicalID))
		}
	}
	models, err := llmClaims(ctx, s.Store.Q, firsts)
	if err != nil {
		return nil, err
	}
	writer := func(claim string) string { // the camp, when a model wrote it for one
		if m := models[uuid.MustParse(statements[claim].CanonicalID)]; m != nil {
			return "model " + *m
		}
		if a := author[claim]; a != nil {
			return *a
		}
		return ""
	}
	mine := pg.UUID(u.ID)
	for _, c := range concepts {
		others := slices.ContainsFunc(c.meanings, func(m meaning) bool { return m.author != c.CreatedBy })
		v := api.Concept{Id: c.ID, Name: c.Name, Meanings: []api.ConceptMeaning{}, Uses: []api.ConceptUse{},
			Removable: runs || signedIn && c.CreatedBy == mine && !others}
		if c.Handle.Valid && !strings.HasPrefix(c.Handle.String, "deleted-") {
			v.Author = &c.Handle.String
		}
		for _, m := range c.meanings {
			mv := api.ConceptMeaning{StatementId: uuid.MustParse(m.claim), CanonicalId: m.first, Text: statements[m.claim].Text, Author: author[m.claim],
				Implications: []api.Implication{}, Model: models[m.first], Reasons: moveViews(said[m.claim].Reasons, statements, author),
				Objections: moveViews(said[m.claim].Objections, statements, author), Removable: runs || signedIn && m.author == mine}
			for _, i := range implied(snap, m.claim) {
				mv.Implications = append(mv.Implications, api.Implication{Id: uuid.MustParse(i.ID), Claim: *claimRef(statements, find(i.ConclusionID)),
					Author: author[i.ID], Reviewed: i.Status == "VALIDATED"})
			}
			v.Meanings = append(v.Meanings, mv)
		}
		senses := sensesOf(snap, c, uses)
		var using []string
		for i, st := range snap.Statements {
			x, known := senses[st.ID]
			if uttered[i] == nil || c.has(st.ID) || !known && !uttered[i](c.Name) {
				continue
			}
			if uttered[i](c.Name) {
				using = append(using, st.ID)
			}
			use := api.ConceptUse{Claim: *claimRef(statements, st.ID), Follows: known && !x.said,
				Settable: signedIn && (!x.said || x.by == mine || reviews || author[st.ID] != nil && *author[st.ID] == u.Handle)}
			if known {
				use.MeaningId = idOrNil(x.meaning)
			}
			v.Uses = append(v.Uses, use)
		}
		known := clashesOf(snap, c, senses)
		out.Clashes = append(out.Clashes, known...)
		for _, k := range clashesOf(snap, c, supposed(c, senses, using, writer)) {
			if k.Kind == api.ConceptClashKindOBJECTION && !slices.ContainsFunc(known, func(x api.ConceptClash) bool { return x.Id == k.Id }) {
				out.LikelyClashes = append(out.LikelyClashes, k)
			}
		}
		out.Concepts = append(out.Concepts, v)
	}
	return api.ListDebateConcepts200JSONResponse(out), nil
}

// ---- the first step ------------------------------------------------------------------------

// boundToConcepts finds the claims and arguments that bear on a meaning or follow from one, however far.
func boundToConcepts(ctx context.Context, q *db.Queries, debate uuid.UUID, snap *snapshot.Snapshot) (map[string]bool, error) {
	concepts, err := conceptsOf(ctx, q, debate, snap)
	if err != nil {
		return nil, err
	}
	find := argumentation.Finder(snap)
	near := map[string][]string{}
	link := func(a, b string) {
		if a != "" && b != "" {
			near[a], near[b] = append(near[a], b), append(near[b], a)
		}
	}
	for _, i := range snap.Inferences {
		if kept(i.Status) {
			link(i.ID, find(i.ConclusionID))
			for _, p := range i.Premises {
				link(i.ID, find(p))
			}
		}
	}
	for _, c := range snap.Conflicts {
		if kept(c.Status) {
			link(find(c.SourceStatementID)+c.SourceInferenceID, find(c.TargetStatementID)+c.TargetInferenceID)
		}
	}
	bound := map[string]bool{}
	var queue []string
	reach := func(id string) {
		if !bound[id] {
			bound[id] = true
			queue = append(queue, id)
		}
	}
	for _, c := range concepts {
		for _, m := range c.meanings {
			reach(m.claim)
		}
	}
	for ; len(queue) > 0; queue = queue[1:] {
		for _, id := range near[queue[0]] {
			reach(id)
		}
	}
	return bound, nil
}

// aboutConcepts refuses, while a debate defines its concepts, a link between claims and arguments
// that have nothing to do with them.
func aboutConcepts(ctx context.Context, q *db.Queries, debate uuid.UUID, ends ...uuid.UUID) error {
	d, err := q.GetDebate(ctx, debate)
	if err != nil || !debateSettings(d).Defining {
		return err
	}
	snap, err := store.LoadSnapshot(ctx, q, debate)
	if err != nil {
		return err
	}
	bound, err := boundToConcepts(ctx, q, debate, snap)
	if err != nil {
		return err
	}
	find := argumentation.Finder(snap)
	for _, id := range ends {
		if bound[id.String()] || bound[find(id.String())] {
			return nil
		}
	}
	return errDefineFirst()
}

func (s *Server) StartArguing(ctx context.Context, req api.StartArguingRequestObject) (api.StartArguingResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	runs := s.debateView(ctx, d).CanSet
	if modelsOnly(d) && !runs {
		return nil, errModelsOnly()
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if !runs {
			if meanings, err := q.ListMeanings(ctx, d.ID); err != nil {
				return err
			} else if len(meanings) == 0 {
				return errConflict("nothing_defined", "give a concept its meaning first")
			}
		}
		d, err = startArguing(ctx, q, d, u.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.StartArguing200JSONResponse(s.debateView(ctx, d)), nil
}

// startArguing ends the first step of a locked debate, if it is still there.
func startArguing(ctx context.Context, q *db.Queries, d db.Debate, actor uuid.UUID) (db.Debate, error) {
	set := debateSettings(d)
	if d.ConcludedAt.Valid {
		return d, errDebateConcluded()
	}
	if !set.Defining {
		return d, nil
	}
	set.Defining = false
	raw, err := json.Marshal(set)
	if err != nil {
		return d, err
	}
	if d, err = q.SetDebateSettings(ctx, db.SetDebateSettingsParams{ID: d.ID, Settings: raw}); err != nil {
		return d, err
	}
	return d, events.Append(ctx, q, service, events.Event{Type: events.DebateSettingsChanged, AggregateType: "debate",
		AggregateID: d.ID, Actor: pg.UUID(actor), Payload: map[string]any{"settings": set}})
}

// ---- writing -------------------------------------------------------------------------------

func conceptEvent(ctx context.Context, q *db.Queries, typ string, debate, actor uuid.UUID, payload map[string]any) error {
	return events.Append(ctx, q, service, events.Event{Type: typ, AggregateType: "debate", AggregateID: debate, Actor: pg.UUID(actor), Payload: payload})
}

// createConcept lists a new concept. The debate is locked, so that the limit holds.
func createConcept(ctx context.Context, q *db.Queries, debate uuid.UUID, name string, actor uuid.UUID) (db.DebateConcept, error) {
	name = strings.Join(strings.Fields(name), " ")
	if len([]rune(name)) < 2 || !strings.ContainsFunc(name, unicode.IsLetter) || strings.ContainsFunc(name, unicode.IsControl) {
		return db.DebateConcept{}, errBadRequest("invalid_name", "name a notion")
	}
	if _, err := q.LockDebate(ctx, debate); err != nil {
		return db.DebateConcept{}, err
	}
	if _, err := q.FindConcept(ctx, db.FindConceptParams{DebateID: debate, Name: name}); err == nil {
		return db.DebateConcept{}, errConflict("already_concept", "the debate lists this concept already")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return db.DebateConcept{}, err
	}
	rows, err := q.ListConcepts(ctx, debate)
	if err != nil {
		return db.DebateConcept{}, err
	}
	if len(rows) >= maxConcepts {
		return db.DebateConcept{}, errUnprocessable("too_many_concepts", "a debate lists at most 20 concepts")
	}
	c, err := q.CreateConcept(ctx, db.CreateConceptParams{ID: uuid.New(), DebateID: debate, Name: name, CreatedBy: pg.UUID(actor)})
	if err != nil {
		return c, err
	}
	return c, conceptEvent(ctx, q, events.ConceptAdded, debate, actor, map[string]any{"concept_id": c.ID})
}

// addMeaning gives a claim as what a concept means.
func addMeaning(ctx context.Context, q *db.Queries, c db.DebateConcept, claim, actor uuid.UUID) error {
	n, err := q.AddMeaning(ctx, db.AddMeaningParams{ConceptID: c.ID, DebateID: c.DebateID, StatementID: claim, CreatedBy: pg.UUID(actor)})
	if err != nil {
		return err
	}
	if n == 0 {
		return errConflict("already_meaning", "this meaning is already given to the concept")
	}
	rows, err := q.ListMeanings(ctx, c.DebateID)
	if err != nil {
		return err
	}
	given := 0
	for _, r := range rows {
		if r.ConceptID == c.ID {
			given++
		}
	}
	if given > maxMeanings {
		return errUnprocessable("too_many_meanings", "a concept has at most 12 meanings")
	}
	return conceptEvent(ctx, q, events.MeaningAdded, c.DebateID, actor, map[string]any{"concept_id": c.ID, "statement_id": claim})
}

func conceptIn(ctx context.Context, q *db.Queries, debate, id uuid.UUID) (db.DebateConcept, error) {
	c, err := q.GetConcept(ctx, db.GetConceptParams{ID: id, DebateID: debate})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound("concept")
	}
	return c, err
}

// meaningOf finds a meaning of a concept, given any version of its claim or a confirmed duplicate,
// with the debate it was read in.
func meaningOf(ctx context.Context, q *db.Queries, debate, conceptID, claim uuid.UUID) (*snapshot.Snapshot, meaning, error) {
	st, err := q.GetDebateStatement(ctx, db.GetDebateStatementParams{StatementID: claim, DebateID: debate})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, meaning{}, errNotFound("meaning")
	}
	if err != nil {
		return nil, meaning{}, err
	}
	snap, err := store.LoadSnapshot(ctx, q, debate)
	if err != nil {
		return nil, meaning{}, err
	}
	concepts, err := conceptsOf(ctx, q, debate, snap)
	if err != nil {
		return nil, meaning{}, err
	}
	id := argumentation.Finder(snap)(st.ID.String())
	for _, c := range concepts {
		for _, m := range c.meanings {
			if c.ID == conceptID && m.claim == id {
				return snap, m, nil
			}
		}
	}
	return nil, meaning{}, errNotFound("meaning")
}

func (s *Server) AddDebateConcept(ctx context.Context, req api.AddDebateConceptRequestObject) (api.AddDebateConceptResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var out api.AddDebateConcept201JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		c, err := createConcept(ctx, q, d.ID, req.Body.Name, u.ID)
		if err != nil {
			return err
		}
		out.Id = c.ID
		if req.Body.Meaning == nil {
			return nil
		}
		st, err := claimOf(ctx, q, d, u.ID, nil, req.Body.Meaning, "DEF")
		if err != nil {
			return err
		}
		out.StatementId = &st.ID
		return addMeaning(ctx, q, c, st.ID, u.ID)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) RemoveDebateConcept(ctx context.Context, req api.RemoveDebateConceptRequestObject) (api.RemoveDebateConceptResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	runs := s.debateView(ctx, d).CanSet
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if _, err := q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		c, err := conceptIn(ctx, q, d.ID, req.ConceptId)
		if err != nil {
			return err
		}
		rows, err := q.ListMeanings(ctx, d.ID)
		if err != nil {
			return err
		}
		others := slices.ContainsFunc(rows, func(m db.ListMeaningsRow) bool { return m.ConceptID == c.ID && m.CreatedBy != c.CreatedBy })
		if !runs && (c.CreatedBy != pg.UUID(u.ID) || others) {
			return errForbidden("not_author", "only who runs the debate can remove a concept that others defined")
		}
		if err := q.DeleteConcept(ctx, c.ID); err != nil {
			return err
		}
		return conceptEvent(ctx, q, events.ConceptRemoved, d.ID, u.ID, map[string]any{"concept_id": c.ID})
	})
	if err != nil {
		return nil, err
	}
	return api.RemoveDebateConcept204Response{}, nil
}

func (s *Server) AddConceptMeaning(ctx context.Context, req api.AddConceptMeaningRequestObject) (api.AddConceptMeaningResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var st db.Statement
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if _, err := q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		c, err := conceptIn(ctx, q, d.ID, req.ConceptId)
		if err != nil {
			return err
		}
		if st, err = claimOf(ctx, q, d, u.ID, req.Body.StatementId, req.Body.Text, "DEF"); err != nil {
			return err
		}
		return addMeaning(ctx, q, c, st.ID, u.ID)
	})
	if err != nil {
		return nil, err
	}
	return api.AddConceptMeaning201JSONResponse{StatementId: st.ID}, nil
}

func (s *Server) RemoveConceptMeaning(ctx context.Context, req api.RemoveConceptMeaningRequestObject) (api.RemoveConceptMeaningResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	runs := s.debateView(ctx, d).CanSet
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		snap, m, err := meaningOf(ctx, q, d.ID, req.ConceptId, req.StatementId)
		if err != nil {
			return err
		}
		if !runs && m.author != pg.UUID(u.ID) {
			return errForbidden("not_author", "only who gave this meaning or who runs the debate can remove it")
		}
		// With those that were found to say the same.
		rows, err := q.ListMeanings(ctx, d.ID)
		if err != nil {
			return err
		}
		find := argumentation.Finder(snap)
		for _, r := range rows {
			if r.ConceptID == req.ConceptId && find(r.CurrentID.String()) == m.claim {
				if err := q.RemoveMeaning(ctx, db.RemoveMeaningParams{ConceptID: r.ConceptID, StatementID: r.StatementID}); err != nil {
					return err
				}
			}
		}
		return conceptEvent(ctx, q, events.MeaningRemoved, d.ID, u.ID, map[string]any{"concept_id": req.ConceptId, "statement_id": m.claim})
	})
	if err != nil {
		return nil, err
	}
	return api.RemoveConceptMeaning204Response{}, nil
}

// implies publishes a claim as what follows from a meaning.
func implies(ctx context.Context, q *db.Queries, d db.Debate, snap *snapshot.Snapshot, means string, claim db.Statement, actor uuid.UUID) (api.LinkClaimToAnswer201JSONResponse, error) {
	out := api.LinkClaimToAnswer201JSONResponse{StatementId: claim.ID}
	to := argumentation.Finder(snap)(claim.ID.String())
	if to == means {
		return out, errUnprocessable("same_claim", "a claim cannot be linked to itself")
	}
	if to != "" && linked(snap, means, to, api.FOR) {
		return out, errConflict("already_linked", "this claim is already linked to that one")
	}
	inf, _, err := createInference(ctx, q, newInference{DebateID: d.ID, Scheme: "definition", Premises: []uuid.UUID{uuid.MustParse(means)},
		Conclusion: claim.ID, Actor: actor})
	out.InferenceId = &inf.ID
	return out, err
}

func (s *Server) LinkClaimToMeaning(ctx context.Context, req api.LinkClaimToMeaningRequestObject) (api.LinkClaimToMeaningResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	var out api.LinkClaimToAnswer201JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		snap, m, err := meaningOf(ctx, q, d.ID, req.ConceptId, req.StatementId)
		if err != nil {
			return err
		}
		claim, err := claimOf(ctx, q, d, u.ID, req.Body.StatementId, req.Body.Text, "")
		if err != nil {
			return err
		}
		if req.Body.As == api.ASIMPLICATION {
			out, err = implies(ctx, q, d, snap, m.claim, claim, u.ID)
		} else {
			out, err = linkClaim(ctx, q, d, snap, claim, m.claim, api.Side(req.Body.As), u.ID, uuid.NullUUID{})
		}
		if err != nil {
			return err
		}
		if out.InferenceId != nil {
			return acceptOwnArgument(ctx, q, u, *out.InferenceId)
		}
		if req.Body.Text != nil {
			return acceptOwnClaim(ctx, q, u, claim)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return api.LinkClaimToMeaning201JSONResponse(out), nil
}

func (s *Server) SetConceptUse(ctx context.Context, req api.SetConceptUseRequestObject) (api.SetConceptUseResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if _, err := q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		c, err := conceptIn(ctx, q, d.ID, req.ConceptId)
		if err != nil {
			return err
		}
		st, err := claimIn(ctx, q, d.ID, req.StatementId)
		if err != nil {
			return err
		}
		uses, err := q.ListConceptUses(ctx, d.ID)
		if err != nil {
			return err
		}
		first := st.CanonicalID.UUID
		for _, x := range uses {
			if x.ConceptID != c.ID || x.StatementID != first || x.CreatedBy == pg.UUID(u.ID) || st.CreatedBy == pg.UUID(u.ID) {
				continue
			}
			if ok, _, err := s.canReview(ctx, q, u); err != nil {
				return err
			} else if !ok {
				return errForbidden("not_author", "somebody said it already: the author of the claim or a reviewer can change it")
			}
		}
		if req.Body.MeaningId == nil {
			if err := q.ClearConceptUse(ctx, db.ClearConceptUseParams{ConceptID: c.ID, StatementID: first}); err != nil {
				return err
			}
		} else {
			snap, m, err := meaningOf(ctx, q, d.ID, c.ID, *req.Body.MeaningId)
			if err != nil {
				return err
			}
			if argumentation.Finder(snap)(st.ID.String()) == m.claim {
				return errUnprocessable("same_claim", "a meaning takes the word in its own sense")
			}
			if err := q.SetConceptUse(ctx, db.SetConceptUseParams{ConceptID: c.ID, DebateID: d.ID, StatementID: first, MeaningID: m.first, CreatedBy: pg.UUID(u.ID)}); err != nil {
				return err
			}
		}
		return conceptEvent(ctx, q, events.ConceptUseSet, d.ID, u.ID, map[string]any{"concept_id": c.ID, "statement_id": first, "meaning_id": req.Body.MeaningId})
	})
	if err != nil {
		return nil, err
	}
	return api.SetConceptUse204Response{}, nil
}
