package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createOAuthRefreshTokensTable is AI apps' refresh tokens, kept as hashes.
// Each refresh spends one (revoked_at, rotated_at) and makes the next; a
// spent one used again ends the family. Access tokens are JWTs, never stored.
func createOAuthRefreshTokensTable(ctx context.Context) error {
	err := schema.Create(ctx, "app.oauth_refresh_tokens", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		belongsTo(table, "client_id", "app.oauth_clients").CascadeOnDelete()
		table.Text("token_hash").Unique()
		// When the person signed in for the consent this token came from.
		moment(table, "auth_time")
		moment(table, "expires_at").Index()
		moment(table, "revoked_at").Nullable()
		moment(table, "rotated_at").Nullable()
		timestamps(table)

		table.Index("user_id", "client_id")
		table.Index("client_id")
	})
	if err != nil {
		return err
	}
	return textArrays(ctx, "app.oauth_refresh_tokens", "scopes")
}
