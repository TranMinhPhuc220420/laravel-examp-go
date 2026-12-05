# Milestone 2: Workflow with the Mock Summarizer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An uploaded document moves through `extracting → summarizing → done` in a durable workflow that calls a mock `Summarizer`; a forced failure retries and recovers, and exhausted retries mark the document `failed`.

**Architecture:** A `Summarizer` interface in `services/llm/` with one implementation, `Mock`, held on `services.Services`. The upload handler starts `workflows.ProcessDocument` in the same transaction that creates the row. The workflow saves each status change in a step, splits the text into chunks, summarizes at most 2 chunks at a time with `run.Go`, combines the chunk summaries, and saves the result. A document detail page shows the summary, provider, and error. No broadcasting (milestone 3), no animation (milestone 4), no real providers (milestone 5).

**Tech Stack:** Laravel for Go `go.laravel.com` v0.2.0 (`workflow`, `workflowtest`), Go 1.27, PostgreSQL, Inertia 3 + React 19 + TypeScript.

**Spec:** `docs/superpowers/specs/2026-12-05-ai-job-board-design.md` (milestone 2 of 6)

## Global Constraints

- Framework docs: the directory printed by `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`; `workflows.md` is the reference for this milestone. Check it rather than guessing an API.
- `Handle` reruns on every advance: all I/O (database, summarizer, clock) happens inside `run.Step` / `run.Do` / `run.Go`. `Handle` branches only on the workflow's fields and on step results.
- Step names are fixed strings and unique per run: `extract`, `mark summarizing`, `summarize chunk N` (N starts at 1), `combine summaries`, `finish`. Never rename them later.
- Steps can run twice: each one must be safe to repeat.
- Application code depends on `llm.Summarizer`, never on a concrete type. The workflow owns retries; the summarizer never retries.
- LLM step options: `workflow.Tries(3)`, `workflow.Backoff(5*time.Second, 30*time.Second)`, `workflow.Timeout(60*time.Second)`.
- At most 2 chunks in flight. Chunk size `LLM_CHUNK_CHARS=2000` runes; `MAX_INPUT_CHARS=6000` already caps a document at 3 chunks.
- Runs start with `workflow.PurgeWhenFinished()`, because step outputs hold document text.
- Never log document content. `content` never reaches Inertia props (`json:"-"` already does this). The stored `error` holds no document text and is at most 500 runes.
- Config via `.env` only: `LLM_DRIVER=mock` (the only accepted value this milestone; anything else fails at startup), `LLM_MOCK_DELAY=2s`, `LLM_CHUNK_CHARS=2000`. Tests set `LLM_MOCK_DELAY=0s`.
- Tests make no network calls. Tests run on the `sync` queue and `memory` workflow store (already set in `tests/tests.go`).
- Plain, idiomatic Go with a short comment where a non-obvious Go concept appears (`context` cancellation, `sync.Mutex`, interfaces, `errors.Is`, goroutines via `run.Go`). Code, comments, and commits in English.
- Work on a branch `milestone-2`, not on `main`.
- Before each commit: `gofmt -l .` (no output), `go vet ./...`, `go test ./...`, `npm run check`.

## Review Focus

1. A paragraph longer than the chunk size with no line breaks (Japanese, no spaces) is hard-split on a rune boundary: every chunk is valid UTF-8 and at most `LLM_CHUNK_CHARS` runes. → Task 2, `TestLongParagraphIsSplitOnRuneBoundaries`.
2. The document is deleted (user deleted, cascade) while its run is queued: the run fails at once with no retries and no panic, and `Failed` does not error. → Task 3, `TestADeletedDocumentFailsWithoutRetrying`.
3. A run is replayed after a summary was already saved (worker crash after `finish`, or `workflow:retry`): no new summarizer call, the saved summary stays. → Task 3, `TestAnAlreadySummarizedDocumentIsNotSummarizedAgain`.
4. A summarizer call hangs: the step timeout cancels `ctx` and the mock returns `ctx.Err()` promptly instead of sleeping on. → Task 1, `TestMockStopsWhenTheContextEnds`.
5. A failure on one chunk retries only that chunk; chunks already summarized are not called again. → Task 3, `TestARetryDoesNotRepeatFinishedChunks`.

