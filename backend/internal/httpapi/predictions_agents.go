package httpapi

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	api "elenchi/internal/apigen"
	"elenchi/internal/db"
	"elenchi/internal/i18n"
	"elenchi/internal/pg"
)

// The agents of an exchange write predictions within the turns that they have anyway: no turn is added for that. The moderator
// names one figure on which the sides expect different things, if there is one, then each side says in its next turn what it
// expects. It is not sealed: a person looks at it first.

// withPrediction tells the agent whose turn it is what it can do about it: name a figure, or say what its side expects.
func (s *Server) withPrediction(ctx context.Context, d db.Debate, x db.LlmExchange, v *api.LLMExchange) error {
	n := v.Next
	if n == nil || n.Person || n.Last || n.Phase != api.PhaseArgue || v.Aside != nil || x.UpdatesAfter.Valid || d.ParentID.Valid || d.ConcludedAt.Valid || len(v.Turns) == 0 {
		return nil
	}
	all, err := predictionsOf(ctx, s.Store.Q, d.ID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(all, func(p prediction) bool {
		return p.Prediction.Model.Valid && p.Prediction.CreatedAt.Time.After(x.CreatedAt.Time)
	})
	if n.Role == api.RoleModerator {
		sides := 2
		if x.Camps {
			sides = 0
			for _, c := range v.Camps {
				if c.Joined {
					sides++
				}
			}
		}
		// Once the sides only have their last word, those that nobody waits for do not speak any more.
		may := at < 0 && len(all) < maxPredictions && !x.ClosedBy.Valid && v.MaxTurns-n.Number > 2*sides
		v.MayPredict = &may
		return nil
	}
	if at < 0 || all[at].Prediction.SealedAt.Valid || len(all[at].forecasts) >= maxForecasts {
		return nil
	}
	p, side := all[at], sideNamed(d, *n)
	if slices.ContainsFunc(p.forecasts, func(f db.ListForecastsRow) bool {
		return strings.EqualFold(f.PredictionForecast.Side, side) && !(p.stale(f.PredictionForecast) && f.PredictionForecast.Model.Valid)
	}) {
		return nil
	}
	seen, err := p.view(predictionRights{})
	v.Prediction = &seen
	return err
}

// sideNamed is how the page of the predictions calls the side whose turn it is.
func sideNamed(d db.Debate, n api.LLMNextTurn) string {
	if n.Camp != nil {
		return *n.Camp
	}
	name := i18n.Words{i18n.EN: "Against", i18n.FR: "Contre", i18n.ES: "En contra", i18n.DE: "Dagegen", i18n.IT: "Contro", i18n.PT: "Contra"}
	if n.Role == api.RoleFor {
		name = i18n.Words{i18n.EN: "For", i18n.FR: "Pour", i18n.ES: "A favor", i18n.DE: "Dafür", i18n.IT: "A favore", i18n.PT: "A favor"}
	}
	return name.In(i18n.Parse(d.Language))
}

// predictInTurn keeps what an agent says of a prediction as it ends its turn. `x` tells what it could.
func predictInTurn(ctx context.Context, q *db.Queries, d db.Debate, key db.LlmKey, x api.LLMExchange, b api.EndTurnJSONRequestBody) error {
	model := pg.Text(key.Model)
	if b.Prediction != nil && x.MayPredict != nil && *x.MayPredict {
		p, err := newPrediction(*b.Prediction)
		if err != nil {
			return err
		}
		if p.Past {
			return errBadRequest("wrong_date", "the date of a prediction is to come")
		}
		p.ID, p.DebateID, p.AuthorID, p.Model = uuid.New(), d.ID, key.UserID, model
		return q.AddPrediction(ctx, p)
	}
	if b.Forecast != nil && x.Prediction != nil {
		f := db.SetForecastParams{ID: uuid.New(), PredictionID: x.Prediction.Id, DebateID: d.ID, Side: sideNamed(d, *x.Next), Low: pg.Float(b.Forecast.Low), High: pg.Float(b.Forecast.High),
			Why: trimmedText(&b.Forecast.Why), SaidUrl: pgtype.Text{}, AuthorID: key.UserID, Model: model}
		if err := wrongForecast(f); err != nil {
			return err
		}
		all, err := predictionsOf(ctx, q, d.ID)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(all, func(p prediction) bool { return p.Prediction.ID == f.PredictionID && !p.Prediction.SealedAt.Valid })
		if at < 0 || slices.ContainsFunc(all[at].forecasts, func(o db.ListForecastsRow) bool {
			return strings.EqualFold(o.PredictionForecast.Side, f.Side) && !o.PredictionForecast.Model.Valid
		}) {
			return nil // a person sealed it, took it away or spoke for this side meanwhile
		}
		return q.SetForecast(ctx, f)
	}
	return nil
}
