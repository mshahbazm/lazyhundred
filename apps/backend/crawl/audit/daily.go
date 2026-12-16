package audit

// The daily run, inside the crawler process (shard 0 only), on the crawler's
// own client: one per-host pacing for both, so the audit's requests wait their
// turn behind the crawl's. Once an hour it asks whether today has a finished
// audit, and if not runs one (a run that died part way leaves its day
// unfinished, so the day runs again). I/O only, little CPU.

import (
	"context"
	"sync"
	"time"

	"app/crawl/fetch"
	"app/crawl/logline"
)

const lookEvery = time.Hour

// StartDaily starts the hourly look for today's audit on the crawler's own
// client, in the background; it returns a stop (a run under way is left to
// end with ctx, the process).
func StartDaily(ctx context.Context, client *fetch.Client, log logline.Func) (stop func()) {
	cfg, err := LoadConfig()
	if err != nil {
		log("audit-error", map[string]any{"error": err.Error()})
		return func() {}
	}
	if !cfg.Enabled {
		log("audit_off", map[string]any{"reason": "AUDIT_ENABLED=0"})
		return func() {}
	}
	look := func() {
		err := func() error {
			done, err := AuditedToday(ctx, time.Now())
			if err != nil || done {
				return err
			}
			if err := PruneRuns(ctx, cfg); err != nil {
				return err
			}
			_, err = Run(ctx, client, cfg, nil, log)
			return err
		}()
		if err != nil && ctx.Err() == nil {
			log("audit-error", map[string]any{"error": err.Error()})
		}
	}
	quit := make(chan struct{})
	go func() {
		// One look at a time: a tick that comes while a run is under way is dropped, as the run's day is then done.
		t := time.NewTicker(lookEvery)
		defer t.Stop()
		for {
			look()
			select {
			case <-ctx.Done():
				return
			case <-quit:
				return
			case <-t.C:
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(quit) }) }
}
