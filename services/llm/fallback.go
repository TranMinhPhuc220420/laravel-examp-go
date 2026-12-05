package llm

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

type Fallback []Summarizer

func (f Fallback) Summarize(ctx context.Context, text string) (Summary, error) {
	if len(f) == 0 {
		return Summary{}, fmt.Errorf("no LLM provider is configured")
	}

	failures := make([]string, 0, len(f))
	for _, provider := range f {
		if err := ctx.Err(); err != nil {
			return Summary{}, err
		}
		summary, err := provider.Summarize(ctx, text)
		if err == nil {
			return summary, nil
		}
		slog.WarnContext(ctx, "llm provider failed", "error", err)
		failures = append(failures, err.Error())
	}
	return Summary{}, fmt.Errorf("all LLM providers failed: %s", strings.Join(failures, "; "))
}

func (f Fallback) Generate(ctx context.Context, system, user string) (Generation, error) {
	if len(f) == 0 {
		return Generation{}, fmt.Errorf("no LLM provider is configured")
	}
	failures := make([]string, 0, len(f))
	for _, provider := range f {
		if err := ctx.Err(); err != nil {
			return Generation{}, err
		}
		generator, ok := provider.(Generator)
		if !ok {
			failures = append(failures, "provider does not support text generation")
			continue
		}
		result, err := generator.Generate(ctx, system, user)
		if err == nil {
			return result, nil
		}
		slog.WarnContext(ctx, "llm provider failed", "error", err)
		failures = append(failures, err.Error())
	}
	return Generation{}, fmt.Errorf("all LLM providers failed: %s", strings.Join(failures, "; "))
}
