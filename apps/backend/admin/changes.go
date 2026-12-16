package admin

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/billing"
	"app/cursor"
	"app/datakeys"
	"app/models"
	"app/pg"
	"app/plans"
)

// What the admin log records.
const (
	GrantAdmin    = "grant_admin"
	RevokeAdmin   = "revoke_admin"
	SetPlanAction = "set_plan"
	RevokeDataKey = "revoke_data_key"
)

// ErrOwnRole: nobody takes their own admin role away in the admin area, so
// it always keeps an admin (another admin, or `admin:revoke`, does).
var ErrOwnRole = errors.New("you can't remove your own admin role")

// ErrNoLiveKey: the key is unknown or already revoked.
var ErrNoLiveKey = errors.New("no such live key")

// entry is one admin_log_entries row; Actor nil = the command line.
type entry struct {
	Actor      *uuid.UUID
	Action     string
	TargetKind string
	TargetID   uuid.UUID
	Label      string
	Before     string
	After      string
}

// log writes an entry, in the transaction ctx is in.
func log(ctx context.Context, e entry) error {
	_, err := db.Exec(ctx, `
		insert into app.admin_log_entries (actor_id, action, target_kind, target_id, target_label, before, after)
		values (?, ?, ?, ?, ?, ?, ?)`, e.Actor, e.Action, e.TargetKind, e.TargetID, e.Label, e.Before, e.After)
	return err
}

// SetRole makes someone an admin or takes it away (actor nil: the command
// line). No change, no log entry.
func SetRole(ctx context.Context, actor *uuid.UUID, userID uuid.UUID, role models.Role) error {
	if actor != nil && *actor == userID && role != models.RoleAdmin {
		return ErrOwnRole
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		type row struct {
			Email string      `db:"email"`
			Role  models.Role `db:"role"`
		}
		user, err := db.SelectOne[row](ctx, "select email, role from app.users where id = ? for update", userID)
		if err != nil {
			return err
		}
		if user.Role == role {
			return nil
		}
		if _, err := db.Exec(ctx, "update app.users set role = ? where id = ?", role, userID); err != nil {
			return err
		}
		action := RevokeAdmin
		if role == models.RoleAdmin {
			action = GrantAdmin
		}
		return log(ctx, entry{actor, action, "user", userID, user.Email, string(user.Role), string(role)})
	})
}

// UserIDByEmail is the account for an email (the command line's way in).
func UserIDByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	return db.SelectOne[uuid.UUID](ctx, "select id from app.users where email = ?", strings.ToLower(strings.TrimSpace(email)))
}

// ErrSubscribed prevents a manual grant from replacing paid Stripe access.
var ErrSubscribed = errors.New("manage this subscription in Stripe")

// SetPlan changes manual access only. It never starts or cancels billing.
func SetPlan(ctx context.Context, actor *uuid.UUID, userID uuid.UUID, plan plans.Plan, days int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		type row struct {
			Email         string     `db:"email"`
			Plan          plans.Plan `db:"plan"`
			PlanExpiresAt *time.Time `db:"plan_expires_at"`
		}
		user, err := db.SelectOne[row](ctx, "select email, plan, plan_expires_at from app.users where id = ? for update", userID)
		if err != nil {
			return err
		}
		// Stripe reconciliation takes the same user lock.
		subscribed, err := billing.HasSubscription(ctx, userID)
		if err != nil {
			return err
		}
		if subscribed {
			return ErrSubscribed
		}
		if plan == plans.Free {
			days = 0
			if user.Plan == plans.Free && user.PlanExpiresAt == nil {
				return nil
			}
		} else if plan == user.Plan && days == 0 && user.PlanExpiresAt == nil {
			return nil
		}
		expires, err := plans.Set(ctx, userID, plan, days)
		if err != nil {
			return err
		}
		return log(ctx, entry{actor, SetPlanAction, "user", userID, user.Email, planText(user.Plan, user.PlanExpiresAt), planText(plan, expires)})
	})
}

// Retain the historical expiration date in the activity log.
func planText(plan plans.Plan, expires *time.Time) string {
	if expires == nil {
		return string(plan)
	}
	return string(plan) + " until " + expires.UTC().Format(time.DateOnly)
}

