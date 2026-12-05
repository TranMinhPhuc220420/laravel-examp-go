# Milestone 3: Realtime Updates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After an upload, the board and the document page move the card through `uploaded → extracting → summarizing → done` (or `failed`) without a manual reload. A reload always shows the same state.

**Architecture:** Every saved status change dispatches one event, `events.DocumentStatusChanged`. It is broadcast on the owner's private channel `users.{id}.documents`, which `routes/channels.go` authorizes for that user only. The pages do not apply event data themselves. The Board's `documents` prop and the Show page's `document` prop are Inertia **live props** (`inertia.Live`), so each event makes the Inertia client partially reload that prop from the handler. The database therefore stays the only source of truth, and the payload only needs `id` and `status`. The Board becomes four columns. No GSAP (milestone 4), no real providers (milestone 5).

**Tech Stack:** Laravel for Go `go.laravel.com` v0.2.0 (`broadcast`, `broadcasttest`, `event`, `inertia` live props, local Reverb), Inertia 3.11 (`@inertiajs/react/echo`), `@laravel/echo-react` + `laravel-echo` + `pusher-js`, React 19, TypeScript.

**Spec:** `docs/superpowers/specs/2026-12-05-ai-job-board-design.md` (milestone 3 of 6)

## Global Constraints

- Framework docs: the directory printed by `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`. `broadcasting.md`, `inertia.md#live-props`, and `websockets.md` are the references for this milestone. Check them rather than guessing an API.
- Order is always **save, then broadcast**. A broadcast describes a row that is already committed. Inside `db.Transaction`, the framework holds the broadcast until commit.
- Payload is exactly `{"id": <document id>, "status": "<status>"}`. Never title, content, summary, error, or user id. Everything else reaches the page through the live-prop reload, which runs the owner-scoped query.
- Channel: `broadcast.Private(fmt.Sprintf("users.%d.documents", userID))`. Event name: the type name `DocumentStatusChanged` (no `BroadcastAs`, so Echo needs no leading dot).
- In the workflow, broadcasting happens inside the same step as the status update (never in `Handle`). Steps can run twice, and a duplicate event is harmless because the client only reloads.
- Broadcasts stay queued (no `BroadcastNow`). A Reverb outage must never fail a step or an upload.
- Remove the starter `example-channel`. Only registered channels can be subscribed to.
- Keys: only `VITE_REVERB_APP_KEY/HOST/PORT/SCHEME` reach the browser. `REVERB_APP_SECRET` never gets a `VITE_` twin.
- Tests keep `BROADCAST_CONNECTION=discard` from `tests/tests.go`. Tests that check channel authorization override it to `reverb` with dummy credentials, because `log` and `discard` refuse every private subscription. No test contacts a Reverb server.
- Plain Go with short comments on non-obvious concepts (interfaces satisfied implicitly by `BroadcastOn`, `context` carrying the app into `event.Dispatch`). Code, comments, and commits in English.
- Branch `milestone-3`, created from `milestone-2` (or from `main` once milestone 2 is merged).
- Before each commit: `gofmt -l .` (no output), `go vet ./...`, `go test ./...`, `npm run check`.

## Review Focus

1. A signed-in user changes the id in `private-users.{id}.documents` to someone else's: `403`, and the callback never authorizes it. → Task 1, `TestUsersCanOnlySubscribeToTheirOwnDocumentsChannel`.
2. The broadcast payload leaks document data (title, error text, content) to the channel: it must carry only `id` and `status`. → Task 1, `TestTheStatusEventCarriesOnlyIdAndStatus`.
3. The document is deleted while its run is queued: the run fails without a broadcast and without an error from `Failed`. → Task 2, `TestADeletedDocumentBroadcastsNothing`.
4. A retried LLM step or a replayed run sends events twice or late: a reload still shows exactly what the database holds. → Task 3, `TestABoardReloadShowsTheSavedStatus`.
5. Reverb is down or `BROADCAST_CONNECTION` is `log`/`discard`: upload and processing still reach `done`. This is already pinned by `TestAnUploadIsSummarizedEndToEnd`, which runs with `discard`. Keep it green and do not add `BroadcastNow`.

---

