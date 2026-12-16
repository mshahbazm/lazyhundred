package users

import (
	"context"
	"strings"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// NormalizeEmail is the form every email address is stored and matched in.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// FindOrCreate returns the account of a proven email address (a code sent
// to it, or Google's word), creating it on first sign-in. One statement, so two sign-ins at once make one account.
func FindOrCreate(ctx context.Context, email, name, image string) (*models.User, error) {
	id, err := db.SelectOne[uuid.UUID](ctx, `
		insert into app.users (email, name, image)
		values (?, ?, nullif(?, ''))
		on conflict (email) do update set
			image = coalesce(app.users.image, excluded.image),
			name = case when app.users.name = '' then excluded.name else app.users.name end
		returning id`, NormalizeEmail(email), name, image)
	if err != nil {
		return nil, err
	}
	user, err := model.Find[models.User](ctx, id)
	return &user, err
}
