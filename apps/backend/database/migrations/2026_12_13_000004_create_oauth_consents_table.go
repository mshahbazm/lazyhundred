package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createOAuthConsentsTable is each person's Allow for an AI app: one row per
// person and app. Its created_at bounds which tokens still work (a token
// older than the consent came under one Disconnect deleted).
func createOAuthConsentsTable(ctx context.Context) error {
	err := schema.Create(ctx, "app.oauth_consents", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		belongsTo(table, "client_id", "app.oauth_clients").CascadeOnDelete()
		moment(table, "last_used_at").Nullable()
		timestamps(table)

		table.Unique("user_id", "client_id")
		table.Index("client_id")
	})
	if err != nil {
		return err
	}
	return textArrays(ctx, "app.oauth_consents", "scopes")
}
