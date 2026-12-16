// Package apitokens signs the extension in: a bearer token per signed-in
// extension, sent as `Authorization: Bearer <token>`. Only the token's SHA-256
// is stored. A token lasts 30 days and is extended (at most daily) while it is
// used.
package apitokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/agents"
	"app/models"
	"app/oauth"
	"app/users"
)

const (
	// Lifetime is how long a token works after it was issued or last extended.
	Lifetime = 30 * 24 * time.Hour
	// extendEvery is how often a token in use is extended.
	extendEvery = 24 * time.Hour
	// prefix marks our tokens (secret scanners can recognise them).
	prefix = "lht_"
)

// Issue makes a new token for the user and returns it. It is shown once: only
// its hash is kept.
func Issue(ctx context.Context, user *models.User, name string) (string, error) {
	token := prefix + rand.Text()
	row := models.APIToken{
		UserID:    user.ID,
		TokenHash: hash(token),
		Name:      name,
		ExpiresAt: date.Now(ctx).Add(Lifetime),
	}
	if err := model.Create(ctx, &row); err != nil {
		return "", err
	}
	return token, nil
}

// Revoke deletes the token the request was signed in with, if any.
func Revoke(r *web.Request) error {
	token := r.BearerToken()
	if token == "" {
		return nil
	}
	_, err := model.Query[models.APIToken]().Where("token_hash", "=", hash(token)).Delete(r)
	return err
}

// User is the request guard for the bearer routes (auth.Via): the user whose
// live token the request carries, or nil. An AI app's token (a JWT) was
// checked by agents.Scope already: its person, if it passed.
func User(r *web.Request) (*models.User, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, nil
	}
	if oauth.LooksLikeJWT(token) {
		return agents.User(r), nil
	}
	row, err := liveToken(r, token)
	if err != nil || row == nil {
		return nil, err
	}
	return row.User, nil
}

func liveToken(r *web.Request, token string) (*models.APIToken, error) {
	now := date.Now(r)
	row, err := model.Query[models.APIToken]().
		With("user").
		Where("token_hash", "=", hash(token)).
		WhereGt("expires_at", now).
		First(r)
	if found, err := auth.Found(&row, err); found == nil || err != nil {
		return nil, err
	}
	if row.ExpiresAt.Before(now.Add(Lifetime - extendEvery)) {
		if _, err := db.Exec(r, "update app.api_tokens set expires_at = ?, last_used_at = ?, updated_at = ? where id = ?", now.Add(Lifetime), now, now, row.ID); err != nil {
			return nil, err
		}
	}
	users.NoteSeen(r, row.User)
	return &row, nil
}

// hash is how a token is stored: its SHA-256.
func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// DeleteExpired removes tokens past their expiry (scheduled hourly), so the
// table holds only tokens that still sign someone in.
func DeleteExpired(ctx context.Context) (int64, error) {
	return model.Query[models.APIToken]().Where("expires_at", "<", date.Now(ctx)).Delete(ctx)
}
