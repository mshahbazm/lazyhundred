package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createApplicationEventsTable is each status an application moved to, when.
func createApplicationEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "app.application_events", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "application_id", "app.applications").CascadeOnDelete()
		table.Text("status")
		table.Text("note").Nullable()
		createdAt(table)

		table.Index("application_id", "created_at")
	})
}
