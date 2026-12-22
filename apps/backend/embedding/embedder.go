package embedding

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/task"

	"app/company"
	"app/pg"
)

// The queue: a trigger on app.jobs adds a job to app.job_embed_queue when it
// is stored, when its title, text or department change, and when it reopens
// without a vector (migration create_job_vectors). A rules run rewriting every
// job touches none of those, so it re-embeds nothing. Priority is when it was
// queued (first_seen_at for the backfill), newest first: a new job is
// searchable within seconds even while the backlog drains.

// Embedder fills app.job_vectors from the queue until stopped: several
// workers, each claiming a batch of the newest queued jobs (skipping those
// another worker holds), embedding them and saving the vectors and the queue
// rows' removal in one transaction. A failed batch leaves its jobs queued.
type Embedder struct {
	cfg    Config
	client *Client
	done   progress
}

// NewEmbedder is an embedder on cfg's server; client is the app's (nil
// without EMBED_URL, which is an error here: there is nothing to run).
func NewEmbedder(cfg Config, client *Client) (*Embedder, error) {
	if client == nil {
		return nil, errors.New("EMBED_URL is not set: there is no embedding server to send jobs to")
	}
	return &Embedder{cfg: cfg, client: client, done: progress{since: time.Now()}}, nil
}

const (
	// idle is the wait after the queue was found empty.
	idle = 10 * time.Second
	// firstRetry doubles up to lastRetry while batches keep failing (the
	// server down or restarting): the queue waits, nothing is dropped.
	firstRetry = 5 * time.Second
	lastRetry  = 2 * time.Minute
	// logEvery jobs embedded, one progress line.
	logEvery = 1000
)

// Run works until ctx ends or a signal arrives on stop; after a signal each
// worker finishes the batch in hand, so its vectors are saved.
func (e *Embedder) Run(ctx context.Context, stop <-chan os.Signal) error {
	stopping := make(chan struct{})
	go func() {
		select {
		case <-stop:
		case <-ctx.Done():
		}
		close(stopping)
	}()
	slog.Info("embedder_started", "workers", e.cfg.Workers, "batch", e.cfg.Batch, "model", Model)
	g := task.NewGroup(ctx)
	for range e.cfg.Workers {
		g.Go(func(ctx context.Context) error {
			e.work(ctx, stopping)
			return nil
		})
	}
	return g.Wait()
}

// work claims and embeds batches until stopping is closed.
func (e *Embedder) work(ctx context.Context, stopping <-chan struct{}) {
	retry := firstRetry
	for {
		n, err := e.batch(ctx)
		wait := time.Duration(0)
		switch {
		case err != nil && ctx.Err() != nil:
			return
		case err != nil:
			slog.Warn("embed_batch_failed", "error", err.Error(), "retry_in", retry.String())
			wait, retry = retry, min(retry*2, lastRetry)
		case n == 0:
			wait, retry = idle, firstRetry
		default:
			retry = firstRetry
			e.done.add(ctx, n)
		}
		select {
		case <-stopping:
			return
		case <-time.After(wait):
		}
	}
}

// queued is a claimed queue row with what its texts are made from.
type queued struct {
	JobID       uuid.UUID `db:"job_id"`
	Open        bool      `db:"open"`
	Title       string    `db:"title"`
	Department  *string   `db:"department"`
	Description string    `db:"description"`
	Employer    *string   `db:"employer"`
}

// claimSQL takes the newest queued jobs no other worker holds. The lock is on
// the queue rows only (`of q`): the crawler goes on saving the jobs, and a job
// changed meanwhile is queued again once this batch commits.
var claimSQL = `
	select q.job_id, j.status = 'open' as open, j.title, j.department, j.description,
		coalesce(` + company.NameSQL("e") + `, f.name) as employer
	from app.job_embed_queue q
	join app.jobs j on j.id = q.job_id
	join crawl.feeds f on f.id = j.feed_id
	left join app.employers e on e.id = j.employer_id
	order by q.priority desc
	limit ?
	for update of q skip locked`

// batch embeds one batch: the number of jobs embedded, 0 when the queue is
// empty. Jobs no longer open leave the queue unembedded (a reopened one comes
// back through the trigger).
func (e *Embedder) batch(ctx context.Context) (int, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int, error) {
		rows, err := db.Select[queued](ctx, claimSQL, e.cfg.Batch)
		if err != nil || len(rows) == 0 {
			return 0, err
		}
		claimed := make(pg.UUIDs, len(rows))
		var ids pg.UUIDs
		var texts []string
		for i, r := range rows {
			claimed[i] = r.JobID
			if !r.Open {
				continue
			}
			employer := ""
			if r.Employer != nil {
				employer = *r.Employer
			}
			ids = append(ids, r.JobID)
			texts = append(texts, TitleCard(r.Title, r.Department), Core(r.Title, r.Description, employer))
		}
		if len(ids) > 0 {
			vectors, err := e.client.EmbedBulk(ctx, texts)
			if err != nil {
				return 0, err
			}
			titles, cores := make(pg.Strings, len(ids)), make(pg.Strings, len(ids))
			for i := range ids {
				titles[i], cores[i] = literal(vectors[2*i]), literal(vectors[2*i+1])
			}
			if _, err := db.Exec(ctx, `
				insert into app.job_vectors (job_id, title_vec, core_vec, embedded_at, model)
				select u.id, u.title::halfvec(384), u.core::halfvec(384), now(), ?
				from unnest(?::uuid[], ?::text[], ?::text[]) as u(id, title, core)
				on conflict (job_id) do update set title_vec = excluded.title_vec, core_vec = excluded.core_vec,
					embedded_at = excluded.embedded_at, model = excluded.model`,
				Model, ids, titles, cores); err != nil {
				return 0, err
			}
		}
		_, err = db.Exec(ctx, "delete from app.job_embed_queue where job_id = any(?::uuid[])", claimed)
		return len(ids), err
	})
}

// literal is a vector as pgvector reads it from text ([0.1,0.2,…]).
func literal(v db.Vector) string {
	text, _ := v.Value()
	s, _ := text.(string)
	return s
}

// progress counts the jobs embedded by every worker, for one log line every
// logEvery: how many, how fast, and how many are still queued.
type progress struct {
	mu    sync.Mutex
	count int
	since time.Time
}

func (p *progress) add(ctx context.Context, n int) {
	p.mu.Lock()
	p.count += n
	if p.count < logEvery {
		p.mu.Unlock()
		return
	}
	count, took := p.count, time.Since(p.since)
	p.count, p.since = 0, time.Now()
	p.mu.Unlock()

	queued, err := db.Table("app.job_embed_queue").Count(ctx)
	if err != nil {
		queued = -1
	}
	slog.Info("embedded", "jobs", count, "per_second", float64(int(float64(count)/took.Seconds()*10))/10, "queued", queued)
}
