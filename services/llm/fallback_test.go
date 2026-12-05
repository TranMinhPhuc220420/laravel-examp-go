package llm_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"app/services/llm"
)

func TestFallbackUsesTheNextSuccessfulProvider(t *testing.T) {
	firstCalls, nextCalls := 0, 0
	first := fakeProvider(t, http.StatusTooManyRequests, `{}`, func(*http.Request, []byte) { firstCalls++ })
	next := fakeProvider(t, http.StatusOK, reply("from next"), func(*http.Request, []byte) { nextCalls++ })
	chain := llm.NewChain([]string{"gemini", "groq"}, map[string]llm.ProviderSettings{
		"gemini": {APIKey: "k", Model: "m", BaseURL: first.URL},
		"groq":   {APIKey: "k", Model: "m", BaseURL: next.URL},
	}, time.Second)
	got, err := chain.Summarize(t.Context(), "text")
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "groq" || firstCalls != 1 || nextCalls != 1 {
		t.Fatalf("got %+v; calls %d, %d", got, firstCalls, nextCalls)
	}
}

func TestFallbackReportsEmptyChainAndStopsOnCancellation(t *testing.T) {
	if _, err := (llm.Fallback{}).Summarize(t.Context(), "text"); err == nil || err.Error() != "no LLM provider is configured" {
		t.Fatalf("got %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false
	chain := llm.Fallback{summarizerFunc(func(context.Context, string) (llm.Summary, error) {
		called = true
		return llm.Summary{}, errors.New("unexpected")
	})}
	_, err := chain.Summarize(ctx, "text")
	if !errors.Is(err, context.Canceled) || called {
		t.Fatalf("got %v, called=%v", err, called)
	}
}

type summarizerFunc func(context.Context, string) (llm.Summary, error)

func (f summarizerFunc) Summarize(ctx context.Context, text string) (llm.Summary, error) {
	return f(ctx, text)
}
