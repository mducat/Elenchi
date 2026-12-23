# Running extraction on a local LLM

Set `ELENCHI_LLM_PROVIDER=local` and the worker sends contributions to a model on
your own machine instead of the Claude API. Nothing leaves the computer. Any server
exposing the OpenAI-compatible `/v1/chat/completions` API works.

| Server | `ELENCHI_LOCAL_LLM_URL` | Model name |
|---|---|---|
| [Ollama](https://ollama.com) (recommended) | `http://localhost:11434/v1` | as pulled, e.g. `qwen2.5:7b-instruct` |
| LM Studio (enable *Developer → Start server*) | `http://localhost:1234/v1` | the model id LM Studio shows |
| llama.cpp `llama-server` | `http://localhost:8080/v1`* | any (ignored) |
| vLLM | `http://localhost:8000/v1` | the served model name |

\* the Elenchi API also defaults to :8080 — start llama-server with `--port 8081`.

## Quick start with Ollama (Windows)

1. Install Ollama from ollama.com, then in a terminal:
   `ollama pull qwen2.5:7b-instruct`
2. Recommended: give the model more context. Set the Windows environment variable
   `OLLAMA_CONTEXT_LENGTH=8192` and restart Ollama.
3. In `.env`: `ELENCHI_LLM_PROVIDER=local` (other defaults already target Ollama),
   or just use the **Worker (local LLM)** run configuration in GoLand.
4. Post a contribution with *Suggest a breakdown* ticked. The worker log shows
   `local LLM url=… json_mode=schema`.

Without a native install: `docker compose --profile local-llm up -d ollama`, then
`docker compose exec ollama ollama pull qwen2.5:7b-instruct` (CPU only unless Docker
has GPU access — slow).

## Choosing a model

Extraction asks for structured, careful output; 7–14B instruction-tuned models are a
reasonable floor. Good starting points on Ollama: `qwen2.5:7b-instruct` (default,
~5 GB), `qwen2.5:14b-instruct` (better, ~9 GB), `llama3.1:8b`, `mistral-nemo`.
Smaller models work but abstain or mis-split more often — you review every proposal
anyway.

## How output is kept safe

1. **Constrained decoding** (`ELENCHI_LOCAL_LLM_JSON_MODE=schema`): the server is
   given the JSON Schema of the extraction contract, so it can only produce matching
   JSON. If your server rejects it (HTTP 400), use `object` (JSON mode + schema in the
   prompt) or `none`.
2. **Deterministic repairs** of common small-model mistakes — never of content:
   prose/code fences around the JSON are stripped; ids are renumbered consistently;
   character offsets are recomputed from each quote; a quote that does not occur in
   the text is downgraded to a *reconstruction* (never shown as a quotation); invalid
   optional `structured` details are dropped. Each repair adds a warning.
3. **The same strict validation** as every provider (schema, offsets, references,
   scheme catalog). Invalid output is retried, then dead-lettered.
4. Provenance on every proposal records the model name, so local and Claude
   proposals stay distinguishable.

## Settings

| Variable | Default | |
|---|---|---|
| `ELENCHI_LOCAL_LLM_URL` | `http://localhost:11434/v1` | base URL, up to `/v1` |
| `ELENCHI_LOCAL_LLM_MODEL` | `qwen2.5:7b-instruct` | |
| `ELENCHI_LOCAL_LLM_JSON_MODE` | `schema` | `schema`, `object` or `none` |
| `ELENCHI_LOCAL_LLM_MAX_TOKENS` | `4096` | raise if you see "output truncated" |
| `ELENCHI_LOCAL_LLM_API_KEY` | — | only if your server requires one |
| `ELENCHI_LOCAL_LLM_URL_DOCKER` | `http://host.docker.internal:11434/v1` | URL used by the worker **container** |
| `ELENCHI_JOB_TIMEOUT` | `6m` with this provider | per-extraction time limit |
| `ELENCHI_LLM_CONCURRENCY` | `2` | parallel requests; use `1` on a modest GPU |

## Testing a model on a realistic debate

`scripts/seed_natural_debate.py` (run configurations *Seed - natural-language debate*) posts
the fourteen messages of a multi-party debate as raw text, lets the worker extract each one,
reviews the proposals as their authors would, and has peers validate the result. It ends
with a report: claims and arguments extracted per post, and whether each **reply reached
the claim it answers** — the best single measure of how well a model works here.

Extraction sees one post at a time. A reply reaches an earlier claim when the model
extracts the quoted or restated claim faithfully (the API then proposes the existing
statement as a duplicate, preferring statements of the same debate) and links the
author's answer to it with a REBUT / UNDERMINE / UNDERCUT relation. Replies that paraphrase
loosely, or a model that proposes no relation, show up in the report as not connected.

## Troubleshooting

- *unreachable (is the server running?)* — start Ollama / LM Studio; check the URL.
  The job is retried automatically.
- *HTTP 404 … not pulled* — run `ollama pull <model>` or fix the model name.
- *HTTP 400 … json_schema* — set `ELENCHI_LOCAL_LLM_JSON_MODE=object`.
- *output truncated* — raise `ELENCHI_LOCAL_LLM_MAX_TOKENS` and the server's context length.
- Extraction always times out — use a smaller model, set `ELENCHI_LLM_CONCURRENCY=1`,
  or raise `ELENCHI_JOB_TIMEOUT`.
