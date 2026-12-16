package embedding

import (
	"context"
	"fmt"
	"uuid"

	"go.laravel.com/db"
)

// backfillBatch is how many jobs (open or not) one backfill statement looks
// at: short statements, so the crawler's saves never wait long behind one.
const backfillBatch = 10_000

// Backfill queues every open job that has no vector yet, oldest last
// (priority = when we first found it, so new jobs, queued at their arrival,
// still come first). Jobs are read in id order a batch at a time; each batch
// commits on its own, so it can be stopped and run again (a job already
// queued stays as it is). done is told after each batch: the jobs looked at
// and queued so far.
func Backfill(ctx context.Context, done func(seen, queued int)) error {
	var after uuid.UUID
	seen, queued := 0, 0
	for {
		type result struct {
			Last   *uuid.UUID `db:"last"`
			Seen   int        `db:"seen"`
			Queued int        `db:"queued"`
		}
		rows, err := db.Select[result](ctx, `
			with batch as (
				select id, status, first_seen_at from app.jobs where id > ? order by id limit ?
			), added as (
				insert into app.job_embed_queue (job_id, priority)
				select b.id, b.first_seen_at from batch b
				where b.status = 'open' and not exists (select 1 from app.job_vectors v where v.job_id = b.id)
				on conflict (job_id) do nothing
				returning 1
			)
			select (select id from batch order by id desc limit 1) as last, (select count(*) from batch)::int as seen,
				(select count(*) from added)::int as queued`, after, backfillBatch)
		if err != nil {
			return err
		}
		r := rows[0]
		if r.Last == nil {
			return nil
		}
		after, seen, queued = *r.Last, seen+r.Seen, queued+r.Queued
		done(seen, queued)
	}
}

// The vector indexes: HNSW over each vector's binary quantization (one bit a
// dimension, 48 bytes), searched by Hamming distance for a few hundred
// candidates that the search then ranks by exact cosine on the halfvec. Full
// halfvec indexes would take about 2 GB each at 1.6M jobs, more than the main
// server's memory can keep warm; these are a fraction of that.
var vectorIndexes = []struct{ name, column string }{
	{"job_vectors_title_bq_idx", "title_vec"},
	{"job_vectors_core_bq_idx", "core_vec"},
}

// BuildIndexes builds the vector indexes that are missing, CONCURRENTLY, so
// the embedder and the crawler go on writing. A build that failed before
// leaves an invalid index behind: it is dropped and built again. Meant to run
// once the backfill has embedded most jobs (building a graph at once is much
// faster than growing it a row at a time). told is told before each build.
func BuildIndexes(ctx context.Context, told func(name string)) error {
	// One connection of its own: a bigger memory budget (the server's default
	// is 256MB) lets the graph be built in memory, and a setting holds only on
	// the connection that made it. CONCURRENTLY can't run in a transaction.
	conn, err := db.From(ctx).Pool().Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "set maintenance_work_mem = '512MB'"); err != nil {
		return err
	}
	// The connection goes back to the pool: not with this budget.
	defer conn.ExecContext(context.WithoutCancel(ctx), "reset maintenance_work_mem")
	for _, ix := range vectorIndexes {
		invalid, err := db.Select[bool](ctx, `
			select not i.indisvalid from pg_index i join pg_class c on c.oid = i.indexrelid
			join pg_namespace n on n.oid = c.relnamespace
			where n.nspname = 'app' and c.relname = ?`, ix.name)
		if err != nil {
			return err
		}
		if len(invalid) > 0 && !invalid[0] {
			continue
		}
		told(ix.name)
		if len(invalid) > 0 {
			if _, err := conn.ExecContext(ctx, "drop index concurrently if exists app."+ix.name); err != nil {
				return err
			}
		}
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(
			"create index concurrently %s on app.job_vectors using hnsw ((binary_quantize(%s)::bit(%d)) bit_hamming_ops)",
			ix.name, ix.column, Dimensions)); err != nil {
			return err
		}
	}
	return nil
}
