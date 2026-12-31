package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// The sides of a debate say what they expect to see by some date if they are right: a figure that some page will give.
// The measure is argued about first, then sealed, and nothing in it changes any more. A person settles what came of it.
// A figure decides a forecast only when every way to count agrees, and not too close to its threshold. It never decides
// a claim or an answer: a forecast can miss for a reason that its side did not think of, which it says afterwards.

const (
	maxPredictions = 40 // in a debate
	maxForecasts   = 12 // in a prediction
	maxObjections  = 60
	contestDays    = 14
)

type prediction struct {
	db.ListPredictionsRow
	forecasts  []db.ListForecastsRow
	objections []db.ListPredictionObjectionsRow
	page       *db.PageReading // what the worker found last on its page, if it opened it
}

func predictionsOf(ctx context.Context, q *db.Queries, debate uuid.UUID) ([]prediction, error) {
	rows, err := q.ListPredictions(ctx, debate)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	forecasts, err := q.ListForecasts(ctx, debate)
	if err != nil {
		return nil, err
	}
	objections, err := q.ListPredictionObjections(ctx, debate)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.Prediction.ID
	}
	pages, err := q.ListPageReadings(ctx, ids)
	out := make([]prediction, len(rows))
	for i, r := range rows {
		out[i].ListPredictionsRow = r
		if at := slices.IndexFunc(pages, func(p db.ListPageReadingsRow) bool { return p.PageReading.WatchID == r.Prediction.ID }); at >= 0 { // the latest first
			out[i].page = &pages[at].PageReading
		}
		for _, f := range forecasts {
			if f.PredictionForecast.PredictionID == r.Prediction.ID {
				out[i].forecasts = append(out[i].forecasts, f)
			}
		}
		for _, o := range objections {
			if o.PredictionObjection.PredictionID == r.Prediction.ID {
				out[i].objections = append(out[i].objections, o)
			}
		}
	}
	return out, err
}

// wrongForecast tells what is missing in a forecast, whoever makes it.
func wrongForecast(f db.SetForecastParams) error {
	switch {
	case f.Side == "" || !enough(f.Why.String):
		return errBadRequest("text_required", "say which side forecasts this, and why")
	case !f.Low.Valid && !f.High.Valid || f.Low.Valid && f.High.Valid && f.Low.Float64 > f.High.Float64:
		return errBadRequest("threshold_required", "say what the figure will be at least, at most, or both in order")
	}
	return nil
}

// today is the day it is, in UTC like every date here.
func today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

// verdictOf tells what some figures say of a forecast. One of them within the margin of a threshold decides nothing.
func verdictOf(low, high pgtype.Float8, margin float64, readings []api.PredictionReading) api.ForecastVerdict {
	one := func(v float64) api.ForecastVerdict {
		near := func(t pgtype.Float8) bool { return t.Valid && math.Abs(v-t.Float64) <= margin }
		switch {
		case margin > 0 && (near(low) || near(high)):
			return api.ForecastTooClose
		case low.Valid && v < low.Float64 || high.Valid && v > high.Float64:
			return api.ForecastMissed
		}
		return api.ForecastHeld
	}
	first := one(readings[0].Value)
	for _, r := range readings[1:] {
		if one(r.Value) != first {
			return api.ForecastAmbiguous
		}
	}
	return first
}

// separates tells whether two forecasts cannot both hold.
func (p prediction) separates() bool {
	for i, a := range p.forecasts {
		for _, b := range p.forecasts[i+1:] {
			x, y := a.PredictionForecast, b.PredictionForecast
			if x.High.Valid && y.Low.Valid && x.High.Float64 <= y.Low.Float64 || y.High.Valid && x.Low.Valid && y.High.Float64 <= x.Low.Float64 {
				return true
			}
		}
	}
	return false
}

func (p prediction) stale(f db.PredictionForecast) bool {
	return !p.Prediction.SealedAt.Valid && f.WrittenAt.Time.Before(p.Prediction.ChangedAt.Time)
}

