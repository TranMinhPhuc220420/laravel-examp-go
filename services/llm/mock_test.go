package llm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestMockSummarizesDeterministically(t *testing.T) {
	got, err := NewMock(0).Summarize(t.Context(), "こんにちは")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := Summary{Text: "Mock summary of 5 characters.", Provider: "mock"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMockFailMarkerAlwaysFails(t *testing.T) {
	m := NewMock(0)

	for i := range 2 {
		_, err := m.Summarize(t.Context(), "a [mock:fail] b")
		if !errors.Is(err, ErrForcedFailure) {
			t.Fatalf("call %d: got err %v, want ErrForcedFailure", i+1, err)
		}
	}
}

func TestMockFlakyMarkerFailsOnceThenSucceeds(t *testing.T) {
	m := NewMock(0)

	if _, err := m.Summarize(t.Context(), "x [mock:flaky]"); !errors.Is(err, ErrForcedFailure) {
		t.Fatalf("first call: got err %v, want ErrForcedFailure", err)
	}

	got, err := m.Summarize(t.Context(), "x [mock:flaky]")
	if err != nil {
		t.Fatalf("second call: unexpected error: %v", err)
	}
	if got.Provider != "mock" {
		t.Fatalf("second call: got provider %q, want %q", got.Provider, "mock")
	}

	if _, err := m.Summarize(t.Context(), "y [mock:flaky]"); !errors.Is(err, ErrForcedFailure) {
		t.Fatalf("different flaky text: got err %v, want ErrForcedFailure", err)
	}
}

func TestMockStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := NewMock(time.Hour).Summarize(ctx, "hi")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got err %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Fatalf("Summarize took %v, expected prompt cancellation", elapsed)
	}
}

func TestMockIsSafeForConcurrentUse(t *testing.T) {
	m := NewMock(0)
	var wg sync.WaitGroup

	for i := range 20 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			text := fmt.Sprintf("chunk-%d [mock:flaky]", id)
			if _, err := m.Summarize(t.Context(), text); !errors.Is(err, ErrForcedFailure) {
				t.Errorf("goroutine %d first call: got %v, want ErrForcedFailure", id, err)
			}
			if _, err := m.Summarize(t.Context(), text); err != nil {
				t.Errorf("goroutine %d second call: unexpected error: %v", id, err)
			}
		}(i)
	}

	wg.Wait()
}
