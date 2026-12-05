package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	FailMarker  = "[mock:fail]"
	FlakyMarker = "[mock:flaky]"
)

var ErrForcedFailure = errors.New("mock summarizer: forced failure")

// Mock simulates an LLM summarizer for local development and tests.
type Mock struct {
	Delay time.Duration

	// mu guards seen because run.Go invokes Summarize concurrently across goroutines.
	mu   sync.Mutex
	seen map[string]bool
}

func NewMock(delay time.Duration) *Mock {
	return &Mock{
		Delay: delay,
		seen:  make(map[string]bool),
	}
}

func (m *Mock) Summarize(ctx context.Context, text string) (Summary, error) {
	if m.Delay > 0 {
		timer := time.NewTimer(m.Delay)
		defer timer.Stop()

		// Return immediately if the step timeout or parent context cancels while waiting.
		select {
		case <-timer.C:
		case <-ctx.Done():
			return Summary{}, ctx.Err()
		}
	} else if err := ctx.Err(); err != nil {
		return Summary{}, err
	}

	if strings.Contains(text, FailMarker) {
		return Summary{}, ErrForcedFailure
	}

	if strings.Contains(text, FlakyMarker) && m.markFirstSeen(text) {
		return Summary{}, ErrForcedFailure
	}

	return Summary{
		Text:     fmt.Sprintf("Mock summary of %d characters.", utf8.RuneCountInString(text)),
		Provider: "mock",
	}, nil
}

func (m *Mock) Generate(ctx context.Context, system, user string) (Generation, error) {
	if err := ctx.Err(); err != nil {
		return Generation{}, err
	}
	return Generation{Text: "Mock answer based on the supplied context. [1]", Provider: "mock"}, nil
}

func (m *Mock) markFirstSeen(text string) bool {
	// Hash the input so the mock never retains document text in memory.
	sum := sha256.Sum256([]byte(text))
	key := hex.EncodeToString(sum[:])

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.seen == nil {
		m.seen = make(map[string]bool)
	}
	if m.seen[key] {
		return false
	}
	m.seen[key] = true
	return true
}