---

### Task 1: `Summarizer` interface and the mock

**Files:**
- Create: `services/llm/summarizer.go`, `services/llm/mock.go`
- Test: `services/llm/mock_test.go` (plain `go test`, package `llm`, no app)
- Modify: `services/services.go`, `tests/tests.go`, `.env.example`

**Interfaces:**
- Produces:
  - `type Summary struct { Text string \`json:"text"\`; Provider string \`json:"provider"\` }` (JSON tags: workflow steps encode their results as JSON)
  - `type Summarizer interface { Summarize(ctx context.Context, text string) (Summary, error) }`
  - `type Mock struct { Delay time.Duration; /* unexported: mu sync.Mutex, seen map[string]bool */ }`, `func NewMock(delay time.Duration) *Mock`, `(*Mock).Summarize`
  - `var ErrForcedFailure = errors.New("mock summarizer: forced failure")`
  - Markers: `const FailMarker = "[mock:fail]"`, `const FlakyMarker = "[mock:flaky]"`
  - `services.Services` gains `Summarizer llm.Summarizer` and `ChunkChars int`.

Mock behaviour, in order:
1. Wait `Delay`, or return `ctx.Err()` as soon as `ctx` ends (`select` on `time.After` and `ctx.Done()`).
2. Text contains `FailMarker` → return `ErrForcedFailure` every time.
3. Text contains `FlakyMarker` and this exact text has not been seen by this `Mock` → remember it, return `ErrForcedFailure`. Key the map by the SHA-256 hex of the text so the mock holds no document content. Guard the map with the mutex: `run.Go` calls it from several goroutines.
4. Otherwise return `Summary{Text: fmt.Sprintf("Mock summary of %d characters.", utf8.RuneCountInString(text)), Provider: "mock"}`.

- [ ] **Step 1: Write the failing tests** in `services/llm/mock_test.go`

