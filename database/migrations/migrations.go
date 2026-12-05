package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_05_094049_create_documents_table", Run: createDocumentsTable},
	{Name: "2026_12_05_095931_create_workflow_tables", Run: createWorkflowTables},
	{Name: "2026_12_05_125714_create_document_chunks_table", Run: createDocumentChunksTable},
	{Name: "2026_12_05_140133_create_conversations_and_messages_tables", Run: createConversationsAndMessagesTables},
}
