package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	api "elenchi/internal/apigen"
	"elenchi/internal/auth"
	"elenchi/internal/db"
	"elenchi/internal/pg"
)

// A connector is a program that stays open on the computer of a person (scripts/connector.py) and runs the
// exchanges that they start from the site, with their own subscription. It is the connector that calls: it asks
// what to run, and all it ever gets is an exchange, with a key made for it at that moment. Only who linked it
// can run something there, and what stopped before its end waits until they ask again.

const (
	connectorRoute     = llmRoutes + "connector"
	connectorKeyPrefix = "elc_"
	connectorHold      = 8 * time.Second // less than the API takes to stop
	connectorLook      = time.Second
	maxConnectors      = 10 // per person
)

const connectorCtx ctxKey = 3

func (s *Server) authenticateConnector(w http.ResponseWriter, r *http.Request, next http.Handler) {
	c, err := s.connectorOf(r.Context(), auth.HashToken(bearer(r)))
	if err != nil {
		mapError(s.Log, w, r, err)
		return
	}
	next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), connectorCtx, c)))
}

// connectorOf finds a connector by its key and notes that it is open.
func (s *Server) connectorOf(ctx context.Context, hash string) (db.LlmConnector, error) {
	row, err := s.Store.Q.UseConnector(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LlmConnector{}, &apiError{http.StatusUnauthorized, "connector_not_linked", "this connector is not linked to an account"}
	}
	if err != nil {
		return db.LlmConnector{}, err
	}
	return row.LlmConnector, answersFor(row.AppUser)
}

func currentConnector(ctx context.Context) (db.LlmConnector, bool) {
	c, ok := ctx.Value(connectorCtx).(db.LlmConnector)
	return c, ok
}

func (s *Server) UseConnector(ctx context.Context, req api.UseConnectorRequestObject) (api.UseConnectorResponseObject, error) {
	c, ok := currentConnector(ctx)
	if !ok {
		return nil, errUnauthenticated()
	}
	b := req.Body
	if b.Failed != nil {
		if err := s.Store.Q.HaltRun(ctx, db.HaltRunParams{ID: b.Failed.Exchange, Connector: c.ID, Reason: pg.TextPtr(b.Failed.Reason)}); err != nil {
			return nil, err
		}
	}
	if b.Running != nil {
		if err := s.Store.Q.KeepRun(ctx, db.KeepRunParams{ID: *b.Running, Connector: c.ID}); err != nil {
			return nil, err
		}
	}
	opened := b.Opened != nil && *b.Opened
	if err := s.Store.Q.HaltOtherRuns(ctx, db.HaltOtherRunsParams{Connector: c.ID, Running: pg.UUIDPtr(b.Running), Waiting: opened}); err != nil {
		return nil, err
	}
	out := api.UseConnector200JSONResponse{}
	if opened || b.Running != nil { // the first answer tells it at once that it is linked
		return out, nil
	}
	for until := time.Now().Add(connectorHold); ; {
		x, secret, model, err := s.takeRun(ctx, c)
		if err == nil {
			out.Run = &api.LLMRunOrder{Exchange: x.ID, Model: model, Secret: secret}
			return out, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if time.Now().After(until) {
			return out, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(connectorLook):
		}
		if c, err = s.connectorOf(ctx, c.KeyHash); err != nil { // unlinked meanwhile
			return nil, err
		}
	}
}

// takeRun gives a connector the next exchange that it is asked to run, with a new key.
func (s *Server) takeRun(ctx context.Context, c db.LlmConnector) (x db.LlmExchange, secret, model string, err error) {
	secret = llmKeyPrefix + auth.RandomToken()
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if x, err = q.TakeRun(ctx, c.ID); err != nil {
			return err
		}
		k, err := q.GetLLMKey(ctx, x.KeyID)
		if err != nil {
			return err
		}
		model = k.Model
		return q.RenewLLMKey(ctx, db.RenewLLMKeyParams{ID: x.KeyID, KeyHash: auth.HashToken(secret)})
	})
	return x, secret, model, err
}

