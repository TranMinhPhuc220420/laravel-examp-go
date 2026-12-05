package models

import (
	"time"

	"go.laravel.com/db"

	"app/services/rag"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

type Message struct {
	ID             int64                   `json:"id"`
	ConversationID int64                   `json:"-"`
	Role           string                  `json:"role"`
	Content        string                  `json:"content"`
	Sources        db.JSON[[]rag.Citation] `json:"sources"`
	Provider       *string                 `json:"provider"`
	CreatedAt      time.Time               `json:"created_at"`
	UpdatedAt      time.Time               `json:"updated_at"`

	Conversation *Conversation `json:"conversation,omitzero" model:"belongs_to"`
}
