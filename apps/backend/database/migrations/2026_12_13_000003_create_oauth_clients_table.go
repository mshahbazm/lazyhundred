package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createOAuthClientsTable is the AI apps that registered (RFC 7591). The id
// is the app's client_id; a secret is kept only as its hash.
func createOAuthClientsTable(ctx context.Context) error {
	err := schema.Create(ctx, "app.oauth_clients", func(table *schema.Blueprint) {
		id(table)
		table.Text("name").Nullable()
		table.Text("uri").Nullable()
		table.Text("logo_uri").Nullable()
		table.Text("secret_hash").Nullable()
		table.Text("auth_method")
		// When a person first allowed the app: an app nobody allowed is swept.
		moment(table, "allowed_at").Nullable()
		timestamps(table)

		table.Index("created_at")
	})
	if err != nil {
		return err
	}
	return textArrays(ctx, "app.oauth_clients", "redirect_uris", "grant_types", "scopes")
}
