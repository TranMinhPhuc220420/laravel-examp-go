package feature_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/services"
	"app/services/embeddings"
	"app/tests"
	"app/workflows"
)

// Two paragraphs that do not fit in one chunk together.
var twoChunks = strings.Repeat("a", 1500) + "\n\n" + strings.Repeat("b", 1500)

// shortEmbedder returns one vector fewer than it was asked for.
type shortEmbedder struct{}

func (shortEmbedder) Embed(ctx context.Context, texts []string, task embeddings.Task) ([][]float32, error) {
	return embeddings.NewMock().Embed(ctx, texts[:len(texts)-1], task)
}

func chunkIndexes(t *testing.T, ctx context.Context, documentID int64) []int {
	t.Helper()
	indexes, err := db.Select[int](ctx, "SELECT chunk_index FROM document_chunks WHERE document_id = ? ORDER BY chunk_index", documentID)
	if err != nil {
		t.Fatalf("read chunks: %v", err)
	}
	return indexes
}

func TestAPartialEmbeddingResultSavesNoChunks(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Embedder = shortEmbedder{}
	user := client.Create(factories.User)
	doc := createDoc(client, user, twoChunks)

	workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID}).AssertRetrying("index chunks 1")

	if got := chunkIndexes(t, client.Context(), doc.ID); len(got) != 0 {
		t.Fatalf("expected no saved chunks, got indexes %v", got)
	}
}

func TestIndexingADocumentAgainReplacesItsChunks(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, twoChunks)
	// A leftover from an earlier, longer version of the index.
	insertChunk(t, client, doc.ID, "stale", axisVector(0))
	if _, err := db.Exec(client.Context(), "UPDATE document_chunks SET chunk_index = 5 WHERE document_id = ?", doc.ID); err != nil {
		t.Fatal(err)
	}

	// A step can run more than once, so a second pass must leave the same rows.
	for range 2 {
		workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID}).AssertCompleted()

		if got := chunkIndexes(t, client.Context(), doc.ID); !slices.Equal(got, []int{0, 1}) {
			t.Fatalf("expected chunk indexes [0 1], got %v", got)
		}
	}
}
