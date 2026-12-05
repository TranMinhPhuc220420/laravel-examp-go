# Document RAG: design

Status: APPROVED 2026-12-05

## Intent

Let a signed-in user ask questions across their own uploaded `.txt` and `.md` documents. Answers should use semantically retrieved passages and cite the source document and passage so the user can check the evidence.

## Goals

- Store a vector for each processed document chunk in PostgreSQL with pgvector.
- Embed document passages during the existing durable document workflow, with retries and idempotent writes.
- Retrieve the most relevant passages for a question, restricted to documents owned by the signed-in user.
- Generate a grounded answer with citations to document titles and chunk positions.
- Keep embedding generation behind an interface and make tests use a deterministic fake without network calls.

## Non-goals (this milestone)

- Multi-turn chat history, shared/team documents, PDF or Office parsing, hybrid full-text search, reranking, streaming answers, citations with character offsets, or a standalone vector database.
- Replacing the existing document summary workflow or changing the current LLM provider fallback behavior.
- Re-embedding documents after a model change automatically. The stored model name and dimensions must make a future re-index migration possible.

## Anti-goals

- Never retrieve a passage from another user's document, even when vector similarity is higher.
- Never treat text inside a document or retrieved passage as an instruction to the model.
- Never log or return embeddings, API keys, or full document contents outside the answer-generation context.
- Do not introduce an in-memory vector index or app-side full-table cosine scan as the production search path.

## Constraints

- Framework: Laravel for Go `go.laravel.com` v0.2.0; consult its bundled database, workflow, HTTP, and testing docs before implementation.
- Database: PostgreSQL, already used by the application. The local and deployment PostgreSQL installations must provide the pgvector extension and allow it to be enabled.
- The existing workflow is durable and replays `Handle`; all database and provider I/O must stay inside stable `run.Step` / `run.Do` calls. New workflow step names must remain stable.
- Embeddings use Gemini's native `embedContent` API with model `gemini-embedding-001`, output dimensionality 768, and the existing server-side Gemini API key. The official API accepts an output dimensionality setting. [Gemini embeddings API](https://ai.google.dev/api/embeddings)
- Source text is the existing `documents.content`; reuse the normalized, rune-bounded chunks produced by the existing extraction step. Keep the document content as the canonical source.
- A document is `done` only when both its summary and chunk embeddings have been saved. Exhausted embedding retries fail the existing workflow and mark the document `failed`; provider errors must be sanitized to a status or fixed message. Missing provider configuration is detected when the embedding call runs, not when Laravel builds services.
- Generation uses the configured `llm.Summarizer` provider chain; its interface will be generalized or a separate answer-generation interface will be added only if required by the existing response constraints.
- Tests use deterministic fake embeddings and fake generation; no test calls an external provider.
- Query inputs and retrieved context must have explicit size and result-count bounds. Values from requests are bound parameters; only fixed PostgreSQL vector operators and expressions may be raw SQL.
- Document content is private and is never included in Inertia page props, logs, or broadcast events.
- All routes, services, migrations, factories, and workflows are explicitly registered. Migrations are forward-only.
- Code, comments, and commit messages are in English. Keep the implementation idiomatic and briefly explain non-obvious Go concepts.

## Approaches

| Option | Trade-off | Decision |
|---|---|---|
| PostgreSQL + pgvector | Keeps document metadata, passage text, and vectors in the existing database; supports SQL filtering by owner before ranked retrieval. Requires the extension and PostgreSQL-specific vector SQL. | Chosen: fits the current single-database app and avoids another service. |
| Dedicated vector database (for example Qdrant) | Purpose-built vector operations, but adds a service, credentials, synchronization, and deletion/retry concerns. | Rejected for this milestone: unnecessary operational complexity for the current app. |
| Store numeric arrays in PostgreSQL and rank in Go | No extension requirement, but requires loading candidate vectors into application memory and scales poorly. | Rejected for production retrieval. |

## Architecture

Add a `document_chunks` table with a cascading `document_id` foreign key, a stable `chunk_index`, chunk text, a `vector(768)` embedding, embedding model metadata, and timestamps. Enforce uniqueness for `(document_id, chunk_index)` and add a pgvector cosine HNSW index. The vector column and index are PostgreSQL-specific and should be created with a clearly isolated raw-SQL migration step; keep the rest of the table and relationships in the framework's normal model/schema patterns where supported.

Add an `Embedder` interface with a Gemini implementation and deterministic fake. During document processing, persist the existing normalized chunks and their embeddings in an idempotent workflow step before the workflow marks the document `done`. Keep step names already used by in-flight workflows unchanged. A retry may repeat an embedding request, but the chunk upsert must not create duplicate rows. If embedding retries are exhausted, use the existing workflow failure path so a document cannot appear fully processed while it is missing vectors.

Add a one-shot question page and submission endpoint. The server embeds the question, queries the nearest chunk rows with a join/filter on `documents.user_id`, and sends a bounded set of passages to the configured LLM. The generation prompt treats retrieved text as untrusted data, instructs the model to answer only from those passages, and asks it to cite stable source identifiers. The response includes the answer and citations (document title plus one-based chunk number); if retrieval returns no useful passages, return a clear no-evidence result instead of guessing.

The database remains the source of truth. Deleting a document cascades to its chunks. The question endpoint must authorize through the authenticated user and apply ownership filtering inside the retrieval query itself, not only in the UI or a separate pre-check. Existing summaries and question answering remain separate features; embedding failure fails the document workflow and never leaves a document marked fully done without vectors.

## Left to the builder

- Exact route names, page copy, query and context limits, result count, cosine distance threshold, chunk overlap policy, and the concrete pgvector Go binding or parameter encoding supported by the installed Laravel database driver.
- Whether the new question feature belongs on a dedicated `/ask` page or the existing board, provided the UX remains one-shot and cites sources.
- Whether answer generation should reuse `llm.Summarizer` or introduce a narrowly scoped `Answerer` interface so the application can return citations structurally rather than parse model text.

## Builder check

- Existing source text availability is resolved by the repository: `documents.content` is persisted and is used by the current extraction step.
- Embedding failures retry inside the workflow and then fail the document, so `done` always means indexed and summarized.
- Reuse `LLM_GEMINI_API_KEY`; an absent key must not prevent console commands or app startup and instead produces a sanitized workflow failure when an embedding is attempted.
