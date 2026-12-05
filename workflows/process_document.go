package workflows

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/events"
	"app/models"
	"app/services"
	"app/services/embeddings"
	"app/services/llm"
)

type ProcessDocument struct {
	DocumentID int64 `json:"document_id"`
}

const (
	// Limits for RAG_EMBEDDING_BATCH: chunks per embedding request and step.
	defaultBatchSize = 20
	maxBatchSize     = 100
	// Only the beginning of a long document is summarized.
	summaryChunks = 10
)

type extracted struct {
	Chunks     []string `json:"chunks"` // the chunks to summarize
	Total      int      `json:"total"`  // chunks in the whole document
	HasSummary bool     `json:"has_summary"`
	// Saved here so that Handle, which replays, always sees the same values.
	BatchSize int `json:"batch_size"`
	// Milliseconds: a time.Duration has no default JSON encoding.
	PauseMillis int64 `json:"pause_ms"`
}

// batchSize also covers results saved before the size was recorded.
func batchSize(saved int) int {
	if saved < 1 {
		return defaultBatchSize
	}
	return min(saved, maxBatchSize)
}

// SummaryIsPartial reports whether a document is too long to be summarized whole.
func SummaryIsPartial(content string, chunkChars int) bool {
	return len(splitIntoChunks(normalizeText(content), chunkChars)) > summaryChunks
}

func (ProcessDocument) WorkflowName() string {
	return "documents.process"
}

func (p ProcessDocument) Handle(run *workflow.Run) error {
	// Handle runs again from the top on every advance; completed steps return
	// their saved results, so all I/O must happen inside steps.
	ext, err := run.Step("extract", p.extract)
	if err != nil {
		return err
	}

	// Each batch is its own step, so a retry never embeds finished batches again.
	// There is always a first batch, which also covers runs saved without a total.
	size := batchSize(ext.BatchSize)
	batches := max(1, (ext.Total+size-1)/size)
	for batch := range batches {
		// A sleep suspends the run without holding a worker.
		if batch > 0 && ext.PauseMillis > 0 {
			if err := run.Sleep(time.Duration(ext.PauseMillis) * time.Millisecond); err != nil {
				return err
			}
		}
		// The waits are long enough to outlast a per-minute rate limit.
		if err := run.Do(fmt.Sprintf("index chunks %d", batch+1), p.indexBatch(batch, size),
			workflow.Tries(5),
			workflow.Backoff(time.Minute, 2*time.Minute, 5*time.Minute),
			workflow.Timeout(90*time.Second),
		); err != nil {
			return err
		}
	}

	if ext.HasSummary {
		return run.Do("finish", p.finish(llm.Summary{}))
	}

	if err := run.Do("mark summarizing", p.markSummarizing); err != nil {
		return err
	}

	llmOptions := []workflow.StepOption{
		workflow.Tries(3),
		workflow.Backoff(5*time.Second, 30*time.Second),
		workflow.Timeout(90 * time.Second), // One try walks the whole provider list.
	}

	summaries := make([]llm.Summary, len(ext.Chunks))
	for start := 0; start < len(ext.Chunks); start += 2 {
		end := min(start+2, len(ext.Chunks))
		tasks := make([]*workflow.Task[llm.Summary], 0, end-start)
		for i := start; i < end; i++ {
			// run.Go executes a step in its own goroutine so up to 2 chunks run concurrently.
			tasks = append(tasks, run.Go(
				fmt.Sprintf("summarize chunk %d", i+1),
				p.summarize(ext.Chunks[i]),
				llmOptions...,
			))
		}

		// Wait for every task in the batch before handling errors or starting the next batch.
		var batchErr error
		for offset, task := range tasks {
			summary, err := task.Wait()
			if err != nil && batchErr == nil {
				batchErr = err
				continue
			}
			summaries[start+offset] = summary
		}
		if batchErr != nil {
			return batchErr
		}
	}

	var finalSummary llm.Summary
	switch len(summaries) {
	case 0:
	case 1:
		finalSummary = summaries[0]
	default:
		parts := make([]string, len(summaries))
		for i, s := range summaries {
			parts[i] = s.Text
		}
		combined := strings.Join(parts, "\n\n")
		finalSummary, err = run.Step("combine summaries", p.summarize(combined), llmOptions...)
		if err != nil {
			return err
		}
	}

	return run.Do("finish", p.finish(finalSummary))
}

// indexBatch embeds one slice of the document's chunks and saves those rows.
// It is safe to run twice: rows are keyed by document and chunk position.
func (p ProcessDocument) indexBatch(batch, size int) func(context.Context) error {
	return func(ctx context.Context) error {
		doc, err := model.Find[models.Document](ctx, p.DocumentID)
		if db.IsNotFound(err) {
			return workflow.Fatal(err)
		}
		if err != nil {
			return err
		}
		service := services.From(ctx)
		chunks := splitIntoChunks(normalizeText(doc.Content), service.ChunkChars)
		start := min(batch*size, len(chunks))
		end := min(start+size, len(chunks))

		var vectors [][]float32
		if start < end {
			vectors, err = service.Embedder.Embed(ctx, chunks[start:end], embeddings.TaskDocument)
			if err != nil {
				return err
			}
			if err := validateEmbeddingBatch(vectors, end-start); err != nil {
				return err
			}
		}

		return db.Transaction(ctx, func(ctx context.Context) error {
			for i, vector := range vectors {
				if _, err := db.Exec(ctx, `
					INSERT INTO document_chunks (document_id, chunk_index, content, embedding, embedding_model, created_at, updated_at)
					VALUES (?, ?, ?, ?::vector(768), ?, now(), now())
					ON CONFLICT (document_id, chunk_index) DO UPDATE
					SET content = excluded.content, embedding = excluded.embedding,
					    embedding_model = excluded.embedding_model, updated_at = excluded.updated_at`,
					p.DocumentID, start+i, chunks[start+i], vectorLiteral(vector), service.EmbeddingModel); err != nil {
					return err
				}
			}
			if end < len(chunks) {
				return nil
			}
			// The last batch drops rows left over from a longer, earlier index.
			_, err := db.Exec(ctx, "DELETE FROM document_chunks WHERE document_id = ? AND chunk_index >= ?", p.DocumentID, len(chunks))
			return err
		})
	}
}