func (s *Server) RunExchange(ctx context.Context, req api.RunExchangeRequestObject) (api.RunExchangeResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.unconcluded(ctx, req.DebateId)
	if err != nil {
		return nil, err
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		if d, err = q.LockDebate(ctx, d.ID); err != nil {
			return err
		}
		if d.ConcludedAt.Valid { // meanwhile
			return errDebateConcluded()
		}
		all, err := q.ListExchanges(ctx, d.ID)
		if err != nil {
			return err
		}
		led, err := q.WaitsFor(ctx, req.ExchangeId)
		if err != nil {
			return err
		}
		for _, r := range all {
			x := r.LlmExchange
			switch {
			case x.ID != req.ExchangeId:
				continue
			case r.UserID != u.ID:
				return errForbidden("not_yours", "only whoever started this exchange can run it")
			case x.EndedAt.Valid:
				return errConflict("exchange_over", "this exchange is over")
			case led:
				return errConflict("led", "the larger debate waits for this one, and runs it: run that one")
			case r.ConnectorOpen && x.RunState.String != string(api.RunHalted):
				return errConflict("already_running", "this exchange runs already")
			}
			mine, err := q.ListConnectors(ctx, u.ID)
			if err != nil {
				return err
			}
			if len(mine) == 0 || !mine[0].Open {
				return errConflict("no_connector", "open your connector first")
			}
			if err := q.AskRun(ctx, db.AskRunParams{ID: x.ID, ConnectorID: pg.UUID(mine[0].LlmConnector.ID)}); err != nil {
				return err
			}
			_, err = settleRun(ctx, q, d)
			return err
		}
		return errNotFound("exchange")
	})
	if err != nil {
		return nil, err
	}
	return api.RunExchange204Response{}, nil
}

func (s *Server) ListConnectors(ctx context.Context, _ api.ListConnectorsRequestObject) (api.ListConnectorsResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.Q.ListConnectors(ctx, u.ID)
	out := api.ListConnectors200JSONResponse{}
	for _, r := range rows {
		out = append(out, toConnector(r.LlmConnector, r.Open))
	}
	return out, err
}

func (s *Server) LinkConnector(ctx context.Context, req api.LinkConnectorRequestObject) (api.LinkConnectorResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.Join(strings.Fields(req.Body.Name), " ")
	if name == "" {
		return nil, errBadRequest("name_required", "name the computer")
	}
	rows, err := s.Store.Q.ListConnectors(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) >= maxConnectors {
		return nil, errConflict("too_many_connectors", "unlink a connector first")
	}
	c, err := s.Store.Q.LinkConnector(ctx, db.LinkConnectorParams{ID: uuid.New(), UserID: u.ID, Name: name, KeyHash: req.Body.KeyHash})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errConflict("connector_taken", "this connector cannot be linked: open it again")
	}
	if err != nil {
		return nil, err
	}
	return api.LinkConnector201JSONResponse(toConnector(c, false)), nil
}

func (s *Server) UnlinkConnector(ctx context.Context, req api.UnlinkConnectorRequestObject) (api.UnlinkConnectorResponseObject, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	err = s.Store.InTx(ctx, func(q *db.Queries) error {
		n, err := q.UnlinkConnector(ctx, db.UnlinkConnectorParams{ID: req.ConnectorId, UserID: u.ID})
		if err == nil && n == 0 {
			err = errNotFound("connector")
		}
		if err != nil {
			return err
		}
		if err := q.LockOutConnector(ctx, req.ConnectorId); err != nil {
			return err
		}
		if err := q.HaltPausedRuns(ctx, req.ConnectorId); err != nil {
			return err
		}
		return q.HaltOtherRuns(ctx, db.HaltOtherRunsParams{Connector: req.ConnectorId, Waiting: true})
	})
	if err != nil {
		return nil, err
	}
	return api.UnlinkConnector204Response{}, nil
}

// setRun tells who started an exchange that is not over where it runs, and whether they can ask for it.
func setRun(v *api.LLMExchange, r db.ListExchangesRow) {
	state := api.LLMRunState(r.LlmExchange.RunState.String)
	free := !r.ConnectorOpen || state == api.RunHalted
	v.CanRun = &free
	if state != "" {
		v.Run = &api.LLMRun{Connector: r.Connector.String, Open: r.ConnectorOpen, Reason: pg.StrPtr(r.LlmExchange.Halted), State: state}
	}
}

func toConnector(c db.LlmConnector, open bool) api.LLMConnector {
	return api.LLMConnector{Id: c.ID, Name: c.Name, Open: open, CreatedAt: ts(c.CreatedAt), LastSeenAt: pg.TimePtr(c.LastSeenAt)}
}
