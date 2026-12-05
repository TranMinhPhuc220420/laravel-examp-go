package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Conversation = factory.New(func(fake *factory.Faker) models.Conversation {
	return models.Conversation{Title: fake.Sentence()}
}).For("user", User)
