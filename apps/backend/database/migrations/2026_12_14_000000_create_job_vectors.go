package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// createJobVectors adds searching jobs by meaning (package embedding): pgvector,
// each job's two vectors (app.job_vectors), the queue of jobs to embed
// (app.job_embed_queue) and the trigger on app.jobs that fills it.
//
// Plain SQL: the schema builder has no halfvec or timestamptz (the job tables'
// times), and no triggers. Vectors are halfvec (half the size of vector, the
// same ranking at 384 dimensions). Their search indexes are built by
// `embed:index`, CONCURRENTLY and after the backfill, never here.
//
// The trigger queues a job when it is stored, and again only when what its
// vectors are made of changes (title, text, department), or when it reopens
// without a vector (the embedder drops a job that closed while queued). Not on
// other changes: a rules run rewrites every open job and must not re-embed
// them. A job queued again keeps its newest priority. The trigger runs as the
// tables' owner (security definer), so a crawl server's save never fails for
// want of a grant on the queue, whatever order a deploy goes in.
//
// Creating the extension needs a superuser: in production the database's
// owner is one (the image's POSTGRES_USER); on a dev machine it is created
// once by hand (apps/backend/CLAUDE.md), and `if not exists` then needs no
// rights. The foreign keys and triggers lock app.jobs briefly: lockTimeout.
func createJobVectors(ctx context.Context) error {
	if err := schema.EnsureVectorExtension(ctx); err != nil {
		return err
	}
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	_, err := db.Unprepared(ctx, `
		create table app.job_vectors (
			job_id uuid primary key references app.jobs (id) on delete cascade,
			title_vec halfvec(384) not null,
			core_vec halfvec(384) not null,
			embedded_at timestamp(3) with time zone not null default now(),
			model text not null
		);

		create table app.job_embed_queue (
			job_id uuid primary key references app.jobs (id) on delete cascade,
			priority timestamp(3) with time zone not null
		);
		create index job_embed_queue_priority_idx on app.job_embed_queue (priority desc);

		create function app.queue_job_embed() returns trigger language plpgsql
		security definer set search_path = pg_catalog, pg_temp as $$
		begin
			if tg_op = 'UPDATE'
				and new.title is not distinct from old.title
				and new.description is not distinct from old.description
				and new.department is not distinct from old.department
				and exists (select 1 from app.job_vectors v where v.job_id = new.id) then
				return null; -- reopened with its text unchanged: its vectors still hold
			end if;
			insert into app.job_embed_queue (job_id, priority) values (new.id, now())
			on conflict (job_id) do update set priority = greatest(app.job_embed_queue.priority, excluded.priority);
			return null;
		end
		$$;

		create trigger jobs_queue_embed_new after insert on app.jobs
			for each row when (new.status = 'open')
			execute function app.queue_job_embed();

		create trigger jobs_queue_embed_changed after update of title, description, department, status on app.jobs
			for each row when (new.status = 'open' and (
				new.title is distinct from old.title
				or new.description is distinct from old.description
				or new.department is distinct from old.department
				or old.status <> 'open'))
			execute function app.queue_job_embed();
	`)
	return err
}
