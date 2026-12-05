package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createDocumentChunksTable(ctx context.Context) error {
	if _, err := db.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
		return err
	}

	if err := schema.Create(ctx, "document_chunks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("document_id").Constrained().CascadeOnDelete()
		table.Integer("chunk_index")
		table.Text("content")
		table.String("embedding_model")
		table.Timestamps()

		table.Unique("document_id", "chunk_index")
	}); err != nil {
		return err
	}

	if _, err := db.Exec(ctx, "ALTER TABLE document_chunks ADD COLUMN embedding vector(768) NOT NULL"); err != nil {
		return err
	}

	_, err := db.Exec(ctx, "CREATE INDEX document_chunks_embedding_hnsw ON document_chunks USING hnsw (embedding vector_cosine_ops)")
	return err
}