```go
func TestMockSummarizesDeterministically(t *testing.T) {
	got, err := NewMock(0).Summarize(t.Context(), "こんにちは")
	// err == nil; got == Summary{Text: "Mock summary of 5 characters.", Provider: "mock"}
}

func TestMockFailMarkerAlwaysFails(t *testing.T) {
	m := NewMock(0)
	// two calls with "a [mock:fail] b": both errors.Is(err, ErrForcedFailure)
}

func TestMockFlakyMarkerFailsOnceThenSucceeds(t *testing.T) {
	m := NewMock(0)
	// first call "x [mock:flaky]": errors.Is(err, ErrForcedFailure)
	// second call same text: err == nil
	// first call with a different flaky text still fails
}

func TestMockStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := NewMock(time.Hour).Summarize(ctx, "hi")
	// errors.Is(err, context.DeadlineExceeded); time.Since(start) < time.Second
}

func TestMockIsSafeForConcurrentUse(t *testing.T) {
	// 20 goroutines call Summarize with distinct flaky texts; run with -race
}
```

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./services/llm/ -race -v`
Expected: FAIL, `undefined: NewMock`.

- [ ] **Step 3: Implement `summarizer.go` and `mock.go`** as specified above. Add a doc comment on `Summarizer` explaining that the workflow depends on the interface so milestone 5 can add real providers without touching it.

- [ ] **Step 4: Run them to verify they pass**

Run: `go test ./services/llm/ -race -v`
Expected: PASS.

- [ ] **Step 5: Wire the services**

In `services.New`:
- `ChunkChars: env.Int("LLM_CHUNK_CHARS", 2000)`
- `delay := env.Value("LLM_MOCK_DELAY", 2*time.Second, time.ParseDuration)`
- `driver := env.Value("LLM_DRIVER", "mock", parseDriver)` where `parseDriver(s string) (string, error)` returns an error for anything but `"mock"`; `env` records it and startup fails.
- `Summarizer: llm.NewMock(delay)`.

Add `"LLM_DRIVER": "mock"` and `"LLM_MOCK_DELAY": "0s"` to the env map in `tests/tests.go`. Add to `.env.example` under `MAX_INPUT_CHARS`:

```
LLM_DRIVER=mock
LLM_MOCK_DELAY=2s
LLM_CHUNK_CHARS=2000
```

- [ ] **Step 6: Verify and commit**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no gofmt output, all tests PASS.

```bash
git add services/ tests/tests.go .env.example
git commit -m "feat: add the Summarizer interface and a mock summarizer"
```

---

### Task 2: Normalize and chunk text

**Files:**
- Create: `workflows/chunks.go`
- Test: `workflows/chunks_test.go` (plain `go test`, package `workflows`)

**Interfaces:**
- Produces: `func normalizeText(s string) string`, `func splitIntoChunks(s string, limit int) []string`

Rules:
- `normalizeText`: `\r\n` and `\r` → `\n`; trim trailing spaces/tabs on each line; collapse 3+ consecutive newlines to 2; trim the whole string.
- `splitIntoChunks`: split on blank lines (`\n\n`) into paragraphs; greedily pack paragraphs, joined by `\n\n`, into chunks of at most `limit` runes; a paragraph longer than `limit` is cut into `limit`-rune pieces (by runes, never bytes). No chunk is empty. Empty input → `nil`. `limit < 1` panics (programmer error).

- [ ] **Step 1: Write the failing tests**

```go
func TestNormalizeText(t *testing.T) {
	// "  a \r\nb\r\r\r\n\nc\t\n" → "a\nb\n\nc"
}

func TestShortTextIsOneChunk(t *testing.T) {
	// splitIntoChunks("a\n\nb", 2000) == []string{"a\n\nb"}
}

func TestParagraphsArePackedUpToTheLimit(t *testing.T) {
	// three paragraphs of 900 "x" each, limit 2000 →
	// 2 chunks: first is p1+"\n\n"+p2 (1802 runes), second is p3
}

func TestLongParagraphIsSplitOnRuneBoundaries(t *testing.T) {
	text := strings.Repeat("あ", 4500)
	chunks := splitIntoChunks(text, 2000)
	// len(chunks) == 3; rune counts 2000, 2000, 500
	// every chunk: utf8.ValidString(chunk)
	// strings.Join(chunks, "") == text
}

func TestEmptyTextHasNoChunks(t *testing.T) {
	// splitIntoChunks("", 2000) == nil
}
```

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./workflows/ -run 'Normalize|Chunk|Paragraph' -v`
Expected: FAIL, `undefined: splitIntoChunks`.

- [ ] **Step 3: Implement both functions** in `workflows/chunks.go`. Comment that `[]rune(s)` converts to Unicode code points so the cut never lands inside a multi-byte character.

- [ ] **Step 4: Run them to verify they pass**

Run: `go test ./workflows/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add workflows/chunks.go workflows/chunks_test.go
git commit -m "feat: normalize document text and split it into chunks"
```

---

### Task 3: The `ProcessDocument` workflow

**Files:**
- Create: `workflows/process_document.go`, `workflows/workflows.go`
- Create (generator): `laravel make:migration create_workflow_tables` → body `return workflow.CreateTables(ctx)` (the generator adds it to `migrations.All`)
- Modify: `bootstrap/app.go` (`Workflows: workflows.All`), `commands/schedule.go`
- Test: `tests/feature/process_document_test.go`

