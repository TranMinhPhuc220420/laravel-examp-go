package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

type storedChunk struct {
	ID             int64
	ChunkIndex     int
	Content        string
	Embedding      string
	EmbeddingModel string
}

func TestDocumentChunkPersistsVectorAndCascades(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "source text")

	id, err := db.SelectOne[int64](client.Context(), `
		insert into document_chunks (document_id, chunk_index, content, embedding, embedding_model)
		values (?, ?, ?, ?::vector(768), ?) returning id
	`, doc.ID, 0, "first passage", vectorLiteral(768), "gemini-embedding-001")
	if err != nil {
		t.Fatalf("insert vector chunk: %v", err)
	}

	got, err := db.SelectOne[storedChunk](client.Context(), `
		select id, chunk_index, content, embedding::text as embedding, embedding_model
		from document_chunks where id = ?
	`, id)
	if err != nil {
		t.Fatalf("read vector chunk: %v", err)
	}
	if got.ID != id || got.ChunkIndex != 0 || got.Content != "first passage" || got.EmbeddingModel != "gemini-embedding-001" || got.Embedding != vectorLiteral(768) {
		t.Fatalf("unexpected stored chunk: %+v", got)
	}

	if _, err := db.Exec(client.Context(), `
		insert into document_chunks (document_id, chunk_index, content, embedding, embedding_model)
		values (?, ?, ?, ?::vector(768), ?)
	`, doc.ID, 0, "duplicate", vectorLiteral(768), "gemini-embedding-001"); err == nil {
		t.Fatal("expected duplicate document chunk index to fail")
	}
	if _, err := db.Exec(client.Context(), `
		insert into document_chunks (document_id, chunk_index, content, embedding, embedding_model)
		values (?, ?, ?, ?::vector(768), ?)
	`, doc.ID, 1, "wrong dimension", vectorLiteral(3), "gemini-embedding-001"); err == nil {
		t.Fatal("expected a non-768-dimensional vector to fail")
	}

	if _, err := db.Exec(client.Context(), "delete from documents where id = ?", doc.ID); err != nil {
		t.Fatalf("delete document: %v", err)
	}
	count, err := db.SelectOne[int64](client.Context(), "select count(*) from document_chunks where document_id = ?", doc.ID)
	if err != nil {
		t.Fatalf("count chunks: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected cascading delete to remove chunks, found %d", count)
	}
}

func vectorLiteral(dimensions int) string {
	return "[" + strings.TrimSuffix(strings.Repeat("0,", dimensions), ",") + "]"
}
