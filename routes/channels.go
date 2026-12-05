package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
)

func Channels(channel *routing.Channels) {
	channel.Private("users.{user}.documents", ownDocuments)
}

func ownDocuments(r *web.Request, user *models.User) (bool, error) {
	id, err := r.PathInt("user")
	if err != nil {
		return false, err
	}

	return user.ID == id, nil
}
