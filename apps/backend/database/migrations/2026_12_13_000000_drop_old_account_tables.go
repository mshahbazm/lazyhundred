package migrations

import (
	"context"

	"go.laravel.com/db"
)

// dropOldAccountTables removes the account side as the old API (Better Auth)
// shaped it, so the migrations after it make it again for this app. Accounts
// start empty: the people, their data, every sign-in (dashboard sessions,
// extension tokens) and every AI app connection go. The job and company data
// (app.jobs, app.employers, app.employer_months, app.data_keys,
// app.data_key_usage, app.job_reports, crawl.*) is untouched, except that a
// job report's reporter is forgotten (user_id null), as deleting the account
// always did.
//
// lock_timeout keeps it from queueing behind a long crawler transaction (the
// job_reports and jobs foreign keys touch those tables): it fails instead
// (run migrate again).
func dropOldAccountTables(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
		set local lock_timeout = '10s';
		alter table app.job_reports drop constraint if exists job_reports_user_id_users_id_fk;
		update app.job_reports set user_id = null where user_id is not null;
		drop table if exists
			app.application_events, app.prepared_applications, app.applications, app.saved_jobs,
			app.resumes, app.answers, app.pending_questions, app.consents, app.profile_pages,
			app.profiles, app.ai_calls, app.admin_log, app.accounts, app.api_tokens,
			app.oauth_refresh_tokens, app.oauth_access_tokens, app.oauth_client_resources,
			app.oauth_consents, app.oauth_resources, app.oauth_clients, app.jwks, app.users;
		delete from public.sessions;
	`)

	return err
}