### Task 1: Status event and the per-user private channel

**Files:**
- Create: `events/document_status_changed.go`
- Delete: `events/example.go` (check with codegraph `codegraph_callers ExampleEvent` that nothing uses it)
- Modify: `routes/channels.go`
- Test: `tests/feature/broadcasting_test.go`

**Interfaces:**
- Produces:
  - `type DocumentStatusChanged struct { DocumentID int64 \`json:"id"\`; UserID int64 \`json:"-"\`; Status string \`json:"status"\` }`
  - `func (e DocumentStatusChanged) BroadcastOn() []broadcast.Channel`: returns the single private channel `users.{UserID}.documents`.
  - `func DocumentsChannel(userID int64) broadcast.Channel` in `events`, used by `BroadcastOn` and by tests, so the channel name is spelled once.
  - `routes.Channels` registers `channel.Private("users.{user}.documents", ...)`. The callback returns `user.ID == r.PathInt("user")`. A path value that does not parse returns the error, and the framework turns it into `403`.

- [ ] **Step 1: Write the failing tests** in `tests/feature/broadcasting_test.go`

```go
func reverbClient(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "test-app",
		"REVERB_APP_KEY":       "test-key",
		"REVERB_APP_SECRET":    "test-secret",
	}))
}

func subscribe(c interface{ Post(string, url.Values) *webtest.Response }, channel string) *webtest.Response {
	return c.Post("/broadcasting/auth", url.Values{"socket_id": {"123.456"}, "channel_name": {channel}})
}

func TestUsersCanOnlySubscribeToTheirOwnDocumentsChannel(t *testing.T) {
	client := reverbClient(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	own := fmt.Sprintf("private-users.%d.documents", owner.ID)

	subscribe(client, own).AssertForbidden()                        // guest
	subscribe(client.ActingAs(&owner), own).AssertOK()
	subscribe(client.ActingAs(&other), own).AssertForbidden()       // someone else's id
	subscribe(client.ActingAs(&owner), "private-users.abc.documents").AssertForbidden()
	subscribe(client.ActingAs(&owner), "private-example-channel").AssertForbidden() // starter channel removed
}

func TestTheStatusEventCarriesOnlyIdAndStatus(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)

	err := event.Dispatch(client.Context(), events.DocumentStatusChanged{DocumentID: 3, UserID: 7, Status: models.StatusDone})
	// t.Fatal on err

	broadcasts.AssertBroadcasted(func(_ events.DocumentStatusChanged, b broadcasttest.Broadcast) bool {
		return len(b.Channels) == 1 && b.Channels[0] == broadcast.Private("users.7.documents") &&
			reflect.DeepEqual(b.Payload(), map[string]any{"id": 3.0, "status": "done"})
	})
}
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `go test ./tests/feature -run 'TestUsersCanOnlySubscribe|TestTheStatusEvent' -v`
Expected: build failure (`events.DocumentStatusChanged` undefined).

- [ ] **Step 3: Implement the event and the channel**, delete `events/example.go`, and replace `example-channel` in `routes/channels.go`.

- [ ] **Step 4: Run the tests and confirm they pass**

Run: `go test ./tests/feature -run 'TestUsersCanOnlySubscribe|TestTheStatusEvent' -v`
Expected: PASS. If the guest case returns something other than `403`, read `broadcasting.md#authorizing-subscriptions` before changing the test.

- [ ] **Step 5: Commit**: `feat: add the document status event and a private channel per user`

---

### Task 2: Broadcast every saved status change

**Files:**
- Modify: `workflows/process_document.go` (replace `updateDocument`), `handlers/documents/documents.go` (`Store`)
- Test: `tests/feature/process_document_test.go`, `tests/feature/documents_test.go`

**Interfaces:**
- Consumes: `events.DocumentStatusChanged`, `events.DocumentsChannel` (Task 1).
- Produces: `func saveStatus(ctx context.Context, id int64, values db.Values) error` in `workflows`, which replaces `updateDocument` in every call site (`extract`, `markSummarizing`, `finish`, `Failed`). It runs the update. If 0 rows changed (document deleted), it returns `nil` without broadcasting. Otherwise it reads the row back with `model.Find` and dispatches `DocumentStatusChanged{DocumentID: doc.ID, UserID: doc.UserID, Status: doc.Status}` with `event.Dispatch(ctx, ...)`. Reading back means the event always carries the saved status and the owner.
- `Store` dispatches `DocumentStatusChanged{..., Status: models.StatusUploaded}` inside its existing `db.Transaction`, after `model.Create` and before `workflow.Start`, so the broadcast is held until commit.

