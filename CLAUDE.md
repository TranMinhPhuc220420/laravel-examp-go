# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

@AGENTS.md

## Skills location

The skills listed above live in `.agents/skills/<name>/SKILL.md`. Claude Code does not discover that directory, so open the file with the Read tool instead of the Skill tool.

Framework docs for the installed version are in the directory printed by `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`; `documentation.md` there is the table of contents.

## Development

- `laravel dev` (or `npm run dev`) — app server, queue worker, and Vite together; the app is at `http://127.0.0.1:8000`. Go and `.env` changes rebuild through Air (`.air.toml`).
- `npm run build && go build -o app .` — production binary.
- `laravel migrate`, `laravel migrate:fresh --seed`, `laravel db:seed [name]`
- `laravel make:migration|make:job|make:command <name>` — creates the file and adds it to that package's `All` list. These are the only generators.
- Single test: `go test ./tests/feature -run TestTheWelcomePageRenders -v`
- `npm run check` covers format, lint, and type-aware type checking; Markdown and `resources/views/` are not formatted.

Tests need a running PostgreSQL server. `tests.New` uses `DATABASE_URL` from `.env` to create separate `<db>_test_N` databases, so that user needs permission to create databases. `.env` values not overridden in `tests/tests.go` also apply during tests.

## Architecture

- The module is named `app`. `main.go` only calls `laravel.Run(bootstrap.Options())`, and the same binary serves HTTP (`serve`) and runs console commands, the queue worker, and the scheduler.
- Nothing is auto-discovered. Routes, commands, jobs, listeners, migrations, and seeders take effect only when listed in their package (`All` or the route functions) and wired in `bootstrap.Options()`. `tests.New` builds the app from those same options.
- Request flow: `routes/web.go` runs with the session auth and Inertia middleware appended in `bootstrap/app.go`; `routes/api.go` is served under `/api`. Handlers return `inertia.Render("Name", props)`, which resolves to `resources/js/pages/Name.tsx` inside the root template `resources/views/app.html`.
- `resources/views` and `database/schema` are embedded into the binary with `go:embed`; built frontend assets in `public/build` are not.
