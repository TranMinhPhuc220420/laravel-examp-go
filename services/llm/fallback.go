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
