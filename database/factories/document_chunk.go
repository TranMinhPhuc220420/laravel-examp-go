package factories

import (
	"strings"

	"go.laravel.com/factory"

	"app/models"
)

var DocumentChunk = factory.New(func(fake *factory.Faker) models.DocumentChunk {
	return models.DocumentChunk{
		ChunkIndex:     0,
		Content:        fake.Paragraph(),
		Embedding:      zeroEmbedding(),
		EmbeddingModel: "gemini-embedding-001",
	}
}).For("document", Document)

func zeroEmbedding() string {
	return "[" + strings.TrimSuffix(strings.Repeat("0,", 768), ",") + "]"
}
