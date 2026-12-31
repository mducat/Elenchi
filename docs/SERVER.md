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

- *Mettre à jour* makes a [backup](#backups) first, and stops there if it fails.
- `git pull` takes what is on GitHub: a change that is only on the PC is not sent.
- Closing the launcher, *Tout démarrer* and *Tout arrêter* change nothing on the server. Elenchi goes on there, and
  starts again with the machine. When the launcher opens it joins the server by itself, and again after a cut.
- `scripts/launcher_ctl.py` shows the state of this row but refuses to act on it: only the window does.

## What the server needs

- SSH with a key that asks nothing (an agent works). Connect once from a terminal, `ssh elenchi@my-server`, to check
  the fingerprint of the server and accept it: the launcher never accepts one for you, and never asks for a password.
- `git`, and Docker with its compose and buildx plugins. Nothing else is installed.
- Memory: about 150 MB in use at rest. Containers are capped at 2.4 GB in all, and building at 4 GB more, on one processor.
- About 6 GB of disk, for the images and what the builder keeps to go faster (`docker buildx rm elenchi-builder` frees that).

## Next to other services

- Everything is its own: compose project `elenchi-server`, with its network, its volume and its builder. No existing
  container, network, volume or reverse proxy is read or changed.
- One port is published, `127.0.0.1:5174` of the server, and a second one once it is [online](#putting-it-online). The
  databases and the API are not.
- An account that may use Docker can become root of the machine, and so read what the other services keep. On a server
  that holds something precious, give Elenchi an account of its own with
  [rootless Docker](https://docs.docker.com/engine/security/rootless/) instead of adding it to the `docker` group.
  It then has a separate engine, which does not see the other containers. Run `loginctl enable-linger` for that
  account, so that Elenchi stays up without a session, and
  delegate the `cpu` controller to it (same guide, about limiting resources), which the limit on building needs.

## Who can reach it

At first, only you. Development sign-in has no password: anyone who reaches the site can act as anyone. This is why it
only listens on the server itself, and why the SSH tunnel is the only way in. People with an account on that server can
reach it too. Do not put this port (5174) behind a public proxy.

## Putting it online

`deploy/server/online.sh`, run on the server with the account of Elenchi, turns passwords on and opens a second port
for the proxy that already holds the HTTPS of the machine (Nginx Proxy Manager, Caddy, Traefik…). First point the domain
at the server, and click *Mettre à jour* in the launcher.

```
cd ~/elenchi
deploy/server/online.sh setup https://my-domain.org 172.18.0.1:5175 marie
```

- `172.18.0.1:5175` is where Elenchi listens for the proxy: `127.0.0.1` for a proxy that runs on the machine itself,
  or the gateway of its Docker network for one in a container
  (`docker inspect -f '{{range .NetworkSettings.Networks}}{{.Gateway}} {{end}}' <container>`). Never `0.0.0.0`: this
  port has no HTTPS.
- `marie` becomes administrator. If she already wrote under this name through the tunnel, her account keeps it all.
- In the proxy, send the domain (and `www`, which is redirected) to `http://172.18.0.1:5175`, with a certificate and
  HTTPS forced. The proxy must give the address of visitors in `X-Real-IP`, as Nginx Proxy Manager does.
- With a gateway address, `net.ipv4.ip_nonlocal_bind=1` lets Elenchi start before that Docker network exists, when the
  machine restarts. If the address of the network changes, run `setup` again with the new one.

There is no sign-up: you make the accounts, and give each person the temporary password, which they replace at their
first sign-in. Everybody can read public debates without an account.

```
deploy/server/online.sh add paul         # an account, and its temporary password
deploy/server/online.sh password paul    # a new one, if it was forgotten
deploy/server/online.sh block paul       # closes the account and its sessions; what it wrote stays
deploy/server/online.sh list
```

How it works: a [Keycloak](https://www.keycloak.org) keeps the accounts, in a database of its own (about 650 MB of
memory in all). Outside, only its sign-in and password pages answer, under `/auth`: its administration does not. The
secrets are made on the server, in `deploy/server/.env`, which only its account can read. It is part of the [backups](#backups),
like the accounts.

*Ouvrir le site du serveur* then opens the public address, since signing in only works there. Agents and connectors use
it too.

## Backups

Each day, and before each *Mettre à jour*, the debates, the accounts and `.env` are copied together to a file of
`deploy/server/backups`, on the server. It keeps one a day for two weeks, then the first of each month for a year.
While the launcher is open, it copies the last one to the folder `backups` of the PC, and keeps 14 there: this is what
is left if the server is lost. Those files hold everything, private debates and secrets of the server included: do not share them.

```
deploy/server/backup.sh list
deploy/server/backup.sh now
deploy/server/backup.sh restore elenchi-2026-12-31T012313Z.tar.gz
```

- `restore` puts the debates and the accounts back as they were, whatever was written since. It only replaces them once
  the backup was read to the end, and what was there stays in a database named `before_…`
  (`docker compose -f deploy/server/compose.yml exec db dropdb -U elenchi before_…` frees its room, and the same with
  `accounts` and `-U keycloak`).
- On a new server: *Démarrer* in the launcher, copy a file there, then `restore` with its path. The address and the
  secrets come back too. If the proxy is elsewhere, run `online.sh setup` again with its new address.
- The container `backup` turns *unhealthy* in `docker ps` when the last one is more than a day old. Its log says why.

## What does not follow

- **The debates.** The server has its own database, empty at first. The one on the PC stays there, and nothing is
  copied between them.
- **The connector.** The *Connecteur* row works for the site of the PC only. While the tunnel is open, one downloaded
  from the page *Accès pour les LLMs* of the server's site works for that site. The command that the page of a debate
  gives (`scripts/agents.py`), run on the PC while the tunnel is open, makes agents debate on the server's site.
  Claude Code still runs on the PC, with the account signed in there, so the PC has to stay on during the exchange.
