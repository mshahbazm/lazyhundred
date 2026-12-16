package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createOAuthKeysTable is the Ed25519 keys AI apps' tokens are signed with.
// The id is the key id (kid); the public key is a JWK; the private key is
// encrypted with APP_KEY (crypt.Encrypted). The newest one signs.
func createOAuthKeysTable(ctx context.Context) error {
	return schema.Create(ctx, "app.oauth_keys", func(table *schema.Blueprint) {
		id(table)
		table.Text("public_key")
		table.Text("private_key")
		timestamps(table)
	})
}
