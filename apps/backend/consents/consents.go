// Package consents is the person's opt-ins, kept as a record: what they
// agreed to (which wording), when, and when they withdrew. The talent pool
// shares nothing without an open grant.
package consents

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/api"
	"app/models"
)

// Scopes are what a person can opt in to.
var Scopes = []string{"talent_pool"}

// Consent is one grant as clients see it (contracts/consents.ts).
type Consent struct {
	ID             uuid.UUID `json:"id"`
	Scope          string    `json:"scope"`
	WordingVersion string    `json:"wordingVersion"`
	GrantedAt      time.Time `json:"grantedAt"`
	// WithdrawnAt is nil while the consent is in force.
	WithdrawnAt *time.Time `json:"withdrawnAt"`
}

func from(r models.Consent) Consent {
	return Consent{ID: r.ID, Scope: r.Scope, WordingVersion: r.WordingVersion, GrantedAt: r.CreatedAt, WithdrawnAt: r.WithdrawnAt}
}

// List is every grant, newest first, withdrawn ones too: it's their history.
func List(ctx context.Context, userID uuid.UUID) ([]Consent, error) {
	rows, err := db.Select[models.Consent](ctx,
		"select * from app.consents where user_id = ? order by created_at desc, id desc", userID)
	if err != nil {
		return nil, err
	}
	out := make([]Consent, 0, len(rows))
	for _, r := range rows {
		out = append(out, from(r))
	}
	return out, nil
}

// Grant opens a grant. Already in force with the same wording: that grant,
// unchanged (created false). A different wording withdraws the old grant and
// opens a new one, so the history shows exactly what was agreed to.
func Grant(ctx context.Context, userID uuid.UUID, scope, wording string) (consent Consent, created bool, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		// One open grant per scope: this person's grants for it go one at a time.
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended(?, 0))", "consent:"+userID.String()+":"+scope); err != nil {
			return err
		}
		open, err := db.Select[models.Consent](ctx,
			"select * from app.consents where user_id = ? and scope = ? and withdrawn_at is null", userID, scope)
		if err != nil {
			return err
		}
		if len(open) > 0 && open[0].WordingVersion == wording {
			consent = from(open[0])
			return nil
		}
		if len(open) > 0 {
			if _, err := db.Exec(ctx, "update app.consents set withdrawn_at = now(), updated_at = now() where id = ?", open[0].ID); err != nil {
				return err
			}
		}
		rows, err := db.Select[models.Consent](ctx,
			"insert into app.consents (user_id, scope, wording_version) values (?, ?, ?) returning *", userID, scope, wording)
		if err != nil {
			return err
		}
		consent, created = from(rows[0]), true
		return nil
	})
	return consent, created, err
}

// Withdraw ends the open grant for a scope; NOT_FOUND when none is in force.
func Withdraw(ctx context.Context, userID uuid.UUID, scope string) (Consent, error) {
	rows, err := db.Select[models.Consent](ctx, `
		update app.consents set withdrawn_at = now(), updated_at = now()
		where user_id = ? and scope = ? and withdrawn_at is null
		returning *`, userID, scope)
	if err != nil {
		return Consent{}, err
	}
	if len(rows) == 0 {
		return Consent{}, api.Fail(api.NotFound, "No consent in force for that scope")
	}
	return from(rows[0]), nil
}