// needs lists what is missing before it is sealed.
func (p prediction) needs() []api.PredictionNeed {
	out := []api.PredictionNeed{}
	need := func(missing bool, what api.PredictionNeed) {
		if missing {
			out = append(out, what)
		}
	}
	of := p.Prediction
	need(!of.Url.Valid, api.NeedsPage)
	need(!of.Past && !of.Due.Time.After(today()), api.NeedsLaterDate)
	need(of.Past && len(p.forecasts) == 0, api.NeedsForecast) // one side is enough to learn from what is over
	need(!of.Past && !p.separates(), api.NeedsDisagreement)
	need(slices.ContainsFunc(p.objections, func(o db.ListPredictionObjectionsRow) bool { return !o.PredictionObjection.RepliedAt.Valid }), api.NeedsReplies)
	need(slices.ContainsFunc(p.forecasts, func(f db.ListForecastsRow) bool { return p.stale(f.PredictionForecast) }), api.NeedsNewForecasts)
	return out
}

// contestableUntil is when a result can be settled: at once when there is nobody else to contest it.
func (p prediction) contestableUntil(runner uuid.UUID) time.Time {
	at := p.Prediction.ResultAt.Time
	others := func(author uuid.UUID) bool { return author != runner }
	if !others(p.Prediction.AuthorID) && !slices.ContainsFunc(p.forecasts, func(f db.ListForecastsRow) bool { return others(f.PredictionForecast.AuthorID) }) &&
		!slices.ContainsFunc(p.objections, func(o db.ListPredictionObjectionsRow) bool { return others(o.PredictionObjection.AuthorID) }) {
		return at
	}
	return at.AddDate(0, 0, contestDays)
}

// contested tells whether somebody objects to how the figure was read, since it was.
func (p prediction) contested() bool {
	return slices.ContainsFunc(p.objections, func(o db.ListPredictionObjectionsRow) bool {
		return o.PredictionObjection.ToResult && o.PredictionObjection.CreatedAt.Time.After(p.Prediction.ResultAt.Time)
	})
}

// predictionRights is what a person can do with the predictions of a debate. What is sealed can still be read, contested and
// settled once the debate is concluded: its date often comes later.
type predictionRights struct {
	calculationRights
	signedIn bool
	wrote    bool // they can write there but for a conclusion
	opens    bool // the server can open the pages of the debate
}

func (s *Server) predictionRights(ctx context.Context, d db.Debate) predictionRights {
	_, in := currentUser(ctx)
	in = in && !d.ArchivedAt.Valid // nothing changes there, whoever reads it
	r := predictionRights{calculationRights: s.calculationRights(ctx, d), signedIn: in}
	r.wrote = in && (r.runs || !modelsOnly(d))
	r.opens = s.Pages != nil && d.Visibility == "PUBLIC"
	return r
}

func (r predictionRights) owns(author uuid.UUID, model pgtype.Text) bool {
	return r.signedIn && (author == r.user || r.runs && model.Valid)
}

func (r predictionRights) changes(p prediction) bool {
	return r.on && !p.Prediction.SealedAt.Valid && (r.runs || p.Prediction.AuthorID == r.user)
}

func (r predictionRights) objects(p prediction) bool {
	of := p.Prediction
	return len(p.objections) < maxObjections && (!of.SealedAt.Valid && r.on || r.signedIn && of.Outcome.Valid && !of.SettledAt.Valid)
}

func (r predictionRights) reads(p prediction) bool {
	of := p.Prediction
	return r.wrote && of.SealedAt.Valid && !of.SettledAt.Valid && !of.Due.Time.After(today()) &&
		(!of.Outcome.Valid || r.runs || r.owns(of.ResultBy.UUID, of.ResultModel))
}

// asksPage tells whether they can have its page opened when its date comes.
func (r predictionRights) asksPage(p prediction) bool {
	of := p.Prediction
	return r.runs && r.opens && of.SealedAt.Valid && !of.Past && !of.Outcome.Valid &&
		(p.page == nil || time.Since(p.page.ReadAt.Time) > time.Hour) // the worker reads no page twice within the hour
}

func (r predictionRights) settles(p prediction) bool {
	return r.runs && p.Prediction.Outcome.Valid && !p.Prediction.SettledAt.Valid && !time.Now().Before(p.contestableUntil(r.user))
}

func dateOf(d pgtype.Date) *openapi_types.Date {
	if !d.Valid {
		return nil
	}
	return &openapi_types.Date{Time: d.Time}
}

