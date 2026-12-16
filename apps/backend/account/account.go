// Package account is the person's own account: their name and language,
// and deleting it with everything in it.
package account

import (
	"context"
	"uuid"

	"go.laravel.com/db"

	"app/resumes"
	"app/services"
)

// Rename sets the name the dashboard and the extension greet the person by.
func Rename(ctx context.Context, userID uuid.UUID, name string) error {
	_, err := db.Exec(ctx, `update app.users set name = ?, updated_at = now() where id = ?`, name, userID)
	return err
}

// Locales are the languages our clients speak (the dashboard's
// resources/js/i18n and the extension's src/i18n/locales).
var Locales = []string{"en", "de", "es", "fr", "it", "nl", "pl", "pt"}

// SetLocale saves the language the person picked, so every device shows it.
func SetLocale(ctx context.Context, userID uuid.UUID, locale string) error {
	_, err := db.Exec(ctx, `update app.users set locale = ?, updated_at = now() where id = ?`, locale, userID)
	return err
}

// Delete deletes the account and, by cascade, everything the person owns:
// profile, page, CVs, answers, applications, consents, tokens. Their CV files
// go first (the rows that name them go with the account), so none is left
// behind; then, in one transaction, the dashboard sessions (public.sessions
// has no foreign key) and the account.
func Delete(ctx context.Context, userID uuid.UUID) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.SelectOne[uuid.UUID](ctx, "select id from app.users where id=? for update", userID); err != nil {
			return err
		}
		if err := services.From(ctx).Billing.DeleteCustomer(ctx, userID); err != nil {
			return err
		}
		if err := resumes.DeleteAllFiles(ctx, userID); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `delete from public.sessions where user_id = ?`, userID); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `delete from app.users where id = ?`, userID)
		return err
	})
}
