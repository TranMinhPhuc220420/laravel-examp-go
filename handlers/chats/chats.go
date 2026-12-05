// Package chats handles saved conversations about the user's own documents.
package chats

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/services/rag"
)

const (
	maxTitleRunes    = 80
	maxConversations = 50
	historyMessages  = 6
	replyFailed      = "Couldn't get an answer right now. Please try again."

	// A turn makes several model calls in a row, so it needs more than the 30s
	// route default. The calls give up first, which leaves time to answer with
	// replyFailed instead of the route's 503.
	replyBudget  = 75 * time.Second
	RouteTimeout = 90 * time.Second
)

type messageForm struct {
	Message string `json:"message"`
}

func (f *messageForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Message, rule.Required, rule.Max(1000)))
}

func Index(r *web.Request) *web.Response {
	return page(r, nil, []models.Message{})
}

func Show(r *web.Request) *web.Response {
	conversation, failure := ownedConversation(r)
	if failure != nil {
		return failure
	}
	messages, err := model.Query[models.Message]().
		WhereEq("conversation_id", conversation.ID).
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return page(r, &conversation, messages)
}

// Store starts a conversation with its first message. The conversation is only
// created once there is an answer, so a failure leaves nothing behind.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[messageForm]()
	if err != nil {
		return web.Fail(err)
	}
	answer, failure := answerTurn(r, nil, form.Message)
	if failure != nil {
		return failure
	}

	conversation := models.Conversation{UserID: models.CurrentUser(r).ID, Title: titleFrom(form.Message)}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Create(ctx, &conversation); err != nil {
			return err
		}
		return saveTurn(ctx, &conversation, form.Message, answer)
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("chats.show", "conversation", conversation.ID)
}

func Reply(r *web.Request) *web.Response {
	// Ownership is checked before validation, so others always get a 404.
	conversation, failure := ownedConversation(r)
	if failure != nil {
		return failure
	}
	form, err := r.Validate[messageForm]()
	if err != nil {
		return web.Fail(err)
	}
	history, err := recentTurns(r, conversation.ID)
	if err != nil {
		return web.Fail(err)
	}
	answer, failure := answerTurn(r, history, form.Message)
	if failure != nil {
		return failure
	}

	// The model call stays outside the transaction so no connection is held while it runs.
	err = db.Transaction(r, func(ctx context.Context) error {
		return saveTurn(ctx, &conversation, form.Message, answer)
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("chats.show", "conversation", conversation.ID)
}

func Destroy(r *web.Request) *web.Response {
	conversation, failure := ownedConversation(r)
	if failure != nil {
		return failure
	}
	if err := model.Delete(r, &conversation); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("chats.index")
}

func page(r *web.Request, conversation *models.Conversation, messages []models.Message) *web.Response {
	conversations, err := model.Query[models.Conversation]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		OrderByDesc("updated_at").
		OrderByDesc("id").
		Limit(maxConversations).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Chats/Show", inertia.Props{
		"conversations": conversations,
		"conversation":  conversation,
		"messages":      messages,
	})
}

// ownedConversation filters by owner in the same query that finds the row.
func ownedConversation(r *web.Request) (models.Conversation, *web.Response) {
	id, err := r.PathInt("conversation")
	if err != nil {
		return models.Conversation{}, web.Fail(err)
	}
	conversation, err := model.Query[models.Conversation]().
		WhereEq("id", id).
		WhereEq("user_id", models.CurrentUser(r).ID).
		First(r)
	if db.IsNotFound(err) {
		return models.Conversation{}, web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return models.Conversation{}, web.Fail(err)
	}
	return conversation, nil
}

// recentTurns returns the last messages of a conversation, oldest first.
func recentTurns(ctx context.Context, conversationID int64) ([]rag.Turn, error) {
	messages, err := model.Query[models.Message]().
		WhereEq("conversation_id", conversationID).
		OrderByDesc("id").
		Limit(historyMessages).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	slices.Reverse(messages)
	turns := make([]rag.Turn, len(messages))
	for i, message := range messages {
		turns[i] = rag.Turn{Role: message.Role, Content: message.Content}
	}
	return turns, nil
}

func answerTurn(r *web.Request, history []rag.Turn, message string) (rag.Answer, *web.Response) {
	ctx, cancel := context.WithTimeout(r, replyBudget)
	defer cancel() // releases the timer once the answer is in

	answer, err := services.From(r).Questions.Reply(ctx, models.CurrentUser(r).ID, history, message)
	if err != nil {
		// Provider errors are already sanitized; message text is never logged.
		slog.WarnContext(r, "chat: reply failed", "error", err)
		return rag.Answer{}, web.Invalid("message", replyFailed)
	}
	return answer, nil
}

// saveTurn writes the question, the answer and the conversation's activity time.
// Call it inside db.Transaction: the ctx carries the transaction to each write.
func saveTurn(ctx context.Context, conversation *models.Conversation, message string, answer rag.Answer) error {
	question := models.Message{
		ConversationID: conversation.ID,
		Role:           models.RoleUser,
		Content:        message,
		Sources:        db.JSON[[]rag.Citation]{V: []rag.Citation{}},
	}
	if err := model.Create(ctx, &question); err != nil {
		return err
	}

	reply := models.Message{
		ConversationID: conversation.ID,
		Role:           models.RoleAssistant,
		Content:        answer.Text,
		Sources:        db.JSON[[]rag.Citation]{V: answer.Sources},
	}
	// No evidence means no model was called, so there is no provider to name.
	if answer.Provider != "" {
		reply.Provider = &answer.Provider
	}
	if err := model.Create(ctx, &reply); err != nil {
		return err
	}

	_, err := model.Query[models.Conversation]().
		WhereEq("id", conversation.ID).
		Update(ctx, db.Values{"updated_at": date.Now(ctx)})
	return err
}

func titleFrom(message string) string {
	// Count runes, not bytes, so Vietnamese and Japanese titles are not cut mid-character.
	title := []rune(strings.Join(strings.Fields(message), " "))
	if len(title) > maxTitleRunes {
		title = title[:maxTitleRunes]
	}
	return string(title)
}
