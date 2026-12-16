package migrations

import (
	"context"

	"go.laravel.com/db"
)

// addJobSpokenLanguages adds the spoken languages a job requires and the ones
// nice to have (ISO 639-1, rules.spokenLanguagesIn), beside skills and in the
// same shape. A constant default adds them without rewriting the table; the
// lock is brief: lockTimeout. Stored jobs get them from `crawl:refill`.
func addJobSpokenLanguages(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	_, err := db.Unprepared(ctx, `
		alter table app.jobs
			add column required_languages text[] not null default '{}',
			add column preferred_languages text[] not null default '{}'`)
	return err
}
