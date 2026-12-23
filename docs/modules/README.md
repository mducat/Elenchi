# Module guide

One short page per major module: what it does, where to look, what to watch for.
The design rationale (the `§`, `P1`–`P8`, `ADR-…` references in the code) is in
[`ARCHITECTURE.md`](../ARCHITECTURE.md).

| Module | Page | Code |
|---|---|---|
| HTTP API | [http-api.md](http-api.md) | `api/`, `backend/cmd/api`, `backend/internal/httpapi` |
| Extraction | [extraction.md](extraction.md) | `backend/internal/extraction`, `internal/pipeline/extract.go` |
| Text analysis | [analysis.md](analysis.md) | `analysis/` (not wired to the backend yet) |
| Argumentation engine | [argumentation.md](argumentation.md) | `backend/internal/argumentation`, `trust`, `summary`, `snapshot` |
| Data and jobs | [data.md](data.md) | `backend/db`, `backend/internal/{store,queue,events,live}`, `cmd/worker`, `cmd/migrate` |
| Frontend | [frontend.md](frontend.md) | `frontend/` |

## How the pieces fit

```
browser (SvelteKit SPA) ── /api/v1 ──► cmd/api ──► PostgreSQL ◄── cmd/worker ──► LLM provider
        ▲                                │             │  job queue, events          (optional)
        └────── Server-Sent Events ──────┴── LISTEN ◄──┘
```

1. A post is stored verbatim as a *contribution*; an extraction job can be queued with it.
2. The worker asks the extraction provider for statements, inferences and questions, and
   stores them as *suggestions*. Nothing is published without human review.
3. Accepted suggestions become *statements* and *inferences*; other participants validate
   inferences and conflicts.
4. An evaluation freezes the debate into a hashed *snapshot* and computes which
   statements stand under a chosen semantics.

## Vocabulary

| Term | Meaning |
|---|---|
| Statement | A typed proposition: `FACT`, `NORM`, `DEF`, `QUAL` or `MODAL` |
| Inference | Premises → conclusion, following an argumentation scheme |
| Conflict | `REBUT` or `UNDERMINE` (targets a statement), `UNDERCUT` (targets an inference) |
| Critical question | A gap attached to an inference: `OPEN`, `ANSWERED` or `CONCEDED` |
| Review status | `PROPOSED`, `VALIDATED`, `REJECTED`, `RETRACTED`; only validated items count in evaluations |
