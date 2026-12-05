package feature_test

import (
	"testing"

	"app/services"
	"app/tests"
)

func TestMockModeSearchesFollowUpsAsTyped(t *testing.T) {
	client := tests.New(t)
	questions := services.From(client.Context()).Questions

	// The mock generator returns a fixed sentence, which would replace every follow-up.
	if questions.Rewriter != nil {
		t.Error("mock mode must not rewrite questions")
	}
	if questions.MaxDistance != 0.45 {
		t.Errorf("MaxDistance = %v, want 0.45", questions.MaxDistance)
	}
}