- [ ] **Step 1: Write the failing tests**

Add a helper in `process_document_test.go`:

```go
func statuses(b *broadcasttest.Fake) []string // the "status" of each DocumentStatusChanged, in order
```

Tests (each starts with `broadcasts := broadcasttest.New(client)`):

- `TestProcessingBroadcastsEachStatusChange`: the `hello world` run. `statuses(broadcasts)` equals `[]string{"extracting", "summarizing", "done"}`, and every broadcast's `Channels[0] == events.DocumentsChannel(user.ID)`.
- `TestExhaustedRetriesBroadcastFailed`: reuse the setup of `TestExhaustedRetriesMarkTheDocumentFailed` (`[mock:fail]`, travel past the backoffs). The last status is `"failed"`, and its payload has no `"error"` key.
- `TestADeletedDocumentBroadcastsNothing`: the setup of `TestADeletedDocumentFailsWithoutRetrying`. `broadcasts.AssertNothingBroadcasted()`.
- In `documents_test.go`, `TestAnUploadBroadcastsEveryStatusInOrder`: upload `hello world` (sync queue runs the whole workflow). `statuses` equals `[]string{"uploaded", "extracting", "summarizing", "done"}`.

- [ ] **Step 2: Run and confirm they fail**

Run: `go test ./tests/feature -run 'Broadcast' -v`
Expected: FAIL. Nothing is broadcast yet, so `statuses` is empty.

- [ ] **Step 3: Implement `saveStatus` and the `Store` dispatch.** Leave the step names untouched (Global Constraints of milestone 2).

- [ ] **Step 4: Run the whole feature suite**

Run: `go test ./tests/feature -v`
Expected: PASS, including all milestone 2 workflow tests and `TestAnUploadIsSummarizedEndToEnd`.

- [ ] **Step 5: Commit**: `feat: broadcast each saved document status`

---

### Task 3: Live props on the board and the document page

**Files:**
- Modify: `handlers/documents/documents.go` (`Index`, `Show`)
- Test: `tests/feature/documents_test.go`

**Interfaces:**
- Consumes: `events.DocumentStatusChanged` (Task 1).
- Produces:
  - `Index`: `"documents": inertia.Live(documents, events.DocumentStatusChanged{UserID: user.ID})`
  - `Show`: keep the owner-scoped lookup and `404` first, then `"document": inertia.Live(doc, events.DocumentStatusChanged{UserID: user.ID})`.
  - The client receives, for the reloaded prop, `liveProps.<prop>.listeners = [{channel: {name: "users.<id>.documents", type: "private"}, events: ["DocumentStatusChanged"]}]`.

- [ ] **Step 1: Write the failing tests**

```go
func liveListeners(userID int64) []any {
	return []any{map[string]any{
		"channel": map[string]any{"name": fmt.Sprintf("users.%d.documents", userID), "type": "private"},
		"events":  []any{"DocumentStatusChanged"},
	}}
}

func TestTheBoardReloadsDocumentsOnStatusEvents(t *testing.T) {
	// GET /dashboard as user, then:
	page.ReloadOnly("documents").
		AssertJSONPath("liveProps", map[string]any{"documents": map[string]any{"listeners": liveListeners(user.ID)}})
}

func TestTheDocumentPageReloadsOnStatusEvents(t *testing.T) {
	// same for GET /documents/{id} and prop "document"
}

func TestABoardReloadShowsTheSavedStatus(t *testing.T) {
	// doc in StatusSummarizing; page := GET /dashboard; AssertProp("documents.0.status", "summarizing")
	// update the row to StatusDone with summary "s" directly via model.Query
	page.ReloadOnly("documents").AssertProp("documents.0.status", "done").AssertPropMissing("documents.0.content")
}
```

