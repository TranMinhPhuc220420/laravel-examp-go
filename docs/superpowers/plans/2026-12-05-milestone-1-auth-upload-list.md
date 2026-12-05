# Milestone 1: Auth, Upload, List Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A user can register, log in, upload a `.txt` or `.md` file, and see their own documents listed with status `uploaded`.

**Architecture:** Session auth with hand-written handlers (the starter ships none), a `documents` table owned by users, and one Inertia page `Board` that holds the upload form and the list. No workflow, broadcasting, LLM, or animation yet.

**Tech Stack:** Laravel for Go `go.laravel.com` v0.2.0, Go 1.27, PostgreSQL, Inertia 3 + React 19 + TypeScript, Tailwind 4.

**Spec:** `docs/superpowers/specs/2026-12-05-ai-job-board-design.md`

## Global Constraints

- Framework docs are in the directory printed by `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`. Check them rather than guessing an API.
- Uploads: `.txt` and `.md` only, UTF-8. `MAX_INPUT_CHARS=6000`, counted in characters (runes), not bytes.
- Per-user upload rate limit: 10 per minute.
- `status` is one of `uploaded | extracting | summarizing | done | failed`. This milestone only writes `uploaded`.
- Document `content` never reaches Inertia props and is never logged.
- Nothing is auto-discovered: register routes and migrations by hand.
- Tests make no network calls and need the local PostgreSQL server.
- Plain, idiomatic Go; add a short comment where a non-obvious Go concept appears (the author is learning). Code, comments, and commits in English.
- Work on a branch `milestone-1`, not on `main`.
- Before each commit: `gofmt -l .` (no output), `go vet ./...`, `go test ./...`, `npm run check`, `npm run types:check`.

## Review Focus

1. A non-UTF-8 file (for example Shift-JIS Japanese) gets a validation error on `file`, not a 500 or garbled text.
2. A file containing NUL bytes gets a validation error (PostgreSQL `text` rejects NUL).
3. An empty, whitespace-only, or BOM-only file gets a validation error.
4. 6000 Japanese characters with a UTF-8 BOM are accepted, and the BOM is not stored.
5. A very long filename or an upper-case extension (`NOTES.TXT`) works; the title is cut to 255 characters.

All five are pinned by tests in Task 2.

---

### Task 1: Register, log in, log out

**Files:**
- Create: `handlers/registrations/registrations.go`, `handlers/sessions/sessions.go`, `handlers/documents/documents.go` (only `Index` for now)
- Create: `resources/js/pages/Auth/Login.tsx`, `resources/js/pages/Auth/Register.tsx`, `resources/js/pages/Board.tsx`
- Modify: `routes/web.go`, `bootstrap/app.go`
- Test: `tests/feature/auth_test.go`

**Interfaces:**
- Consumes: `models.User`, `factories.User` (password `password`), `tests.New(t)`.
- Produces: `registrations.Create`, `registrations.Store`, `sessions.Create`, `sessions.Store`, `sessions.Destroy`, `documents.Index`, all `func(*web.Request) *web.Response`. Route names `login`, `register`, `dashboard`. Shared Inertia prop `auth.user` (`{id, name, email, ...}` or `null`).

| Method | Path | Handler | Middleware |
|---|---|---|---|
| GET, POST | `/register` | `registrations.Create`, `.Store` | `auth.RedirectIfAuthenticated` |
| GET, POST | `/login` | `sessions.Create`, `.Store` | `auth.RedirectIfAuthenticated` |
| POST | `/logout` | `sessions.Destroy` | `auth.Authenticate` |
| GET | `/dashboard` | `documents.Index` | `auth.Authenticate` |

`/` stays the Welcome page. The existing fallback stays last.

- [ ] **Step 1: Write the failing tests** in `tests/feature/auth_test.go`

```go
func TestGuestsAreSentToLogin(t *testing.T) {
	tests.New(t).WithoutRedirects().Get("/dashboard").AssertRedirect("/login")
}

func TestAUserCanRegister(t *testing.T) {
	client := tests.New(t)

	client.Post("/register", url.Values{
		"name": {"Taylor"}, "email": {"Taylor@Example.com"},
		"password": {"secret-password"}, "password_confirmation": {"secret-password"},
	}).AssertRedirect("/dashboard").AssertAuthenticated()

	client.AssertDatabaseHas("users", db.Values{"email": "taylor@example.com"})
}

func TestRegistrationRejectsATakenEmail(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/register", url.Values{
		"name": {"Other"}, "email": {user.Email},
		"password": {"secret-password"}, "password_confirmation": {"secret-password"},
	}).AssertInvalid("email").AssertGuest()
}

func TestAUserCanLogInAndOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).
		AssertRedirect("/dashboard").
		AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).AssertRedirect("/").AssertGuest()
}

func TestAWrongPasswordIsRejectedAndThrottled(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	wrong := url.Values{"email": {user.Email}, "password": {"wrong"}}

	for range 5 {
		client.Post("/login", wrong).AssertInvalid("email").AssertGuest()
	}

	client.Post("/login", wrong).AssertInvalidMessage("email", "Too many login attempts")
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./tests/feature -run 'Login|Log|Regist' -v`
Expected: FAIL (404 or missing redirect).

