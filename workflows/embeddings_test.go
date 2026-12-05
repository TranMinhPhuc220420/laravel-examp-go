package workflows

import (
	"math"
	"testing"

	"app/services/embeddings"
)

func TestValidateEmbeddingBatchRejectsPartialOrMalformedResults(t *testing.T) {
	valid := make([]float32, embeddings.Dimensions)
	for name, vectors := range map[string][][]float32{
		"partial batch":   {valid},
		"wrong dimension": {make([]float32, 2), valid},
		"infinite value":  {func() []float32 { v := make([]float32, embeddings.Dimensions); v[3] = float32(math.Inf(1)); return v }(), valid},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateEmbeddingBatch(vectors, 2); err == nil {
				t.Fatal("expected malformed embedding batch to fail")
			}
		})
	}
	if err := validateEmbeddingBatch([][]float32{valid, valid}, 2); err != nil {
		t.Fatalf("valid batch rejected: %v", err)
	}
}
