package feature_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/services/embeddings"
	"app/services/llm"
	"app/services/rag"
	"app/tests"
)

const chatFailure = "Couldn't get an answer right now. Please try again."

type scriptedGenerator struct {
	text  string
	err   error
	user  string
	calls int
}

func (g *scriptedGenerator) Generate(_ context.Context, _, user string) (llm.Generation, error) {
	g.user = user
	g.calls++
	return llm.Generation{Text: g.text, Provider: "test"}, g.err
}

type failingEmbedder struct{}

func (failingEmbedder) Embed(context.Context, []string, embeddings.Task) ([][]float32, error) {
	return nil, errors.New("gemini: HTTP 429")
}

func say(message string) url.Values { return url.Values{"message": {message}} }

func conversationsOf(t *testing.T, ctx context.Context) []models.Conversation {
	t.Helper()
	conversations, err := model.Query[models.Conversation]().OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return conversations
}

func messagesOf(t *testing.T, ctx context.Context, conversationID int64) []models.Message {
	t.Helper()
	messages, err := model.Query[models.Message]().WhereEq("conversation_id", conversationID).OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return messages
}

func TestGuestsAreRedirectedFromChats(t *testing.T) {
	client := tests.New(t).WithoutRedirects()

	client.Get("/chats").AssertRedirect("/login")
	client.Post("/chats", say("hello")).AssertRedirect("/login")
}

func TestAskRedirectsToChats(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).WithoutRedirects().Get("/ask").AssertRedirect("/chats")
}

func TestStartingAChatSavesBothMessagesAndRedirects(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "evidence")
	insertChunk(t, client, doc.ID, "evidence", axisVector(0))
	services.From(client.Context()).Questions = rag.Questions{Embedder: fixedEmbedder{vector: axisVector(0)}, Generator: &captureGenerator{}}

	response := client.ActingAs(&user).WithoutRedirects().Post("/chats", say("Tell me\n about   the guide"))

	conversations := conversationsOf(t, client.Context())
	if len(conversations) != 1 || conversations[0].UserID != user.ID || conversations[0].Title != "Tell me about the guide" {
		t.Fatalf("unexpected conversations %+v", conversations)
	}
	response.AssertRedirect(fmt.Sprintf("/chats/%d", conversations[0].ID))

	messages := messagesOf(t, client.Context(), conversations[0].ID)
	if len(messages) != 2 {
		t.Fatalf("got %d messages", len(messages))
	}
	question, reply := messages[0], messages[1]
	if question.Role != models.RoleUser || question.Content != "Tell me\n about   the guide" || question.Provider != nil || len(question.Sources.V) != 0 {
		t.Errorf("unexpected user message %+v", question)
	}
	if reply.Role != models.RoleAssistant || reply.Content != "supported [1] and unknown [9]" || reply.Provider == nil || *reply.Provider != "test" {
		t.Errorf("unexpected reply %+v", reply)
	}
	if want := []rag.Citation{{DocumentID: doc.ID, Title: doc.Title, Chunk: 1}}; !slices.Equal(reply.Sources.V, want) {
		t.Errorf("sources = %+v", reply.Sources.V)
	}
}

func TestConversationTitleIsCutToEightyCharacters(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Post("/chats", say(strings.Repeat("あ", 100)))

	conversations := conversationsOf(t, client.Context())
	if len(conversations) != 1 || utf8.RuneCountInString(conversations[0].Title) != 80 {
		t.Fatalf("unexpected conversations %+v", conversations)
	}
}

func TestFollowUpSearchesTheRewrittenQuestion(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	conversation := client.Create(factories.Conversation.For("user", user))
	client.Create(factories.Message.For("conversation", conversation).State(content(models.RoleUser, "Tell me about the X100")))
	client.Create(factories.Message.For("conversation", conversation).State(content(models.RoleAssistant, "It is a phone.")))
	embedder := &recordingEmbedder{vector: axisVector(0)}
	rewriter := &scriptedGenerator{text: "What is the X100 warranty?"}
	services.From(client.Context()).Questions = rag.Questions{Embedder: embedder, Generator: &captureGenerator{}, Rewriter: rewriter}

	client.ActingAs(&user).WithoutRedirects().Post(fmt.Sprintf("/chats/%d/messages", conversation.ID), say("its warranty?")).
		AssertRedirect(fmt.Sprintf("/chats/%d", conversation.ID))

	if !slices.Equal(embedder.texts, []string{"What is the X100 warranty?"}) {
		t.Errorf("searched for %q", embedder.texts)
	}
	first, second := strings.Index(rewriter.user, "user: Tell me about the X100"), strings.Index(rewriter.user, "assistant: It is a phone.")
	if first < 0 || second < first {
		t.Errorf("history is missing or out of order: %q", rewriter.user)
	}
	messages := messagesOf(t, client.Context(), conversation.ID)
	if len(messages) != 4 || messages[2].Content != "its warranty?" {
		t.Fatalf("unexpected messages %+v", messages)
	}
}

