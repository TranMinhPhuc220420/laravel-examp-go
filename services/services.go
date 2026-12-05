package services

import (
	"context"
	"fmt"
	"slices"
	"strings"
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
	if driver == "mock" {
		delay := env.Value("LLM_MOCK_DELAY", 2*time.Second, time.ParseDuration)
		return Services{
			MaxInputChars: env.Int("MAX_INPUT_CHARS", 6000),
			ChunkChars:    env.Int("LLM_CHUNK_CHARS", 2000),
			Summarizer:    llm.NewMock(delay),
		}
	}

	order := env.Value("LLM_PROVIDERS", llm.ProviderNames, parseProviders)
	timeout := env.Value("LLM_TIMEOUT", 15*time.Second, time.ParseDuration)
	settings := make(map[string]llm.ProviderSettings, len(order))
	for _, name := range order {
		prefix := "LLM_" + strings.ToUpper(name) + "_"
		settings[name] = llm.ProviderSettings{
			APIKey:  env.String(prefix+"API_KEY", ""),
			Model:   env.String(prefix+"MODEL", ""),
			BaseURL: env.String(prefix+"BASE_URL", ""),
		}
		if name == "cloudflare" {
			settings[name] = llm.ProviderSettings{
				APIKey: env.String(prefix+"API_KEY", ""), Model: env.String(prefix+"MODEL", ""),
				BaseURL: env.String(prefix+"BASE_URL", ""), AccountID: env.String("LLM_CLOUDFLARE_ACCOUNT_ID", ""),
			}
		}
	}

	return Services{
		MaxInputChars: env.Int("MAX_INPUT_CHARS", 6000),
		ChunkChars:    env.Int("LLM_CHUNK_CHARS", 2000),
		Summarizer:    llm.NewChain(order, settings, timeout),
	}
}

func parseDriver(s string) (string, error) {
	if s != "mock" && s != "live" {
		return "", fmt.Errorf("unsupported LLM driver %q: expected mock or live", s)
	}
	return s, nil
}

func parseProviders(s string) ([]string, error) {
	providers := make([]string, 0)
	for _, name := range strings.Split(s, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if !slices.Contains(llm.ProviderNames, name) {
			return nil, fmt.Errorf("unknown provider %q", name)
		}
		providers = append(providers, name)
	}
	return providers, nil
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
