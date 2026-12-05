<p align="center"><a href="https://laravel.com" target="_blank"><img src="https://raw.githubusercontent.com/laravel/art/master/logo-lockup/5%20SVG/2%20CMYK/1%20Full%20Color/laravel-logolockup-cmyk-red.svg" width="400" alt="Laravel Logo"></a></p>

## About Laravel

Laravel for Go is a full-stack web framework built for ambitious applications. We believe building software should be a productive, rewarding experience from day one. Laravel gives you everything you need out of the box by handling the foundational pieces of modern web development, such as:

- [Simple, fast routing engine](https://laravel.com/go/docs/routing).
- Expressive [request validation](https://laravel.com/go/docs/validation).
- Multiple back-ends for [session](https://laravel.com/go/docs/session) and [cache](https://laravel.com/go/docs/cache) storage.
- Expressive, intuitive [database ORM](https://laravel.com/go/docs/models).
- Database agnostic [schema migrations](https://laravel.com/go/docs/migrations).
- [Robust background job processing](https://laravel.com/go/docs/queues).
- [Concurrent task management](https://laravel.com/go/docs/tasks).
- [Durable, fault-tolerant workflows](https://laravel.com/go/docs/workflows).
- [Real-time event broadcasting](https://laravel.com/go/docs/broadcasting).
- Modern full-stack frontend integration with [Inertia](https://laravel.com/go/docs/inertia).

Laravel is accessible, powerful, and provides tools required for large, robust applications.

## Learning Laravel

Laravel for Go has extensive and thorough [documentation](https://laravel.com/go/docs), making it a breeze to get started with the framework. If you're new to Laravel for Go, start with the [installation guide](https://laravel.com/go/docs/installation).

## Code of Conduct

In order to ensure that the Laravel community is welcoming to all, please review and abide by the [Code of Conduct](https://laravel.com/docs/contributions#code-of-conduct).

## Security Vulnerabilities

If you discover a security vulnerability within Laravel, please send an e-mail to Taylor Otwell via [taylor@laravel.com](mailto:taylor@laravel.com). All security vulnerabilities will be promptly addressed.

## AI Job Board

Upload UTF-8 `.txt` or `.md` documents of up to 1,000,000 characters (`MAX_INPUT_CHARS`) on the dashboard. Long documents are indexed in full but only their beginning is summarized. The workflow summarizes each upload and indexes normalized text chunks for private semantic search. Open **Chat** to ask questions in saved conversations; follow-up questions are rewritten into standalone searches, and answers include links to the document and one-based chunk citations.

### RAG setup

- Use PostgreSQL with the pgvector extension installed. The database role must be allowed to run `CREATE EXTENSION vector`, or an administrator must install the extension in the database first.
- Set `LLM_DRIVER=live` and configure `LLM_GEMINI_API_KEY` for Gemini embeddings. The embedding model defaults to `gemini-embedding-001`, outputs 768 dimensions, and uses the same server-side key as the Gemini text provider. Configure a provider chain with `LLM_PROVIDERS` for answer generation.
- Long documents are embedded `RAG_EMBEDDING_BATCH` chunks at a time (default `20`) with `RAG_EMBEDDING_BATCH_PAUSE` (default `60s`) between batches, so 1,000,000 characters take 25 minutes or more. The pause needs `QUEUE_CONNECTION=database`; on `sync` a long document stops at the first pause.
- `RAG_EMBEDDING_BASE_URL` is optional and defaults to Google's Gemini API.
- `RAG_EMBEDDING_TIMEOUT` defaults to `15s`; `RAG_MAX_COSINE_DISTANCE` defaults to `0.45`; raise it if relevant questions find nothing.
- Run database migrations, then run `laravel documents:index` to index completed documents created before this feature. New uploads are indexed by the document workflow.
- Local development defaults to deterministic mock embeddings and answers and makes no provider requests. Mock embeddings carry no meaning (only text identical to a stored chunk matches) and follow-ups are not rewritten, so try chat with `LLM_DRIVER=live`.

Use sample documents when calling provider free tiers; review their data-use terms before submitting sensitive material.

## License

Laravel for Go is open-sourced software licensed under the [MIT license](https://opensource.org/licenses/MIT).
