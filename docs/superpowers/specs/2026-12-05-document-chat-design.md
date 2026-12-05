# Document chat: design

Status: APPROVED 2026-12-05

## Intent

The one-shot `/ask` page answers a single question with citations, but every question starts from nothing and nothing is kept. The author wants a chat: several saved conversations, follow-up questions that refer back ("what about its price?"), and cited answers on every turn. This is a personal project that runs locally; it is also a Go learning exercise.

## Goals

- Several conversations per user, stored in PostgreSQL; a page reload shows the same state.
- Follow-up questions work: before searching, the latest message is rewritten into a standalone question using the recent history.
- Every assistant reply carries citations (document title and one-based chunk number), like `/ask` today.
- Search covers all of the signed-in user's indexed documents.
- Chat replaces the `/ask` page.

## Non-goals (this milestone)

- Streaming replies token by token (needs changes to `llm.Generator` and the provider fallback; a later milestone).
- Choosing specific documents per conversation.
- General chat that is not grounded in documents.
- Editing or regenerating messages, sharing conversations, renaming conversations.

## Anti-goals

- A conversation, its messages, or its retrieved passages are never visible to another user.
- Conversation history and passages are never treated as instructions to the model.
- No message text, document text, or vectors in logs or broadcast events.
- A failed reply never leaves half a turn in the database.

## Constraints

- Everything in `2026-12-05-document-rag-design.md` still holds: owner filtering inside the ranking SQL, bounded inputs, mock providers in tests, no network in tests.
- Laravel for Go v0.2.0; Inertia v3 + React + TypeScript; GSAP through `useGSAP` with a `scope` ref; respect `prefers-reduced-motion`.
- Migrations are forward-only and listed in `migrations.All`.

## Approaches

| Option | Trade-off | Decision |
|---|---|---|
| A. Inertia pages and forms: the message POST runs retrieval and generation, saves both messages, and redirects back to the conversation | Matches every other page in the app; the database is the source of truth; validation errors and the typed text survive a failure for free. The request takes several seconds with no partial output. | Chosen (author handed over the how) |
| B. JSON endpoint called with `fetch`, local React state | What `/ask` does now; more client code to keep in sync with the database, and a reload loses anything not re-fetched. | Rejected |
| C. Queue a job per message and push the reply over Reverb | Non-blocking, but adds a job, an event, a pending state in the database, and Reverb as a hard dependency for chat. | Rejected for now; streaming is the better upgrade later |

## Design

**Data.** `conversations` (id, user_id → users cascade, title, timestamps; index on user_id, updated_at). `messages` (id, conversation_id → conversations cascade, role `user`|`assistant`, content text, sources JSONB default `[]`, provider nullable, timestamps). Deleting a user or a conversation removes its messages.

**Turn flow.** `POST /chats` (first message, creates the conversation) and `POST /chats/{conversation}/messages` (later messages):
1. Validate the message: required, at most 1000 characters.
2. Load the conversation with `user_id` = current user in the same query; otherwise 404.
3. Rewrite: with no earlier messages, the message is used as is. Otherwise send the last 6 messages (each cut to 1000 characters) and the new message to the rewriter, which returns one standalone question. An empty reply, one over 1000 characters, or an error falls back to the original message.
4. Answer the standalone question with the existing `rag.Questions.Answer` (owner-scoped retrieval, untrusted-passage prompt, citations). The answer step sees only the standalone question and the passages, not the history, so answers stay grounded.
5. In one transaction, save the user message (the original text), the assistant message, and touch the conversation's `updated_at`. On any failure in steps 3–5 nothing is saved and the form shows "Couldn't get an answer right now. Please try again." with the typed text kept.

**Title.** The first message with whitespace collapsed, cut to 80 characters. No model call.

**Pages.** One Inertia page `Chats/Show` for `/chats` (no conversation selected) and `/chats/{conversation}`: a sidebar with the 50 most recently updated conversations and a "New chat" link, the message list with citation links to `/documents/{id}`, and a composer. Enter sends, Shift+Enter adds a line, and Enter while an IME is composing (Vietnamese, Japanese) does not send. While a reply is pending, the sent text shows as a pending bubble with "Searching your documents…". New messages fade in with GSAP, skipped under reduced motion. A conversation can be deleted after a confirmation. `/ask` redirects to `/chats`; the board links to Chat.

## Builder's calls (marked so the author can check them)

- History window of 6 messages and the 1000-character limits.
- The rewriter is an optional `Rewriter llm.Generator` on `rag.Questions`. In `LLM_DRIVER=mock` it is left nil (the mock generator returns a fixed sentence, which would replace every question), so follow-ups are searched as typed in mock mode.
- Chat message posts are throttled at 20 per minute per user, to protect free-tier quotas from double submits.
- `RAG_MAX_COSINE_DISTANCE` default lowered from 0.65 to 0.45. The milestone 7 live check measured 0.32–0.38 for on-topic questions and 0.47–0.55 for off-topic ones, so 0.65 rejected nothing. It is still overridable in `.env`.
- The old `/questions` JSON endpoint and `Questions/Index` page are removed; `rag.Questions` stays.
- A rewrite failure is logged with `slog.WarnContext` and the error only (provider errors are already sanitized); no message text is logged.
