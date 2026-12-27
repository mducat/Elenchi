package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// apiError is a structured error with a stable code and no internal details (§12.1).
type apiError struct {
	Status  int
	Code    string
	Message string
}

// itemError is one about some of several things that were sent together.
type itemError struct {
	*apiError
	item int // from 0
}

func (e *itemError) Unwrap() error { return e.apiError }

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

func errBadRequest(code, msg string) error { return &apiError{http.StatusBadRequest, code, msg} }
func errNotFound(what string) error {
	return &apiError{http.StatusNotFound, "not_found", what + " not found"}
}
func errForbidden(code, msg string) error { return &apiError{http.StatusForbidden, code, msg} }
func errConflict(code, msg string) error  { return &apiError{http.StatusConflict, code, msg} }
func errUnprocessable(code, msg string) error {
	return &apiError{http.StatusUnprocessableEntity, code, msg}
}
func errUnauthenticated() error {
	return &apiError{http.StatusUnauthorized, "unauthenticated", "sign in to perform this action"}
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": msg})
}

// mapError converts handler errors to HTTP responses without leaking internals.
func mapError(log *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	var ae *apiError
	var pe *pgconn.PgError
	var ie *itemError
	switch {
	case errors.As(err, &ie):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(ie.Status)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": ie.Code, "message": ie.Message, "item": ie.item})
	case errors.As(err, &ae):
		writeError(w, ae.Status, ae.Code, ae.Message)
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.As(err, &pe) && pe.Code == "23505":
		writeError(w, http.StatusConflict, "already_exists", "resource already exists")
	case errors.As(err, &pe) && pe.Code == "23503":
		writeError(w, http.StatusUnprocessableEntity, "invalid_reference", "a referenced resource does not exist")
	case errors.As(err, &pe) && (pe.Code == "23514" || pe.Code == "22P02"):
		writeError(w, http.StatusUnprocessableEntity, "constraint_violation", "the request violates a data constraint")
	case errors.As(err, &pe) && (pe.Code == "42703" || pe.Code == "42P01"): // undefined column / table
		log.Error("database schema out of date", "err", err, "path", r.URL.Path)
		writeError(w, http.StatusInternalServerError, "schema_out_of_date", "the database is missing migrations: run Migrate and restart the API")
	case errors.Is(err, r.Context().Err()) && r.Context().Err() != nil:
		writeError(w, 499, "cancelled", "request cancelled")
	default:
		log.Error("unhandled error", "err", err, "path", r.URL.Path, "request_id", r.Header.Get("X-Request-Id"))
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}
