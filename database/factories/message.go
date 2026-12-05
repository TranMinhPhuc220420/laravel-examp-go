package factories

import (
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
	"app/services/rag"
)

var Message = factory.New(func(fake *factory.Faker) models.Message {
	return models.Message{
		Role:    models.RoleUser,
		Content: fake.Sentence(),
		Sources: db.JSON[[]rag.Citation]{V: []rag.Citation{}},
	}
}).For("conversation", Conversation)
