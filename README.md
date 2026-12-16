# aigw

AI Gateway — one unified API entrypoint for LLM traffic, with translation between
OpenAI-compatible, Anthropic-compatible and Google Gemini APIs, CEL-based request
routing, weighted load balancing, provider-level retries, and a
SvelteKit management console.

## Features

- **Unified LLM entrypoint**
  - `POST /v1/chat/completions` (OpenAI Chat Completions)
  - `POST /v1/responses` (OpenAI Responses)
  - `POST /v1/messages` and `POST /messages` (Anthropic Messages)
  - `POST /v1beta/interactions` and `POST /v1/interactions`
    (Google Gemini Interactions API)
- **Audio entrypoint**
  - `POST /v1/audio/transcriptions` (OpenAI-compatible multipart speech
    recognition) and `POST /v1/audio/speech` (OpenAI-compatible JSON request,
    binary audio response).
  - API schemas translate only between schemas of the same Kind (`llm`,
    `asr`, `tts`); audio requests therefore never fall back to a text schema.
  - Audio is billed per **second** for ASR (`input_cost_per_second`) and per
    **character** for TTS (`input_cost_per_character`); every request log row
    records `audio_seconds` and `audio_characters` next to the token counters.
  - The `api_schema` registry is served by the backend
    (`GET /api/admin/api-schemas`) instead of a hard-coded frontend list.
  - `gateway.audio_max_body_bytes` (default 64MB, env
    `AIGW_AUDIO_MAX_BODY_BYTES`) caps audio request bodies, while text requests
    keep `gateway.max_body_bytes`.
  - `audio.translations` is not supported yet.
- **Bidirectional API schema translation**
  - Every inbound API schema can be routed to any supported upstream API schema —
    request bodies, non-streaming responses and SSE streams are converted through
    a provider-neutral IR. Translation only happens within one Kind (`llm`, `asr`,
    `tts`): an inbound API schema the upstream speaks is forwarded untouched;
    otherwise the gateway takes the first API schema of that Kind the target
    enables (declared, or left at its built-in default), in registry order. An
    inbound schema of a Kind the target does not speak leaves that target
    unsupported.
