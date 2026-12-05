package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestGuestsAreSentToLogin(t *testing.T) {
	tests.New(t).WithoutRedirects().Get("/dashboard").AssertRedirect("/login")
}

func TestAUserCanRegister(t *testing.T) {
	client := tests.New(t)

	client.Post("/register", url.Values{
		"name": {"Taylor"}, "email": {"Taylor@Example.com"},
		"password": {"secret-password"}, "password_confirmation": {"secret-password"},
	}).AssertRedirect("/dashboard").AssertAuthenticated()

	client.AssertDatabaseHas("users", db.Values{"email": "taylor@example.com"})
}

func TestRegistrationRejectsATakenEmail(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/register", url.Values{
		"name": {"Other"}, "email": {user.Email},
		"password": {"secret-password"}, "password_confirmation": {"secret-password"},
	}).AssertInvalid("email").AssertGuest()
}

func TestAUserCanLogInAndOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).
		AssertRedirect("/dashboard").
		AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).AssertRedirect("/").AssertGuest()
}

func TestAWrongPasswordIsRejectedAndThrottled(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	wrong := url.Values{"email": {user.Email}, "password": {"wrong"}}

	for range 5 {
		client.Post("/login", wrong).AssertInvalid("email").AssertGuest()
	}

	client.Post("/login", wrong).AssertInvalidMessage("email", "Too many login attempts")
}
