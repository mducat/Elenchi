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
| Connector | runs `scripts/connector.py`, which starts the agents of the debates that you launch from the site, with your Claude subscription or a model added with `python scripts/connector.py --models`. The first time, a page opens to link it to your account | |
| Server | the same Elenchi on a Linux server, over SSH, shown only with `ELENCHI_SERVER` in `.env`: see [SERVER.md](SERVER.md) | *Mettre à jour*: `git pull`, build, migrate, then swap |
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

## From a command

`scripts/launcher_ctl.py` does what the buttons do, through the open launcher, and prints the log. It is there
for Claude, when it works on this machine: the window shows that Claude asked, and when.

```
python scripts/launcher_ctl.py status                        # the state of each part
python scripts/launcher_ctl.py start|stop|restart api web    # db, keycloak, api, worker, web, connector
python scripts/launcher_ctl.py rebuild api worker connector  # also: python scripts/rebuild.py api worker connector
python scripts/launcher_ctl.py restart launcher              # the launcher itself, after its code changed
```

- Everything but `status` is refused while agents debate (`scripts/agents.py`). A rebuild looks again before swapping.
- Restarting the connector or the launcher, and stopping any part, is also refused while a debate waits for a
  person who holds a side: that debate goes on in the connector as soon as they have written. This needs
  an API that answers. The buttons of the window always work.
- `restart` and `rebuild` only concern a part that runs in the launcher, or that failed there. A part started
  elsewhere is never touched. `rebuild` only restarts the connector, which has nothing to compile.
- The launcher listens on `127.0.0.1` only, with a key that changes each time it opens, kept in
  `logs/launcher.json` (ignored by Git). It knows these actions and nothing else.

`restart launcher` opens a second launcher with the code as it is now, hidden, and changes nothing until its window
is ready. The first one then stops its parts, except the containers, and closes; the second starts the same parts
again, without compiling, and shows up in the same place. Its log starts empty. If the new code does not open,
nothing has changed. If it fails after that, the first launcher starts its parts again and says why. If the
first one disappears halfway, the second takes over.