- [ ] **Step 3: Implement the handlers and routes**

Follow `authentication.md`: "Logging users in", "Throttling login attempts" (5 per minute, key `login:<email>|<ip>`), "Logging in a user you already have", "Logging out".

- `SignUp{Name, Email, Password}`: name required, max 255; email lowercased, required, email, `model.Unique[models.User]()`; password required, min 8, `hash.Password`, `rule.Confirmed`.
- `Login{Email, Password, Remember}`: email lowercased, required.
- `documents.Index` renders `Board` with no document props yet.
- `bootstrap/app.go`: add `"auth.user": models.CurrentUser(r)` to `share`, and set `EncryptHistory: true` on `inertia.Middleware`. `sessions.Destroy` calls `inertia.ClearHistory(r)` and redirects to `/`.

- [ ] **Step 4: Write the three pages**

Use Inertia `<Form>` (`inertia.md`, "Forms") and show `errors.<field>` under each input. Field names match the structs, plus `password_confirmation`; Login has a `remember` checkbox. Login and Register link to each other. `Board` shows the user's name and a logout button that posts to `/logout`.

- [ ] **Step 5: Run all checks**

Run the five commands from Global Constraints. Expected: all pass.

- [ ] **Step 6: Commit**

```bash
git add handlers routes bootstrap resources/js tests docs
git commit -m "feat: add registration, login and logout"
```

---

### Task 2: Documents table, upload, and list

**Files:**
- Create: `database/migrations/<timestamp>_create_documents_table.go` (via `laravel make:migration create_documents_table`), `models/document.go`, `database/factories/document.go`
- Modify: `handlers/documents/documents.go`, `routes/web.go`, `services/services.go`, `resources/js/pages/Board.tsx`, `.env.example`
- Test: `tests/feature/documents_test.go`

**Interfaces:**
- Consumes: `documents.Index`, the authenticated route group, route name `dashboard`.
- Produces:
  - `models.Document{ID, UserID int64; Title, Content, Status string; Summary, Provider, Error *string; CreatedAt, UpdatedAt time.Time}`, JSON tags in snake case, `Content` tagged `json:"-"`.
  - `models.StatusUploaded = "uploaded"`, `StatusExtracting`, `StatusSummarizing`, `StatusDone`, `StatusFailed`.
  - `factories.Document`
  - `services.Services{MaxInputChars int}` from `env.Int("MAX_INPUT_CHARS", 6000)`
  - `documents.Store`; `POST /documents` with multipart field `file`
  - Inertia prop `documents` on `Board`, newest first

**Schema:** `id`; `user_id` foreign key, cascade on delete, indexed; `title` string; `content` text; `status` string; `summary`, `provider`, `error` nullable text; timestamps.

- [ ] **Step 1: Write the failing tests** in `tests/feature/documents_test.go`