// RevokeKey revokes a buyer's key at once, logged (actor nil: the command line).
func RevokeKey(ctx context.Context, actor *uuid.UUID, keyID uuid.UUID) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		type row struct {
			Name   string `db:"name"`
			Prefix string `db:"key_prefix"`
		}
		key, err := db.SelectOne[row](ctx, "select name, key_prefix from app.data_keys where id = ?", keyID)
		if db.IsNotFound(err) {
			return ErrNoLiveKey
		}
		if err != nil {
			return err
		}
		revoked, err := datakeys.Revoke(ctx, keyID)
		if err != nil {
			return err
		}
		if !revoked {
			return ErrNoLiveKey
		}
		return log(ctx, entry{actor, RevokeDataKey, "data_key", keyID, key.Name + " (" + key.Prefix + "…)", "live", "revoked"})
	})
}

// DataKey is a buyer's key with its use per UTC day over the last 30.
type DataKey struct {
	datakeys.Key
	Usage []KeyDay `json:"usage"`
}

type KeyDay struct {
	KeyID    uuid.UUID `db:"key_id" json:"-"`
	Day      string    `db:"day" json:"day"`
	Requests int64     `db:"requests" json:"requests"`
	Rows     int64     `db:"rows" json:"rows"`
}

// DataKeys is every key, newest first, with its last 30 days' use.
func DataKeys(ctx context.Context) ([]DataKey, error) {
	keys, err := datakeys.List(ctx)
	if err != nil {
		return nil, err
	}
	days, err := db.Select[KeyDay](ctx, `
		select key_id, day::text, requests::bigint, rows::bigint from app.data_key_usage
		where day >= (now() at time zone 'utc')::date - 29 order by day`)
	if err != nil {
		return nil, err
	}
	out := make([]DataKey, len(keys))
	for i, k := range keys {
		out[i] = DataKey{Key: k, Usage: []KeyDay{}}
		for _, d := range days {
			if d.KeyID == k.ID {
				out[i].Usage = append(out[i].Usage, d)
			}
		}
	}
	return out, nil
}

// LogEntry is one change in the admin log.
type LogEntry struct {
	ID         uuid.UUID  `db:"id" json:"id"`
	Action     string     `db:"action" json:"action"`
	ActorID    *uuid.UUID `db:"actor_id" json:"-"`
	ActorEmail *string    `db:"actor_email" json:"-"`
	Actor      *struct {
		ID    uuid.UUID `json:"id"`
		Email string    `json:"email"`
	} `db:"-" json:"actor"`
	TargetKind  string    `db:"target_kind" json:"-"`
	TargetID    uuid.UUID `db:"target_id" json:"-"`
	TargetLabel string    `db:"target_label" json:"-"`
	Target      struct {
		Kind  string    `json:"kind"`
		ID    uuid.UUID `json:"id"`
		Label string    `json:"label"`
	} `db:"-" json:"target"`
	Before    *string   `db:"before" json:"before"`
	After     *string   `db:"after" json:"after"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
}

// Log is a page of changes, newest first; target narrows it to one person or key.
func Log(ctx context.Context, target *uuid.UUID, cursorText string) (Page[LogEntry], error) {
	after := cursor.DecodeOrFirst(&cursorText)
	var w pg.Where
	if target != nil {
		w.Add("l.target_id = ?", *target)
	}
	if after != nil {
		w.Add("(l.created_at, l.id) < (?, ?)", after.At, after.ID)
	}
	rows, err := db.Select[LogEntry](ctx, `
		select l.id, l.action, l.actor_id, a.email as actor_email, l.target_kind, l.target_id, l.target_label,
		  l.before, l.after, l.created_at
		from app.admin_log_entries l left join app.users a on a.id = l.actor_id
		where `+w.SQL()+` order by l.created_at desc, l.id desc limit ?`, append(w.Args(), pageSize+1)...)
	if err != nil {
		return Page[LogEntry]{}, err
	}
	rows, next := cursor.Trim(rows, pageSize, func(r LogEntry) cursor.Key { return cursor.Key{At: r.CreatedAt, ID: r.ID} })
	for i, r := range rows {
		if r.ActorID != nil {
			rows[i].Actor = &struct {
				ID    uuid.UUID `json:"id"`
				Email string    `json:"email"`
			}{*r.ActorID, deref(r.ActorEmail)}
		}
		rows[i].Target.Kind, rows[i].Target.ID, rows[i].Target.Label = r.TargetKind, r.TargetID, r.TargetLabel
	}
	return pageOf(cursorText, rows, next), nil
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
