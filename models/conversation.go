package models

import "time"

type Conversation struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	User     *User     `json:"user,omitzero" model:"belongs_to"`
	Messages []Message `json:"messages,omitzero" model:"has_many"`
}
