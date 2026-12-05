package feature_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/services/embeddings"
	"app/services/llm"
	"app/tests"
	"app/workflows"
)

// manyChunks makes a document that splits into exactly n chunks.
func manyChunks(n int) string {
	return strings.TrimSuffix(strings.Repeat(strings.Repeat("a", 1500)+"\n\n", n), "\n\n")
}

// batchEmbedder records batch sizes and fails the calls listed in failOn.
type batchEmbedder struct {
	sizes  []int
	failOn func(call int) bool
}

func (e *batchEmbedder) Embed(ctx context.Context, texts []string, task embeddings.Task) ([][]float32, error) {
	e.sizes = append(e.sizes, len(texts))
	if e.failOn != nil && e.failOn(len(e.sizes)) {
		return nil, errors.New("gemini embeddings: HTTP 429")
	}
	return embeddings.NewMock().Embed(ctx, texts, task)
}

func TestIndexingSendsChunksInBatches(t *testing.T) {
	client := tests.New(t)
	embedder := &batchEmbedder{}
	services.From(client.Context()).Embedder = embedder
	doc := createDoc(client, client.Create(factories.User), manyChunks(50))

	workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID}).AssertCompleted()

	if !slices.Equal(embedder.sizes, []int{20, 20, 10}) {
		t.Fatalf("batch sizes = %v", embedder.sizes)
	}
	indexes := chunkIndexes(t, client.Context(), doc.ID)
	if len(indexes) != 50 || indexes[0] != 0 || indexes[49] != 49 {
		t.Fatalf("got %d chunks", len(indexes))
	}
}

func TestAFailedBatchResumesWithoutRepeatingFinishedOnes(t *testing.T) {
	client := tests.New(t)
	embedder := &batchEmbedder{failOn: func(call int) bool { return call == 2 }}
	services.From(client.Context()).Embedder = embedder
	doc := createDoc(client, client.Create(factories.User), manyChunks(30))

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	run.AssertRetrying("index chunks 2")
	client.Travel(61 * time.Second)
	run.Advance().AssertCompleted()

	if !slices.Equal(embedder.sizes, []int{20, 10, 10}) {
		t.Fatalf("batch sizes = %v", embedder.sizes)
	}
	if got := len(chunkIndexes(t, client.Context(), doc.ID)); got != 30 {
		t.Fatalf("got %d chunks", got)
	}
}

func TestAFailedRunLeavesNoChunks(t *testing.T) {
	client := tests.New(t)
	// The first batch is saved; every later one fails.
	services.From(client.Context()).Embedder = &batchEmbedder{failOn: func(call int) bool { return call > 1 }}
	doc := createDoc(client, client.Create(factories.User), manyChunks(30))

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	for _, wait := range []time.Duration{61 * time.Second, 121 * time.Second, 301 * time.Second, 301 * time.Second} {
		client.Travel(wait)
		run.Advance()
	}
	run.AssertFailed()

	if got := chunkIndexes(t, client.Context(), doc.ID); len(got) != 0 {
		t.Fatalf("a failed document kept %d chunks", len(got))
	}
}

// A run started by the previous version saved an extract result with no total.
func TestARunSavedWithoutAChunkTotalStillIndexes(t *testing.T) {
	client := tests.New(t)
	doc := createDoc(client, client.Create(factories.User), twoChunks)

	workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID},
		workflowtest.WithStep("extract", map[string]any{"chunks": []string{"a", "b"}, "has_summary": false}),
	).AssertCompleted()

	if got := chunkIndexes(t, client.Context(), doc.ID); !slices.Equal(got, []int{0, 1}) {
		t.Fatalf("got chunks %v", got)
	}
}

// run.Go summarizes chunks concurrently, so the record needs a lock.
type countingSummarizer struct {
	mu    sync.Mutex
	texts []string
}

func (s *countingSummarizer) Summarize(_ context.Context, text string) (llm.Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.texts = append(s.texts, text)
	return llm.Summary{Text: "part", Provider: "test"}, nil
}

func TestOnlyTheBeginningOfALongDocumentIsSummarized(t *testing.T) {
	client := tests.New(t)
	summarizer := &countingSummarizer{}
	services.From(client.Context()).Summarizer = summarizer
	content := manyChunks(11) + "\n\n" + strings.Repeat("z", 1500)
	doc := createDoc(client, client.Create(factories.User), content)

	workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID}).AssertCompleted()

	// Ten chunks and one call that combines their summaries.
	if len(summarizer.texts) != 11 {
		t.Fatalf("got %d summarizer calls", len(summarizer.texts))
	}
	if slices.ContainsFunc(summarizer.texts, func(text string) bool { return strings.Contains(text, "z") }) {
		t.Fatal("text past the tenth chunk was summarized")
	}
	saved, err := model.Find[models.Document](client.Context(), doc.ID)
	if err != nil || saved.Status != models.StatusDone {
		t.Fatalf("status %q, %v", saved.Status, err)
	}
}

// A quota counted per minute needs the run to wait between batches.
func TestIndexingPausesBetweenBatches(t *testing.T) {
	client := tests.New(t)
	embedder := &batchEmbedder{}
	service := services.From(client.Context())
	service.Embedder, service.EmbeddingPause = embedder, time.Minute
	doc := createDoc(client, client.Create(factories.User), manyChunks(30))

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	run.AssertSleeping()
	if !slices.Equal(embedder.sizes, []int{20}) {
		t.Fatalf("batch sizes before the pause = %v", embedder.sizes)
	}
	client.Travel(61 * time.Second)
	run.Advance().AssertCompleted()

	if !slices.Equal(embedder.sizes, []int{20, 10}) {
		t.Fatalf("batch sizes = %v", embedder.sizes)
	}
}

type failingSummarizer struct{}

func (failingSummarizer) Summarize(context.Context, string) (llm.Summary, error) {
	return llm.Summary{}, errors.New("groq: HTTP 429")
}

func failTheSummary(t *testing.T, client *laraveltest.Client, documentID int64) {
	t.Helper()
	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: documentID})
	client.Travel(6 * time.Second)
	run.Advance()
	client.Travel(31 * time.Second)
	run.Advance().AssertFailed()
}

func TestAFailedSummaryKeepsACompleteIndex(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Summarizer = failingSummarizer{}
	doc := createDoc(client, client.Create(factories.User), twoChunks)

	failTheSummary(t, client, doc.ID)

	if got := chunkIndexes(t, client.Context(), doc.ID); !slices.Equal(got, []int{0, 1}) {
		t.Fatalf("got chunks %v", got)
	}
}

func TestAFailedCleanupStillMarksTheDocumentFailed(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Embedder = &batchEmbedder{failOn: func(call int) bool { return call > 1 }}
	doc := createDoc(client, client.Create(factories.User), manyChunks(30))
	for _, statement := range []string{
		`CREATE FUNCTION refuse_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'no delete'; END $$`,
		`CREATE TRIGGER refuse_delete BEFORE DELETE ON document_chunks FOR EACH ROW EXECUTE FUNCTION refuse_delete()`,
	} {
		if _, err := db.Exec(client.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	for _, wait := range []time.Duration{61 * time.Second, 121 * time.Second, 301 * time.Second, 301 * time.Second} {
		client.Travel(wait)
		run.Advance()
	}

	saved, err := model.Find[models.Document](client.Context(), doc.ID)
	if err != nil || saved.Status != models.StatusFailed {
		t.Fatalf("status %q, %v", saved.Status, err)
	}
}
