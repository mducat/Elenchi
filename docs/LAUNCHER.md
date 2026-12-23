# Launcher (Windows)

Double-click `Elenchi.cmd` at the repository root. A window starts, stops, restarts and
rebuilds everything a development machine needs. It uses only Python's standard library
(`scripts/launcher.pyw`) and needs the tools of the [quick start](../README.md#quick-start):
Docker Desktop, Go, Node and Python 3.9+. Go does not have to be on `PATH`: SDKs downloaded
by GoLand (`~/gosdk`, `~/sdk`) are found too.

| Part | Start | Rebuild button |
|---|---|---|
| Postgres | opens Docker Desktop if needed, then `docker compose up db` | *Reconstruire*: rebuilds the image, keeps the data |
| API | compiles if the code changed, applies migrations, runs `backend/bin/api.exe` | *Recompiler*: compiles, migrates, then swaps the running version |
| Worker | compiles if the code changed, runs `backend/bin/worker.exe` | *Recompiler* |
| Frontend | `npm install` if the lock file changed, then Vite on :5173 | *Réinstaller*: `npm install`; code changes need nothing, Vite reloads them |
| Ollama | `ollama serve`; shown only with `ELENCHI_LLM_PROVIDER=local` | |
| Keycloak | `docker compose up keycloak`; shown only with `ELENCHI_AUTH_MODE=oidc` and an issuer on port 8081 | |

Good to know:

- *Relancer* restarts without compiling: use it after editing `.env`. An orange note says
  when the code or `.env` is newer than what is running.
- When a build or a migration fails, the version already running is left alone.
- A part started elsewhere (GoLand, a terminal) shows a blue dot; the launcher never stops it.
  The worker has no port, so one started elsewhere cannot be detected.
- Closing the window stops the frontend, API, worker and the Ollama it started, and asks
  about the database. Docker Desktop stays open.