**Interfaces:**
- Consumes: `llm.Summary`, `services.From(ctx).Summarizer`, `services.From(ctx).ChunkChars` (Task 1); `normalizeText`, `splitIntoChunks` (Task 2); `models.Status*` constants.
- Produces:
  - `type ProcessDocument struct { DocumentID int64 \`json:"document_id"\` }`
  - `func (ProcessDocument) WorkflowName() string { return "documents.process" }` (stable name, so moving the type does not strand runs)
  - `func (p ProcessDocument) Handle(run *workflow.Run) error`
  - `func (p ProcessDocument) Failed(ctx context.Context, err error) error`
  - `var All = []any{ProcessDocument{}}`

`Handle` flow:
1. `extracted, err := run.Step("extract", p.extract)` → `type extracted struct { Chunks []string \`json:"chunks"\`; HasSummary bool \`json:"has_summary"\` }`. The step loads the document (`db.IsNotFound(err)` → return `workflow.Fatal(err)`), sets `status=extracting`, and if `summary` is already set returns `HasSummary: true` without chunking; otherwise returns `splitIntoChunks(normalizeText(doc.Content), ChunkChars)`.
2. If `HasSummary`: `run.Do("finish", ...)` with an empty summary, which only sets `status=done, error=NULL`. Return.
3. `run.Do("mark summarizing", ...)` sets `status=summarizing`.
4. Summarize chunks in batches of 2: for each batch, start `run.Go(fmt.Sprintf("summarize chunk %d", i+1), ..., llmOptions...)` for each chunk, then `Wait()` every task of the batch before starting the next batch (the framework requires waiting for every task before the next operation).
5. One chunk → its summary is the result. More → `run.Step("combine summaries", ...)` summarizes the chunk texts joined by `\n\n`, with the LLM options.
6. `run.Do("finish", ...)` saves `summary`, `provider`, `status=done`, `error=NULL`.

`Failed` sets `status=failed` and `error` = `err.Error()` cut to 500 runes. Updating zero rows (deleted document) is not an error.

Use one helper for every write: `func updateDocument(ctx context.Context, id int64, values db.Values) error`, through the model query builder so `updated_at` changes.

Add to `commands.Schedule`: `s.Command("workflow:recover").EveryFiveMinutes()` and `s.Command("workflow:prune").Daily()`.

- [ ] **Step 1: Write the failing tests** in `tests/feature/process_document_test.go`

Helper: `createDoc(client, user, content string) models.Document` via `client.Create(factories.Document...)` with `UserID` and `Content` set (see `database/factories/document.go`).

