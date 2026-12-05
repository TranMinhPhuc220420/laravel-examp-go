package models

import "time"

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
