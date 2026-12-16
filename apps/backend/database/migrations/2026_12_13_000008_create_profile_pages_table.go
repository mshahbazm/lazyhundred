package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createProfilePagesTable is each person's public profile page: its handle,
// whether it is published, and which parts it shows.
func createProfilePagesTable(ctx context.Context) error {
	return schema.Create(ctx, "app.profile_pages", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		table.Text("handle").Unique()
		table.Boolean("published").Default(false)
		table.JSONB("show").Default("{}")
		table.Text("template").Nullable()
		moment(table, "published_at").Nullable()
		timestamps(table)

		table.Unique("user_id")
		table.Check("profile_pages_handle_format", `handle ~ '^[a-z0-9]+(-[a-z0-9]+)*$' and length(handle) between 3 and 40`)
	})
}
