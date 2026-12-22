package migrations

import (
	"context"

	"go.laravel.com/db"
)

// widenJobsCountryIndex replaces jobs_countries_idx (open jobs only) with
// jobs_country_codes_idx (every job). Postgres never combines two indexes
// with the same `where`, so a country could not be combined with the title's
// words or the posting date (jobs_title_words_idx, jobs_posted_idx): a search
// for a word in one country opened every job in the world with that word.
//
// In production the new index was built CONCURRENTLY by hand and the old one
// dropped the same way before this ran, so nothing here locks app.jobs there.
func widenJobsCountryIndex(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	_, err := db.Unprepared(ctx, `
		do $$ begin
			if to_regclass('app.jobs_country_codes_idx') is null then
				create index jobs_country_codes_idx on app.jobs using gin (app.job_countries(locations));
			end if;
		end $$;
		drop index if exists app.jobs_countries_idx`)
	return err
}
