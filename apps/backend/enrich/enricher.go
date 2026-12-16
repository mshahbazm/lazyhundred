package enrich

import (
	"context"
	"log/slog"
	"os"
	"time"

	"app/ai/generate"
	"app/crawl/careers"
	"app/crawl/fetch"
)

// idle is the wait after a round that found nothing to do.
const idle = time.Minute

// Enricher is what the enricher and its backfill both work with: the
// settings, the HTTP client for homepages and, when configured, our AI.
type Enricher struct {
	Cfg  Config
	HTTP *fetch.Client
	// AI is nil when the industry step is off; AIOff says why.
	AI    generate.Generator
	AIOff string
}

// New sets up an enricher. ai is the app's client (nil without any AI provider's key).
func New(cfg Config, ai *generate.Client) *Enricher {
	e := &Enricher{
		Cfg: cfg,
		// One request per host per second, as the careers-page finder; some
		// homepages carry megabytes of inline script, past MaxPageBytes a page is skipped.
		HTTP: fetch.New(fetch.Config{Gap: time.Second, Timeout: 15 * time.Second, Retries: 1, MaxBytes: careers.MaxPageBytes}),
	}
	switch {
	case !cfg.AI:
		e.AIOff = "ENRICH_AI is not 1"
	case ai == nil:
		e.AIOff = "no AI provider key (OPENAI_API_KEY)"
	default:
		e.AI = ai
	}
	return e
}

// HomepageBatch and IndustryBatch are one round's share of each step.
func (e *Enricher) HomepageBatch() int { return e.Cfg.Concurrency * 5 }
func (e *Enricher) IndustryBatch() int { return e.Cfg.AIConcurrency * 5 }

// Run keeps company details current, in rounds, until ctx ends or a signal
// arrives on stop (the round in hand finishes first): job facts for
// employers whose boards changed, homepages due a read, then the industry
// call for those with enough to go on. New employers are picked up by the
// same rounds after their first jobs land. A step that fails is logged and
// the round goes on.
func (e *Enricher) Run(ctx context.Context, stop <-chan os.Signal) {
	if e.AIOff != "" {
		slog.Info("enrich_industry_off", "reason", e.AIOff)
	}
	step := func(name string, fn func() (int, error)) int {
		n, err := fn()
		if err != nil && ctx.Err() == nil {
			slog.Error("enrich_step_failed", "step", name, "error", err.Error())
		}
		return n
	}
	var facts, homepages, industries int
	since := time.Now()
	for {
		f := step("facts", func() (int, error) { return RefreshFacts(ctx, FactsBatch) })
		h := step("homepage", func() (int, error) {
			r, err := e.ReadHomepages(ctx, e.HomepageBatch(), Pick{}, false)
			return len(r), err
		})
		i := 0
		if e.AI != nil {
			i = step("industry", func() (int, error) {
				r, err := e.ClassifyCompanies(ctx, e.AI, e.IndustryBatch(), false)
				return len(r), err
			})
		}
		facts, homepages, industries = facts+f, homepages+h, industries+i
		work := f + h + i
		// One progress line a minute, not one per round.
		if facts+homepages+industries > 0 && (work == 0 || time.Since(since) > time.Minute) {
			slog.Info("enriched", "facts", facts, "homepages", homepages, "industries", industries)
			facts, homepages, industries = 0, 0, 0
			since = time.Now()
		}
		if stopped(ctx, stop, work == 0) {
			return
		}
	}
}

// stopped says whether to stop, first waiting out the idle time when asked
// to (a round that found nothing); a stop cuts the wait short.
func stopped(ctx context.Context, stop <-chan os.Signal, wait bool) bool {
	if !wait {
		select {
		case <-ctx.Done():
			return true
		case <-stop:
			return true
		default:
			return false
		}
	}
	select {
	case <-ctx.Done():
		return true
	case <-stop:
		return true
	case <-time.After(idle):
		return false
	}
}
