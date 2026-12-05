package llm

import "context"

// Summary holds the generated summary text and the provider that produced it.
type Summary struct {
	Text     string `json:"text"`
	Provider string `json:"provider"`
}

// Summarizer generates a summary for a piece of text.
// Workflows depend on this interface rather than a concrete client so real LLM
// providers can be swapped in later without changing workflow code.
type Summarizer interface {
	Summarize(ctx context.Context, text string) (Summary, error)
}