func (p prediction) view(may predictionRights) (api.Prediction, error) {
	of := p.Prediction
	out := api.Prediction{Id: of.ID, Past: of.Past, Measure: of.Measure, Unit: of.Unit, Margin: of.Margin, Start: pg.StrPtr(of.Start), Url: pg.StrPtr(of.Url), BackupUrl: pg.StrPtr(of.BackupUrl),
		Due: *dateOf(of.Due), VoidIf: of.VoidIf, Author: shownHandle(p.Handle), Model: pg.StrPtr(of.Model), CreatedAt: ts(of.CreatedAt), SealedAt: pg.TimePtr(of.SealedAt),
		Needs: []api.PredictionNeed{}, Separates: p.separates(), Forecasts: []api.Forecast{}, Objections: []api.PredictionObjection{},
		CanChange: may.changes(p), CanForecast: may.writes && !of.SealedAt.Valid, CanObject: may.objects(p), CanSeal: may.on && may.runs && !of.SealedAt.Valid,
		CanRead: may.reads(p), CanSettle: may.settles(p),
		OpensPage: of.OpenFor.Valid && !of.OpenedAt.Valid, CanOpenPage: may.asksPage(p)}
	if r := p.page; r != nil {
		out.Page = &api.PredictionPage{ReadAt: ts(r.ReadAt), Url: r.Url, Passage: pg.StrPtr(r.Passage)}
		if r.Trouble.Valid {
			trouble := api.PredictionPageTrouble(r.Trouble.String)
			out.Page.Trouble = &trouble
		}
	}
	if !of.SealedAt.Valid {
		out.Needs = p.needs()
	}
	readings := []api.PredictionReading{}
	if of.Outcome.Valid {
		if of.Readings != nil {
			if err := json.Unmarshal(of.Readings, &readings); err != nil {
				return out, err
			}
		}
		until := p.contestableUntil(may.user)
		out.Result = &api.PredictionResult{Outcome: api.PredictionOutcome(of.Outcome.String), Readings: readings, Url: pg.StrPtr(of.ResultUrl), Note: pg.StrPtr(of.ResultNote), Reader: shownHandle(p.Reader.String),
			Model: pg.StrPtr(of.ResultModel), ReadAt: ts(of.ResultAt), ContestableUntil: until, SettledAt: pg.TimePtr(of.SettledAt), SettledWhy: pg.StrPtr(of.SettledWhy), Settler: shownHandle(p.Settler.String)}
	}
	for _, r := range p.forecasts {
		f := r.PredictionForecast
		v := api.Forecast{Id: f.ID, Side: f.Side, Low: floatPtr(f.Low), High: floatPtr(f.High), Why: pg.StrPtr(f.Why), SaidOn: dateOf(f.SaidOn), SaidUrl: pg.StrPtr(f.SaidUrl), Stale: p.stale(f),
			Afterwards: pg.StrPtr(f.Afterwards), Author: shownHandle(r.Handle), Model: pg.StrPtr(f.Model), WrittenAt: ts(f.WrittenAt),
			CanChange: may.on && !of.SealedAt.Valid && (may.runs || f.AuthorID == may.user)}
		if len(readings) > 0 {
			verdict := verdictOf(f.Low, f.High, of.Margin, readings)
			v.Verdict = &verdict
			v.CanExplain = verdict == api.ForecastMissed && of.SettledAt.Valid && may.owns(f.AuthorID, f.Model)
		}
		out.Forecasts = append(out.Forecasts, v)
	}
	for _, r := range p.objections {
		o := r.PredictionObjection
		replied := o.RepliedAt.Valid
		out.Objections = append(out.Objections, api.PredictionObjection{Id: o.ID, ToResult: o.ToResult, Text: o.Text, Author: shownHandle(r.Handle), Model: pg.StrPtr(o.Model), CreatedAt: ts(o.CreatedAt),
			Replied: &replied, Reply: pg.StrPtr(o.Reply), Replier: shownHandle(r.Replier.String), CanReply: !replied && !o.ToResult && may.changes(p)})
	}
	return out, nil
}

