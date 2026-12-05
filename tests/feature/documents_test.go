package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func upload(client *laraveltest.Client, name string, content []byte) *webtest.Response {
	return client.Upload("/documents", nil, webtest.File{Field: "file", Name: name, Content: content})
}

func TestAUserCanUploadADocument(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	upload(client.ActingAs(&user), "notes.md", []byte("# Hello")).AssertRedirect("/dashboard")

	client.AssertDatabaseHas("documents", db.Values{
		"user_id": user.ID, "title": "notes", "content": "# Hello", "status": "uploaded",
	})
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
		"too long":        {"a.txt", []byte(strings.Repeat("a", 6001))},
	}

	for label, c := range cases {
		t.Run(label, func(t *testing.T) {
			client := tests.New(t)
			user := client.Create(factories.User)

			upload(client.ActingAs(&user), c.name, c.content).AssertInvalid("file")
			client.AssertDatabaseCount("documents", 0)
		})
	}
}

func TestTheLimitCountsCharactersAndTheBOMIsDropped(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	text := strings.Repeat("あ", 6000)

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

func TestUploadsAreRateLimited(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	acting := client.ActingAs(&user)

	for range 10 {
		upload(acting, "a.txt", []byte("hi")).AssertValid()
	}

	upload(acting, "a.txt", []byte("hi")).AssertTooManyRequests()
}
