package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAdminLogEntriesTable is every write staff made in the admin area or
// by command (actor null): what changed, on what, from what to what.
func createAdminLogEntriesTable(ctx context.Context) error {
	return schema.Create(ctx, "app.admin_log_entries", func(table *schema.Blueprint) {
		id(table)
		mayBelongTo(table, "actor_id", "app.users").NullOnDelete()
		table.Text("action")
		table.Text("target_kind")
		table.UUID("target_id")
		table.Text("target_label")
		table.Text("before").Nullable()
		table.Text("after").Nullable()
		createdAt(table)

		table.Index("created_at", "id")
		table.Index("target_id", "created_at")
	})
}
