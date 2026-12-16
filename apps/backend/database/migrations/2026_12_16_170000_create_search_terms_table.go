package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSearchTermsTable(ctx context.Context) error {
	return schema.Create(ctx, "app.search_terms", func(table *schema.Blueprint) {
		table.Date("day")
		table.String("term").Length(200)
		table.BigInteger("searches")
		// Day first so the same index serves both increments and expiry.
		table.Primary("day", "term")
	})
}
