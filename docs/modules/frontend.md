# Frontend

A SvelteKit 2 / Svelte 5 single-page app (`adapter-static`). All data comes from the API;
in development Vite proxies `/api` to `localhost:8080` (override with `ELENCHI_API`).

## Pages (`src/routes`)

| Route | Purpose |
|---|---|
| `/` | Debates |
| `/debates/[id]` | A debate |
| `/debates/[id]/graph` | Interactive argument graph |
| `/debates/[id]/focus` | One suggested action at a time (prototype) |
| `/statements/[id]`, `/users/[handle]` | Statement and profile |
| `/search`, `/discover`, `/groups`, `/moderation` | Search, discovery, groups, moderation |

## Shared code (`src/lib`)

| File | Content |
|---|---|
| `api.ts`, `types.ts` | API client and its hand-maintained types |
| `session.svelte.ts` | Current user, `dev` or `oidc` mode |
| `live.svelte.ts` | Live updates, using `fetch` so the dev identity header can be sent |
| `focus.ts` | Builds and ranks the focus-mode cards |
| `i18n.svelte.ts`, `i18n/` | English and French text |
| `pending.ts` | Busy state on buttons, prevents double submission |
| `components/GraphView.svelte` | Cytoscape graph |

## Watch for

- Add each interface string to both `i18n/en.ts` and `i18n/fr.ts`; a key missing from French
  fails the type-check.
- When the API contract changes, update `types.ts` as well.

## Checks

`npm run check` type-checks. `npm run test:e2e` runs the Playwright journeys in `e2e/`, which
need a running API in `dev` mode (see the main [README](../../README.md)).
