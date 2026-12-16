package commands

import (
	"context"
	"errors"
	"strconv"
	"uuid"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/admin"
	"app/datakeys"
)

// DataKey makes, revokes and lists buyers' data API keys:
// `data:key create <name>`, `data:key revoke <id>`, `data:key list`.
// The key is printed once at creation; only its hash is stored.
type DataKey struct{}

func (*DataKey) Name() string { return "data:key" }
func (*DataKey) Description() string {
	return "Make, revoke or list data API keys (create <name> | revoke <id> | list)"
}
func (*DataKey) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "action", Description: "create, revoke or list", Required: true},
		{Name: "value", Description: "The buyer's name (create) or the key's id (revoke)"},
	}
}

func (*DataKey) Run(ctx context.Context, c *console.Console) error {
	value := ""
	if len(c.Args) > 1 {
		value = c.Args[1]
	}
	switch c.Args[0] {
	case "create":
		if value == "" {
			return errors.New("name the buyer: data:key create <name>")
		}
		made, err := datakeys.Create(ctx, value)
		if err != nil {
			return err
		}
		c.Successf("Key for %s (id %s). Shown once, keep it safe:", value, made.ID)
		c.Line(made.Key)
		return nil
	case "revoke":
		id, err := uuid.Parse(value)
		if err != nil {
			return errors.New("give the key's id: data:key revoke <id>")
		}
		err = admin.RevokeKey(ctx, nil, id)
		if errors.Is(err, admin.ErrNoLiveKey) {
			return errors.New("no live key with that id")
		}
		if err != nil {
			return err
		}
		c.Success("Revoked.")
		return nil
	case "list":
		keys, err := datakeys.List(ctx)
		if err != nil {
			return err
		}
		rows := make([][]string, len(keys))
		for i, k := range keys {
			state := "live"
			if k.RevokedAt != nil {
				state = "revoked"
			}
			rows[i] = []string{k.ID.String(), k.Name, k.KeyPrefix + "…", state,
				strconv.FormatInt(k.Requests30d, 10), strconv.FormatInt(k.Rows30d, 10)}
		}
		c.Table([]string{"Id", "Buyer", "Key", "State", "Requests 30d", "Rows 30d"}, rows)
		return nil
	}
	return errors.New("use create <name>, revoke <id> or list")
}
