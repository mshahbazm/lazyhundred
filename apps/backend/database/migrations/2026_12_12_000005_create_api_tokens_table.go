package migrations

import (
	"context"

	"go.laravel.com/db"
)

// createBetterAuthAPITokensTable held the extension's bearer tokens, as SHA-256 hashes
// (the token itself is shown once, at sign-in). It replaces Better Auth's
// app.sessions for the extension: every unexpired session there is carried
// over with the hash of its token, so a signed-in extension stays signed in
// across the cut-over.
func createBetterAuthAPITokensTable(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
		create table app.api_tokens (
			id uuid primary key default uuidv7(),
			user_id uuid not null references app.users(id) on delete cascade,
			token_hash text not null unique,
			name text not null default 'extension',
			expires_at timestamp(3) with time zone not null,
			last_used_at timestamp(3) with time zone,
			created_at timestamp(3) with time zone not null default now()
		);
		create index api_tokens_user_idx on app.api_tokens (user_id);

		insert into app.api_tokens (user_id, token_hash, expires_at, last_used_at, created_at)
		select user_id, encode(sha256(convert_to(token, 'UTF8')), 'hex'), expires_at, updated_at, created_at
		from app.sessions
		where expires_at > now()
		on conflict (token_hash) do nothing;
	`)

	return err
}
