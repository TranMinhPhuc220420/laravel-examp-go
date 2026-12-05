package llm

import (
	"context"
	"fmt"
	"strings"
	"time"
)

var ProviderNames = []string{"gemini", "groq", "openrouter", "huggingface", "cloudflare"}

type ProviderSettings struct {
	APIKey, Model, BaseURL, AccountID string
}

var providerBaseURLs = map[string]string{
	"gemini":      "https://generativelanguage.googleapis.com/v1beta/openai/",
	"groq":        "https://api.groq.com/openai/v1",
	"openrouter":  "https://openrouter.ai/api/v1",
	"huggingface": "https://router.huggingface.co/v1",
}

func NewChain(order []string, settings map[string]ProviderSettings, timeout time.Duration) Fallback {
	chain := make(Fallback, 0, len(order))
	for _, name := range order {
		cfg, ok := settings[name]
		if !ok || cfg.APIKey == "" {
			continue
		}
		if name == "cloudflare" && cfg.AccountID == "" && cfg.BaseURL == "" {
			continue
		}
		if cfg.Model == "" {
			chain = append(chain, unavailable{name: name, err: fmt.Sprintf("LLM_%s_MODEL is not set", strings.ToUpper(name))})
			continue
		}
		baseURL := cfg.BaseURL
		if baseURL == "" && name == "cloudflare" {
			baseURL = fmt.Sprintf("https://api.cloudflare.com/client/v4/accounts/%s/ai/v1", cfg.AccountID)
		}
		if baseURL == "" {
			baseURL = providerBaseURLs[name]
		}
		chain = append(chain, NewOpenAI(OpenAIConfig{Name: name, BaseURL: baseURL, APIKey: cfg.APIKey, Model: cfg.Model, Timeout: timeout}))
	}
	return chain
}

type unavailable struct {
	name string
	err  string
}

func (u unavailable) Summarize(context.Context, string) (Summary, error) {
	return Summary{}, fmt.Errorf("%s: %s", u.name, u.err)
}

func (u unavailable) Generate(context.Context, string, string) (Generation, error) {
	return Generation{}, fmt.Errorf("%s: %s", u.name, u.err)
}
