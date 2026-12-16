package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createSessionsTable is the session driver's table (session.CreateTable),
// with a uuid user_id: our users' ids are UUIDs. It lives in public, apart
// from app.sessions (Better Auth's, kept until the cut-over).
func createSessionsTable(ctx context.Context) error {
	return schema.Create(ctx, "sessions", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.UUID("user_id").Nullable().Index()
		table.String("ip_address").Length(45).Nullable()
		table.Text("user_agent").Nullable()
		table.LongText("payload")
		table.Timestamp("last_activity").Index()
	})
}
