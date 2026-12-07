package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/events"
	"app/models"
	"app/tests"
	"app/workflows"
)

func createDoc(client *laraveltest.Client, user models.User, content string) models.Document {
	return client.Create(factories.Document.State(func(_ *factory.Faker, d *models.Document) {
		d.UserID = user.ID
		d.Content = content
	}))
}

// statuses lists the "status" of each broadcast status event, oldest first.
func statuses(b *broadcasttest.Fake) []string {
	var got []string
	for _, sent := range b.Named("DocumentStatusChanged") {
		got = append(got, fmt.Sprint(sent.Payload()["status"]))
	}
	return got
}

func TestProcessingBroadcastsEachStatusChange(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "hello world")

	workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID}).AssertCompleted()

	want := []string{"extracting", "summarizing", "done"}
	if got := statuses(broadcasts); !slices.Equal(got, want) {
		t.Fatalf("expected statuses %v, got %v", want, got)
	}
	for _, sent := range broadcasts.Named("DocumentStatusChanged") {
		if sent.Channels[0] != events.DocumentsChannel(user.ID) {
			t.Fatalf("expected the owner's channel, got %v", sent.Channels[0])
		}
	}
}

func TestExhaustedRetriesBroadcastFailed(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "secret text [mock:fail]")

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	client.Travel(6 * time.Second)
	run.Advance()
	client.Travel(31 * time.Second)
	run.Advance().AssertFailed()

	sent := broadcasts.Named("DocumentStatusChanged")
	if len(sent) == 0 {
		t.Fatal("expected status broadcasts")
	}
	last := sent[len(sent)-1].Payload()
	if last["status"] != models.StatusFailed {
		t.Fatalf("expected the last status to be failed, got %v", last["status"])
	}
	if _, ok := last["error"]; ok {
		t.Fatalf("expected no error in the payload, got %v", last)
	}
}

func TestADeletedDocumentBroadcastsNothing(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "hello")

	if _, err := model.Query[models.Document]().WhereEq("id", doc.ID).Delete(client.Context()); err != nil {
		t.Fatalf("unexpected delete error: %v", err)
	}

	workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID}).AssertFailed()

	broadcasts.AssertNothingBroadcasted()
}

func TestProcessingADocumentSavesItsSummary(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "hello world")

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})

	run.AssertCompleted().
		AssertStepRan("extract").
		AssertStepRan("summarize chunk 1").
		AssertStepNotRan("combine summaries")

	client.AssertDatabaseHas("documents", db.Values{
		"id":       doc.ID,
		"status":   models.StatusDone,
		"summary":  "Mock summary of 11 characters.",
		"provider": "mock",
		"error":    nil,
	})
	chunks, err := db.Select[models.DocumentChunk](client.Context(), "select * from document_chunks where document_id = ? order by chunk_index", doc.ID)
	if err != nil || len(chunks) != 1 || chunks[0].ChunkIndex != 0 || chunks[0].Content != "hello world" || chunks[0].EmbeddingModel != "gemini-embedding-001" {
		t.Fatalf("unexpected indexed chunks: %+v, %v", chunks, err)
	}
}

func TestALongDocumentIsSummarizedInChunksAndCombined(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	para := strings.Repeat("a", 1500)
	doc := createDoc(client, user, para+"\n\n"+para+"\n\n"+para)

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})

	run.AssertCompleted().
		AssertStepRan("summarize chunk 1").
		AssertStepRan("summarize chunk 2").
		AssertStepRan("summarize chunk 3").
		AssertStepRan("combine summaries")

	client.AssertDatabaseHas("documents", db.Values{
		"id":      doc.ID,
		"status":  models.StatusDone,
		"summary": "Mock summary of 100 characters.",
	})
}

func TestAFlakySummarizerIsRetriedAndRecovers(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "hello [mock:flaky]")

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	run.AssertRetrying("summarize chunk 1")
	client.AssertDatabaseHas("documents", db.Values{"id": doc.ID, "status": models.StatusSummarizing})

	client.Travel(6 * time.Second)
	run.Advance().AssertCompleted().AssertStepTries("summarize chunk 1", 2)

	client.AssertDatabaseHas("documents", db.Values{"id": doc.ID, "status": models.StatusDone})
}

func TestExhaustedRetriesMarkTheDocumentFailed(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "secret text [mock:fail]")

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	client.Travel(6 * time.Second)
	run.Advance()
	client.Travel(31 * time.Second)
	run.Advance()

	run.AssertFailed().AssertStepTries("summarize chunk 1", 3)

	client.AssertDatabaseHas("documents", db.Values{
		"id":      doc.ID,
		"status":  models.StatusFailed,
		"summary": nil,
	})

	saved, err := model.Find[models.Document](client.Context(), doc.ID)
	if err != nil {
		t.Fatalf("unexpected error loading document: %v", err)
	}
	if saved.Error == nil {
		t.Fatal("expected error message to be saved")
	}
	if !strings.Contains(*saved.Error, "forced failure") {
		t.Fatalf("expected error %q to contain %q", *saved.Error, "forced failure")
	}
	if strings.Contains(*saved.Error, "secret text") {
		t.Fatalf("expected error %q not to contain document content", *saved.Error)
	}
	if utf8.RuneCountInString(*saved.Error) > 500 {
		t.Fatalf("expected error to be at most 500 runes, got %d", utf8.RuneCountInString(*saved.Error))
	}
}

func TestARetryDoesNotRepeatFinishedChunks(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	p1 := strings.Repeat("a", 1500)
	p2 := strings.Repeat("a", 1500)
	p3 := strings.Repeat("a", 1500) + " [mock:flaky]"
	doc := createDoc(client, user, p1+"\n\n"+p2+"\n\n"+p3)

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	run.AssertRetrying("summarize chunk 3")

	client.Travel(6 * time.Second)
	run.Advance().
		AssertCompleted().
		AssertStepTries("summarize chunk 1", 1).
		AssertStepTries("summarize chunk 2", 1).
		AssertStepTries("summarize chunk 3", 2)
}

func TestAnAlreadySummarizedDocumentIsNotSummarizedAgain(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	summary := "kept"
	provider := "earlier"
	doc := client.Create(factories.Document.State(func(_ *factory.Faker, d *models.Document) {
		d.UserID = user.ID
		d.Content = "hello world"
		d.Status = models.StatusSummarizing
		d.Summary = &summary
		d.Provider = &provider
	}))

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	run.AssertCompleted().AssertStepNotRan("summarize chunk 1").AssertStepRan("index chunks 1")

	client.AssertDatabaseHas("documents", db.Values{
		"id":       doc.ID,
		"summary":  "kept",
		"provider": "earlier",
		"status":   models.StatusDone,
	})
	client.AssertDatabaseHas("document_chunks", db.Values{"document_id": doc.ID, "chunk_index": 0, "content": "hello world"})
}

func TestADeletedDocumentFailsWithoutRetrying(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "hello")

	if _, err := model.Query[models.Document]().WhereEq("id", doc.ID).Delete(client.Context()); err != nil {
		t.Fatalf("unexpected delete error: %v", err)
	}

	run := workflowtest.Start(client, workflows.ProcessDocument{DocumentID: doc.ID})
	run.AssertFailed().AssertStepTries("extract", 1)
}
