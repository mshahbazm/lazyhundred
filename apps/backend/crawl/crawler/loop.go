package crawler

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"app/crawl/config"
	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/logline"
	"app/crawl/schedule"
	"app/crawl/sources"
	"app/crawl/store"
)

const (
	cleanupEvery = time.Hour
	// wakeAfter: a check that ends brings the next tick this close, instead of a whole tick later: a slot of
	// a site paced on one gap would otherwise idle up to CRAWL_TICK_SECONDS after every one-request check.
	wakeAfter = time.Second
	// checkErrorPause: after a check that failed for a reason other than the database being away, its feed waits this long (in memory).
	checkErrorPause = 10 * time.Minute
	// stopGrace: how long Run waits for running checks once stopped.
	stopGrace = 30 * time.Second
	// stopCutWait: how long it then waits for the checks it cut short to return.
	stopCutWait = 5 * time.Second
)

// Loop is one crawler process.
type Loop struct {
	cfg  config.Crawl
	http *fetch.Client
	log  logline.Func

	mu sync.Mutex
	// inFlight: running checks by feed key (its site counts toward MaxInFlight).
	inFlight map[string]schedule.Company
	// notBefore: feeds whose last check couldn't be saved (not a database outage): not started again before this time.
	notBefore   map[string]time.Time
	wg          sync.WaitGroup
	wake        chan struct{}
	lastCleanup time.Time
	// cleaning: a cleanup is running (its own goroutine: a month build takes minutes at full size).
	cleaning bool
}

// New makes a crawl loop on one fetch client (shared with the daily audit, so pacing is shared).
func New(cfg config.Crawl, h *fetch.Client, log logline.Func) *Loop {
	return &Loop{cfg: cfg, http: h, log: log, inFlight: map[string]schedule.Company{}, notBefore: map[string]time.Time{}, wake: make(chan struct{}, 1)}
}

// Run ticks until ctx ends, then stops taking new work and waits for running checks (up to 30 s).
func (l *Loop) Run(ctx context.Context) {
	l.log("start", map[string]any{"shard": strconv.Itoa(l.cfg.ShardIndex) + "/" + strconv.Itoa(l.cfg.Shards), "concurrency": l.cfg.Concurrency})
	// Checks run on a context that outlives the stop signal by the grace period, so they finish their saves.
	work, cancelWork := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelWork()
	for {
		woke := l.tick(ctx, work, time.Now())
		wait := time.Duration(l.cfg.TickSeconds) * time.Second
		if woke {
			wait = wakeAfter
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			l.stop(cancelWork)
			return
		case <-timer.C:
		case <-l.wake:
			timer.Stop()
			// One tick for checks ending together.
			select {
			case <-ctx.Done():
				l.stop(cancelWork)
				return
			case <-time.After(wakeAfter):
			}
		}
	}
}

func (l *Loop) stop(cancelWork context.CancelFunc) {
	done := make(chan struct{})
	go func() { l.wg.Wait(); close(done) }()
	unfinished := 0
	select {
	case <-done:
	case <-time.After(stopGrace):
		l.mu.Lock()
		unfinished = len(l.inFlight)
		l.mu.Unlock()
		// Cut short: their transactions roll back, nothing about those feeds is saved, and they
		// stay due. Wait for them to see it (briefly), so the process doesn't exit mid-rollback.
		cancelWork()
		select {
		case <-done:
		case <-time.After(stopCutWait):
		}
	}
	l.log("stop", map[string]any{"unfinished": unfinished})
}

// tick starts whatever is due, up to the free capacity; woke: a check ended during the tick.
func (l *Loop) tick(ctx, work context.Context, now time.Time) (woke bool) {
	// A signal from before this tick counted its free slots is spent by it.
	select {
	case <-l.wake:
	default:
	}
	if err := l.startDue(ctx, work, now); err != nil {
		l.log("tick-error", map[string]any{"error": err.Error()})
	}
	l.cleanup(ctx, now)
	select {
	case <-l.wake:
		return true
	default:
		return false
	}
}

