package embeddings

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
)

type Mock struct{}

func NewMock() *Mock { return &Mock{} }

func (m *Mock) Embed(ctx context.Context, texts []string, _ Task) ([][]float32, error) {
	vectors := make([][]float32, len(texts))
	for i, text := range texts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		hash := sha256.Sum256([]byte(text))
		vector := make([]float32, Dimensions)
		for j := 0; j < len(hash); j += 4 {
			vector[j/4] = float32(int32(binary.BigEndian.Uint32(hash[j:j+4]))) / 2147483648
		}
		vectors[i] = vector
	}
	return vectors, nil
}
