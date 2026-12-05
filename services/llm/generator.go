package llm

import "context"

type Generation struct {
	Text     string
	Provider string
}

type Generator interface {
	Generate(ctx context.Context, system, user string) (Generation, error)
}
