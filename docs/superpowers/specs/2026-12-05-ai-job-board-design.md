# AI Job Board: design

Status: APPROVED 2026-12-05

## Intent
A portfolio piece that is also a way to learn Go. It should show background processing, failure recovery, realtime UI, and swappable LLM providers.

## Goals
- Upload a document and watch it move across a board until its summary appears.
- A failed LLM call is retried without repeating finished steps.
- Switching provider is a configuration change.

## Non-goals (v1)
PDF/Office parsing, teams, billing, RAG, chat, Redis.

## Anti-goals
Animation work before the pipeline works. Real client data on free tiers.

## Constraints
Laravel for Go (beta), Go 1.27+, PostgreSQL, free LLM tiers.

## Approaches
| Option | Trade-off | Decision |
|---|---|---|
| A. One job + polling | Fastest, weak portfolio value | Rejected |
| B. Durable workflow + WebSocket | Three processes to run | Chosen by the author |
| C. Hand-written worker pool | Deepest concurrency practice, skips the framework | Rejected |

## Screens
1. Login / register (starter auth)
2. Board: columns Uploaded, Extracting, Summarizing, Done; failed cards are marked
3. Document detail: summary, provider used, error message

## Data model
`documents`: id, user_id, title, content, status, summary, provider, error, created_at, updated_at.
status: uploaded | extracting | summarizing | done | failed

## Flow
1. Handler validates the upload, stores the row, starts the workflow.
2. Step "extract": normalize text, split into chunks.
3. Step "summarize": call the Summarizer; skip if a summary is already saved.
4. Step "finish": mark done.
Each status change is saved first, then broadcast on a private per-user channel. When retries are exhausted the document is marked failed.

## LLM (confirmed 2026-12-05)
- `LLM_DRIVER=mock` (delay and forced failures) or `live`.
- Providers, in default order: Google Gemini (primary), Groq, OpenRouter, Hugging Face Inference Providers, Cloudflare Workers AI. `LLM_PROVIDERS` changes the order or the set.
- Any provider failure (429, other HTTP error, timeout, empty reply) moves on to the next provider.
- One OpenAI-compatible adapter (openai-go v3), configured per provider:
  LLM_<PROVIDER>_API_KEY, LLM_<PROVIDER>_MODEL, optional LLM_<PROVIDER>_BASE_URL, and LLM_CLOUDFLARE_ACCOUNT_ID.

## Limits (confirmed 2026-12-05)
- .txt and .md only, UTF-8
- MAX_INPUT_CHARS=6000, to stay within free token-per-minute limits (Japanese text uses more tokens per character)
- At most 2 chunks in flight
- No upload rate limit

## Milestones (each one runs on its own)
1. Auth, upload, list
2. Workflow with the mock summarizer, including a forced failure
3. Realtime updates
4. GSAP board animation
5. Real providers and fallback
6. README, demo recording, deploy

## Done means
Upload a sample file, see it reach Done without reloading; a forced failure retries and recovers; tests pass without network access.

## Left to the builder
Visual style, package-internal naming, chunking strategy.