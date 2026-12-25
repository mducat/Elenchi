package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"elenchi/internal/db"
	"elenchi/internal/pg"
)

const maxBodyBytes = 1 << 20

// idempotency implements replay-safe creation commands (§10.1, App. E #7):
// the first request with a key is executed and its 2xx response stored; replays
// with the same key and body return the stored response; a different body under
// the same key is rejected. It leaves out the routes of models, which nobody is signed in to, and what
// makes a key for them, whose secret must not be stored.
func (s *Server) idempotency(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" || (r.Method != http.MethodPost && r.Method != http.MethodDelete) || isLLMRoute(r) || r.URL.Path == llmKeysRoute || strings.HasSuffix(r.URL.Path, "/exchanges") {
			next.ServeHTTP(w, r)
			return
		}
		u, ok := currentUser(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "idempotency keys require an identity")
			return
		}
		if len(key) > 128 {
			writeError(w, http.StatusBadRequest, "invalid_idempotency_key", "key too long")
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
		if err != nil || len(body) > maxBodyBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body too large")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		h := sha256.Sum256(append([]byte(r.Method+" "+r.URL.Path+"\n"), body...))
		hash := hex.EncodeToString(h[:])
		ctx := r.Context()

		n, err := s.Store.Q.ReserveIdempotencyKey(ctx, db.ReserveIdempotencyKeyParams{
			UserID: u.ID, Key: key, Method: r.Method, Path: r.URL.Path, RequestHash: hash,
		})
		if err != nil {
			mapError(s.Log, w, r, err)
			return
		}
		if n == 0 {
			prev, err := s.Store.Q.GetIdempotencyKey(ctx, db.GetIdempotencyKeyParams{UserID: u.ID, Key: key})
			if errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusConflict, "idempotency_retry", "retry the request")
				return
			} else if err != nil {
				mapError(s.Log, w, r, err)
				return
			}
			switch {
			case prev.RequestHash != hash:
				writeError(w, http.StatusUnprocessableEntity, "idempotency_key_reused", "key was used with a different request")
			case !prev.StatusCode.Valid:
				writeError(w, http.StatusConflict, "request_in_progress", "a request with this key is in progress")
			default:
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Idempotent-Replayed", "true")
				w.WriteHeader(int(prev.StatusCode.Int32))
				_, _ = w.Write(prev.ResponseBody)
			}
			return
		}

		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if rec.status >= 200 && rec.status < 300 {
			if err := s.Store.Q.SaveIdempotencyResponse(ctx, db.SaveIdempotencyResponseParams{
				UserID: u.ID, Key: key, StatusCode: pg.Int4(rec.status), ResponseBody: rec.buf.Bytes(),
			}); err != nil {
				s.Log.Error("save idempotent response", "err", err)
			}
		} else {
			_ = s.Store.Q.ReleaseIdempotencyKey(ctx, db.ReleaseIdempotencyKeyParams{UserID: u.ID, Key: key})
		}
	})
}

type recorder struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.buf.Write(b)
	return r.ResponseWriter.Write(b)
}