func (l *Loop) startDue(ctx, work context.Context, now time.Time) error {
	l.mu.Lock()
	free := l.cfg.Concurrency - len(l.inFlight)
	// Slots per site, and how many of them unproven feeds hold, counting what this tick takes as it goes.
	running := map[job.ATS]int{}
	runningUnproven := map[job.ATS]int{}
	unproven := 0
	count := func(c schedule.Company) {
		running[c.Source]++
		if schedule.IsUnproven(c) {
			runningUnproven[c.Source]++
		}
	}
	taken := map[string]bool{}
	for k, c := range l.inFlight {
		count(c)
		taken[k] = true
		if schedule.IsUnproven(c) {
			unproven++
		}
	}
	l.mu.Unlock()
	if free <= 0 {
		return nil
	}
	// An unknown site (a stray feed row) has no limit here; its check fails on its own.
	slots := func(id job.ATS) int {
		mif := 0
		if s, ok := sources.All[id]; ok {
			mif = s.MaxInFlight
		}
		return schedule.ATSSlots(mif, l.cfg.Concurrency)
	}
	hasRoom := func(id job.ATS) bool { return running[id] < slots(id) }
	// The first pass leaves room in each site for its proven feeds.
	hasUnprovenRoom := func(id job.ATS) bool {
		return hasRoom(id) && runningUnproven[id] < schedule.ATSUnprovenSlots(slots(id))
	}
	accept := func(room func(job.ATS) bool) func(schedule.Company) bool {
		return func(c schedule.Company) bool {
			key := c.Key()
			if taken[key] || l.otherShard(c.Source, c.Company) {
				return false
			}
			if l.paused(key, now) || !room(c.Source) {
				return false
			}
			count(c)
			taken[key] = true
			return true
		}
	}
	full := func(room func(job.ATS) bool) func() []job.ATS {
		return func() []job.ATS {
			var out []job.ATS
			for _, id := range job.AllATS {
				// Another process's whole ATS is left out of the query: this one would only page past it.
				if !room(id) || (!schedule.SplitAcrossShards(id) && l.otherShard(id, "")) {
					out = append(out, id)
				}
			}
			return out
		}
	}
	// Unproven feeds first but only up to their share (about half of all slots, and about half of
	// each site's); proven feeds take the rest, so a big batch of new boards can't crowd them out.
	// What proven feeds leave free goes to unproven ones after all (a third pass), so no slot idles.
	no, yes := false, true
	fresh, err := store.Due(ctx, now, min(free, schedule.UnprovenSlots(l.cfg.Concurrency)-unproven), accept(hasUnprovenRoom), full(hasUnprovenRoom), &no)
	if err != nil {
		return err
	}
	known, err := store.Due(ctx, now, free-len(fresh), accept(hasRoom), full(hasRoom), &yes)
	if err != nil {
		return err
	}
	late, err := store.Due(ctx, now, free-len(fresh)-len(known), accept(hasRoom), full(hasRoom), &no)
	if err != nil {
		return err
	}
	for _, list := range [][]schedule.Company{fresh, known, late} {
		for _, c := range list {
			l.run(work, c)
		}
	}
	return nil
}

// otherShard: the feed belongs to another crawler process (see schedule.SiteOf).
func (l *Loop) otherShard(source job.ATS, company string) bool {
	return schedule.ShardOf(source, company, l.cfg.Shards) != l.cfg.ShardIndex
}

func (l *Loop) run(ctx context.Context, c schedule.Company) {
	key := c.Key()
	l.mu.Lock()
	l.inFlight[key] = c
	l.mu.Unlock()
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		defer func() {
			l.mu.Lock()
			delete(l.inFlight, key)
			l.mu.Unlock()
			select {
			case l.wake <- struct{}{}:
			default:
			}
		}()
		// A check whose outcome couldn't be saved: its feed is still due, so a later tick retries it. At once
		// after a database outage; otherwise not for checkErrorPause, so a save that keeps failing
		// doesn't fetch the whole board again every tick.
		if err := Check(ctx, l.cfg, l.http, c, l.log); err != nil {
			away := DatabaseAway(err)
			if !away {
				l.mu.Lock()
				l.notBefore[key] = time.Now().Add(checkErrorPause)
				l.mu.Unlock()
			}
			l.log("check-error", map[string]any{"ats": string(c.Source), "company": key, "errorKind": string(fail.Kind(err)), "databaseAway": away, "error": err.Error()})
		}
	}()
}

// paused: a feed still waiting out checkErrorPause.
func (l *Loop) paused(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	until, ok := l.notBefore[key]
	if !ok {
		return false
	}
	if until.After(now) {
		return true
	}
	delete(l.notBefore, key)
	return false
}

// cleanup: about once an hour, company months and deleting long-closed jobs,
// beside the ticks, so a month's build (minutes over every employer) never
// holds up starting checks. On ctx: a stop cuts it short, and the next hour
// carries on (a month is recorded built only once it all is; deletes go a
// batch per transaction).
func (l *Loop) cleanup(ctx context.Context, now time.Time) {
	l.mu.Lock()
	if l.cleaning || now.Sub(l.lastCleanup) < cleanupEvery {
		l.mu.Unlock()
		return
	}
	l.lastCleanup, l.cleaning = now, true
	l.mu.Unlock()
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		defer func() {
			l.mu.Lock()
			l.cleaning = false
			l.mu.Unlock()
		}()
		got, err := store.Cleanup(ctx, l.cfg, now)
		if err != nil {
			if ctx.Err() == nil {
				l.log("cleanup-error", map[string]any{"error": err.Error()})
			}
			return
		}
		if got.Deleted > 0 || len(got.Months) > 0 {
			l.log("cleanup", map[string]any{"deleted": got.Deleted, "months": got.Months})
		}
	}()
}

// DatabaseAway says the error (or one it wraps) is the database being away: refused, dropped,
// shutting down (57P01-3), not accepting yet, or a connection exception (class 08).
func DatabaseAway(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return strings.HasPrefix(pg.Code, "08") || pg.Code == "57P01" || pg.Code == "57P02" || pg.Code == "57P03"
	}
	var ne net.Error
	var ce *pgconn.ConnectError
	return errors.As(err, &ce) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.ErrUnexpectedEOF) || (errors.As(err, &ne) && !errors.Is(err, context.Canceled))
}
