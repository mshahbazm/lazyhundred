package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// createConsentsTable is what each person agreed to (scope, the wording's
// version): granted at created_at, until withdrawn_at. At most one open
// grant per scope.
func createConsentsTable(ctx context.Context) error {
	err := schema.Create(ctx, "app.consents", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		table.Text("scope")
		table.Text("wording_version")
		moment(table, "withdrawn_at").Nullable()
		timestamps(table)

		table.Index("user_id", "scope")
	})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "create unique index app_consents_one_open_unique on app.consents (user_id, scope) where withdrawn_at is null")
	return err
}
