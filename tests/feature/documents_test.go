package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/models"
	"app/tests"
	"app/workflows"
)

func upload(client *laraveltest.Client, name string, content []byte) *webtest.Response {
	return client.Upload("/documents", nil, webtest.File{Field: "file", Name: name, Content: content})
}

func TestAUserCanUploadADocument(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	started := workflowtest.New(client)

	upload(client.ActingAs(&user), "notes.md", []byte("# Hello")).AssertRedirect("/dashboard")

	client.AssertDatabaseHas("documents", db.Values{
		"user_id": user.ID, "title": "notes", "content": "# Hello", "status": "uploaded",
	})

	doc, err := model.Query[models.Document]().First(client.Context())
	if err != nil {
		t.Fatalf("unexpected error finding uploaded document: %v", err)
	}
	started.AssertStarted(func(w workflows.ProcessDocument) bool {
		return w.DocumentID == doc.ID
	})
}

func TestAnUploadIsSummarizedEndToEnd(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	upload(client.ActingAs(&user), "notes.txt", []byte("hello world")).AssertRedirect("/dashboard")

	client.AssertDatabaseHas("documents", db.Values{
		"user_id":  user.ID,
		"status":   models.StatusDone,
		"provider": "mock",
		"summary":  "Mock summary of 11 characters.",
	})
}

func TestAnUploadBroadcastsEveryStatusInOrder(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)
	user := client.Create(factories.User)

	upload(client.ActingAs(&user), "notes.txt", []byte("hello world")).AssertRedirect("/dashboard")

	want := []string{"uploaded", "extracting", "summarizing", "done"}
	if got := statuses(broadcasts); !slices.Equal(got, want) {
		t.Fatalf("expected statuses %v, got %v", want, got)
	}
}

func TestGuestsCannotUpload(t *testing.T) {
	client := tests.New(t)

	upload(client.WithoutRedirects(), "notes.txt", []byte("hi")).AssertRedirect("/login")
	client.AssertDatabaseCount("documents", 0)
}

func TestBadUploadsAreRejected(t *testing.T) {
	cases := map[string]struct {
		name    string
		content []byte
	}{
		"wrong extension": {"a.pdf", []byte("text")},
		"not utf-8":       {"a.txt", []byte{0x93, 0xfa, 0x96, 0x7b}}, // Shift-JIS
		"nul byte":        {"a.txt", []byte("a\x00b")},
		"empty":           {"a.txt", []byte{}},
		"whitespace only": {"a.txt", []byte(" \n\t ")},
		"bom only":        {"a.txt", []byte("\ufeff")},
		"too long":        {"a.txt", []byte(strings.Repeat("a", 1_000_001))},
	}

	for label, c := range cases {
		t.Run(label, func(t *testing.T) {
			client := tests.New(t)
			user := client.Create(factories.User)
			started := workflowtest.New(client)

			upload(client.ActingAs(&user), c.name, c.content).AssertInvalid("file")
			client.AssertDatabaseCount("documents", 0)
			started.AssertNothingStarted()
		})
	}
}

func TestTheLimitCountsCharactersAndTheBOMIsDropped(t *testing.T) {
	client := tests.New(t)
	// Only the upload is under test: do not process a million characters here.
	workflowtest.New(client)
	user := client.Create(factories.User)
	text := strings.Repeat("あ", 1_000_000)

	upload(client.ActingAs(&user), "ja.txt", []byte("\ufeff"+text)).AssertValid()

	client.AssertDatabaseHas("documents", db.Values{"content": text})
}

func TestUpperCaseExtensionsAndLongNamesWork(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	upload(client.ActingAs(&user), strings.Repeat("é", 300)+".TXT", []byte("hi")).AssertValid()

	client.AssertDatabaseHas("documents", db.Values{"title": strings.Repeat("é", 255)})
}

func TestUsersSeeOnlyTheirOwnDocuments(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	owned := func(id int64, title string) func(*factory.Faker, *models.Document) {
		return func(_ *factory.Faker, d *models.Document) { d.UserID, d.Title = id, title }
	}
	client.Create(factories.Document.State(owned(user.ID, "older")))
	client.Create(factories.Document.State(owned(user.ID, "newer")))
	client.Create(factories.Document.State(owned(other.ID, "private")))

	client.ActingAs(&user).Get("/dashboard").
		AssertInertia("Board").
		AssertProp("documents.0.title", "newer").
		AssertProp("documents.1.title", "older").
		AssertPropMissing("documents.2").
		AssertPropMissing("documents.0.content")
}