func TestOtherUsersConversationsAreNotFound(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	conversation := client.Create(factories.Conversation.For("user", owner))
	client.Create(factories.Message.For("conversation", conversation))
	path := fmt.Sprintf("/chats/%d", conversation.ID)

	acting := client.ActingAs(&other)
	acting.Get(path).AssertNotFound()
	acting.Post(path+"/messages", say("hello")).AssertNotFound()
	// 404 comes before validation, so an invalid message reveals nothing either.
	acting.Post(path+"/messages", say("")).AssertNotFound()
	acting.Delete(path).AssertNotFound()
	acting.Get("/chats/abc").AssertNotFound()
	acting.Get("/chats").AssertOK().AssertProp("conversations", []any{})

	if got := len(messagesOf(t, client.Context(), conversation.ID)); got != 1 {
		t.Fatalf("message count changed to %d", got)
	}
}

func TestRetrievalInAChatIsScopedToTheOwner(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	owned := createDoc(client, owner, "owned evidence")
	foreign := createDoc(client, other, "foreign secret evidence")
	insertChunk(t, client, owned.ID, "owned evidence", nearVector())
	insertChunk(t, client, foreign.ID, "foreign secret evidence", axisVector(0))
	generator := &captureGenerator{}
	services.From(client.Context()).Questions = rag.Questions{Embedder: fixedEmbedder{vector: axisVector(0)}, Generator: generator}

	client.ActingAs(&owner).Post("/chats", say("what?"))

	if !strings.Contains(generator.user, "owned evidence") || strings.Contains(generator.user, "foreign secret evidence") {
		t.Fatalf("unexpected evidence sent to generator: %q", generator.user)
	}
	messages := messagesOf(t, client.Context(), conversationsOf(t, client.Context())[0].ID)
	if sources := messages[1].Sources.V; len(sources) != 1 || sources[0].DocumentID != owned.ID {
		t.Fatalf("unexpected citations %+v", sources)
	}
}

func TestMessageValidation(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	acting := client.ActingAs(&user)

	for _, message := range []string{"", strings.Repeat("あ", 1001)} {
		acting.From("/chats").Post("/chats", say(message)).AssertInvalid("message")
	}

	if got := len(conversationsOf(t, client.Context())); got != 0 {
		t.Fatalf("%d conversations created", got)
	}
}

func TestAFailedReplySavesNothing(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	services.From(client.Context()).Questions = rag.Questions{Embedder: failingEmbedder{}, Generator: &captureGenerator{}}
	acting := client.ActingAs(&user)

	acting.From("/chats").Post("/chats", say("hello")).AssertInvalidMessage("message", chatFailure)
	if got := len(conversationsOf(t, client.Context())); got != 0 {
		t.Fatalf("%d conversations created", got)
	}

	conversation := client.Create(factories.Conversation.For("user", user))
	client.Create(factories.Message.For("conversation", conversation))
	path := fmt.Sprintf("/chats/%d", conversation.ID)
	acting.From(path).Post(path+"/messages", say("hello")).AssertInvalidMessage("message", chatFailure)
	if got := len(messagesOf(t, client.Context(), conversation.ID)); got != 1 {
		t.Fatalf("message count changed to %d", got)
	}
}

func TestDeletingAChatRedirectsToTheIndex(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	conversation := client.Create(factories.Conversation.For("user", user))
	client.Create(factories.Message.For("conversation", conversation))

	client.ActingAs(&user).WithoutRedirects().Delete(fmt.Sprintf("/chats/%d", conversation.ID)).AssertRedirect("/chats")

	if conversations, messages := countRows(t, client, "conversations"), countRows(t, client, "messages"); conversations != 0 || messages != 0 {
		t.Fatalf("%d conversations and %d messages left", conversations, messages)
	}
}

