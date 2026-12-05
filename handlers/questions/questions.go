package questions

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

type askForm struct {
	Question string `json:"question"`
}

func (f *askForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Question, rule.Required, rule.Max(1000)))
}

func Index(*web.Request) *web.Response {
	return inertia.Render("Questions/Index", inertia.Props{})
}

func Ask(r *web.Request) *web.Response {
	form, err := r.Validate[askForm]()
	if err != nil {
		return web.Fail(err)
	}
	answer, err := services.From(r).Questions.Answer(r, models.CurrentUser(r).ID, form.Question)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(answer)
}
