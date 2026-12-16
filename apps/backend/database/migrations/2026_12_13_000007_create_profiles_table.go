package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createProfilesTable is each person's profile: one document (data, the
// clients' Profile, saved whole with an optimistic version), plus the few
// columns the admin area lists, copied out on save.
func createProfilesTable(ctx context.Context) error {
	err := schema.Create(ctx, "app.profiles", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		table.JSONB("data")
		table.Integer("version").Default(1)
		table.Text("headline").Nullable()
		table.Text("country").Nullable()
		table.Text("city").Nullable()
		table.Float("years_experience").Nullable()
		table.Boolean("open_to_work").Default(true)
		timestamps(table)

		table.Unique("user_id")
	})
	if err != nil {
		return err
	}
	return textArrays(ctx, "app.profiles", "skills", "categories")
}
