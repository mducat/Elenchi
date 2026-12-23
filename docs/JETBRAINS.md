# Working on Elenchi in GoLand and WebStorm

Open the **repository root** (`D:\dev\Elenchi`) in either IDE. Shared run
configurations live in `.run/` and appear automatically in the run widget
(top-right). GoLand shows all of them (it bundles JavaScript support); WebStorm
shows the frontend, database and demo ones.

## One-time setup

| What | Where |
|---|---|
| Go SDK 1.24+ | GoLand → Settings → Go → GOROOT |
| Go modules | GoLand → Settings → Go → Go Modules → *Enable Go modules integration*. The root `go.work` points at `backend/`, so the IDE resolves `elenchi/...` imports from the root. When GoLand offers **Sync dependencies** / `go mod tidy`, accept — this completes `go.sum` (commit it). |
| Node 20+ | Settings → Languages & Frameworks → Node.js → Node interpreter (run configs use the *project* interpreter) |
| TypeScript | Settings → Languages & Frameworks → TypeScript → use `frontend/node_modules/typescript` (after *npm install*) |
| Svelte | WebStorm/GoLand: install the **Svelte** plugin (Settings → Plugins → Marketplace) |
| Docker | Install Docker Desktop, then Settings → Build, Execution, Deployment → Docker → add a connection named **Docker** (the default name; the database run configuration refers to it) |
| `.env` | Copy `.env.example` to `.env` at the root. The Go binaries load it themselves (from their working directory or any parent), so run configurations need no environment variables. Real environment variables override it. |
| Formatting | GoLand → Settings → Tools → Actions on Save → *Reformat code* + *Optimize imports* (gofmt/goimports). For TS/Svelte, *Run Prettier* is optional. |

## Run configurations (`.run/`)

| Configuration | IDE | Does |
|---|---|---|
| **Database (docker compose)** | both | `docker compose up db` — PostgreSQL 16 + AGE + pgvector on host port **5433** |
| **Migrate** | GoLand | applies `backend/db/migrations` from the IDE (safe to re-run) |
| **Migrate (docker compose)** | both | same, but inside the compose network (`db:5432`): independent of host ports and of a local Go toolchain |
| **API** / **Worker** | GoLand | the two backend processes (debuggable: use the bug icon) |
| **Backend (API + Worker)** | GoLand | both at once |
| **API (OIDC login)** | GoLand | the API with real sign-in against the local Keycloak (see `docs/AUTH.md`) |
| **Keycloak (docker compose)** | both | local identity provider on :8081 with test users martin / dubois / leroy |
| **Worker (local LLM)** | GoLand | the worker with `ELENCHI_LLM_PROVIDER=local` (Ollama by default, see `docs/LOCAL_LLM.md`) |
| **Go tests** | GoLand | `go test ./...` in `backend/` |
| **npm install** | both | installs frontend dependencies |
| **Frontend dev server** | both | Vite on http://localhost:5173, proxying `/api` to :8080 |
| **Frontend in browser (debug)** | both | opens the app with the JavaScript debugger attached (start the dev server first) |
| **Frontend check** / **Frontend build** | both | `svelte-check` / production build |
| **Everything (API + Worker + Frontend)** | GoLand | the full app in one click |
| **Demo - Swedish journey** | both | runs `scripts/demo_swedish.py` against the running API (needs Python on PATH) |

First run, in order: *Database* → *Migrate* → *npm install* → *Everything*
(or *Backend* in GoLand plus *Frontend dev server* in WebStorm). Then open
http://localhost:5173 and choose a handle in the header bar.

If a Go configuration shows a red cross saying the module `Elenchi` is unknown,
open it (*Edit Configurations…*) and pick your project's module in the **Module**
field — the IDE names it after the folder you opened.

## Database tool window

Database → **+** → Data Source → PostgreSQL: host `127.0.0.1`, port `5433`,
database `elenchi`, user `elenchi`, password `elenchi`. Useful tables to browse:
`statement`, `inference`, `conflict`, `critical_question`, `suggestion`, `job`,
`domain_event` (append-only: deletes are rejected by a trigger).

## HTTP Client

`api/requests.http` walks through the API (create a debate, post a contribution,
review a proposal, attach a source, compute an evaluation). Choose the **dev**
environment (from `api/http-client.env.json`) and run the requests top to bottom —
each one stores the ids the next ones need. The OpenAPI contract
`api/openapi.yaml` is also browsable in the IDE's OpenAPI preview.

## Troubleshooting

**`failed SASL auth … password authentication failed for user "elenchi"`** (possibly
in French: *authentification par mot de passe échouée*) means another PostgreSQL
answered — typically one installed natively on Windows on port 5432. The compose
database is therefore published on **5433**, and the default `DATABASE_URL` uses
`127.0.0.1:5433`. If you still see the error:

1. Re-run **Database (docker compose)** so the container is recreated with the new port.
2. Check what listens: `netstat -ano | findstr :5433` (PowerShell) — the PID should be
   Docker's (`com.docker.backend` / `wslrelay`).
3. Make sure `.env` does not set an old `DATABASE_URL` with port 5432.
4. If the volume was first created with other credentials, reset it (this deletes the
   local database): `docker compose down -v`, then start the database again.

To use another port, set `ELENCHI_DB_PORT` and the matching `DATABASE_URL` in `.env`.

**Migrate (docker compose)** reuses the backend image; if you added a migration,
rebuild it first (`docker compose build migrate`, or enable *Build: Always* in that
run configuration) since migrations are embedded in the binary.

## Windows notes

- `make` is optional: every Makefile target has a run configuration.
- `.gitattributes` keeps LF line endings in the repository so Go, SQL and shell
  files behave identically on Windows and in Docker.
- Regenerating code (`sqlc`, `oapi-codegen`) works from the GoLand terminal after
  `go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0` and
  `go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.4.1`.
