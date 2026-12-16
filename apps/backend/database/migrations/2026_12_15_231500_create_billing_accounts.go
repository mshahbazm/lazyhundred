package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createBillingAccounts(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	return schema.Create(ctx, "app.billing_accounts", func(t *schema.Blueprint) {
		belongsTo(t, "user_id", "app.users").CascadeOnDelete()
		t.Unique("user_id")
		t.Text("customer_id").Unique()
		t.Text("subscription_id").Nullable()
		createdAt(t)
	})
}
