# HTTP API

The contract is [`api/openapi.yaml`](../../api/openapi.yaml). `oapi-codegen` turns it into
`backend/internal/apigen` (do not edit); `internal/httpapi` implements that interface.

## Request path

`internal/httpapi/server.go` wires, under `/api/v1`: language → authentication → CSRF →
rate limiting → object access → OpenAPI validation → idempotency → handler.
The event streams and login routes are mounted before OpenAPI validation, as they are not
part of the JSON contract. `/healthz`, `/readyz` and `/metrics` sit outside `/api/v1`.

## Where to look

| File | Content |
|---|---|
| `handlers_debates.go`, `handlers_statements.go`, `handlers_arguments.go` | Core graph: debates, statements, inferences, conflicts, questions |
| `handlers_answers.go` | Possible answers of a debate, claims linked to them, answers read in a question |
| `handlers_suggestions.go`, `handlers_breakdown.go` | What was read in a post, and publishing it |
| `handlers_discovery.go` | Search, discovery, what-if, profiles, signals |
| `handlers_groups.go`, `handlers_moderation.go`, `handlers_interop.go` | Groups, moderation, export/import |
| `auth.go`, `auth_routes.go`, `../auth/oidc.go` | Identity, see [AUTH.md](../AUTH.md) |
| `access.go` | Visibility of private debates |
| `policy.go` | Who may review (`ELENCHI_REVIEW_POLICY`) |
| `errors.go`, `idempotency.go` | Error format, safe retries |

## Watch for

- An object in a private debate answers `404`, never `403`, so its existence does not leak.
- Authors never review their own proposals. Giving a premise its own type is not a review: it
  changes how the premise is read, not what is computed, so the author of the argument may
  do it like the reviewers.
- `ELENCHI_AUTH_MODE=dev` trusts a request header: local use only.
- The rate limiter is in memory, so it only works with a single API process.

## Adding an endpoint

Edit `openapi.yaml`, run `make generate`, implement the new method in `httpapi`, then add
the call to `frontend/src/lib/api.ts`. If the path addresses an object by id, check that
`access.go` covers it.
