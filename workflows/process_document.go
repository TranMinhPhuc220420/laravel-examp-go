package workflows

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/events"
	"app/models"
	"app/services"
	"app/services/llm"
)

type ProcessDocument struct {
	DocumentID int64 `json:"document_id"`
}

type extracted struct {
	Chunks     []string `json:"chunks"`
	HasSummary bool     `json:"has_summary"`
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

func (p ProcessDocument) Failed(ctx context.Context, err error) error {
	msg := err.Error()
	runes := []rune(msg)
	if len(runes) > 500 {
		msg = string(runes[:500])
	}

	return saveStatus(ctx, p.DocumentID, db.Values{
		"status": models.StatusFailed,
		"error":  msg,
	})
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

	if doc.Summary != nil && *doc.Summary != "" {
		return extracted{HasSummary: true}, nil
	}

	chunks := splitIntoChunks(normalizeText(doc.Content), services.From(ctx).ChunkChars)
	return extracted{Chunks: chunks}, nil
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