func (s *Server) predictionsView(ctx context.Context, d db.Debate) (out api.PredictionsJSONResponse, err error) {
	all, err := predictionsOf(ctx, s.Store.Q, d.ID)
	if err != nil {
		return out, err
	}
	may := s.predictionRights(ctx, d)
	out = api.PredictionsJSONResponse{CanAdd: may.writes && len(all) < maxPredictions, Sides: []string{}, Predictions: []api.Prediction{}}
	for _, p := range all {
		v, err := p.view(may)
		if err != nil {
			return out, err
		}
		out.Predictions = append(out.Predictions, v)
	}
	exchanges, err := s.Store.Q.ListExchanges(ctx, d.ID)
	if err != nil {
		return out, err
	}
	for _, x := range exchanges { // the latest first
		camps, err := campsOf(ctx, s.Store.Q, x.LlmExchange)
		if err != nil {
			return out, err
		}
		for _, c := range camps {
			if c.JoinedAt.Valid {
				out.Sides = append(out.Sides, c.Name)
			}
		}
		if len(out.Sides) > 0 {
			break
		}
	}
	return out, nil
}

func (s *Server) GetPredictions(ctx context.Context, req api.GetPredictionsRequestObject) (api.GetPredictionsResponseObject, error) {
	d, err := s.readableDebate(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	out, err := s.predictionsView(ctx, d)
	return api.GetPredictions200JSONResponse{PredictionsJSONResponse: out}, err
}

// onPredictions does something to the predictions of a debate, for somebody signed in, while nobody else does. `id` is the one that it
// is about, if any.
func (s *Server) onPredictions(ctx context.Context, debate uuid.UUID, id *uuid.UUID, do func(q *db.Queries, p prediction, may predictionRights) error) (out api.PredictionsJSONResponse, err error) {
	if _, err := requireUser(ctx); err != nil {
		return out, err
	}
	d, err := s.readableDebate(ctx, debate)
	if err != nil {
		return out, err
	}
	may := s.predictionRights(ctx, d)
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ArchivedAt.Valid {
			return errDebateArchived()
		}
		if d.ConcludedAt.Valid { // meanwhile, perhaps
			may.on, may.writes = false, false
		}
		all, err := predictionsOf(ctx, q, d.ID)
		if err != nil {
			return err
		}
		if id == nil {
			if err := frozen(d); err != nil {
				return err
			}
			if len(all) >= maxPredictions {
				return errConflict("too_many_predictions", "this debate has as many predictions as it can")
			}
			return do(q, prediction{}, may)
		}
		at := slices.IndexFunc(all, func(p prediction) bool { return p.Prediction.ID == *id })
		if at < 0 {
			return errNotFound("prediction")
		}
		if d.ConcludedAt.Valid && !all[at].Prediction.SealedAt.Valid {
			return errDebateConcluded()
		}
		return do(q, all[at], may)
	})
	if err != nil {
		return out, err
	}
	return s.predictionsView(ctx, d)
}

func errSealed() error {
	return errConflict("sealed", "this prediction is sealed: write another one next to it")
}

func errNotRunner() error {
	return errForbidden("not_runner", "only whoever runs the debate can do that")
}

// pageOf reads the address of a page, if one is given.
func pageOf(given *string) (pgtype.Text, error) {
	if given == nil || strings.TrimSpace(*given) == "" {
		return pgtype.Text{}, nil
	}
	if !pageURL(strings.TrimSpace(*given)) {
		return pgtype.Text{}, errBadRequest("not_a_page", "give the address of a public page, with https://")
	}
	return pg.Text(strings.TrimSpace(*given)), nil
}

// enough tells whether a text says something once its spaces are gone.
func enough(text string) bool { return len([]rune(strings.TrimSpace(text))) >= 3 }

func trimmedText(text *string) pgtype.Text {
	if text == nil {
		return pgtype.Text{}
	}
	return pg.Text(strings.TrimSpace(*text))
}