```go
func TestProcessingADocumentSavesItsSummary(t *testing.T) {
	// content "hello world"
	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	run.AssertCompleted().AssertStepRan("extract").AssertStepRan("summarize chunk 1").AssertStepNotRan("combine summaries")
	client.AssertDatabaseHas("documents", db.Values{"id": doc.ID, "status": "done",
		"summary": "Mock summary of 11 characters.", "provider": "mock", "error": nil})
}

func TestALongDocumentIsSummarizedInChunksAndCombined(t *testing.T) {
	// content: three paragraphs of 1500 "a" joined by "\n\n" (chunk size 2000 → 3 chunks)
	// AssertCompleted; steps "summarize chunk 1..3" and "combine summaries" ran
	// each chunk summary is "Mock summary of 1500 characters." (32 runes), so the
	// combine input is 3*32 + 2*2 = 100 runes:
	// row: status "done", summary "Mock summary of 100 characters."
}

func TestAFlakySummarizerIsRetriedAndRecovers(t *testing.T) {
	// content "hello [mock:flaky]"
	run := workflowtest.Start(...)
	run.AssertRetrying("summarize chunk 1")
	client.AssertDatabaseHas("documents", db.Values{"id": doc.ID, "status": "summarizing"})
	client.Travel(6 * time.Second)
	run.Advance().AssertCompleted().AssertStepTries("summarize chunk 1", 2)
	// status "done"
}

func TestExhaustedRetriesMarkTheDocumentFailed(t *testing.T) {
	// content "secret text [mock:fail]"
	run := workflowtest.Start(...)
	client.Travel(6 * time.Second); run.Advance()
	client.Travel(31 * time.Second); run.Advance()
	run.AssertFailed().AssertStepTries("summarize chunk 1", 3)
	// row: status "failed", summary nil; error contains "forced failure",
	// does not contain "secret text", and is at most 500 runes
}

func TestARetryDoesNotRepeatFinishedChunks(t *testing.T) {
	// three 1500-"a" paragraphs, the third ends with " [mock:flaky]"
	// first Start: AssertRetrying("summarize chunk 3")
	// Travel 6s, Advance: AssertCompleted
	// AssertStepTries("summarize chunk 1", 1), ("summarize chunk 2", 1), ("summarize chunk 3", 2)
}

func TestAnAlreadySummarizedDocumentIsNotSummarizedAgain(t *testing.T) {
	// doc with Summary "kept", Provider "earlier", Status "summarizing"
	// AssertCompleted().AssertStepNotRan("summarize chunk 1")
	// row: summary "kept", provider "earlier", status "done"
}

func TestADeletedDocumentFailsWithoutRetrying(t *testing.T) {
	// create doc, then delete it (model.Delete or db.Table("documents").WhereEq("id", id).Delete)
	run := workflowtest.Start(...)
	run.AssertFailed().AssertStepTries("extract", 1)
}
```

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./tests/feature -run 'Process|Long|Flaky|Exhausted|Retry|Already|Deleted' -v`
Expected: FAIL, `undefined: workflows.ProcessDocument`.

- [ ] **Step 3: Create the workflow tables migration** with `laravel make:migration create_workflow_tables`, body `return workflow.CreateTables(ctx)`. Run `laravel migrate` once locally to check it applies.

- [ ] **Step 4: Implement the workflow, `workflows.All`, the `Workflows:` option, and the schedule entries** as specified above. In `Handle`, comment that it runs again from the top on each advance and that `run.Go` runs a step in its own goroutine.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./tests/feature -v`
Expected: PASS, including the milestone 1 tests.

- [ ] **Step 6: Verify and commit**

Run: `gofmt -l . && go vet ./... && go test ./...`

```bash
git add workflows/ database/migrations/ bootstrap/app.go commands/schedule.go tests/feature/process_document_test.go
git commit -m "feat: process documents in a durable workflow with the mock summarizer"
```

---

### Task 4: Start the workflow on upload

**Files:**
- Modify: `handlers/documents/documents.go` (`Store`)
- Test: `tests/feature/documents_test.go`

**Interfaces:**
- Consumes: `workflows.ProcessDocument` (Task 3).

In `Store`, replace the bare `model.Create` with:

```go
err := db.Transaction(r, func(ctx context.Context) error {
	if err := model.Create(ctx, &doc); err != nil {
		return err
	}
	_, err := workflow.PurgeWhenFinished().Start(ctx, workflows.ProcessDocument{DocumentID: doc.ID})
	return err
})
```

Comment that inside a transaction the run is queued only after commit, so the worker never looks for a row that is not there yet, and a rolled-back insert starts nothing.

- [ ] **Step 1: Update and add tests** in `tests/feature/documents_test.go`

- `TestAUserCanUploadADocument`: add `started := workflowtest.New(client)` before the upload; keep the `status: "uploaded"` assertion (the fake does not run the workflow); add `started.AssertStarted(func(w workflows.ProcessDocument) bool { return w.DocumentID == <the new row's id> })` (read the id with `model.Query[models.Document]().First`).
- `TestBadUploadsAreRejected`: add a fake per subtest and `started.AssertNothingStarted()`.
- New `TestAnUploadIsSummarizedEndToEnd`: no fake; upload `notes.txt` with `hello world`; on the `sync` queue the run advances inline, so `AssertDatabaseHas("documents", {"status": "done", "provider": "mock", "summary": "Mock summary of 11 characters."})`.

- [ ] **Step 2: Run them to verify the new assertions fail**

