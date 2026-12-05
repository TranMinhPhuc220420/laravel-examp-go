package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Document = factory.New(func(fake *factory.Faker) models.Document {
	return models.Document{
		Title:   fake.Sentence(),
		Content: fake.Paragraph(),
		Status:  models.StatusUploaded,
	}
}).For("user", User)