- [ ] **Step 2: Run and confirm they fail**

Run: `go test ./tests/feature -run 'ReloadsDocuments|ReloadsOnStatus|ReloadShows' -v`
Expected: the two `liveProps` tests FAIL (no `liveProps` key). `TestABoardReloadShowsTheSavedStatus` may already pass. It pins the "reload shows the database state" requirement.

- [ ] **Step 3: Wrap the props with `inertia.Live`**

- [ ] **Step 4: Run and confirm they pass**

Run: `go test ./tests/feature -v`
Expected: PASS, including `TestUsersSeeOnlyTheirOwnDocuments` and `TestAUserCanSeeTheirDocument` unchanged.

- [ ] **Step 5: Commit**: `feat: reload board and document props on status broadcasts`

---

### Task 4: Echo client, four-column board, and a manual end-to-end check

**Files:**
- Modify: `package.json`, `package-lock.json`, `resources/js/app.tsx`, `resources/js/pages/Board.tsx`, `.env.example`
- Create: `resources/js/lib/board.ts`, `resources/js/components/ConnectionBadge.tsx`

**Interfaces:**
- Produces:
  - `export type Column = 'uploaded' | 'extracting' | 'summarizing' | 'done'`
  - `export const columns: { key: Column; label: string }[]`, with labels `Uploaded`, `Extracting`, `Summarizing`, `Done` (spec, Screens 2)
  - `export function columnFor(status: string): Column`. `failed` goes to `done` (the run has ended). The card is marked as failed, see below. Unknown values go to `uploaded`.
  - `ConnectionBadge`: shows `useConnectionStatus()` as a small label ("Live" when `connected`, the raw status otherwise).

- [ ] **Step 1: Install the client packages**

Run: `npm install @laravel/echo-react laravel-echo pusher-js`
Expected: added to `dependencies`. `@inertiajs/react` stays `3.11.0` (live props need `>= 3.11`). Record the installed versions in the commit message body.

- [ ] **Step 2: Configure Echo and live props in `resources/js/app.tsx`**: `configureEcho({ broadcaster: 'reverb', namespace: false })` at the top, and `live: echo()` (from `@inertiajs/react/echo`) in `createInertiaApp`. If Context7 is needed for these packages, do one lookup with the installed versions.

- [ ] **Step 3: Rebuild `Board.tsx` as four columns.** Keep the upload form. Group `documents` with `columnFor`, keeping the server's newest-first order inside each column. Each card links to `/documents/{id}` and shows the title. A `failed` card uses the existing red badge classes and the text "Failed". Show an empty-column hint ("Nothing here"). Add `ConnectionBadge` in the header. Use responsive columns (`grid-cols-1 sm:grid-cols-2 lg:grid-cols-4`). No animation in this milestone.

- [ ] **Step 4: Update `.env.example`** with `BROADCAST_CONNECTION=reverb` and local-only placeholder credentials (`REVERB_APP_ID=job-board`, `REVERB_APP_KEY=job-board-key`, `REVERB_APP_SECRET=change-me-locally`). Add a comment saying these are for the local `reverb:start` only.

- [ ] **Step 5: Static checks**

Run: `npm run check && npm run build`
Expected: no errors.

- [ ] **Step 6: Manual end-to-end** (spec "Done means"). Set `.env` as in Step 4. Run `laravel dev`, and `laravel reverb:start --debug` in a second terminal. Register, then upload a sample `.txt`. Expected without reloading:
  - The badge shows "Live", and Reverb logs a subscription to `private-users.<id>.documents`.
  - The card moves Uploaded → Extracting → Summarizing → Done, about 2 s per mock call (`LLM_MOCK_DELAY=2s`).
  - Upload a file containing `[mock:flaky]`. It pauses in Summarizing (retry backoff 5 s), then reaches Done.
  - Upload one containing `[mock:fail]`. After the retries it shows "Failed" in the Done column, and the document page shows the error.
  - With a document page open in a second tab, its status and summary update too.
  - Reload: the same state.

- [ ] **Step 7: Full verification and commit**

Run: `gofmt -l . && go vet ./... && go test ./... && npm run check`
Commit: `feat: show live status on a four-column board`
