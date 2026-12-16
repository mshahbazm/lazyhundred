package migrations

import (
	"context"

	"go.laravel.com/db"
)

// dropOldAPILeftovers removes what only the Bun API used, now that the switch
// is done:
//   - Better Auth's sessions (the extension's were copied into app.api_tokens
//     by create_api_tokens_table, which runs first) and one-time codes, and the
//     OAuth tokens' link to those sessions (never set by this app);
//   - app.files, the API's Postgres fallback for CV files (empty: files live on
//     the storage disk);
//   - app.job_matches and app.oauth_client_assertions, which nothing reads;
//   - the job embedding columns and their queue index (vectors were removed);
//   - Drizzle's bookkeeping schema.
//
// lock_timeout keeps it from queueing behind a long crawler transaction and
// blocking everyone behind it: it fails instead (run migrate again).
func dropOldAPILeftovers(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
		set local lock_timeout = '10s';
		alter table app.oauth_access_tokens drop column if exists session_id;
		alter table app.oauth_refresh_tokens drop column if exists session_id;
		drop table if exists app.sessions, app.verifications, app.files,
			app.job_matches, app.oauth_client_assertions;
		drop index if exists app.jobs_embed_queue_idx;
		alter table app.jobs
			drop column if exists embedded_hash,
			drop column if exists embed_attempts,
			drop column if exists embed_error,
			drop column if exists embed_next_at;
		drop schema if exists drizzle cascade;
	`)

	return err
}
