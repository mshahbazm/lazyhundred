package commands

import (
	"context"
	"os"

	"go.laravel.com/console"

	"app/embedding"
	"app/services"
)

// Embedder embeds queued jobs until stopped: its own process, on the embed
// server next to the embedding server (deploy/fleet). Long-running rather
// than queued jobs: the queue lives in app.job_embed_queue, so a restart
// resumes by itself, and 1.6M jobs would flood the framework's queue.
type Embedder struct{}

func (*Embedder) Name() string { return "embedder" }
func (*Embedder) Description() string {
	return "Embed queued jobs for searching by meaning (until stopped)"
}
func (*Embedder) LongRunning() bool    { return true }
func (*Embedder) Signals() []os.Signal { return console.ShutdownSignals() }

func (*Embedder) Run(ctx context.Context, c *console.Console) error {
	s := services.From(ctx)
	e, err := embedding.NewEmbedder(s.Embedding, s.Embed)
	if err != nil {
		return err
	}
	c.Info("Embedding queued jobs. Ctrl+C finishes the batches in hand and stops.")
	return e.Run(ctx, c.Signals)
}

// EmbedBackfill queues every open job without a vector, once (new and
// changed jobs are queued by a trigger). Safe to run again.
type EmbedBackfill struct{}

func (*EmbedBackfill) Name() string { return "embed:backfill" }
func (*EmbedBackfill) Description() string {
	return "Queue every open job that has no vector yet for the embedder"
}

func (*EmbedBackfill) Run(ctx context.Context, c *console.Console) error {
	last, total := 0, 0
	err := embedding.Backfill(ctx, func(seen, queued int) {
		if total = queued; seen-last >= 100_000 {
			c.Infof("%d jobs looked at, %d queued", seen, queued)
			last = seen
		}
	})
	if err != nil {
		return err
	}
	c.Infof("Done: %d jobs queued.", total)
	return nil
}

// EmbedIndex builds the vector search indexes, CONCURRENTLY: once, after the
// backfill was embedded. Safe to run again (an index already built is kept).
type EmbedIndex struct{}

func (*EmbedIndex) Name() string { return "embed:index" }
func (*EmbedIndex) Description() string {
	return "Build the vector search indexes (after the backfill was embedded)"
}

func (*EmbedIndex) Run(ctx context.Context, c *console.Console) error {
	err := embedding.BuildIndexes(ctx, func(name string) { c.Infof("Building %s…", name) })
	if err != nil {
		return err
	}
	c.Info("Done.")
	return nil
}

// EmbedPrewarm reads the vector indexes and the vectors into the operating
// system's cache, so a search doesn't find them on disk (embedding.Prewarm).
// Scheduled hourly; safe to run any time.
type EmbedPrewarm struct{}

func (*EmbedPrewarm) Name() string { return "embed:prewarm" }
func (*EmbedPrewarm) Description() string {
	return "Read the vector indexes and vectors into memory, so searches don't wait on disk"
}

func (*EmbedPrewarm) Run(ctx context.Context, c *console.Console) error {
	return embedding.Prewarm(ctx, true, func(name string, blocks int64) {
		c.Infof("%s: %d blocks", name, blocks)
	})
}
