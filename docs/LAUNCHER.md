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
| Worker | compiles if the code changed, applies migrations, runs `backend/bin/worker.exe` | *Recompiler* |
| Frontend | `npm install` if the lock file changed, then Vite on :5173 | *Réinstaller*: `npm install`; code changes need nothing, Vite reloads them |
| Connector | runs `scripts/connector.py`, which starts the agents of the debates that you launch from the site, with your Claude subscription. The first time, a page opens to link it to your account | |
| Keycloak | `docker compose up keycloak`; shown only with `ELENCHI_AUTH_MODE=oidc` and an issuer on port 8081 | |

Good to know:

- Migrations need no separate step: each start, restart or rebuild of the API or the worker
  first applies the ones the database does not have yet. *Relancer* does not compile, so
  migrations added since the last build come with *Recompiler*.
- The site says when the API that answers it is older (by its last migration) and has to be rebuilt.
- *Relancer* restarts without compiling: use it after editing `.env`. An orange note says
  when the code or `.env` is newer than what is running.
- When a build or a migration fails, the version already running is left alone.
- A part started elsewhere (GoLand, a terminal) shows a blue dot; the launcher never stops it.
  The worker has no port, so one started elsewhere cannot be detected.
- *Tout démarrer* also opens the connector once it is linked. It spends nothing until a debate is started from
  the site. Closing it during an exchange interrupts that one, which the page of the debate can resume.
- Closing the window stops the frontend, API, worker and connector, and asks about the database. Docker Desktop stays open.

## Rebuilding from a command

`python scripts/rebuild.py api worker connector` (or only some of them) does what *Recompiler* does, or *Relancer* for the connector, through
the open launcher, and prints the log. It is there for Claude, when it works on this machine: the
window shows that Claude asked, and when.

- It refuses while agents debate (`scripts/agents.py`), before compiling and again before swapping.
- It does not restart the connector while a debate waits for a person who holds a side either: that debate
  goes on there as soon as they have written. *Relancer*, in the window, always works.
- It only rebuilds a part that runs in the launcher, or that failed there. It never starts one that
  was stopped, and never touches one started elsewhere.
- The launcher listens on `127.0.0.1` only, with a key that changes each time it opens, kept in
  `logs/launcher.json` (ignored by Git).