func newPrediction(b api.NewPrediction) (p db.AddPredictionParams, err error) {
	p = db.AddPredictionParams{Past: b.Past, Measure: strings.TrimSpace(b.Measure), Unit: strings.TrimSpace(b.Unit), Margin: b.Margin, Start: trimmedText(b.Start),
		Due: pgtype.Date{Time: b.Due.Time, Valid: true}, VoidIf: strings.TrimSpace(b.VoidIf)}
	if !enough(p.Measure) || !enough(p.VoidIf) {
		return p, errBadRequest("text_required", "say what is measured, and what would make the prediction pointless")
	}
	if p.Url, err = pageOf(b.Url); err != nil {
		return p, err
	}
	if p.BackupUrl, err = pageOf(b.BackupUrl); err != nil {
		return p, err
	}
	if b.Past == b.Due.Time.After(today()) {
		return p, errBadRequest("wrong_date", "the date of a prediction is to come, unless it is about the past")
	}
	return p, nil
}

func (s *Server) AddPrediction(ctx context.Context, req api.AddPredictionRequestObject) (api.AddPredictionResponseObject, error) {
	p, err := newPrediction(*req.Body)
	if err != nil {
		return nil, err
	}
	out, err := s.onPredictions(ctx, req.DebateId, nil, func(q *db.Queries, _ prediction, may predictionRights) error {
		if !may.writes {
			return errModelsOnly()
		}
		p.ID, p.DebateID, p.AuthorID = uuid.New(), req.DebateId, may.user
		return q.AddPrediction(ctx, p)
	})
	return api.AddPrediction200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) ChangePrediction(ctx context.Context, req api.ChangePredictionRequestObject) (api.ChangePredictionResponseObject, error) {
	v, err := newPrediction(*req.Body)
	if err != nil {
		return nil, err
	}
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		switch {
		case p.Prediction.SealedAt.Valid:
			return errSealed()
		case !may.changes(p):
			return errForbidden("not_your_prediction", "only who wrote this prediction, or runs the debate, can change it")
		case p.Prediction.Past != v.Past:
			return errBadRequest("other_kind", "a prediction about the past stays one: write another one")
		}
		if err := q.ChangePrediction(ctx, db.ChangePredictionParams{ID: p.Prediction.ID, Measure: v.Measure, Unit: v.Unit, Margin: v.Margin, Start: v.Start, Url: v.Url, BackupUrl: v.BackupUrl, Due: v.Due, VoidIf: v.VoidIf}); err != nil {
			return err
		}
		return q.KeepForecasts(ctx, db.KeepForecastsParams{PredictionID: p.Prediction.ID, AuthorID: may.user})
	})
	return api.ChangePrediction200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) DeletePrediction(ctx context.Context, req api.DeletePredictionRequestObject) (api.DeletePredictionResponseObject, error) {
	_, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		if p.Prediction.SealedAt.Valid {
			return errSealed()
		}
		if !may.changes(p) {
			return errForbidden("not_your_prediction", "only who wrote this prediction, or runs the debate, can take it away")
		}
		return q.DeletePrediction(ctx, p.Prediction.ID)
	})
	return api.DeletePrediction204Response{}, err
}

func (s *Server) SetForecast(ctx context.Context, req api.SetForecastRequestObject) (api.SetForecastResponseObject, error) {
	b := req.Body
	f := db.SetForecastParams{ID: uuid.New(), PredictionID: req.PredictionId, DebateID: req.DebateId, Side: strings.Join(strings.Fields(b.Side), " "), Low: pg.Float(b.Low), High: pg.Float(b.High), Why: trimmedText(&b.Why)}
	var err error
	if f.SaidUrl, err = pageOf(b.SaidUrl); err != nil {
		return nil, err
	}
	if err := wrongForecast(f); err != nil {
		return nil, err
	}
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		if p.Prediction.SealedAt.Valid {
			return errSealed()
		}
		if !may.writes {
			return errModelsOnly()
		}
		if p.Prediction.Past {
			if b.SaidOn == nil || !f.SaidUrl.Valid || !b.SaidOn.Time.Before(p.Prediction.Due.Time) {
				return errBadRequest("not_dated", "say when this was published, before the date of the figure, and on which page")
			}
			f.SaidOn = pgtype.Date{Time: b.SaidOn.Time, Valid: true}
		} else {
			f.SaidUrl = pgtype.Text{}
		}
		at := slices.IndexFunc(p.forecasts, func(o db.ListForecastsRow) bool { return strings.EqualFold(o.PredictionForecast.Side, f.Side) })
		if at < 0 && len(p.forecasts) >= maxForecasts {
			return errConflict("too_many_forecasts", "this prediction has as many forecasts as it can")
		}
		if at >= 0 && !may.owns(p.forecasts[at].PredictionForecast.AuthorID, p.forecasts[at].PredictionForecast.Model) {
			return errConflict("side_taken", "somebody else forecast this for that side")
		}
		f.AuthorID = may.user
		return q.SetForecast(ctx, f)
	})
	return api.SetForecast200JSONResponse{PredictionsJSONResponse: out}, err
}

