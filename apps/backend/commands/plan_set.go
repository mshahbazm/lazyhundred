package commands

import (
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/admin"
	"app/plans"
)

// PlanSet puts a person on a plan by hand:
// plan:set <email> <plan> [--days N]. The plan starts now; with --days it
// ends after N days, otherwise it is open-ended.
type PlanSet struct {
	days int
}

func (*PlanSet) Name() string { return "plan:set" }
func (*PlanSet) Description() string {
	return "Set manual access (free, pro or ultra) for an account without a Stripe subscription"
}

func (p *PlanSet) Flags(flags *flag.FlagSet) {
	flags.IntVar(&p.days, "days", 0, "End paid access after this many `days`; open-ended otherwise")
}

func (*PlanSet) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "email", Description: "The account's email address", Required: true},
		{Name: "plan", Description: "free, pro or ultra", Required: true},
	}
}

func (p *PlanSet) Run(ctx context.Context, c *console.Console) error {
	email, name := c.Args[0], c.Args[1]
	if !plans.IsPlan(name) {
		return fmt.Errorf("no plan %q: use one of %v", name, plans.IDs)
	}
	if name == string(plans.Free) && p.days != 0 {
		return fmt.Errorf("--days applies only to pro or ultra")
	}
	if p.days < 0 || p.days > 3650 {
		return fmt.Errorf("--days needs a whole number of days, between 1 and 3650")
	}
	id, err := admin.UserIDByEmail(ctx, email)
	if db.IsNotFound(err) {
		return fmt.Errorf("no account with the email %s", email)
	}
	if err != nil {
		return err
	}
	if err := admin.SetPlan(ctx, nil, id, plans.Plan(name), p.days); err != nil {
		return err
	}
	status, err := plans.StatusOf(ctx, id)
	if err != nil {
		return err
	}
	out, err := json.Marshal(status, json.Deterministic(true))
	if err != nil {
		return err
	}
	c.Line(string(out))
	return nil
}
