# On a server, from the launcher

The [launcher](LAUNCHER.md) can also install, update, start and stop Elenchi on a Linux server, over SSH. The
*Serveur* row appears once `.env`, on the PC, says where it is:

```
ELENCHI_SERVER=elenchi@my-server      # or a name of your .ssh/config
# ELENCHI_SERVER_DIR=elenchi          # folder on the server, from the home of that account
# ELENCHI_SERVER_PORT=5174            # port of the site, on the server and at your end of the tunnel
```

| Button | On the server |
|---|---|
| *Démarrer* | the first time `git clone`, then `git pull`; builds, applies migrations, starts. If Elenchi already runs there, it only joins it |
| *Mettre à jour* | the same while it runs: the version in place is only replaced once the new one is built and the migrations have passed |
| *Relancer* | starts the containers again without a pull or a build, for a change in `deploy/server/.env` |
| *Arrêter* | stops the containers. The data stays |
| *Ouvrir le site du serveur* | opens `http://localhost:5174`, through the tunnel |

- `git pull` takes what is on GitHub: a change that is only on the PC is not sent.
- Closing the launcher, *Tout démarrer* and *Tout arrêter* change nothing on the server. Elenchi goes on there, and
  starts again with the machine. When the launcher opens it joins the server by itself, and again after a cut.
- `scripts/launcher_ctl.py` shows the state of this row but refuses to act on it: only the window does.

## What the server needs

- SSH with a key that asks nothing (an agent works). Connect once from a terminal, `ssh elenchi@my-server`, to check
  the fingerprint of the server and accept it: the launcher never accepts one for you, and never asks for a password.
- `git`, and Docker with its compose and buildx plugins. Nothing else is installed.
- Memory: about 150 MB in use at rest. Containers are capped at 2.4 GB in all, and building at 2 GB more, on one processor.
- About 6 GB of disk, for the images and what the builder keeps to go faster (`docker buildx rm elenchi-builder` frees that).

## Next to other services

- Everything is its own: compose project `elenchi-server`, with its network, its volume and its builder. No existing
  container, network, volume or reverse proxy is read or changed.
- One port is published, `127.0.0.1:5174` of the server. The database and the API are not.
- An account that may use Docker can become root of the machine, and so read what the other services keep. On a server
  that holds something precious, give Elenchi an account of its own with
  [rootless Docker](https://docs.docker.com/engine/security/rootless/) instead of adding it to the `docker` group.
  It then has a separate engine, which does not see the other containers. Run `loginctl enable-linger` for that
  account, so that Elenchi stays up without a session, and
  delegate the `cpu` controller to it (same guide, about limiting resources), which the limit on building needs.

## Who can reach it

Development sign-in has no password: anyone who reaches the site can act as anyone. This is why it only listens on
the server itself, and why the SSH tunnel is the only way in. People with an account on that server can reach it too.
Do not put it behind your public proxy as it is: opening it to others needs `ELENCHI_AUTH_MODE=oidc` in
`deploy/server/.env`, with the settings of [AUTH.md](AUTH.md).

## What does not follow

- **The debates.** The server has its own database, empty at first. The one on the PC stays there, and nothing is
  copied between them.
- **The connector.** The *Connecteur* row works for the site of the PC only. While the tunnel is open, one downloaded
  from the page *Accès pour les LLMs* of the server's site works for that site. The command that the page of a debate
  gives (`scripts/agents.py`), run on the PC while the tunnel is open, makes agents debate on the server's site.
  Claude Code still runs on the PC, with the account signed in there, so the PC has to stay on during the exchange.
