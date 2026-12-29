package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	api "elenchi/internal/apigen"
	"elenchi/internal/calc"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// The agents of an exchange between camps write the calculation of their debate, in scripts/calculate.py. Once each camp
// has argued, one that takes no side writes what all share, if the question suits it, and has what weighs the most there looked
// up online. Then each camp writes what it changes there.
// Before the last words, each criticises the others, replies to what waits for it, that visitors wrote as well, takes up what
// was corrected for everybody where it had put its own, then says what is left of its answer. The server tells what comes next, and keeps what was done, so that the same command goes on from there. A camp that a person
// holds is left to them.

// setCalculation tells what the agents of an exchange have to do now about its calculation, and why it has none.
func setCalculation(ctx context.Context, q *db.Queries, d db.Debate, x db.LlmExchange, turns []db.LlmTurn, sides []side, seats []db.ListDebateSeatsRow, v *api.LLMExchange) error {
	c, err := calculationOf(ctx, q, d.ID)
	if err != nil {
		return err
	}
	steps, err := q.ListCalculationSteps(ctx, x.ID)
	if err != nil {
		return err
	}
	if c != nil {
		yes := true
		v.Calculated = &yes
	}
	for _, s := range steps {
		if c == nil && s.Step == string(api.StepShared) {
			v.NotCalculated = pg.StrPtr(s.Note)
		}
	}
	if x.EndedAt.Valid || v.Aside != nil || x.UpdatesAfter.Valid || d.ParentID.Valid || d.ConcludedAt.Valid || !modelsOnly(d) || !*debateSettings(d).Calculation {
		return nil
	}
	v.CalculationStep = calculationStep(c, steps, turns, sides, seats, *v.Next, mayCheck(d, 0) > 0)
	return nil
}

func calculationStep(c *calculation, steps []db.CalculationStep, turns []db.LlmTurn, sides []side, seats []db.ListDebateSeatsRow, next api.LLMNextTurn, online bool) *api.CalculationStep {
	argued := 0
	for _, t := range turns {
		if api.LLMRole(t.Role) != api.RoleModerator && !t.Defining {
			argued++
		}
	}
	if len(sides) < minCamps || argued < len(sides) {
		return nil
	}
	due := func(step api.CalculationStepKind, camp string) *api.CalculationStep {
		held := camp != "" && slices.ContainsFunc(seats, func(s db.ListDebateSeatsRow) bool { return s.Side.String == camp })
		if held || slices.ContainsFunc(steps, func(s db.CalculationStep) bool { return s.Step == string(step) && s.Camp == camp }) {
			return nil
		}
		out := &api.CalculationStep{Step: step}
		if camp != "" {
			out.Camp = &camp
		}
		return out
	}
	if c == nil {
		return due(api.StepShared, "")
	}
	if online && c.untouched() && c.row.Calculation.Model.Valid { // the camps start from what is found
		if step := due(api.StepSource, ""); step != nil {
			return step
		}
	}
	for _, s := range sides {
		if step := due(api.StepVersion, s.camp); step != nil && c.named(s.camp) == nil && len(c.versions) < maxVersions {
			return step
		}
	}
	if len(c.versions) == 0 || !next.Closing && !next.Last {
		return nil
	}
	for _, s := range sides {
		if step := due(api.StepCritique, s.camp); step != nil && len(c.critiques) < maxCritiques {
			return step
		}
	}
	concluding := slices.ContainsFunc(steps, func(s db.CalculationStep) bool { return s.Step == string(api.StepReading) })
	if step := due(api.StepReply, ""); step != nil && !concluding && c.row.Calculation.Model.Valid && c.waits(uuid.NullUUID{}) {
		return step
	}
	for _, s := range sides {
		if v := c.named(s.camp); v != nil && v.Model.Valid && !concluding && c.waits(pg.UUID(v.ID)) {
			if step := due(api.StepReply, s.camp); step != nil {
				return step
			}
		}
	}
	for _, s := range sides { // whoever was not criticised, or replied without a word on it
		if v := c.named(s.camp); v != nil && v.Model.Valid && !concluding && slices.ContainsFunc(v.behind, func(b api.CalculationBehind) bool { return b.Why == nil }) {
			if step := due(api.StepUpdate, s.camp); step != nil {
				return step
			}
		}
	}
	for _, s := range sides { // once nothing moves any more: what is criticised from now on waits for its author
		if v := c.named(s.camp); v != nil && v.Model.Valid {
			if step := due(api.StepReading, s.camp); step != nil {
				return step
			}
		}
	}
	return nil
}

