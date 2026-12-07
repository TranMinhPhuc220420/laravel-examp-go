package models

import (
	"context"
	"time"

	"go.laravel.com/db"
)

const (
	StatusUploaded    = "uploaded"
	StatusExtracting  = "extracting"
	StatusSummarizing = "summarizing"
	StatusDone        = "done"
	StatusFailed      = "failed"
)

type Document struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Title     string    `json:"title"`
	Content   string    `json:"-"`
	Status    string    `json:"status"`
	Summary   *string   `json:"summary"`
	Provider  *string   `json:"provider"`
	Error     *string   `json:"error"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	User   *User           `json:"user,omitzero" model:"belongs_to"`
	Chunks []DocumentChunk `json:"chunks,omitzero" model:"has_many"`
}

// BoardDocuments lists a user's documents, newest first, without their content:
// it can be megabytes each and the board reloads on every status change.
func BoardDocuments(ctx context.Context, userID int64) ([]Document, error) {
	return db.Select[Document](ctx, `
		SELECT id, user_id, title, status, summary, provider, error, created_at, updated_at
		FROM documents WHERE user_id = ? ORDER BY id DESC`, userID)
}