```go
func upload(client *laraveltest.Client, name string, content []byte) *webtest.Response {
	return client.Upload("/documents", nil, webtest.File{Field: "file", Name: name, Content: content})
}

func TestAUserCanUploadADocument(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	upload(client.ActingAs(&user), "notes.md", []byte("# Hello")).AssertRedirect("/dashboard")

	client.AssertDatabaseHas("documents", db.Values{
		"user_id": user.ID, "title": "notes", "content": "# Hello", "status": "uploaded",
	})
}

func TestGuestsCannotUpload(t *testing.T) {
	client := tests.New(t)

	upload(client.WithoutRedirects(), "notes.txt", []byte("hi")).AssertRedirect("/login")
	client.AssertDatabaseCount("documents", 0)
}

func TestBadUploadsAreRejected(t *testing.T) {
	cases := map[string]struct {
		name    string
		content []byte
	}{
		"wrong extension": {"a.pdf", []byte("text")},
		"not utf-8":       {"a.txt", []byte{0x93, 0xfa, 0x96, 0x7b}}, // Shift-JIS
		"nul byte":        {"a.txt", []byte("a\x00b")},
		"empty":           {"a.txt", []byte{}},
		"whitespace only": {"a.txt", []byte(" \n\t ")},
		"bom only":        {"a.txt", []byte("﻿")},
		"too long":        {"a.txt", []byte(strings.Repeat("a", 6001))},
	}

	for label, c := range cases {
		t.Run(label, func(t *testing.T) {
			client := tests.New(t)
			user := client.Create(factories.User)

			upload(client.ActingAs(&user), c.name, c.content).AssertInvalid("file")
			client.AssertDatabaseCount("documents", 0)
		})
	}
}

func TestTheLimitCountsCharactersAndTheBOMIsDropped(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	text := strings.Repeat("あ", 6000)

	upload(client.ActingAs(&user), "ja.txt", []byte("﻿"+text)).AssertValid()

	client.AssertDatabaseHas("documents", db.Values{"content": text})
}

func TestUpperCaseExtensionsAndLongNamesWork(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	upload(client.ActingAs(&user), strings.Repeat("é", 300)+".TXT", []byte("hi")).AssertValid()

	client.AssertDatabaseHas("documents", db.Values{"title": strings.Repeat("é", 255)})
}

func TestUsersSeeOnlyTheirOwnDocuments(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	owned := func(id int64, title string) func(*factory.Faker, *models.Document) {
		return func(_ *factory.Faker, d *models.Document) { d.UserID, d.Title = id, title }
	}
	client.Create(factories.Document.State(owned(user.ID, "older")))
	client.Create(factories.Document.State(owned(user.ID, "newer")))
	client.Create(factories.Document.State(owned(other.ID, "private")))

	client.ActingAs(&user).Get("/dashboard").
		AssertInertia("Board").
		AssertProp("documents.0.title", "newer").
		AssertProp("documents.1.title", "older").
		AssertPropMissing("documents.2").
		AssertPropMissing("documents.0.content")
}

func TestUploadsAreRateLimited(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	acting := client.ActingAs(&user)

	for range 10 {
		upload(acting, "a.txt", []byte("hi")).AssertValid()
	}

	upload(acting, "a.txt", []byte("hi")).AssertTooManyRequests()
}
```

A filename of 300 two-byte characters may exceed what the multipart temp-file handling accepts. If the test client rejects it before the handler runs, report that instead of weakening the assertion silently.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./tests/feature -run 'Upload|Document|Limit' -v`
Expected: compile FAIL (`models.Document` undefined).

- [ ] **Step 3: Add the migration, model, factory, and service setting**

The factory defaults `Status` to `models.StatusUploaded`. Add `MAX_INPUT_CHARS=6000` to `.env.example`.

- [ ] **Step 4: Implement `documents.Store` and extend `documents.Index`**

- Route: `POST /documents` in the authenticated group, with `middleware.ThrottlePerMinute(10).WithBucket("uploads")`.
- Input struct with `File *web.Upload`; rules: required, `rule.Extensions("txt", "md")`, `rule.Max(1024)` (kilobytes, a guard before reading the file).
- After validation: read with `Open` (`defer file.Close()`), strip one leading BOM, then reject with `web.Invalid("file", message)` if not `utf8.Valid`, if it contains NUL, if blank after `strings.TrimSpace`, or if `utf8.RuneCountInString` exceeds `services.From(r).MaxInputChars`.
- Title: filename without extension, cut to 255 runes, `Untitled` when empty. Store content otherwise unchanged (normalizing belongs to the milestone 2 "extract" step).
- `UserID` comes from the logged-in user, never from the request. Redirect to route `dashboard`.
- `Index`: the user's documents only, `Latest("id")`.

- [ ] **Step 5: Add the upload form and list to `Board.tsx`**

`<Form action="/documents" method="post">` with `<input type="file" name="file" accept=".txt,.md">`, showing `errors.file` and disabling the button while `processing`. List each document's title and status; show an empty state when there are none.

- [ ] **Step 6: Run all checks**

Run the five commands from Global Constraints. Expected: all pass.

- [ ] **Step 7: Migrate and try it in the browser**

Run `laravel migrate`, then `laravel dev`. At `http://127.0.0.1:8000/register`: register, upload a sample `.md` file, see it listed as `uploaded`, reload (still there), log out, and confirm `/dashboard` redirects to `/login`. Use sample documents only.

- [ ] **Step 8: Commit**

```bash
git add database models handlers routes services resources/js tests .env.example
git commit -m "feat: upload text documents and list them"
```

---

## Not in this milestone

Board columns, document detail page, workflow, `Summarizer`, Reverb, GSAP, password reset, email verification.