// named finds the version that bears a name, or nil.
func (c *calculation) named(name string) *calculationVersion {
	at := slices.IndexFunc(c.versions, func(v calculationVersion) bool { return strings.EqualFold(v.Name, name) })
	if at < 0 {
		return nil
	}
	return &c.versions[at]
}

// waits tells whether nobody replied yet to a critique of a version, or of what all share.
func (c *calculation) waits(version uuid.NullUUID) bool {
	return slices.ContainsFunc(c.critiques, func(k db.ListCalculationCritiquesRow) bool {
		return k.CalculationCritique.VersionID == version && !k.CalculationCritique.Verdict.Valid
	})
}

func (s *Server) ReadMyCalculation(ctx context.Context, _ api.ReadMyCalculationRequestObject) (api.ReadMyCalculationResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.readableDebate(ctx, x.DebateId)
	if err != nil {
		return nil, err
	}
	view, err := s.calculationView(ctx, d)
	if err != nil {
		return nil, err
	}
	out := api.ReadMyCalculation200JSONResponse{Calculation: view}
	if view.Shared == nil {
		return nil, errNoCalculation()
	}
	add := func(version *uuid.UUID, changes []calc.Change) {
		m, result, err := workedOut(*view.Shared, changes)
		if err != nil {
			return
		}
		run, err := calc.New(m)
		if err != nil {
			return
		}
		start, err := run.Get(m.Outcome.ID, m.Years[0])
		if err != nil {
			return
		}
		if weights, idle, err := calc.Weights(m); err == nil {
			out.Worked = append(out.Worked, struct {
				AtStart   float64       `json:"at_start"`
				Idle      []string      `json:"idle"`
				Result    float64       `json:"result"`
				VersionId *uuid.UUID    `json:"version_id,omitempty"`
				Weights   []calc.Weight `json:"weights"`
			}{start, idle, result, version, weights})
		}
	}
	add(nil, nil)
	for _, v := range view.Versions {
		add(&v.Id, v.Changes)
	}
	return out, nil
}

var errTrial = errors.New("a trial keeps nothing")

func (s *Server) WriteMyCalculation(ctx context.Context, req api.WriteMyCalculationRequestObject) (api.WriteMyCalculationResponseObject, error) {
	x, err := s.myExchange(ctx)
	if err != nil {
		return nil, err
	}
	key, _ := currentLLM(ctx)
	b, camp := *req.Body, ""
	if b.Camp != nil {
		camp = *b.Camp
	}
	var out api.WriteMyCalculation200JSONResponse
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		d, err := q.LockDebate(ctx, x.DebateId)
		if err != nil {
			return err
		}
		if d.ConcludedAt.Valid {
			return errDebateConcluded()
		}
		all, err := s.exchangesOf(ctx, q, d) // as it stands now that nobody else writes
		if err != nil {
			return err
		}
		if at := slices.IndexFunc(all, func(v api.LLMExchange) bool { return v.Id == x.Id }); at < 0 || all[at].CalculationStep == nil ||
			all[at].CalculationStep.Step != b.Step || pg.TextPtr(all[at].CalculationStep.Camp).String != camp {
			return errConflict("not_this_step", "this is not what comes next for the calculation: read the exchange again")
		}
		c, err := calculationOf(ctx, q, d.ID)
		if err != nil {
			return err
		}
		w := writer{user: key.UserID, model: key.Model, speaks: camp}
		result, err := w.writes(ctx, q, d.ID, c, b)
		if err != nil {
			return err
		}
		out.Result = result
		if b.Trial != nil && *b.Trial {
			return errTrial
		}
		if b.Done != nil && *b.Done {
			return q.AddCalculationStep(ctx, db.AddCalculationStepParams{ExchangeID: x.Id, DebateID: d.ID, Step: string(b.Step), Camp: camp, Note: pg.TextPtr(b.Note)})
		}
		return nil
	})
	if err != nil && !errors.Is(err, errTrial) {
		return nil, err
	}
	out.Exchange, err = s.myExchange(ctx)
	return out, err
}

