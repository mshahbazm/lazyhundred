package plans

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// Status reports the effective plan. Manual grants have no recurring price.
type Status struct {
	InForce
	Limits     Limits `json:"limits"`
	PriceCents int    `json:"priceCents,omitempty"`
}

func (d Dates) Status(now time.Time) Status {
	active := d.At(now)
	status := Status{InForce: active, Limits: All[active.Plan]}
	if active.Interval != "" {
		status.PriceCents = Subscriptions[d.Plan].Cents
	}
	return status
}

func StatusOf(ctx context.Context, userID uuid.UUID) (Status, error) {
	u, err := db.SelectOne[struct {
		Plan      Plan       `db:"plan"`
		ExpiresAt *time.Time `db:"plan_expires_at"`
	}](ctx, "select plan, plan_expires_at from app.users where id = ?", userID)
	if err != nil {
		return Status{}, err
	}
	return Dates{Plan: u.Plan, ExpiresAt: u.ExpiresAt}.Status(date.Now(ctx)), nil
}

// Set grants manual access. Only verified billing events set subscription codes.
func Set(ctx context.Context, userID uuid.UUID, plan Plan, days int) (*time.Time, error) {
	if !IsPlan(string(plan)) {
		return nil, fmt.Errorf("invalid plan %q", plan)
	}
	now := date.Now(ctx)
	var expires *time.Time
	if days > 0 {
		expires = new(now.Add(time.Duration(days) * 24 * time.Hour))
	}
	_, err := db.Exec(ctx, `update app.users set plan = ?, plan_started_at = ?, plan_expires_at = ?, updated_at = now()
 where id = ?`, plan, now, expires, userID)
	return expires, err
}
