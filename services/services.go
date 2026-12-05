package services

import (
	"context"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/services/llm"
)

type Services struct {
	MaxInputChars int
	ChunkChars    int
	Summarizer    llm.Summarizer
}

func New(env *config.Env, app *laravel.App) Services {
	driver := env.Value("LLM_DRIVER", "mock", parseDriver)
	_ = driver
	delay := env.Value("LLM_MOCK_DELAY", 2*time.Second, time.ParseDuration)

	return Services{
		MaxInputChars: env.Int("MAX_INPUT_CHARS", 6000),
		ChunkChars:    env.Int("LLM_CHUNK_CHARS", 2000),
		Summarizer:    llm.NewMock(delay),
	}
}

func parseDriver(s string) (string, error) {
	if s != "mock" {
		return "", fmt.Errorf("unsupported LLM driver %q: expected \"mock\"", s)
	}
	return s, nil
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