func validateEmbeddingBatch(vectors [][]float32, expected int) error {
	if len(vectors) != expected {
		return fmt.Errorf("embedding: expected %d vectors, got %d", expected, len(vectors))
	}
	for _, vector := range vectors {
		if len(vector) != embeddings.Dimensions {
			return fmt.Errorf("embedding: expected %d dimensions", embeddings.Dimensions)
		}
		for _, value := range vector {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return errors.New("embedding: invalid vector value")
			}
		}
	}
	return nil
}

func vectorLiteral(vector []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, value := range vector {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(value), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

func (p ProcessDocument) Failed(ctx context.Context, err error) error {
	msg := err.Error()
	runes := []rune(msg)
	if len(runes) > 500 {
		msg = string(runes[:500])
	}

	// The status is saved first: Failed runs once, so a cleanup error must not
	// leave the document looking as if it were still being processed.
	if err := saveStatus(ctx, p.DocumentID, db.Values{
		"status": models.StatusFailed,
		"error":  msg,
	}); err != nil {
		return err
	}
	return p.dropPartialIndex(ctx)
}

// dropPartialIndex removes the chunks of a document that was only partly
// indexed, so it cannot answer questions with part of its text. A complete
// index is kept: then only the summary failed.
func (p ProcessDocument) dropPartialIndex(ctx context.Context) error {
	doc, err := model.Find[models.Document](ctx, p.DocumentID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	saved, err := db.Select[int](ctx, "SELECT count(*) FROM document_chunks WHERE document_id = ?", p.DocumentID)
	if err != nil {
		return err
	}
	if saved[0] == len(splitIntoChunks(normalizeText(doc.Content), services.From(ctx).ChunkChars)) {
		return nil
	}
	_, err = db.Exec(ctx, "DELETE FROM document_chunks WHERE document_id = ?", p.DocumentID)
	return err
}

func (p ProcessDocument) extract(ctx context.Context) (extracted, error) {
	doc, err := model.Find[models.Document](ctx, p.DocumentID)
	if db.IsNotFound(err) {
		return extracted{}, workflow.Fatal(err)
	}
	if err != nil {
		return extracted{}, err
	}

	if err := saveStatus(ctx, p.DocumentID, db.Values{"status": models.StatusExtracting}); err != nil {
		return extracted{}, err
	}

	service := services.From(ctx)
	chunks := splitIntoChunks(normalizeText(doc.Content), service.ChunkChars)
	result := extracted{Total: len(chunks), BatchSize: batchSize(service.EmbeddingBatch), PauseMillis: service.EmbeddingPause.Milliseconds()}
	if doc.Summary != nil && *doc.Summary != "" {
		result.HasSummary = true
		return result, nil
	}

	// Only what will be summarized is kept in the workflow's saved state.
	result.Chunks = chunks[:min(len(chunks), summaryChunks)]
	return result, nil
}

func (p ProcessDocument) markSummarizing(ctx context.Context) error {
	return saveStatus(ctx, p.DocumentID, db.Values{"status": models.StatusSummarizing})
}

func (p ProcessDocument) summarize(text string) func(context.Context) (llm.Summary, error) {
	return func(ctx context.Context) (llm.Summary, error) {
		return services.From(ctx).Summarizer.Summarize(ctx, text)
	}
}

func (p ProcessDocument) finish(summary llm.Summary) func(context.Context) error {
	return func(ctx context.Context) error {
		values := db.Values{
			"status": models.StatusDone,
			"error":  nil,
		}
		if summary.Text != "" {
			values["summary"] = summary.Text
			values["provider"] = summary.Provider
		}
		return saveStatus(ctx, p.DocumentID, values)
	}
}

// saveStatus writes a status change and then tells the owner's pages about it.
// A step can run more than once, which only repeats the event: pages reload
// from the database when they receive it.
func saveStatus(ctx context.Context, id int64, values db.Values) error {
	updated, err := model.Query[models.Document]().WhereEq("id", id).Update(ctx, values)
	if err != nil || updated == 0 {
		return err // no row means the document was deleted: nothing to announce
	}

	// Read the row back so the event carries the saved status and the owner.
	doc, err := model.Find[models.Document](ctx, id)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// ctx carries the app, which is how event.Dispatch finds the broadcaster.
	return event.Dispatch(ctx, events.DocumentStatusChanged{
		DocumentID: doc.ID,
		UserID:     doc.UserID,
		Status:     doc.Status,
	})
}
