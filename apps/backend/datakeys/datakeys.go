// Package datakeys is the data API's buyer keys (app.data_keys) and their
// usage (app.data_key_usage). A key is "lh_" + 32 random bytes (base64url);
// only its SHA-256 is stored, so it is shown once, when made (`data:key
// create`). One row = one buyer.
package datakeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"
)

// Prefix starts every key.
const Prefix = "lh_"

// Caller is a buyer whose key was accepted.
type Caller struct {
	ID   uuid.UUID `db:"id"`
	Name string    `db:"name"`
}

// Made is a new key: Key is the only copy, it can't be read again.
type Made struct {
	ID   uuid.UUID
	Name string
	Key  string
}

// Create makes a key for a new buyer.
func Create(ctx context.Context, name string) (Made, error) {
	secret := make([]byte, 32)
	rand.Read(secret)
	key := Prefix + base64.RawURLEncoding.EncodeToString(secret)
	id, err := db.SelectOne[uuid.UUID](ctx,
		"insert into app.data_keys (name, key_hash, key_prefix) values (?, ?, ?) returning id",
		name, hash(key), key[:len(Prefix)+6])
	if err != nil {
		return Made{}, err
	}
	return Made{ID: id, Name: name, Key: key}, nil
}

// Revoke stops a key at once (its next request is refused). False when there
// is no such live key.
func Revoke(ctx context.Context, id uuid.UUID) (bool, error) {
	res, err := db.Exec(ctx, "update app.data_keys set revoked_at = now() where id = ? and revoked_at is null", id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Key is a key as staff see it, with its last 30 days' use.
type Key struct {
	ID          uuid.UUID  `db:"id" json:"id"`
	Name        string     `db:"name" json:"name"`
	KeyPrefix   string     `db:"key_prefix" json:"keyPrefix"`
	CreatedAt   time.Time  `db:"created_at" json:"createdAt"`
	RevokedAt   *time.Time `db:"revoked_at" json:"revokedAt"`
	LastUsedAt  *time.Time `db:"last_used_at" json:"lastUsedAt"`
	Requests30d int64      `db:"requests_30d" json:"requests30d"`
	Rows30d     int64      `db:"rows_30d" json:"rows30d"`
}

// List is every key, newest first, with its requests and rows over the last
// 30 UTC days.
func List(ctx context.Context) ([]Key, error) {
	return db.Select[Key](ctx, `
		select k.id, k.name, k.key_prefix, k.created_at, k.revoked_at, k.last_used_at,
		  coalesce(sum(u.requests), 0)::bigint as requests_30d,
		  coalesce(sum(u.rows), 0)::bigint as rows_30d
		from app.data_keys k
		left join app.data_key_usage u on u.key_id = k.id and u.day >= (now() at time zone 'utc')::date - 29
		group by k.id
		order by k.created_at desc`)
}

// CallerFor is the buyer a key belongs to, if the key is live: one lookup by
// the hash's unique index. Nil for anything else.
func CallerFor(ctx context.Context, key string) (*Caller, error) {
	if !strings.HasPrefix(key, Prefix) {
		return nil, nil
	}
	caller, err := db.SelectOne[Caller](ctx,
		"select id, name from app.data_keys where key_hash = ? and revoked_at is null", hash(key))
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &caller, nil
}

// RecordUse counts one request and the rows it returned on today's (UTC)
// usage row, and notes the key's last use at most once a minute: one
// statement.
func RecordUse(ctx context.Context, keyID uuid.UUID, rows int) error {
	_, err := db.Exec(ctx, `
		with usage as (
		  insert into app.data_key_usage (key_id, day, requests, rows)
		  values (?, (now() at time zone 'utc')::date, 1, ?)
		  on conflict (key_id, day) do update set
		    requests = app.data_key_usage.requests + 1,
		    rows = app.data_key_usage.rows + excluded.rows
		)
		update app.data_keys set last_used_at = now()
		where id = ? and (last_used_at is null or last_used_at < now() - interval '1 minute')`,
		keyID, rows, keyID)
	return err
}

func hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
