package embeddings

import "context"

type Task string

const (
	TaskDocument Task = "RETRIEVAL_DOCUMENT"
	TaskQuery    Task = "RETRIEVAL_QUERY"
)

const Dimensions = 768

type Embedder interface {
	Embed(ctx context.Context, texts []string, task Task) ([][]float32, error)
}