func TestChatPagesDoNotExposeDocumentContentOrVectors(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	doc := createDoc(client, user, "private document body")
	insertChunk(t, client, doc.ID, "private chunk body", axisVector(0))
	conversation := client.Create(factories.Conversation.For("user", user))
	client.Create(factories.Message.For("conversation", conversation))

	client.ActingAs(&user).Get(fmt.Sprintf("/chats/%d", conversation.ID)).AssertOK().
		AssertInertia("Chats/Show").
		AssertProp("conversation.id", conversation.ID).
		AssertPropMissing("conversation.user_id").
		AssertPropMissing("messages.0.conversation_id").
		AssertPropMissing("documents").
		AssertDontSee("private document body").
		AssertDontSee("private chunk body")
}

func TestMessagesAreListedOldestFirst(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	conversation := client.Create(factories.Conversation.For("user", user))
	client.Create(factories.Message.For("conversation", conversation).State(content(models.RoleUser, "first")))
	client.Create(factories.Message.For("conversation", conversation).State(content(models.RoleAssistant, "second")))

	client.ActingAs(&user).Get(fmt.Sprintf("/chats/%d", conversation.ID)).
		AssertProp("messages.0.content", "first").
		AssertProp("messages.1.content", "second").
		AssertProp("messages.1.sources", []any{})
}

func TestSidebarListsTheNewestFiftyConversations(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	var newest models.Conversation
	// The first one created gets the latest updated_at, so ids cannot stand in for it.
	for i := range 51 {
		conversation := client.Create(factories.Conversation.For("user", user))
		if i == 0 {
			newest = conversation
		}
		if _, err := db.Exec(client.Context(), "UPDATE conversations SET updated_at = now() - make_interval(mins => ?) WHERE id = ?", i, conversation.ID); err != nil {
			t.Fatal(err)
		}
	}

	listed := client.ActingAs(&user).Get("/chats").AssertProp("conversation", nil).
		AssertProp("messages", []any{}).Prop[[]models.Conversation]("conversations")

	if len(listed) != 50 || listed[0].ID != newest.ID {
		t.Fatalf("got %d conversations starting with %d, want 50 starting with %d", len(listed), listed[0].ID, newest.ID)
	}
}

func TestReplyingMovesTheConversationToTheTop(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	older := client.Create(factories.Conversation.For("user", user))
	client.Create(factories.Conversation.For("user", user))
	if _, err := db.Exec(client.Context(), "UPDATE conversations SET updated_at = now() - interval '1 day' WHERE id = ?", older.ID); err != nil {
		t.Fatal(err)
	}
	acting := client.ActingAs(&user)

	acting.Post(fmt.Sprintf("/chats/%d/messages", older.ID), say("again"))

	acting.Get("/chats").AssertProp("conversations.0.id", older.ID)
}

func TestChatPostsAreThrottled(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	acting := client.ActingAs(&user).WithoutRedirects()

	for range 20 {
		acting.Post("/chats", say("hello")).AssertStatus(302)
	}

	acting.Post("/chats", say("hello")).AssertTooManyRequests()
}

func content(role, text string) func(*factory.Faker, *models.Message) {
	return func(_ *factory.Faker, message *models.Message) {
		message.Role, message.Content = role, text
	}
}

type deadlineGenerator struct{ remaining time.Duration }

func (g *deadlineGenerator) Generate(ctx context.Context, _, _ string) (llm.Generation, error) {
	if deadline, ok := ctx.Deadline(); ok {
		g.remaining = time.Until(deadline)
	}
	return llm.Generation{Text: "answer [1]", Provider: "test"}, nil
}

// A turn makes several model calls in a row. The answer has to be allowed more
// than the 30s route default, yet give up before the route does, so that a slow
// provider ends in the retry message and not in a 503 page.
func TestAChatTurnOutlastsTheDefaultRouteTimeout(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	insertChunk(t, client, createDoc(client, user, "evidence").ID, "evidence", axisVector(0))
	generator := &deadlineGenerator{}
	services.From(client.Context()).Questions = rag.Questions{Embedder: fixedEmbedder{vector: axisVector(0)}, Generator: generator}
	conversation := client.Create(factories.Conversation.For("user", user))
	acting := client.ActingAs(&user)

	for _, path := range []string{"/chats", fmt.Sprintf("/chats/%d/messages", conversation.ID)} {
		generator.remaining = 0
		acting.Post(path, say("hello"))

		if generator.remaining < 60*time.Second || generator.remaining > 80*time.Second {
			t.Errorf("%s: the answer had %v left", path, generator.remaining)
		}
	}
}
