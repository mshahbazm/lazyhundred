package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// linkJobReportsToUsers points the kept job reports at the new people table
// again: a report outlives its reporter (user_id null).
func linkJobReportsToUsers(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	return schema.Alter(ctx, "app.job_reports", func(table *schema.Blueprint) {
		table.Foreign("user_id").References("app.users").NullOnDelete()
	})
}
