package oauth

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/db"
)

// ConnectedApp is an app the person allowed (the contract's ConnectedApp).
type ConnectedApp struct {
	ClientID    string     `json:"clientId" db:"client_id"`
	Name        *string    `json:"name" db:"name"`
	URI         *string    `json:"uri" db:"uri"`
	Icon        *string    `json:"icon" db:"icon"`
	ConnectedAt time.Time  `json:"connectedAt" db:"connected_at"`
	LastUsedAt  *time.Time `json:"lastUsedAt" db:"last_used_at"`
}

// ConnectedApps lists every app the person allowed, most recently allowed first.
func ConnectedApps(ctx context.Context, userID uuid.UUID) ([]ConnectedApp, error) {
	apps, err := db.Select[ConnectedApp](ctx, `
		select o.client_id::text as client_id, nullif(btrim(c.name), '') as name, c.uri, c.logo_uri as icon,
			o.updated_at as connected_at, o.last_used_at
		from app.oauth_consents o
		join app.oauth_clients c on c.id = o.client_id
		where o.user_id = ?
		order by o.created_at desc`, userID)
	if apps == nil {
		apps = []ConnectedApp{}
	}
	return apps, err
}

// Disconnect ends an app's access at once: its consent and the person's
// refresh tokens for it go in one transaction (access tokens stop working
// with the consent: Agent needs it). False when the person never allowed it.
func Disconnect(ctx context.Context, userID uuid.UUID, clientID string) (bool, error) {
	id, err := uuid.Parse(clientID)
	if err != nil {
		return false, nil
	}
	found := false
	err = db.Transaction(ctx, func(ctx context.Context) error {
		res, err := db.Exec(ctx, `delete from app.oauth_consents where user_id = ? and client_id = ?`, userID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		found = true
		// The app keeps its client id and may connect again: the sweep must keep it.
		if _, err := db.Exec(ctx, `update app.oauth_clients set allowed_at = now() where id = ? and allowed_at is null`, id); err != nil {
			return err
		}
		_, err = db.Exec(ctx, `delete from app.oauth_refresh_tokens where user_id = ? and client_id = ?`, userID, id)
		return err
	})
	return found, err
}