- **Routing** (CEL rules)
  - Each routing has `enabled`, `name`, `description`, `rules`, `priority` and
    `targets` (edited on the console's **Routing** page).
  - `rules` is a [CEL](https://cel.dev) expression over three string variables:
    `provider`, `model` and `api_schema`. The rule editor has IDE-style
    autocompletion, hover and diagnostics, powered by the
    [cells](https://github.com/stefanvanburen/cells) language server (same
    cel-go engine as the gateway) over a WebSocket LSP bridge. The requested model is split at the
    first `/` into provider and model id; `api_schema` is the inbound API schema
    (`chat.completions`, `responses`, `messages`, `interactions`,
    `audio.transcriptions`, `audio.speech`), using the ids from the `api_schema`
    registry (`GET /api/admin/api-schemas`). An empty expression matches every
    request.
  - Routings are evaluated by `priority`, higher first (ties by creation
    order); the first match wins and its targets serve the request. Priority
    defaults to `len(rules)`, so longer, more specific rules naturally win and
    an empty catch-all (0) matches last; it can also be set explicitly.
  - Two target roles only: weighted **LB** across enabled targets (smooth
    exponential-race weighted shuffle) and ordered **fallback** targets used
    when the LB targets are failing. One pass, no routing-level
    retry — retries are configured per provider (`exponential` or `linear`
    backoff). Targets are never probed in the background: health is decided per
    request by whether the upstream actually answers.
- **Model catalog** — one flat page listing the provider models the gateway can
  serve, exposed as `{providerId}/{modelId}` (provider slug, falling back to the
  provider name) with `{providerName}/{modelName}` as display name.
  - Model ids are joined verbatim: a provider model literally named
    `deepseek/deepseek-flash` under provider `yllm` is exposed as
    `yllm/deepseek/deepseek-flash`.
- **Auto model matching** (opt-in, Settings → Routing)
  - When no routing rule matches, the gateway can fall back to the first
    provider model whose public id _contains_ the requested name. A request
    for `deepseek/deepseek-flash` therefore resolves to
    `yllm/deepseek/deepseek-flash` when only `yllm` is configured.
  - The matched model keeps its provider-level API schema, endpoint, retry and
    proxy settings; the request log records `auto-match` in `routing_name`.
- **Multi API key management**
  - Create/list/update/delete client API keys from the UI.
  - Only a SHA-256 hash is stored; the plaintext key is shown exactly once.
  - Allowed-model allowlist, expiry time and enable flag.
  - Provider secrets are encrypted at rest with AES-256-GCM.
- **Cost accounting** — pricing is per model (input/output per 1M tokens); each log
  row stores computed cost based on the model actually used.
- **Observability**
  - Full request log: time, entry API schema, model, upstream model, API key name,
    provider, routing name, status, latency, prompt/completion/total tokens, cost,
    stream flag, attempt count, fallback used, error, client IP.
  - Dashboard: request counts, success rate, avg/P95 latency, token totals, cost,
    model distribution and per-hour request series.
- **Configuration backup & restore** — Settings → Backup & Restore exports the whole
  configuration (settings, providers, provider models, routings and API key
  records) as one JSON file and restores it back. Provider secrets are exported
  **as stored, i.e. encrypted** — never decrypted — and client API keys as their
  hashes, so a backup file leaks no plaintext. Restoring requires the same
  `security.encryption_key` as the exporting instance.
- **SvelteKit management console**, built on
  [shadcn-svelte](https://www.shadcn-svelte.com) (Tailwind CSS v4) with pages for:
  - Models (provider model catalog, read-only)
  - Model Provider
  - Routing
  - API Keys
  - Logs & statistics
  - Settings, split into three sub-pages with a sidebar: Routing (auto model
    matching), Backup & Restore, and Migration (schema migration task history)
  - Light/dark theme, responsive sidebar, toasts and accessible dialogs out of the box.
  - English and Chinese UI with a language switcher; English is the default
    (see [Console languages](#console-languages)).

## Architecture

```
cmd/aigw              main entrypoint
config/               config templates (*.example.*) and local configs
internal/
  admin/              authenticated management REST API
  app/                gateway request pipeline, retries, logging
  config/             YAML + env config
  crypto/             AES-256-GCM secret encryption
  router/             weighted LB and ordered fallback execution
  rules/              CEL compilation/evaluation of routing rules
  lsp/                WebSocket ⇄ stdio bridge to the cells CEL language server
  server/             chi router, middleware, static frontend serving
  store/              pgx pool, schema, queries
  translate/          Chat Completions ⇄ Responses ⇄ Messages ⇄ Interactions IR + SSE conversion
  upstream/           outbound HTTP client and URL/auth handling
pkg/sse/              SSE reader/writer helpers
web/                  SvelteKit frontend
```

Request flow:

```
client → API key auth → api_schema parse (IR)
       → split model into provider / model-id (first "/")
       → CEL routing rules match (first match wins) → else auto model match
       → weighted LB, then ordered fallbacks (one pass)
       → api_schema resolution (inbound first, else first enabled schema of the same Kind)
       → upstream call with provider-level retry
       → response or SSE translation → client
       → async usage/cost/attempt logging → PostgreSQL
```

## Quick start

### Docker Compose (recommended)

Two images plus an nginx edge:

- `Containerfile.backend` — the Go gateway, no frontend.
- `Containerfile.web` — the SvelteKit console as a Node server (`adapter-node`).
- `edge` — `nginx:alpine` running `config/nginx.conf`, the only published port.

Traffic enters through `edge`, which sends `/api`, `/v1` and `/readyz` to the
gateway and everything else to the console.

```bash
cp compose.example.yml compose.yml
cp config/nginx.example.conf config/nginx.conf
cp config/aigw.example.yaml config/aigw.yaml
# edit the admin token, encryption key and POSTGRES_PASSWORD
docker compose -f compose.yml up -d --build
```

Open <http://localhost:8080> and log in with `AIGW_ADMIN_TOKEN`.

The gateway needs outbound access to provider APIs, so it joins `aigw_egress`
(a plain bridge) as well as the private `aigw_internal`. List `aigw_egress`
first: Docker picks a container's default route arbitrarily among attached
networks, and on an `internal: true` network there is no gateway at all, which
surfaces as `dial tcp: lookup <host> on 127.0.0.11:53: server misbehaving`.

#### Config templates

Everything in `config/` is ignored by git **except** `*.example.*`. Copy a
template to its real name and edit it locally:

| Template                    | Copy to             | Purpose            |
| --------------------------- | ------------------- | ------------------ |
| `config/aigw.example.yaml`  | `config/aigw.yaml`  | gateway config     |
| `config/nginx.example.conf` | `config/nginx.conf` | edge reverse proxy |

The same rule applies to environment files: `*.example.env` is tracked, any
other `.env` is not.

### Local development

Requirements: Go 1.27+, Node 22+, PostgreSQL 18.

```bash
cp config/aigw.example.yaml config/aigw.yaml
# edit database.url and secrets

make web-install
make web            # build the console into web/build
make run            # starts the Go backend on :8080
# or: make dev       # backend + Vite dev server on :5173
```

Checks:

```bash
make lint
cd web && npm run check
```

The console uses shadcn-svelte components generated into `web/src/lib/components/ui`
and the theme tokens in `web/src/app.css`. To add more primitives:

```bash
cd web
npx shadcn-svelte@latest add <component>   # e.g. accordion, command, calendar
```

The Vite dev server proxies `/api/admin` and `/v1` to `http://localhost:8080`; set
`AIGW_DEV_BACKEND` to point it at another backend, e.g.
`AIGW_DEV_BACKEND=http://localhost:8989 make dev`.

### Configuration

See [`config/aigw.example.yaml`](config/aigw.example.yaml). Every important
value can also be set with environment variables such as:

| Env var                     | Purpose                                            |
| --------------------------- | -------------------------------------------------- |
| `AIGW_CONFIG`               | config file path                                   |
| `AIGW_SERVER_ADDRESS`       | listen address                                     |
| `AIGW_ADMIN_TOKEN`          | admin console/API token                            |
| `AIGW_DATABASE_URL`         | PostgreSQL URL                                     |
| `AIGW_ENCRYPTION_KEY`       | AES key material for provider secrets              |
| `AIGW_REQUEST_TIMEOUT`      | per-request timeout                                |
| `AIGW_MODELSDEV_URL`        | models.dev catalog URL (empty disables price sync) |
| `AIGW_LSP_CEL_BINARY`       | path to the `cells` CEL language server binary     |
| `AIGW_MODELSDEV_TTL`        | how long the catalog stays cached, e.g. `6h`       |
| `AIGW_CORS_ORIGINS`         | comma-separated CORS origins                       |
| `AIGW_AUDIO_MAX_BODY_BYTES` | audio request body cap, e.g. `67108864`            |

## Usage

Create an API key in the console, then:

```bash
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer aigw_..." \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek-flash","messages":[{"role":"user","content":"hello"}]}'

curl http://localhost:8080/v1/responses \
  -H "Authorization: Bearer aigw_..." \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek-flash","input":"hello"}'

curl http://localhost:8080/v1/messages \
  -H "x-api-key: aigw_..." \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek-flash","max_tokens":128,"messages":[{"role":"user","content":"hello"}]}'

curl http://localhost:8080/v1beta/interactions \
  -H "x-goog-api-key: aigw_..." \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek-flash","input":"hello"}'
```

Streaming (`"stream": true`) is supported for all four entrypoints, including
cross-API-schema streaming conversion.

## Provider configuration → models → routing

An **API schema** is one of the registered wire shapes — `chat.completions`,
`responses`, `messages`, `interactions` (Kind `llm`), `audio.transcriptions`
(Kind `asr`) or `audio.speech` (Kind `tts`) — the request/response shape an
upstream speaks. API schemas are configured as a single `api_schema` document,
**per provider and per model**, never per target and never per routing rule:

```json
"api_schema": {
  "chat.completions": { "enabled": true,  "endpoint": "" },
  "responses":        { "enabled": true,  "endpoint": "" },
  "messages":         { "enabled": false, "endpoint": "/v1/messages" },
  "interactions":     { "enabled": false, "endpoint": "/v1beta/interactions" }
}
```

- `enabled` — whether the upstream speaks that API schema.
- `endpoint` — the upstream path for it. An empty string means the built-in
  default (`/v1/chat/completions`, `/v1/responses`, `/v1/messages`,
  `/v1beta/interactions`, `/v1/audio/transcriptions`, `/v1/audio/speech`).
- `{}` (empty document) means **not configured**: a provider then speaks the
  built-in defaults and a provider model inherits its provider. In a non-empty
  document, an API schema it does not declare keeps its built-in default (every
  `llm` schema enabled, `audio.transcriptions` and `audio.speech` disabled), so
  disable one explicitly with `"enabled": false`.

1. **Provider level** — each provider declares the `api_schema` it supports.
2. **Model level** — models exist only under a provider. They can be pulled from the
   provider's OpenAI-compatible `GET /models` endpoint or added manually. Every model
   may override the provider's `api_schema` (per API schema `enabled` and `endpoint`)
   and carries its own **input/output price per 1M tokens** used for cost accounting.
3. **Routing** — the console's **Routing** page edits routing rules: a name, an
   optional description, a CEL `rules` expression, a matching `priority`
   (optional, defaults to the rule length) and a target set (provider + one of
   its models, role LB/fallback, weight and target priority). Routing accepts
   **every** entry API schema; nothing about API schemas is configured there.

   A target's model field is a type-ahead: it lists the provider's catalog
   models and filters them as you type, and any text that matches no catalog
   model is accepted as a **manual upstream model id**. That keeps a target
   configurable when the provider's `GET /models` cannot be reached, returns
   nothing, or does not list the model you need — the target then stores
   `upstream_model` verbatim instead of a catalog `provider_model_id` (the
   console marks such targets as *manual*).

Resolution rules for an inbound request:

- The requested `model` is split at the first `/`: the prefix is the provider
  (empty when there is no slash), the remainder is the model id. Routing rules
  are evaluated by priority (higher first, ties by creation order) against
  `{provider, model, api_schema}`; the first match serves the request through
  its targets. With no match and auto
  model matching enabled, the request goes to the first provider model whose
  `{providerId}/{modelId}` id contains the requested name (case-insensitive).
- API schema conversion is **global**, resolved per target from the destination
  model/provider — never from the routing rule. A target's effective
  `api_schema` is resolved as
  `model api_schema > provider api_schema > built-in defaults` for support, and
  per API schema `model endpoint > provider endpoint > built-in default` for the
  path.
- **The inbound API schema is forwarded as-is** whenever that upstream supports it —
  no translation happens in the common case.
- If the upstream does not support it, the gateway falls back only within the same
  **Kind** (`llm`, `asr`, `tts`) and takes the first API schema of that Kind the
  target enables (declared, or left at its built-in default), in registry order —
  for `llm` that is `chat.completions`, `responses`, `messages`, `interactions` —
  translating the request/response/stream as needed. There is no fallback across
  Kinds: each candidate that does not speak the inbound Kind fails resolution
  (`api_schema "…" is not supported by target`) and is skipped, and when no
  candidate supports the inbound schema the request fails with a 502 upstream
  error instead of falling back to `chat.completions`.
- Targets carry neither an `api_schema` nor an endpoint field: both are resolved from
  the model/provider `api_schema`.

Example: two targets whose `api_schema` enables only `chat.completions` +
`responses` (provider1) and only `responses` + `messages` (provider2) — the
other `llm` schemas must be explicitly disabled, otherwise they keep their
built-in enabled default.

| Inbound          | provider1 target                | provider2 target        |
| ---------------- | ------------------------------- | ----------------------- |
| Chat Completions | Chat Completions (exact match)  | Responses (translated)  |
| Responses        | Responses (exact match)         | Responses (exact match) |
| Messages         | Chat Completions (translated)   | Messages (exact match)  |

Streaming is a request-body flag (`"stream": true`), not a separate API schema: it
is never part of `api_schema`.

### Model pricing from models.dev

The models tab has two price-sync entry points backed by the
[models.dev](https://models.dev/) catalog (USD per 1M tokens):

- **Per model** — **Sync from models.dev** in the price section of the model
  editor fills in input/output/cache prices, tiered pricing, and any missing
  context window / max output tokens. Nothing is written until the model is
  saved.
- **Per provider** — **Sync prices** previews the whole model list (old price,
  new price, source, action) and writes only after you confirm. Existing prices
  are kept unless `overwrite` is enabled.

Providers are matched to the catalog by slug, then by API base URL host, then by
display name. Aggregators usually match none of these, and models.dev lists the
same model id under many upstreams at genuinely different prices, so the bulk
dialog has a **source picker** listing the catalog providers that cover the most
of your models. Automatic matching only applies a result when a single source
scores best; otherwise the dialog asks you to pick one.

The catalog is downloaded once and cached in memory (`modelsdev.url`,
`modelsdev.ttl`). Set `modelsdev.url` to an empty string to disable the feature;
the endpoints then return `503`.

## Routing example

`deepseek-flash` load-balanced 50/50 over two providers with a provider3
fallback maps to one routing rule:

- Name: `deepseek-flash-lb`
- Rules: `model == "deepseek-flash"` (priority defaults to 25, the rule length)
- LB target A: provider1 → model `deepseek/deepseek-flash`, weight 50
- LB target B: provider2 → model `deepseek/deepseek-flash`, weight 50
- Fallback target: provider3 → model `deepseek/deepseek-v4-flash`

Behavior:

- Each request tries the LB targets in weighted random order, then the
  fallback targets in priority order — a single pass. When a target fails, the
  next one is tried immediately.
- Retries (count, exponential/linear backoff) are configured **per provider**
  and apply inside each upstream call.
- When the LB targets all fail, every request goes directly to the fallback.

More rule examples:

```cel
provider == "openai"                          // any openai/... request
model.startsWith("gpt")                       // any provider, gpt* models
api_schema == "messages"                      // Anthropic-entry traffic
provider == "" && model == "deepseek-flash"   // bare model name only
```

An empty rules field matches every request — useful as a catch-all routing.
Its default priority of 0 makes it match after any rule-bearing routing; set
`priority` explicitly to override the length-based default.

## Google Gemini (Interactions API)

The fourth API schema is Google's **Interactions API**, which became Google's
recommended interface for Gemini in June 2026; the older `generateContent` API is
now legacy but still supported upstream. It is not an OpenAI or Anthropic shape,
so it gets its own translation target:

- **Inbound**: `POST /v1beta/interactions` and `POST /v1/interactions`, with
  `x-goog-api-key` accepted as the API-key header (alongside `Authorization:
Bearer` and `x-api-key`).
- **Upstream**: set a provider's `auth_type` to `x-goog-api-key` and enable the
  `interactions` API schema in its `api_schema`; the default endpoint is
  `/v1beta/interactions`.

```json
{
  "model": "gemini-4-hydrogen",
  "input": "Explain how AI works in a few words",
  "generation_config": { "max_output_tokens": 256 },
  "store": false
}
```

Differences the translation layer accounts for:

- Messages are a list of **steps** (`user_input`, `model_output`, `function_result`)
  rather than a `messages` array, and the system prompt is a top-level
  `system_instruction` string.
- `max_output_tokens`, `stop_sequences` and `tool_choice` live under
  `generation_config`.
- Tool declarations are flat (`{"type": "function", "name": …, "parameters": …}`),
  with no nested `function` object.
- Streaming is a step-based SSE protocol (`step.start` / `step.delta` / `step.stop`
  plus `interaction.created` / `interaction.completed`), converted to and from the
  other API schemas' SSE shapes.
- The Interactions API has **no `temperature` or `top_p`** — sampling is steered by
  `thinking_level`. Those fields are dropped when translating _to_ interactions and
  never cause an error; they still flow between the other three API schemas.
- The gateway sends `store: false` by default so interactions are not retained
  server-side; callers that pass `previous_interaction_id` still get server-side
  conversation state.

`Api-Revision` is not a documented Interactions header. If an upstream requires one,
add it as a custom header on the provider.

## Console languages

The console ships with an English and a Chinese UI. English is the default and
the fallback: any message missing from the active dictionary falls back to
English, so a gap never renders as an empty string.

Switch languages with the globe icon in the console header (or on the login
page). The choice is stored in `localStorage` under `aigw_locale` and also
updates `<html lang>`. Numbers, prices, durations and timestamps follow the
active locale.

Messages live in `web/src/lib/i18n/locales/<locale>/`, one module per feature
namespace (`common`, `nav`, `auth`, `app`, `settings`, `providers`, `models`,
`logs`, `keys`, `routing`). English plural forms are opt-in: a dictionary
may define `<key>_one` / `<key>_other` next to the plain key, which is what
Chinese uses.

To add a language: add its id to `LOCALES` in `web/src/lib/i18n/index.svelte.js`,
add a `locales/<id>/` directory mirroring the English namespaces, and register it
in both `locales/<id>/index.js` and `DICTIONARIES`. The language switcher then
picks it up automatically.

## API (admin)

All admin endpoints require `Authorization: Bearer <admin_token>`:

| Method | Path                                                      | Description                                    |
| ------ | --------------------------------------------------------- | ---------------------------------------------- |
| GET    | `/api/admin/session`                                      | token check                                    |
| GET    | `/api/admin/api-schemas`                                  | list registered API schemas                    |
| GET    | `/api/admin/models`                                       | list provider models                           |
| GET    | `/api/admin/settings`                                     | read gateway settings                          |
| PUT    | `/api/admin/settings`                                     | update gateway settings (auto model match)     |
| GET    | `/api/admin/migrations`                                   | migration task records in execution order      |
| GET    | `/api/admin/migrations/version`                           | app build version, stored schema version, floor |
| DELETE | `/api/admin/migrations/{task_id}`                         | delete a task record so it re-runs on restart  |
| GET    | `/api/admin/backup`                                       | export the whole configuration as JSON         |
| POST   | `/api/admin/backup`                                       | restore configuration from a backup document   |
| GET    | `/api/admin/providers`                                    | list providers                                 |
| POST   | `/api/admin/providers`                                    | create provider                                |
| PUT    | `/api/admin/providers/{id}`                               | update provider                                |
| DELETE | `/api/admin/providers/{id}`                               | delete provider                                |
| GET    | `/api/admin/providers/{id}/models`                        | list provider models                           |
| POST   | `/api/admin/providers/{id}/models`                        | add a model manually                           |
| POST   | `/api/admin/providers/{id}/models/discover`               | sync models from `/models`                     |
| GET    | `/api/admin/providers/{id}/models/modelsdev?model_id=...` | look up a model's prices on models.dev         |
| POST   | `/api/admin/providers/{id}/models/sync-prices`            | preview (`dry_run`) or apply models.dev prices |
| PUT    | `/api/admin/providers/{id}/models/{modelID}`              | update model pricing and `api_schema`          |
| DELETE | `/api/admin/providers/{id}/models/{modelID}`              | delete model                                   |
| GET    | `/api/admin/routings`                                     | list routing rules                             |
| POST   | `/api/admin/routings`                                     | create routing rule                            |
| PUT    | `/api/admin/routings/{id}`                                | update routing rule                            |
| DELETE | `/api/admin/routings/{id}`                                | delete routing rule                            |
| GET    | `/api/admin/keys`                                         | list API keys                                  |
| POST   | `/api/admin/keys`                                         | create key (returns plaintext once)            |
| PUT    | `/api/admin/keys/{id}`                                    | update key                                     |
| DELETE | `/api/admin/keys/{id}`                                    | delete key                                     |
| GET    | `/api/admin/logs`                                         | paginated/filterable request logs (`api_schema`, `model`, `search`, ...) |
| GET    | `/api/admin/stats?range=24h`                              | aggregated statistics                          |
| GET    | `/healthz`                                                | liveness                                       |
| GET    | `/readyz`                                                 | readiness (checks PostgreSQL)                  |

## Database migrations

Schema changes are applied by the `internal/migrate` component on startup
(`database.migrate: true`, the default). It is a task framework copied from an
initializer: a fixed, ordered list of named tasks, each an arbitrary Go
function (`Task{Name, Once, Run func(ctx, *Migrator) error}`) that receives the
`Migrator` (repositories, logger, lock) and does whatever its migration
needs — run SQL, rewrite rows, call an API. The framework itself only brackets
each task with bookkeeping.

- `migration_tasks` records the completed task name, the build `version` that
  completed it and the completion time. A task marked `Once` is skipped once
  its record is `complete`; deleting the record makes it run again on the next
  startup, so every `Once` task must be idempotent.
- `schema_version` records the build version that last finished a migration
  run. Before running tasks the upgrade path is checked: a database migrated by
  a newer build (downgrade) is refused, and so is one older than
  `migrate.MigrationFloor` (set it to the previous release tag whenever
  migration tasks are added or removed; empty disables the floor check).
- A distributed lock (`internal/lock`, Postgres advisory locks) keeps a single
  instance migrating.
- The build version comes from `-ldflags -X .../internal/version.Version=...`
  (`Makefile`, `Containerfile.backend`, default `dev`, which disables the
  version comparison).

Every schema or data change ships as its own migration task: one
`migrate_*.go` file per task, named after what it does, with its SQL in
`sql/<task name>.sql` and idempotent so it can be replayed. Rename tasks run
before the initial schema task (which creates every table in its final shape),
and `record_version` always stays last.

The console's **Settings → Migration** page lists the recorded tasks with their
status, completed version and completion time, and lets an operator delete a
record.

## Upgrading from "virtual models"

The configuration entity was briefly called a **virtual model**
(`virtual_models` / `virtual_model_targets`, `/api/admin/virtual-models`, log
field `virtual_model_name`). It is now a **routing rule** end to end, matched by
CEL expressions instead of an exact public model name. The migration is
automatic on startup (`database.migrate: true`) and keeps existing data:

| Legacy                                            | New                            | How                                                                   |
| ------------------------------------------------- | ------------------------------ | --------------------------------------------------------------------- |
| `virtual_models` / `virtual_model_targets` tables | `routings` / `routing_targets` | renamed in place                                                      |
| `virtual_model` public name column                | `rules` CEL expression         | backfilled as `model == "<name>"`, then dropped                       |
| routing-level retry/fallback policy columns       | —                              | dropped; retries live on the provider                                 |
| console URL `/virtual-models`                     | `/routing`                     | a 301 redirect                                                        |
| `virtual_model_name` log column                   | `routing_name`                 | renamed in place, history preserved                                   |
| `auto_route_match` settings key                   | `auto_model_match`             | read on load (migrated transparently), written back under the new key |
| config block `routing:`                           | `gateway:`                     | still parsed when no `gateway` block is present                       |

The old `/api/admin/virtual-models` and `/api/admin/routes` endpoints are
removed; use `/api/admin/routings`.

The inbound API dialect used to be called `api_type` in request logs, the logs
filter (`/api/admin/logs?api_type=...`), the logs CEL search and the logs LSP
environment. It is now `api_schema` everywhere, matching routing rules and the
provider/model configuration document; `request_logs.api_type` is renamed to
`api_schema` in place on startup, preserving history.

## Security notes

- Change `server.admin_token` and `security.encryption_key` before deployment.
- Provider API keys are encrypted at rest; client API keys are stored as hashes.
- If `security.encryption_key` changes, existing provider secrets can no longer be
  decrypted and must be re-entered.
- A backup file is **not** an exception: it carries provider secrets as the same
  ciphertext and client keys as hashes, so it is only as sensitive as the
  database, and restoring it on an instance with a different
  `security.encryption_key` is rejected. Request logs are not part of a backup.
- The gateway authenticates callers with `Authorization: Bearer ...`,
  `x-api-key: ...` or `x-goog-api-key: ...`.

## License

MIT
