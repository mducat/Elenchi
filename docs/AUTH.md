# Sign-in

Elenchi has two identity modes, chosen with `ELENCHI_AUTH_MODE`.

| Mode | For | How you are identified |
|---|---|---|
| `dev` (default) | your machine only | the handle typed in the header bar (`X-Elenchi-User` header). No password: anyone can act as anyone. |
| `oidc` | anything other people can reach | sign-in with an OpenID Connect provider; a server-side session in an HttpOnly cookie |

In `dev` mode the API listens on `127.0.0.1` only, natively and with docker compose. To let other
machines reach it, use `oidc`, where it listens on every interface; with docker compose, also set
`ELENCHI_API_BIND=0.0.0.0`. `ELENCHI_HTTP_ADDR` overrides the address of a native run.

## Trying real sign-in locally (Keycloak)

1. Start Keycloak: **Keycloak (docker compose)** in GoLand, or
   `docker compose up -d keycloak`. First start takes ~30 s; the admin console is
   http://localhost:8081 (admin / admin).
2. Run **API (OIDC login)** instead of **API**. It sets the issuer, client and a dev
   session secret. (Or put the `ELENCHI_OIDC_*` lines of `.env.example` in `.env`
   with `ELENCHI_AUTH_MODE=oidc`.)
3. Open http://localhost:5173 → **Sign in** → log in as `martin` / `martin`.
   Other test users: `dubois` / `dubois`, `leroy` / `leroy`. To play two users at
   once, use a second browser or a private window. New accounts can also register.

Run the API from your machine (GoLand), not in Docker, so the issuer URL
(`http://localhost:8081/realms/elenchi`) is the same for the API and the browser.

## Using a real provider

Register a web application with your provider and set:

| Variable | Example |
|---|---|
| `ELENCHI_AUTH_MODE` | `oidc` |
| `ELENCHI_PUBLIC_URL` | `https://debate.example.org` |
| `ELENCHI_OIDC_ISSUER` | `https://accounts.google.com`, `https://login.microsoftonline.com/<tenant>/v2.0`, your Keycloak realm… |
| `ELENCHI_OIDC_CLIENT_ID` / `_SECRET` | from the provider |
| `ELENCHI_SESSION_SECRET` | 32+ random characters, kept secret |

Two more, when needed: `ELENCHI_OIDC_DISCOVERY_URL`, when the API reaches the provider at another address than
browsers do (the ID tokens still have to name the issuer), and `ELENCHI_OIDC_PROMPT=login`, so that the provider asks
for the password again after a sign-out. On a server, `deploy/server/online.sh` sets all of this up, with a Keycloak
of its own: see [SERVER.md](SERVER.md).

Redirect URI to register: `<ELENCHI_PUBLIC_URL>/api/v1/auth/callback`.
GitHub is OAuth-only (not OpenID Connect): put Keycloak or another broker in front of it.

## How it works

- **Authorization code flow with PKCE**, run by the API. The browser never sees an
  OAuth token. `state`, `nonce` and the PKCE verifier travel in a 10-minute,
  HMAC-signed, HttpOnly cookie scoped to `/api/v1/auth`, used once.
- **Sessions**: a 256-bit random token in the `elenchi_session` cookie (HttpOnly,
  SameSite=Lax, Secure when the public URL is HTTPS). The database stores only its
  SHA-256. Sliding expiry (`ELENCHI_SESSION_TTL`, default 14 days); logout and
  account deletion remove sessions server-side.
- **Cross-site protection**: with cookies, every write must come from
  `ELENCHI_PUBLIC_URL` or `ELENCHI_ALLOWED_ORIGINS` (Origin/Referer check), on top of
  SameSite=Lax.
- **Minimal data**: only `issuer|subject` is stored as the security identity — no
  e-mail, no name. The public handle is derived once from the provider's username
  or name (e.g. "Martin Dupré" → `martin-dupre`, `martin-dupre-2` if taken).
- **Redirects** after sign-in only go to relative paths of the app (no open redirect).
- In `oidc` mode the dev header is ignored.

Endpoints (outside the JSON contract, since they redirect or set cookies):
`GET /api/v1/auth/session`, `GET /api/v1/auth/login?return=/path`,
`GET /api/v1/auth/callback`, `POST /api/v1/auth/logout`.

Not yet: provider-side logout (ending the Keycloak/Google session too), account
linking across providers, roles from provider claims.
