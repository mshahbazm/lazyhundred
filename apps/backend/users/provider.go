package users

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

// Provider is how the framework's auth finds people (laravel.Options.Users).
// Nobody has a password or a "remember me" token: sign-in is by Google
// or LinkedIn, and a session lasts SESSION_LIFETIME. So the two writes the
// framework makes for those are no-ops (signing out still ends the session).
type Provider struct {
	auth.ModelUsers[models.User]
}

func (Provider) UpdatePassword(context.Context, *models.User, string) error { return nil }

func (Provider) UpdateRememberToken(context.Context, *models.User, string) error { return nil }