// writes does what an agent gives at a step, if anything, and tells what the outcome comes to with it.
func (w writer) writes(ctx context.Context, q *db.Queries, debate uuid.UUID, c *calculation, b api.WriteMyCalculationJSONRequestBody) (*float64, error) {
	worked := func(m calc.Model, changes []calc.Change) (*float64, error) {
		_, result, err := workedOut(m, changes)
		return &result, err
	}
	switch {
	case b.Step == api.StepShared && b.Shared != nil:
		if err := w.sets(ctx, q, debate, *b.Shared); err != nil {
			return nil, err
		}
		return worked(*b.Shared, nil)
	case b.Step == api.StepVersion && b.Version != nil:
		v := *b.Version
		v.Name = w.speaks
		if err := w.adds(ctx, q, c, v); err != nil {
			return nil, err
		}
		return worked(c.shared, v.Changes)
	case b.Step == api.StepCritique && b.Critique != nil:
		var changes []calc.Change
		if v := c.version(pg.UUIDPtr(b.Critique.VersionId)); v != nil {
			if strings.EqualFold(v.Name, w.speaks) {
				return nil, errBadRequest("own_version", "a camp criticises the others")
			}
			changes = append(changes, v.changes...)
		}
		if err := w.criticizes(ctx, q, c, *b.Critique); err != nil || b.Critique.Changes == nil {
			return nil, err
		}
		return worked(c.shared, append(changes, *b.Critique.Changes...))
	case b.Step == api.StepReply && b.Reply != nil && b.CritiqueId != nil:
		k, err := c.critique(*b.CritiqueId)
		if err != nil {
			return nil, err
		}
		of := uuid.NullUUID{}
		var changes []calc.Change
		if v := c.named(w.speaks); w.speaks != "" && v != nil {
			of, changes = pg.UUID(v.ID), append(changes, v.changes...)
		}
		if k.VersionID != of {
			return nil, errForbidden("not_yours", "whoever wrote what is criticised answers")
		}
		if err := w.replies(ctx, q, c, k, *b.Reply); err != nil || b.Reply.Changes == nil {
			return nil, err
		}
		return worked(c.shared, append(changes, *b.Reply.Changes...))
	case b.Step == api.StepSource && b.Update != nil && b.Update.Changes != nil:
		for _, k := range *b.Update.Changes {
			at := slices.IndexFunc(c.shared.Values, func(v calc.Value) bool { return v.ID == k.ID })
			if k.Op != "set" || at < 0 || c.shared.Values[at].Kind == "decision" || k.Kind != nil && *k.Kind == "decision" {
				return nil, errBadRequest("not_looked_up", "only a value that is not a decision is looked up online")
			}
		}
		m, result, err := workedOut(c.shared, *b.Update.Changes)
		if err != nil {
			return nil, err
		}
		return &result, w.sets(ctx, q, debate, m) // nobody started from it yet, so this is how it was first written
	case b.Step == api.StepUpdate && b.Update != nil:
		v := c.named(w.speaks)
		if v == nil {
			return nil, errNotFound("version")
		}
		if err := c.updates(ctx, q, v, *b.Update); err != nil || b.Update.Changes == nil {
			return nil, err
		}
		return worked(c.shared, append(slices.Clone(v.changes), *b.Update.Changes...))
	case b.Step == api.StepReading && b.Conclusion != nil:
		v := c.named(w.speaks)
		if v == nil {
			return nil, errNotFound("version")
		}
		return nil, w.concludes(ctx, q, v, *b.Conclusion)
	case b.Done != nil && *b.Done:
		return nil, nil
	}
	return nil, errBadRequest("nothing_written", "give what this step is about, or done")
}
