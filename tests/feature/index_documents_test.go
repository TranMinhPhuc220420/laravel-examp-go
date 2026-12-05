package feature_test

import (
	"testing"

	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/models"
	"app/tests"
	"app/workflows"
)

func TestIndexDocumentsCommandStartsRunsForCompletedDocumentsMissingChunks(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	missing := client.Create(factories.Document.State(func(_ *factory.Faker, doc *models.Document) {
		doc.UserID, doc.Status = user.ID, models.StatusDone
	}))
	client.Create(factories.Document.State(func(_ *factory.Faker, doc *models.Document) {
		doc.UserID, doc.Status = user.ID, models.StatusUploaded
	}))
	indexed := client.Create(factories.Document.State(func(_ *factory.Faker, doc *models.Document) {
		doc.UserID, doc.Status = user.ID, models.StatusDone
	}))
	client.Create(factories.DocumentChunk.State(func(_ *factory.Faker, chunk *models.DocumentChunk) {
		chunk.DocumentID = indexed.ID
	}))
	started := workflowtest.New(client)

	client.Command("documents:index").AssertSuccessful().AssertErrorOutputContains("Started indexing for 1 document(s).")
	started.AssertStarted(func(process workflows.ProcessDocument) bool { return process.DocumentID == missing.ID })
	started.AssertNotStarted(func(process workflows.ProcessDocument) bool { return process.DocumentID != missing.ID })
}

func TestIndexDocumentsDoesNotStartASecondRunWhileOneIsPending(t *testing.T) {
	// The database queue holds the first advance until a worker takes it, so
	// the first run is still unfinished when the command runs again.
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	user := client.Create(factories.User)
	client.Create(factories.Document.State(func(_ *factory.Faker, doc *models.Document) {
		doc.UserID, doc.Status = user.ID, models.StatusDone
	}))

	client.Command("documents:index").AssertSuccessful().AssertErrorOutputContains("Started indexing for 1 document(s).")
	client.Command("documents:index").AssertSuccessful().AssertErrorOutputContains("Started indexing for 0 document(s).")

	client.AssertDatabaseCount("jobs", 1)
}
