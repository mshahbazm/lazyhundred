// Package users is the work on people's accounts that several features share.
package users

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"go.laravel.com/db"

	"app/models"
)

// seenEvery is how often users.last_seen_at is written per person: the admin
// area's "active today" needs no more.
const seenEvery = time.Hour

var (
	seenMu sync.Mutex
	seen   = map[string]time.Time{}
)

// NoteSeen notes that the person used LazyHundred just now, at most hourly per
// process. Raw SQL so updated_at stays the account's last change, not its last
// use. A failure is logged, never the request's.
func NoteSeen(ctx context.Context, user *models.User) {
	if user == nil {
		return
	}
	id, now := user.ID.String(), time.Now()
	seenMu.Lock()
	if now.Sub(seen[id]) < seenEvery {
		seenMu.Unlock()
		return
	}
	if len(seen) > 100_000 {
		clear(seen)
	}
	seen[id] = now
	seenMu.Unlock()

	_, err := db.Exec(ctx, "update app.users set last_seen_at = now() where id = ? and (last_seen_at is null or last_seen_at < now() - interval '1 hour')", user.ID)
	if err != nil {
		slog.ErrorContext(ctx, "Last seen not noted.", "error", err)
	}
}
