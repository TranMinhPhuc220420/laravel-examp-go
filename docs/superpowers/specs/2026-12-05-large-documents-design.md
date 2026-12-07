# Large documents: design

Status: APPROVED 2026-12-05

## Intent
Accept documents of up to 1,000,000 characters (today 6,000), so chat can answer from long documents.

## Goals
- A document of up to 1,000,000 characters uploads, is indexed in full, and reaches Done.
- Search and chat cover the whole document.
- A provider failure partway through indexing resumes from the failed batch.

## Non-goals
Summarizing the whole of a long document, PDF/Office parsing, changing the chunk size, paying for higher quotas.

## Approaches
| Option | Trade-off | Decision |
|---|---|---|
| A. Only raise the limit | Large documents fail at embedding or summarizing | Rejected |
| B. Raise the limit, batch embeddings, summarize the beginning | The summary reflects only the first part | Chosen by the author |
| C. Hierarchical summary of the whole document | 500+ LLM calls per document; likely to exhaust free quotas | Rejected |

## Design
- `MAX_INPUT_CHARS` default becomes 1000000 (also in `.env.example` and the local `.env`, which currently overrides it with 6000). The upload size rule rises from 1 MB to 4 MB, enough for 1,000,000 characters of up to 4 bytes each. The board shows the limit the server enforces instead of a hardcoded number.
- Indexing runs one durable step per 100 chunks. Each step embeds its batch, validates it, and upserts those rows by `(document_id, chunk_index)`, so finished batches are not repeated. Each step gets 5 tries with growing backoff, to ride out rate limits. `RAG_EMBEDDING_TIMEOUT` default rises from 15s to 60s.
- When a run fails, its document's chunks are deleted, so a failed document never answers questions with part of its text.
- Summarizing uses only the first 10 chunks (about 20,000 characters). The extract step stores only those in workflow state. A longer document's page says the summary covers only the beginning.
- The board no longer loads document content from the database.

## Builder's calls
- Batch size 100 (Gemini's per-request cap is not confirmed in current official docs; 100 is a safe size), 10 summary chunks, 4 MB.
- While a long document is still processing, chat can already find its finished batches. This replaces the earlier "replace all chunks atomically" rule; AGENTS.md is updated to match.

## Limits to expect
Free-tier embedding quotas are not confirmed. A very large document may still run out of tries and end as Failed. After building, try one large made-up file with the live provider and record how far it gets (this spends quota).

## Done means
Tests with a fake embedder show batching, resume after a failed batch, cleanup on failure, and the summary cap; the existing checks pass; the large-file trial is recorded.

## Amendment (2026-12-05, approved by the author)
The first live trial got HTTP 429 on every 100-chunk request. This replaces the batch size and cleanup rules above:
- Batches are `RAG_EMBEDDING_BATCH` chunks (default 20, at most 100), with a durable sleep of `RAG_EMBEDDING_BATCH_PAUSE` (default 60s, none in mock mode) between them. Retries wait 1, 2, then 5 minutes.
- A failed run deletes chunks only when the index is incomplete.
- A failed run saves the failed status before cleaning up.
