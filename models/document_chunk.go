package models

import "time"

type DocumentChunk struct {
	ID             int64     `json:"id"`
	DocumentID     int64     `json:"document_id"`
	ChunkIndex     int       `json:"chunk_index"`
	Content        string    `json:"-"`
	Embedding      string    `json:"-"`
	EmbeddingModel string    `json:"embedding_model"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	Document *Document `json:"document,omitzero" model:"belongs_to"`
}