Run: `go test ./tests/feature -run 'Upload' -v`
Expected: FAIL on `AssertStarted` and on `status done`.

- [ ] **Step 3: Implement the change in `Store`.**

- [ ] **Step 4: Run all tests**

Run: `go test ./...`
Expected: PASS. If `TestAnUploadIsSummarizedEndToEnd` shows `uploaded`, the sync queue did not advance the run inside the request: check `workflows.md` › Testing and `queues.md` › sync before changing the test.

- [ ] **Step 5: Manual check, then commit**

With `laravel dev` running (queue worker included), upload a sample file; reload `/dashboard` after ~2 s and see `done`. Upload a file containing `[mock:flaky]`: it stays `summarizing` ~5 s, then `done`. Upload one containing `[mock:fail]`: `failed` after ~35 s. `laravel workflow:list` lists the runs.

```bash
git add handlers/documents/documents.go tests/feature/documents_test.go
git commit -m "feat: start document processing when a file is uploaded"
```

---

### Task 5: Document detail page and failed cards

**Files:**
- Modify: `handlers/documents/documents.go` (add `Show`), `routes/web.go`, `resources/js/pages/Board.tsx`
- Create: `resources/js/pages/Documents/Show.tsx`
- Test: `tests/feature/documents_test.go`

**Interfaces:**
- Produces: `documents.Show(r *web.Request) *web.Response`, route `GET /documents/{document}` named `documents.show`, inside the `auth.Authenticate` group. Inertia page `Documents/Show` with prop `document` (`models.Document`; `content` is excluded by its `json:"-"` tag).

`Show` loads the document with `WhereEq("id", …)` and `WhereEq("user_id", currentUser.ID)`, so another user's document is a 404, not a 403 (do not reveal that it exists). A non-numeric id is a 404.

The page shows title, status, summary (or "No summary yet."), provider, and error. The Board links each title to its page and marks `failed` cards (red status badge). Reuse the `Document` TypeScript type: move it to `resources/js/types/document.ts` and import it from both pages.

- [ ] **Step 1: Write the failing tests**

```go
func TestAUserCanSeeTheirDocument(t *testing.T) {
	// doc with Summary "short summary", Provider "mock", Status "done", Content "private body"
	// GET /documents/{id} as owner: AssertOK; Inertia component "Documents/Show";
	// prop document.summary == "short summary"; response does not contain "private body"
}

func TestOtherUsersDocumentsAreNotFound(t *testing.T) {
	// GET another user's doc → 404; GET /documents/abc → 404
}

func TestGuestsCannotSeeDocuments(t *testing.T) {
	// WithoutRedirects GET /documents/1 → redirect /login
}
```

Use the Inertia assertions already used in `tests/feature/documents_test.go` for the Board.

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./tests/feature -run 'SeeTheir|OtherUsers|GuestsCannotSee' -v`
Expected: FAIL with 404 for the owner (no route yet).

- [ ] **Step 3: Implement `Show`, the route, `Documents/Show.tsx`, the shared type, and the Board changes.**

- [ ] **Step 4: Verify everything**

Run: `gofmt -l . && go vet ./... && go test ./... && npm run check`
Expected: all pass. In the browser, a failed document's page shows its error and the Board marks it red.

- [ ] **Step 5: Commit**

```bash
git add handlers/documents/documents.go routes/web.go resources/js/ tests/feature/documents_test.go
git commit -m "feat: add the document detail page and mark failed documents"
```

---

## Out of scope (later milestones)

- Broadcasting status changes and the per-user private channel: milestone 3.
- GSAP board animation: milestone 4.
- OpenAI-compatible adapter (openai-go v3, `option.WithMaxRetries(0)`), Gemini primary, Groq fallback on 429, `LLM_PRIMARY_*` / `LLM_FALLBACK_*`: milestone 5. The spec marks this section "proposed, not yet confirmed", so confirm it before planning milestone 5.
- A retry button in the UI. Use `laravel workflow:retry ID` for now.
