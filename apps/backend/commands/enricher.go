package commands

import (
	"context"
	"os"

	"go.laravel.com/console"

	"app/enrich"
	"app/services"
)

// Enricher keeps company details current until stopped: its own process,
// like the crawler. A long-running command rather than queued or scheduled
// batches: what is due lives in app.employers (so a restart resumes by
// itself), and one process keeps one HTTP client whose per-host pacing every
// homepage read shares; 50k per-company jobs would flood the queue and lose it.
type Enricher struct{}

func (*Enricher) Name() string { return "enricher" }
func (*Enricher) Description() string {
	return "Keep company details current: job facts, homepages, industry (until stopped)"
}
func (*Enricher) LongRunning() bool    { return true }
func (*Enricher) Signals() []os.Signal { return console.ShutdownSignals() }

func (*Enricher) Run(ctx context.Context, c *console.Console) error {
	s := services.From(ctx)
	c.Info("Enriching companies. Ctrl+C finishes the round and stops.")
	enrich.New(s.Enrich, s.AI).Run(ctx, c.Signals)
	return nil
}
