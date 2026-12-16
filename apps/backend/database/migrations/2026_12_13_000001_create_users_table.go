package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createUsersTable is the people. Nobody has a password: everyone signs in with
// Google or LinkedIn, so an address on an account is always proven.
// provider + provider_id link that account (social login's columns).
func createUsersTable(ctx context.Context) error {
	return schema.Create(ctx, "app.users", func(table *schema.Blueprint) {
		id(table)
		table.Text("name").Default("")
		table.Text("email").Unique()
		table.Text("image").Nullable()
		table.Text("provider").Nullable()
		table.Text("provider_id").Nullable()
		table.Text("locale").Nullable()
		table.JSONB("settings").Default("{}")
		table.Text("role").Default("user")
		table.Text("plan").Default("free")
		moment(table, "plan_started_at").UseCurrent()
		moment(table, "plan_expires_at").Nullable()
		moment(table, "last_seen_at").Nullable()
		timestamps(table)

		table.Unique("provider", "provider_id")
		// The admin area's people list, newest first.
		table.Index("created_at", "id")
	})
}
