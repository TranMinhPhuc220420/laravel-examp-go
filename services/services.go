package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	MaxInputChars int
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		MaxInputChars: env.Int("MAX_INPUT_CHARS", 6000),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