func (p prediction) forecast(id uuid.UUID) (f db.PredictionForecast, err error) {
	at := slices.IndexFunc(p.forecasts, func(r db.ListForecastsRow) bool { return r.PredictionForecast.ID == id })
	if at < 0 {
		return f, errNotFound("forecast")
	}
	return p.forecasts[at].PredictionForecast, nil
}

func (s *Server) DeleteForecast(ctx context.Context, req api.DeleteForecastRequestObject) (api.DeleteForecastResponseObject, error) {
	_, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		f, err := p.forecast(req.ForecastId)
		if err != nil {
			return err
		}
		if p.Prediction.SealedAt.Valid {
			return errSealed()
		}
		if !may.runs && f.AuthorID != may.user {
			return errForbidden("not_your_prediction", "only who wrote this forecast, or runs the debate, can take it away")
		}
		return q.DeleteForecast(ctx, f.ID)
	})
	return api.DeleteForecast204Response{}, err
}

func (s *Server) ExplainForecast(ctx context.Context, req api.ExplainForecastRequestObject) (api.ExplainForecastResponseObject, error) {
	if !enough(req.Body.Text) {
		return nil, errBadRequest("text_required", "say what you make of it")
	}
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		f, err := p.forecast(req.ForecastId)
		if err != nil {
			return err
		}
		v, err := p.view(may)
		if err != nil {
			return err
		}
		if at := slices.IndexFunc(v.Forecasts, func(o api.Forecast) bool { return o.Id == f.ID }); !v.Forecasts[at].CanExplain {
			return errForbidden("nothing_to_explain", "whoever wrote a forecast says what they make of it, once it is settled that it missed")
		}
		return q.ExplainForecast(ctx, db.ExplainForecastParams{ID: f.ID, Afterwards: trimmedText(&req.Body.Text)})
	})
	return api.ExplainForecast200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) ObjectToPrediction(ctx context.Context, req api.ObjectToPredictionRequestObject) (api.ObjectToPredictionResponseObject, error) {
	if !enough(req.Body.Text) {
		return nil, errBadRequest("text_required", "say what is wrong")
	}
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		if !may.objects(p) {
			return errConflict("cannot_object", "one objects to a measure before it is sealed, or to a figure before it is settled")
		}
		return q.ObjectToPrediction(ctx, db.ObjectToPredictionParams{ID: uuid.New(), PredictionID: p.Prediction.ID, DebateID: req.DebateId, ToResult: p.Prediction.SealedAt.Valid, Text: strings.TrimSpace(req.Body.Text), AuthorID: may.user})
	})
	return api.ObjectToPrediction200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) ReplyToPredictionObjection(ctx context.Context, req api.ReplyToPredictionObjectionRequestObject) (api.ReplyToPredictionObjectionResponseObject, error) {
	if !enough(req.Body.Text) {
		return nil, errBadRequest("text_required", "say what you make of it")
	}
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		at := slices.IndexFunc(p.objections, func(r db.ListPredictionObjectionsRow) bool { return r.PredictionObjection.ID == req.ObjectionId })
		if at < 0 {
			return errNotFound("objection")
		}
		o := p.objections[at].PredictionObjection
		if o.ToResult {
			return errConflict("settled_instead", "what is held against a figure is answered by whoever settles it")
		}
		if o.RepliedAt.Valid {
			return errConflict("answered", "this objection was answered already")
		}
		if !may.changes(p) {
			return errForbidden("not_your_prediction", "whoever wrote the prediction answers")
		}
		return q.ReplyToPredictionObjection(ctx, db.ReplyToPredictionObjectionParams{ID: o.ID, Reply: trimmedText(&req.Body.Text), RepliedBy: pg.UUID(may.user)})
	})
	return api.ReplyToPredictionObjection200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) SealPrediction(ctx context.Context, req api.SealPredictionRequestObject) (api.SealPredictionResponseObject, error) {
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		if p.Prediction.SealedAt.Valid {
			return errSealed()
		}
		if !may.runs {
			return errNotRunner()
		}
		if needs := p.needs(); len(needs) > 0 {
			return errConflict("not_ready", "something is missing: "+string(needs[0]))
		}
		return q.SealPrediction(ctx, p.Prediction.ID)
	})
	return api.SealPrediction200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) OpenPredictionPage(ctx context.Context, req api.OpenPredictionPageRequestObject) (api.OpenPredictionPageResponseObject, error) {
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		of := db.OpenPredictionPageParams{ID: p.Prediction.ID}
		switch {
		case !may.runs:
			return errNotRunner()
		case !req.Body.On:
			return q.OpenPredictionPage(ctx, of)
		case s.Pages == nil:
			return errPagesOff()
		case !may.opens:
			return errPrivatePages()
		case !may.asksPage(p):
			return errConflict("nothing_awaited", "a page is opened for a prediction that is sealed, to come, and whose figure nobody gave")
		}
		of.OpenFor = pg.UUID(may.user)
		return q.OpenPredictionPage(ctx, of)
	})
	return api.OpenPredictionPage200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) SetPredictionResult(ctx context.Context, req api.SetPredictionResultRequestObject) (api.SetPredictionResultResponseObject, error) {
	b := req.Body
	r := db.SetPredictionResultParams{ID: req.PredictionId, Outcome: pg.Text(string(b.Outcome)), ResultNote: trimmedText(b.Note)}
	var err error
	if r.ResultUrl, err = pageOf(b.Url); err != nil {
		return nil, err
	}
	readings := []api.PredictionReading{}
	if b.Readings != nil {
		readings = append(readings, *b.Readings...)
	}
	switch read := b.Outcome == api.FigureRead; {
	case read != (len(readings) > 0):
		return nil, errBadRequest("figure_required", "give a figure when it was read, and none otherwise")
	case read && !r.ResultUrl.Valid:
		return nil, errBadRequest("source_needed", "give the page where the figure was read")
	case !read && !enough(r.ResultNote.String):
		return nil, errBadRequest("text_required", "say what happened")
	case read:
		if r.Readings, err = json.Marshal(readings); err != nil {
			return nil, err
		}
	}
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		if !may.reads(p) {
			switch of := p.Prediction; {
			case !may.wrote:
				return errModelsOnly()
			case !of.SealedAt.Valid || of.Due.Time.After(today()):
				return errConflict("too_early", "a figure is read once the prediction is sealed and its date has come")
			case of.SettledAt.Valid:
				return errConflict("settled", "this prediction is settled")
			}
			return errConflict("already_read", "somebody read the figure already: contest it if it is wrong")
		}
		r.ResultBy = pg.UUID(may.user)
		return q.SetPredictionResult(ctx, r)
	})
	return api.SetPredictionResult200JSONResponse{PredictionsJSONResponse: out}, err
}

func (s *Server) SettlePrediction(ctx context.Context, req api.SettlePredictionRequestObject) (api.SettlePredictionResponseObject, error) {
	out, err := s.onPredictions(ctx, req.DebateId, &req.PredictionId, func(q *db.Queries, p prediction, may predictionRights) error {
		why := trimmedText(req.Body.Why)
		switch of := p.Prediction; {
		case !may.runs:
			return errNotRunner()
		case !of.Outcome.Valid:
			return errConflict("too_early", "nobody read the figure yet")
		case of.SettledAt.Valid:
			return errConflict("settled", "this prediction is settled")
		case !may.settles(p):
			return errConflict("still_contestable", "the others can still contest the figure")
		case p.contested() && !enough(why.String):
			return errBadRequest("text_required", "say why, since somebody contests the figure")
		}
		return q.SettlePrediction(ctx, db.SettlePredictionParams{ID: p.Prediction.ID, SettledBy: pg.UUID(may.user), SettledWhy: why})
	})
	return api.SettlePrediction200JSONResponse{PredictionsJSONResponse: out}, err
}
