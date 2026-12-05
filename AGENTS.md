# AGENTS.md

This file provides guidance to coding agents working in this repository.

## Skills

Load the relevant skill from `.agents/skills/<name>/SKILL.md` when working on these areas:

- `writing-laravel-go-apps` — version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — upgrading `go.laravel.com` and applying changes from the bundled `docs/upgrade.md`.

Framework docs for the installed version are in the directory printed by `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`; `documentation.md` there is the table of contents.

## Tools

Use a tool only when it answers something the open files do not.

- Code lookup (where is X, what calls it, what a change breaks): codegraph first (`codegraph_explore`, `codegraph_callers`, `codegraph_impact`); Read/Grep only for what it does not cover. If it reports that no project is loaded, pass `projectPath` set to the repository root. The index is in `.codegraph/` (ignored by git); rebuild it with `codegraph index` if results look stale.
- Laravel for Go (`go.laravel.com`): read the local framework docs above. They match the installed version; do not use Context7 or web search for this framework.
- Other libraries: Context7, passing the version installed according to `go.mod` or `package-lock.json` (not the range in `package.json`). At most one lookup per question; skip it when the code in this repository already shows the usage.
- Memory: claude-mem. Search it when resuming work or revisiting a past decision. Save only decisions and non-obvious lessons; never secrets, `.env` values, or document content.

## Development

- `laravel dev` (or `npm run dev`) — app server, queue worker, and Vite together; the app is at `http://127.0.0.1:8000`. Go and `.env` changes rebuild through Air (`.air.toml`).
- `npm run build && go build -o app .` — production binary.
- `laravel migrate`, `laravel migrate:fresh --seed`, `laravel db:seed [name]`
- `laravel make:migration|make:job|make:command <name>` — creates the file and adds it to that package's `All` list. These are the only generators.
- Single test: `go test ./tests/feature -run TestTheWelcomePageRenders -v`
- `npm run check` covers format, lint, and type-aware type checking; Markdown and `resources/views/` are not formatted.
- `npm test` runs the frontend unit tests (Vitest through `vp test`).

Tests need a running PostgreSQL server. `tests.New` uses `DATABASE_URL` from `.env` to create separate `<db>_test_N` databases, so that user needs permission to create databases. `.env` values not overridden in `tests/tests.go` also apply during tests.

## Architecture

- The module is named `app`. `main.go` only calls `laravel.Run(bootstrap.Options())`, and the same binary serves HTTP (`serve`) and runs console commands, the queue worker, and the scheduler.
- Nothing is auto-discovered. Routes, commands, jobs, listeners, migrations, and seeders take effect only when listed in their package (`All` or the route functions) and wired in `bootstrap.Options()`. `tests.New` builds the app from those same options.
- Request flow: `routes/web.go` runs with the session auth and Inertia middleware appended in `bootstrap/app.go`; `routes/api.go` is served under `/api`. Handlers return `inertia.Render("Name", props)`, which resolves to `resources/js/pages/Name.tsx` inside the root template `resources/views/app.html`.
- `resources/views` and `database/schema` are embedded into the binary with `go:embed`; built frontend assets in `public/build` are not.

## Project: AI Job Board

Portfolio project and Go learning exercise. A user uploads a document, a durable workflow summarizes it and indexes its chunks with Gemini embeddings in PostgreSQL + pgvector, and the board shows progress in realtime. Signed-in users can ask questions against only their own indexed documents and receive citations.

The design is in `docs/superpowers/specs/2026-12-05-ai-job-board-design.md`. Read it before adding features. Its status line says whether it is approved; do not build from a draft.

Laravel for Go is in beta. Check the installed framework docs (see "Skills location") instead of guessing an API, and do not carry over PHP Laravel conventions.

### Planned layout (create as needed)

- `services/llm/` — `Summarizer` interface, mock, OpenAI-compatible adapter, fallback
- `services/embeddings/` — embedding interface, deterministic mock, Gemini REST adapter
- `services/rag/` — owner-scoped vector retrieval and grounded question answering
- `handlers/chats/` — saved conversations with follow-up rewriting and cited answers
- `workflows/` — document processing workflow, listed in `workflows.All` and wired as `Workflows: workflows.All`
- `events/` — status events broadcast on private channels, authorized in `routes/channels.go`
- `resources/js/pages/` — board and upload pages

Workflows have no `make:` generator; write them and register them by hand.

### Running realtime locally

- `laravel dev` plus `laravel reverb:start` in a second terminal.
- `.env`: `QUEUE_CONNECTION=database`, `BROADCAST_CONNECTION=reverb`. With `log` or `discard`, private channel subscriptions return 403.
- `DATABASE_URL` uses the `postgres://` scheme.

### Workflow rules

- `Handle` reruns on every advance: do all I/O inside steps (`run.Do`, `run.Step`).
- Step names are unique within a run. Renaming a step reruns it.
- Steps can run more than once, so make them idempotent.
- The workflow owns retries: LLM clients use `option.WithMaxRetries(0)` and a per-request timeout.
- Workflow tables come from a migration that calls `workflow.CreateTables(ctx)`.

### LLM rules

- Application code depends on `Summarizer`, `Generator`, and `embeddings.Embedder` interfaces, never directly on provider SDKs. Set `LLM_DRIVER=live` to use Gemini, then fall back to Groq, OpenRouter, Hugging Face, and Cloudflare Workers AI; `LLM_PROVIDERS` configures the text provider order.
- Providers are configured through `.env`; never hardcode keys or model IDs.
- API keys stay server side. Never expose them through Inertia props or `VITE_` variables.
- Never log document content or API keys.
- Tests use the mock summarizer and make no network calls.
- RAG uses Gemini `gemini-embedding-001` at 768 dimensions in live mode; install pgvector and configure `LLM_GEMINI_API_KEY`. Migrations enable the `vector` extension, so the database role must have permission or an administrator must preinstall it.
- Indexing is a durable workflow step. `laravel documents:index` backfills completed documents without chunks; it runs one step per `RAG_EMBEDDING_BATCH` chunks with a pause between steps, each validating and upserting its batch, so finished batches are not repeated; a failed run deletes the chunks of a partly indexed document and keeps a complete index. Only the first 10 chunks are summarized.
- Every RAG retrieval query filters by `documents.user_id` in the same SQL statement that ranks vectors. Keep document text and vectors out of logs, events, and Inertia props.
- Free tiers may use submitted data for training: use sample documents only, never client data.

### Frontend

- Inertia + React + TypeScript. Animate with GSAP through `useGSAP` (`@gsap/react`) with a `scope` ref.
- The database is the source of truth. Broadcast events update the UI; a page reload must show the same state.
- Respect `prefers-reduced-motion`.

### Working style

- The author is learning Go: prefer plain, idiomatic code and briefly explain non-obvious Go concepts (`context`, goroutines, interfaces, error wrapping).
- Code, comments, and commit messages are in English.
- Before calling a change done, run `gofmt -l .`, `go vet ./...`, `go test ./...`, `npm run check`, and `npm test`.
