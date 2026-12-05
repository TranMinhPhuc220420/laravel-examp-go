# Large Documents Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans. Execution method chosen by the author: native.

**Goal:** Accept, index in full, and process documents of up to 1,000,000 characters.

**Architecture:** One durable step per 100 chunks embeds and upserts that batch; summarizing sees only the first 10 chunks; a failed run deletes the document's chunks.

**Tech Stack:** Go, Laravel for Go v0.2.0 workflows, PostgreSQL + pgvector, Inertia + React.

**Spec:** `docs/superpowers/specs/2026-12-05-large-documents-design.md`

## Global Constraints

- `MAX_INPUT_CHARS` default 1000000; upload rule 4096 KB; embedding batch 100; summary chunks 10; `RAG_EMBEDDING_TIMEOUT` default 60s.
- Batch steps: `workflow.Tries(5)`, `workflow.Backoff(15*time.Second, time.Minute, 5*time.Minute)`, `workflow.Timeout(90*time.Second)`. Names `index chunks 1`, `index chunks 2`, …
- Never log document content or vectors. Tests make no network calls.
- Completion checks: `gofmt -l .`, `go vet ./...`, `go test ./...`, `npm run check`, `npm test`.

## Review Focus

1. A failed batch retries without embedding earlier batches again (Task 1).
2. A run saved by the old code (extract result without a chunk total) still indexes (Task 1).
3. A failed run leaves no chunks (Task 1).
4. 1,000,000 three-byte characters pass the size rule; 1,000,001 characters are rejected (Task 2).
5. A short document is not labelled as partially summarized (Task 2).

### Task 1: Batched indexing and capped summary

**Files:** Modify `workflows/process_document.go`, `services/services.go`, `.env.example`; test `tests/feature/indexing_test.go`.

**Interfaces:** Produces `workflows.SummaryIsPartial(content string, chunkChars int) bool`; `extracted{Chunks []string; Total int; HasSummary bool}`.

- [ ] Failing tests: a recording embedder over 250 chunks sees batch sizes `[100 100 50]` and rows `0..249`; an embedder failing on its 2nd call leaves the run retrying at `index chunks 2`, and after travel the completed run has embedded batch 1 once; exhausted retries leave 0 chunks and status failed; a 12-chunk document calls the summarizer with the first 10 chunks plus one combine; update the old `AssertRetrying("index chunks")` to `index chunks 1`.
- [ ] Run `go test ./tests/feature -run 'Batch|Index|Embedding|Summar' -v`; expect FAIL.
- [ ] Implement: batch count `max(1, ceil(Total/100))`; each step re-splits the document, embeds `chunks[lo:hi]`, validates, upserts with `ON CONFLICT (document_id, chunk_index) DO UPDATE`; the last batch deletes `chunk_index >= len(chunks)`. `Failed` deletes the chunks. `extract` returns at most 10 chunks and the total.
- [ ] Tests pass; commit `feat: index large documents in resumable batches`.

### Task 2: Limit, board and document page

**Files:** Modify `services/services.go`, `handlers/documents/documents.go`, `models/document.go`, `resources/js/pages/Board.tsx`, `resources/js/pages/Documents/Show.tsx`, `tests/tests.go`, `tests/feature/documents_test.go`, `.env.example`, `.env` (the one line), `README.md`, `AGENTS.md`.

**Interfaces:** Board prop `maxInputChars int`; Show prop `summaryPartial bool`; `models.BoardDocuments(ctx, userID int64) ([]models.Document, error)` (no `content`).

- [ ] Failing tests: 1,000,000 × `あ` is valid and 1,000,001 × `a` invalid; board prop `maxInputChars` is 1000000; `BoardDocuments` returns empty `Content`, newest first, owner only; `summaryPartial` false for a short document, true for a 12-chunk one.
- [ ] Run `go test ./tests/feature -run 'Limit|BadUploads|Board|SummaryPartial' -v`; expect FAIL.
- [ ] Implement. Board copy: `(up to {maxInputChars.toLocaleString('en-US')} characters)`. Show copy when partial and a summary exists: `This summary covers only the beginning of the document.` `tests.go` pins `MAX_INPUT_CHARS` to `""` so tests use the code default. Replace the AGENTS.md "replacing stored chunks" rule with per-batch upsert and delete-on-failure.
- [ ] All completion checks pass; commit `feat: accept documents up to a million characters`.

### Task 3: Large-file trial

- [ ] On an isolated database with the live provider, upload a made-up file of about 300,000 characters through a queue worker; record how far indexing gets and any provider errors in this plan. Tear down. Commit `docs: record the large document trial`.

## Trial results (2026-12-05): large documents do NOT work yet with the free Gemini key

- A made-up 300,276-character file, live provider, queue worker: `index chunks 1` (100 chunks) got `gemini embeddings: HTTP 429` on attempts 1-4. No chunk was saved and the document was still `extracting` after 8 minutes. The trial was stopped before attempt 5.
- A one-chunk file uploaded right after reached Done, so the key still had quota. Likely cause (not verified): a 100-chunk request exceeds the free per-minute limit on its own, so no retry can succeed.
- Open: smaller batches with pacing; the exact free-tier limits are unknown.
- Review findings are also open: a summary failure deletes a complete index; a failed delete in `Failed` leaves the document stuck.

## Second trial (2026-12-05), batches of 20 with a 60s pause

- A made-up 100,122-character file reached Done in 202s: 61 chunks, no HTTP 429, summary marked as covering the beginning, and a chat question about a fact in chunk 50 was answered with that citation.
- Not tried: 300,000 or 1,000,000 characters, daily quota limits, several large uploads at once.
