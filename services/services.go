package services

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/services/embeddings"
	"app/services/llm"
	"app/services/rag"
)

type Services struct {
	// Chunks per embedding request, and the wait between requests that keeps
	// a long document inside a per-minute quota.
	EmbeddingBatch int
	EmbeddingPause time.Duration

	MaxInputChars  int
	ChunkChars     int
	EmbeddingModel string
	Summarizer     llm.Summarizer
	Generator      llm.Generator
	Questions      rag.Questions
	Embedder       embeddings.Embedder
}

func New(env *config.Env, app *laravel.App) Services {
	driver := env.Value("LLM_DRIVER", "mock", parseDriver)
	if driver == "mock" {
		delay := env.Value("LLM_MOCK_DELAY", 2*time.Second, time.ParseDuration)
		mock := llm.NewMock(delay)
		embedder := embeddings.NewMock()
		maxDistance := env.Value("RAG_MAX_COSINE_DISTANCE", 0.45, func(value string) (float64, error) {
			return strconv.ParseFloat(value, 64)
		})
		// No Rewriter here: the mock generator returns a fixed sentence that would
		// replace every follow-up question.
		return Services{
			// No pause: the mock embedder has no quota.
			EmbeddingBatch: env.Int("RAG_EMBEDDING_BATCH", 20),
			MaxInputChars:  env.Int("MAX_INPUT_CHARS", 1_000_000),
			ChunkChars:     env.Int("LLM_CHUNK_CHARS", 2000),
			EmbeddingModel: env.String("RAG_EMBEDDING_MODEL", "gemini-embedding-001"),
			Summarizer:     mock,
			Generator:      mock,
			Embedder:       embedder,
			Questions:      rag.Questions{Embedder: embedder, Generator: mock, MaxDistance: maxDistance},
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
	embeddingModel := env.String("RAG_EMBEDDING_MODEL", "gemini-embedding-001")
	embeddingTimeout := env.Value("RAG_EMBEDDING_TIMEOUT", 60*time.Second, time.ParseDuration)
	embedder := embeddings.NewGemini(env.String("LLM_GEMINI_API_KEY", ""), embeddingModel, embeddingTimeout, env.String("RAG_EMBEDDING_BASE_URL", ""))

	chain := llm.NewChain(order, settings, timeout)
	maxDistance := env.Value("RAG_MAX_COSINE_DISTANCE", 0.45, func(value string) (float64, error) {
		return strconv.ParseFloat(value, 64)
	})
	questions := rag.Questions{Embedder: embedder, Generator: chain, Rewriter: chain, MaxDistance: maxDistance}
	return Services{
		EmbeddingBatch: env.Int("RAG_EMBEDDING_BATCH", 20),
		EmbeddingPause: env.Value("RAG_EMBEDDING_BATCH_PAUSE", time.Minute, time.ParseDuration),
		MaxInputChars:  env.Int("MAX_INPUT_CHARS", 1_000_000),
		ChunkChars:     env.Int("LLM_CHUNK_CHARS", 2000),
		EmbeddingModel: embeddingModel,
		Summarizer:     chain,
		Generator:      chain,
		Embedder:       embedder,
		Questions:      questions,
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
