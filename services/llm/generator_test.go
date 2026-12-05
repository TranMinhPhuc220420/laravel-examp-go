package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"app/services/llm"
)

func TestOpenAIGeneratesFromTheSuppliedMessages(t *testing.T) {
	server := fakeProvider(t, http.StatusOK, reply(" grounded [1] "), func(r *http.Request, raw []byte) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer secret-key" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		var body struct {
			Model    string                           `json:"model"`
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
			return
		}
		if body.Model != "test-model" || len(body.Messages) != 2 || body.Messages[0].Role != "system" || body.Messages[0].Content != "system prompt" || body.Messages[1].Role != "user" || body.Messages[1].Content != "question and context" {
			t.Errorf("unexpected request body: %+v", body)
		}
	})
	got, err := newClient(server.URL).Generate(t.Context(), "system prompt", "question and context")
	if err != nil {
		t.Fatal(err)
	}
	if got != (llm.Generation{Text: "grounded [1]", Provider: "groq"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestGeneratorSanitizesErrorsAndFallsBackInOrder(t *testing.T) {
	first := fakeProvider(t, http.StatusTooManyRequests, `{"error":{"message":"secret source"}}`, nil)
	second := fakeProvider(t, http.StatusOK, reply("answer"), nil)
	chain := llm.NewChain([]string{"gemini", "groq"}, map[string]llm.ProviderSettings{
		"gemini": {APIKey: "key", Model: "m", BaseURL: first.URL},
		"groq":   {APIKey: "key", Model: "m", BaseURL: second.URL},
	}, time.Second)
	got, err := chain.Generate(t.Context(), "system", "user")
	if err != nil || got.Provider != "groq" || got.Text != "answer" {
		t.Fatalf("got %+v, %v", got, err)
	}

	failed := llm.NewOpenAI(llm.OpenAIConfig{Name: "safe", BaseURL: first.URL, APIKey: "key", Model: "m", Timeout: time.Second})
	_, err = failed.Generate(t.Context(), "system", "secret source")
	if err == nil || err.Error() != "safe: HTTP 429" {
		t.Fatalf("got %v", err)
	}
}

func TestGeneratorStopsOnCancellationAndMockCites(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false
	chain := llm.Fallback{generatorFunc(func(context.Context, string, string) (llm.Generation, error) {
		called = true
		return llm.Generation{}, errors.New("unexpected")
	})}
	if _, err := chain.Generate(ctx, "system", "user"); !errors.Is(err, context.Canceled) || called {
		t.Fatalf("got %v; called=%v", err, called)
	}

	got, err := llm.NewMock(0).Generate(t.Context(), "system", "user")
	if err != nil || got.Provider != "mock" || !strings.Contains(got.Text, "[1]") {
		t.Fatalf("got %+v, %v", got, err)
	}
}

type generatorFunc func(context.Context, string, string) (llm.Generation, error)

func (f generatorFunc) Generate(ctx context.Context, system, user string) (llm.Generation, error) {
	return f(ctx, system, user)
}

func (f generatorFunc) Summarize(context.Context, string) (llm.Summary, error) {
	return llm.Summary{}, nil
}