func TestUploadsAreNotRateLimited(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	acting := client.ActingAs(&user)

	for range 11 {
		upload(acting, "a.txt", []byte("hi")).AssertValid()
	}
}

func TestAUserCanSeeTheirDocument(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	summary := "short summary"
	provider := "mock"
	doc := client.Create(factories.Document.State(func(_ *factory.Faker, d *models.Document) {
		d.UserID = user.ID
		d.Status = models.StatusDone
		d.Summary = &summary
		d.Provider = &provider
		d.Content = "private body"
	}))

	client.ActingAs(&user).Get(fmt.Sprintf("/documents/%d", doc.ID)).
		AssertOK().
		AssertInertia("Documents/Show").
		AssertProp("document.summary", "short summary").
		AssertPropMissing("document.content").
		AssertDontSee("private body")
}

func TestOtherUsersDocumentsAreNotFound(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	doc := createDoc(client, owner, "secret")

	acting := client.ActingAs(&other)
	acting.Get(fmt.Sprintf("/documents/%d", doc.ID)).AssertNotFound()
	acting.Get("/documents/abc").AssertNotFound()
}

func TestGuestsCannotSeeDocuments(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Get("/documents/1").AssertRedirect("/login")
}

func liveListeners(userID int64) []any {
	return []any{map[string]any{
		"channel": map[string]any{"name": fmt.Sprintf("users.%d.documents", userID), "type": "private"},
		"events":  []any{"DocumentStatusChanged"},
	}}
}

func TestTheBoardReloadsDocumentsOnStatusEvents(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	createDoc(client, user, "hello")

	client.ActingAs(&user).Get("/dashboard").
		ReloadOnly("documents").
		AssertJSONPath("liveProps", map[string]any{"documents": map[string]any{"listeners": liveListeners(user.ID)}})
}

func TestTheDocumentPageReloadsOnStatusEvents(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "hello")

	client.ActingAs(&user).Get(fmt.Sprintf("/documents/%d", doc.ID)).
		ReloadOnly("document").
		AssertJSONPath("liveProps", map[string]any{"document": map[string]any{"listeners": liveListeners(user.ID)}})
}

func TestABoardReloadShowsTheSavedStatus(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := client.Create(factories.Document.State(func(_ *factory.Faker, d *models.Document) {
		d.UserID = user.ID
		d.Status = models.StatusSummarizing
	}))

	page := client.ActingAs(&user).Get("/dashboard")
	page.AssertProp("documents.0.status", "summarizing")

	_, err := model.Query[models.Document]().WhereEq("id", doc.ID).
		Update(client.Context(), db.Values{"status": models.StatusDone, "summary": "s"})
	if err != nil {
		t.Fatalf("unexpected update error: %v", err)
	}

	page.ReloadOnly("documents").
		AssertProp("documents.0.status", "done").
		AssertPropMissing("documents.0.content")
}

func TestTheBoardIsToldTheCharacterLimit(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/dashboard").AssertProp("maxInputChars", 1_000_000)
}

func TestBoardDocumentsLeaveTheContentInTheDatabase(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	older := createDoc(client, user, "older body")
	newer := createDoc(client, user, "newer body")
	createDoc(client, client.Create(factories.User), "someone else's")

	got, err := models.BoardDocuments(client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 || got[0].ID != newer.ID || got[1].ID != older.ID {
		t.Fatalf("unexpected documents %+v", got)
	}
	if got[0].Content != "" || got[0].Title != newer.Title || got[0].Status != newer.Status {
		t.Fatalf("unexpected columns %+v", got[0])
	}
}

func TestSummaryPartialMarksOnlyLongDocuments(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	short := createDoc(client, user, "hello")
	long := createDoc(client, user, manyChunks(12))
	acting := client.ActingAs(&user)

	acting.Get(fmt.Sprintf("/documents/%d", short.ID)).AssertProp("summaryPartial", false)
	acting.Get(fmt.Sprintf("/documents/%d", long.ID)).AssertProp("summaryPartial", true)
}
