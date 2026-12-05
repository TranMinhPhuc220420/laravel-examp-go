package feature_test

import (
	"context"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/services/rag"
	"app/tests"
)

func countRows(t *testing.T, client interface{ Context() context.Context }, table string) int64 {
	t.Helper()
	rows, err := db.Select[struct{ Total int64 }](client.Context(), "SELECT count(*) AS total FROM "+table)
	if err != nil {
		t.Fatal(err)
	}
	return rows[0].Total
}

func TestDeletingAConversationDeletesItsMessages(t *testing.T) {
	client := tests.New(t)
	conversation := client.Create(factories.Conversation)
	client.CreateMany(2, factories.Message.For("conversation", conversation))

	if err := model.Delete(client.Context(), &conversation); err != nil {
		t.Fatal(err)
	}

	if got := countRows(t, client, "messages"); got != 0 {
		t.Fatalf("%d messages left", got)
	}
}

func TestDeletingAUserDeletesTheirConversations(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	conversation := client.Create(factories.Conversation.For("user", user))
	client.Create(factories.Message.For("conversation", conversation))

	if err := model.Delete(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	if conversations, messages := countRows(t, client, "conversations"), countRows(t, client, "messages"); conversations != 0 || messages != 0 {
		t.Fatalf("%d conversations and %d messages left", conversations, messages)
	}
}

func TestMessageSourcesRoundTrip(t *testing.T) {
	client := tests.New(t)
	conversation := client.Create(factories.Conversation)
	want := []rag.Citation{{DocumentID: 7, Title: "Guide", Chunk: 2}}
	message := models.Message{
		ConversationID: conversation.ID, Role: models.RoleAssistant, Content: "cited",
		Sources: db.JSON[[]rag.Citation]{V: want},
	}
	if err := model.Create(client.Context(), &message); err != nil {
		t.Fatal(err)
	}

	got, err := model.Query[models.Message]().WhereEq("id", message.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got.Sources.V, want) {
		t.Fatalf("got %+v", got.Sources.V)
	}
}
