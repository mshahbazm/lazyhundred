package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAPITokensTable is the extension's bearer tokens: only each token's
// SHA-256 is kept (the token is shown once, at sign-in).
func createAPITokensTable(ctx context.Context) error {
	return schema.Create(ctx, "app.api_tokens", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		table.Text("name")
		table.Text("token_hash").Unique()
		moment(table, "last_used_at").Nullable()
		moment(table, "expires_at").Index()
		timestamps(table)

		table.Index("user_id")
	})
}
