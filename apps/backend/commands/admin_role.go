package commands

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/admin"
	"app/models"
)

// AdminGrant lets someone into the admin area (`admin:grant <email>`); the
// way to make the first admin. Logged, with no actor (the command line).
type AdminGrant struct{}

func (*AdminGrant) Name() string        { return "admin:grant" }
func (*AdminGrant) Description() string { return "Let a person open the admin area" }
func (*AdminGrant) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "email", Description: "Their sign-in email", Required: true}}
}
func (*AdminGrant) Run(ctx context.Context, c *console.Console) error {
	return setRole(ctx, c, c.Args[0], models.RoleAdmin)
}

// AdminRevoke takes the admin area away (`admin:revoke <email>`), even from
// the last admin.
type AdminRevoke struct{}

func (*AdminRevoke) Name() string        { return "admin:revoke" }
func (*AdminRevoke) Description() string { return "Take the admin area away from a person" }
func (*AdminRevoke) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "email", Description: "Their sign-in email", Required: true}}
}
func (*AdminRevoke) Run(ctx context.Context, c *console.Console) error {
	return setRole(ctx, c, c.Args[0], models.RoleUser)
}

func setRole(ctx context.Context, c *console.Console, email string, role models.Role) error {
	id, err := admin.UserIDByEmail(ctx, email)
	if db.IsNotFound(err) {
		return fmt.Errorf("no account for %s: they sign in once first", email)
	}
	if err != nil {
		return err
	}
	if err := admin.SetRole(ctx, nil, id, role); err != nil {
		return err
	}
	c.Successf("%s is now %s.", email, role)
	return nil
}
