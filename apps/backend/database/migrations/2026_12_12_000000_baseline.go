package migrations

import (
	"context"
	_ "embed"

	"go.laravel.com/db"
)

// baselineSQL is the app and crawl schemas as Drizzle left them after its
// last migration (0037), dumped with pg_dump --schema-only. Laravel migrations
// take over from here; never edit this file, write a new migration instead.
//
//go:embed baseline.sql
var baselineSQL string

// baseline builds the app and crawl schemas on a new database. On a database
// Drizzle already built (local, production) they exist, so it does nothing and
// is only recorded as run.
func baseline(ctx context.Context) error {
	built, err := db.SelectOne[bool](ctx, "select to_regclass('app.users') is not null")
	if err != nil || built {
		return err
	}

	_, err = db.Unprepared(ctx, baselineSQL)

	return err
}
