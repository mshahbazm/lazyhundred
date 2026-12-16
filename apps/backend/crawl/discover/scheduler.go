package discover

// Scheduled company discovery: `discoverer [--once [job…]]`. Its own process,
// like the crawler and the enricher. Runs the jobs in jobs.go one at a time,
// each when due, and keeps where each got to in crawl.discover_state, so
// every run carries on from the last instead of starting from zero.
//
// Gentle on the box: one job at a time, each with its own budget (sites,
// lookups, pages) and a time limit. One gate for every job: it runs only in
// quiet hours, starts only with enough of them left, and never while the
// crawler has too many boards it never checked (checked again during a run,
// as boards are added). A failure is recorded and backs off; the other jobs
// go on. A stop (SIGTERM on a deploy) cuts the job in hand short, in-flight
// requests included, and saves its cursor.
//
// Its own loop, not the framework's scheduler: a job's next run moves with
// what its last run did (cut short, failed, the crawler behind, quiet hours),
// and the claim is a lease in crawl.discover_state shared with the TypeScript
// discoverer while both run on one database; a fixed timetable can't say that.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"

	"app/crawl/locks"
	"app/crawl/logline"
	"app/crawl/shapes"
	"app/pg"
)

// cut says why a run was cut short.
type cut string

const (
	cutStop     cut = "stop"
	cutDeadline cut = "deadline"
	cutBehind   cut = "behind"
)

// cutShort is the cause a run's context is cancelled with.
type cutShort struct{ cut cut }

func (c *cutShort) Error() string { return fmt.Sprintf("cut short (%s)", c.cut) }

// ErrStopped is the cause the caller cancels the scheduler's stop context with.
var ErrStopped error = &cutShort{cutStop}

// cutOf says why ctx was cut short, "" when it wasn't.
func cutOf(ctx context.Context) cut {
	if ctx.Err() == nil {
		return ""
	}
	var c *cutShort
	if errors.As(context.Cause(ctx), &c) {
		return c.cut
	}
	return cutStop
}

func log(event string, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["worker"] = "discover"
	logline.Write(event, fields)
}

// errMessage is an error in one line, at most 500 characters.
func errMessage(err error) string {
	s := strings.ReplaceAll(err.Error(), "\n", " ")
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}

// thousands writes n as 20,000.
func thousands(n int) string {
	s := fmt.Sprint(n)
	if n < 0 {
		return "-" + thousands(-n)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// ── Quiet hours ─────────────────────────────────────────────────────────────

// quietWindow is the quiet hours `at` is in: their start and end; ok false when outside them. Without quiet hours: always, ending far off.
func quietWindow(cfg Config, at time.Time) (from, to time.Time, ok bool) {
	w := cfg.QuietHours
	if w == nil || w.From == w.To {
		return at, at.Add(365 * 24 * time.Hour), true
	}
	at = at.UTC()
	// The window that started most recently at or before `at`.
	from = time.Date(at.Year(), at.Month(), at.Day(), w.From, 0, 0, 0, time.UTC)
	if from.After(at) {
		from = from.AddDate(0, 0, -1)
	}
	to = time.Date(from.Year(), from.Month(), from.Day(), w.To, 0, 0, 0, time.UTC)
	if !to.After(from) {
		to = to.AddDate(0, 0, 1)
	}
	return from, to, at.Before(to)
}

// nextQuietStart is when the next quiet hours start, after `at`.
func nextQuietStart(cfg Config, at time.Time) time.Time {
	at = at.UTC()
	hour := 0
	if cfg.QuietHours != nil {
		hour = cfg.QuietHours.From
	}
	d := time.Date(at.Year(), at.Month(), at.Day(), hour, 0, 0, 0, time.UTC)
	if !d.After(at) {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// ── State ───────────────────────────────────────────────────────────────────

// uncheckedBoards is the watched boards the crawler has never checked (crawl:stats' "watched, never checked").
func uncheckedBoards(ctx context.Context) (int, error) {
	return db.SelectOne[int](ctx, "select count(*)::int from crawl.feeds where status = 'active' and last_checked_at is null")
}

// addNewJobs makes a row for every job not seen yet, first due at a random time within the spread.
func addNewJobs(ctx context.Context, cfg Config) error {
	// A job taken out of the code leaves its row behind: drop it, so the stats don't list it for ever.
	names := make([]string, len(Jobs))
	for i, j := range Jobs {
		names[i] = j.Name
	}
	if _, err := db.Exec(ctx, "delete from crawl.discover_state where job <> all(?::text[])", pg.Strings(names)); err != nil {
		return err
	}
	for _, j := range Jobs {
		at := time.Now().Add(time.Duration(rand.Float64() * float64(cfg.FirstRunSpreadHours) * float64(time.Hour)))
		if _, err := db.Exec(ctx, "insert into crawl.discover_state (job, next_run_at) values (?, ?) on conflict (job) do nothing", j.Name, at); err != nil {
			return err
		}
	}
	return nil
}

// running is the rows in a run: started after they last finished, less than
// the longest run (plus slack) ago. Kept apart from next_run_at, which also
// carries a failure back-off: a run that died (killed, out of memory) stops
// counting as running once its time is up, whatever its own next run says.
func running(cfg Config) string {
	return fmt.Sprintf("(last_started_at > coalesce(last_finished_at, '-infinity'::timestamptz) and last_started_at > now() - %d * interval '1 minute')", cfg.MaxRunMinutes+15)
}

func notRunning(cfg Config) string { return "not coalesce(" + running(cfg) + ", false)" }

// putOff puts a due job off without running it, saying why (in waiting_for; note keeps what its last run said).
func putOff(ctx context.Context, cfg Config, job string, until time.Time, why string) error {
	_, err := db.Exec(ctx, "update crawl.discover_state set next_run_at = ?, waiting_for = ? where job = ? and "+notRunning(cfg), until, why, job)
	if err != nil {
		return err
	}
	log("put_off", map[string]any{"job": job, "until": iso(until), "why": why})
	return nil
}

func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// backoff is the retry wait after failures in a row: doubling with each, never past the job's own interval.
func backoff(cfg Config, j *Job, failures int) time.Duration {
	wait := float64(cfg.RetryMinutes) * float64(time.Minute) * math.Pow(2, float64(max(0, failures-1)))
	return time.Duration(min(wait, float64(j.EveryDays(cfg))*24*float64(time.Hour)))
}

type claimed struct {
	Cursor   *string `db:"cursor"`
	Failures int     `db:"failures"`
}

// claim claims a due job, if no job is running anywhere (one at a time across
// processes: a hand-run --once next to the daemon waits its turn). Its next
// run becomes its lease: past the run's deadline, and past a back-off for
// the failures so far plus this one, since failures is counted up here and
// only set back when a run ends, so a job whose process dies backs off too.
// Returns its cursor and failures before this run, or nil when it can't be
// taken now.
func claim(ctx context.Context, cfg Config, j *Job, deadline time.Time) (*claimed, error) {
	var got *claimed
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := locks.Take(ctx, locks.DiscoverClaim, "claim", locks.Exclusive); err != nil {
			return err
		}
		busy, err := db.Select[string](ctx, "select job from crawl.discover_state where "+running(cfg)+" limit 1")
		if err != nil {
			return err
		}
		if len(busy) > 0 {
			log("busy", map[string]any{"job": j.Name, "running": busy[0]})
			return nil
		}
		rows, err := db.Select[claimed](ctx, "select cursor::text as cursor, failures from crawl.discover_state where job = ? and next_run_at <= ?", j.Name, time.Now())
		if err != nil || len(rows) == 0 {
			return err
		}
		row := rows[0]
		lease := deadline.Add(15 * time.Minute)
		if b := time.Now().Add(backoff(cfg, j, row.Failures+1)); b.After(lease) {
			lease = b
		}
		if _, err := db.Exec(ctx, "update crawl.discover_state set next_run_at = ?, last_started_at = ?, waiting_for = null, failures = ? where job = ?",
			lease, time.Now(), row.Failures+1, j.Name); err != nil {
			return err
		}
		got = &row
		return nil
	})
	return got, err
}

// nextRun is when a run that ended should run next. Cut short by a stop
// (a deploy): right after it. By the crawler falling behind: after
// BehindRecheckHours. Failed: back off. Otherwise its interval after it
// started, moved back to the start of that night's quiet hours, so a job
// that once started late gets the whole night next time.
func nextRun(cfg Config, j *Job, startedAt time.Time, failures int, c cut) time.Time {
	switch {
	case c == cutStop:
		return time.Now()
	case c == cutBehind:
		return time.Now().Add(time.Duration(cfg.BehindRecheckHours) * time.Hour)
	case failures > 0:
		return time.Now().Add(backoff(cfg, j, failures))
	}
	due := startedAt.Add(time.Duration(j.EveryDays(cfg)) * 24 * time.Hour)
	if cfg.QuietHours == nil {
		return due
	}
	if from, _, ok := quietWindow(cfg, due); ok {
		if now := time.Now(); now.After(from) {
			return now
		}
		return from
	}
	return due
}

// ── Running a job ───────────────────────────────────────────────────────────

// jsonOrNull is a cursor as a jsonb parameter: its JSON, or NULL for nil.
func jsonOrNull(cursor any) (*string, error) {
	if cursor == nil {
		return nil, nil
	}
	b, err := json.Marshal(cursor)
	if err != nil {
		return nil, err
	}
	if string(b) == "null" {
		return nil, nil
	}
	s := string(b)
	return &s, nil
}

// finish is how a run ended, written to its row.
type finish struct {
	cursor    any
	setCursor bool // write cursor (a run that returned); else the last checkpoint stays
	lastError string
	note      string
	failures  int
	nextRunAt time.Time
}

// runJob runs one job to its budget, deadline, a stop or a backlog, and saves
// how it went. Returns false when it couldn't be claimed (another job is running).
func runJob(ctx, stop context.Context, cfg Config, j *Job, nightEnd time.Time, out io.Writer) (bool, error) {
	startedAt := time.Now()
	deadline := startedAt.Add(time.Duration(cfg.MaxRunMinutes) * time.Minute)
	if nightEnd.Before(deadline) {
		deadline = nightEnd
	}
	got, err := claim(ctx, cfg, j, deadline)
	if err != nil || got == nil {
		return false, err
	}

	// The run's own stop: the caller's stop, the deadline, or the crawler falling behind.
	runCtx, cancel := context.WithCancelCause(stop)
	defer cancel(nil)
	timer := time.AfterFunc(time.Until(deadline), func() { cancel(&cutShort{cutDeadline}) })
	defer timer.Stop()

	// Saves found boards; every BacklogCheckNew new ones, looks at the crawler's backlog again.
	saver, err := NewFeedSaver(j.Way, false, nil)
	if err != nil {
		return true, err
	}
	var mu sync.Mutex
	sinceCheck, behind := 0, 0
	save := func(ctx context.Context, found []shapes.Found) (int, error) {
		added, err := saver.Save(ctx, found)
		if err != nil {
			return added, err
		}
		mu.Lock()
		defer mu.Unlock()
		sinceCheck += added
		if sinceCheck >= cfg.BacklogCheckNew {
			sinceCheck = 0
			unchecked, err := uncheckedBoards(ctx)
			if err != nil {
				return added, err
			}
			if unchecked > cfg.MaxUnchecked {
				behind = unchecked
				cancel(&cutShort{cutBehind})
			}
		}
		return added, nil
	}
	checkpoint := func(cursor any) error {
		c, err := jsonOrNull(cursor)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, "update crawl.discover_state set cursor = ?::jsonb where job = ?", c, j.Name)
		return err
	}
	write := func(f finish) error {
		found, added := saver.Totals()
		sets := "last_finished_at = ?, last_found = ?, last_new = ?, last_error = ?, note = ?, failures = ?, next_run_at = ?"
		args := []any{time.Now(), found, added, nullable(f.lastError), nullable(f.note), f.failures, f.nextRunAt}
		if f.setCursor {
			c, err := jsonOrNull(f.cursor)
			if err != nil {
				return err
			}
			sets += ", cursor = ?::jsonb"
			args = append(args, c)
		}
		_, err := db.Exec(ctx, "update crawl.discover_state set "+sets+" where job = ?", append(args, j.Name)...)
		return err
	}

	log("start", map[string]any{"job": j.Name, "until": iso(deadline)})
	run := &Run{
		Flag:  func(string) string { return "" },
		Stop:  runCtx,
		Save:  save,
		Total: saver.Total,
		Out:   out,
		Err:   out,
	}
	result, runErr := j.Run(ctx, JobRun{Run: run, Cfg: cfg, Cursor: cursorJSON(got.Cursor), Checkpoint: checkpoint})
	// Read at once: a stop that arrives after the job returned didn't cut it short.
	c := cutOf(runCtx)
	minutes := math.Round(time.Since(startedAt).Minutes()*10) / 10
	if runErr == nil {
		// A refusal counts as a failure; a stop or a backlog doesn't, nor does it set the count back.
		failures := 0
		switch {
		case result.Refusal != "":
			failures = got.Failures + 1
		case c == cutStop || c == cutBehind:
			failures = got.Failures
		}
		note := result.Note
		if c == cutBehind {
			if note != "" {
				note += "; "
			}
			note += fmt.Sprintf("stopped: the crawler has %s watched boards never checked", thousands(behind))
		}
		if err := write(finish{cursor: result.Cursor, setCursor: true, lastError: result.Refusal, note: note, failures: failures, nextRunAt: nextRun(cfg, j, startedAt, failures, c)}); err != nil {
			return true, err
		}
		found, added := saver.Totals()
		fields := map[string]any{"job": j.Name, "found": found, "new": added, "minutes": minutes}
		if note != "" {
			fields["note"] = note
		}
		if c != "" {
			fields["cut"] = string(c)
		}
		if result.Refusal != "" {
			fields["error"] = result.Refusal
		}
		log("done", fields)
		return true, nil
	}
	// The cursor stays at its last checkpoint.
	found, added := saver.Totals()
	if c != "" {
		// Failed because of the cut itself (a request cut short): a cut, not a failure.
		failures := got.Failures
		if c == cutDeadline {
			failures = 0
		}
		if err := write(finish{note: fmt.Sprintf("cut short (%s)", c), failures: failures, nextRunAt: nextRun(cfg, j, startedAt, failures, c)}); err != nil {
			return true, err
		}
		log("done", map[string]any{"job": j.Name, "found": found, "new": added, "cut": string(c), "threw": errMessage(runErr)})
		return true, nil
	}
	failures := got.Failures + 1
	if err := write(finish{lastError: errMessage(runErr), failures: failures, nextRunAt: nextRun(cfg, j, startedAt, failures, "")}); err != nil {
		return true, err
	}
	log("error", map[string]any{"job": j.Name, "error": errMessage(runErr), "found": found, "new": added})
	return true, nil
}

func cursorJSON(s *string) json.RawMessage {
	if s == nil {
		return nil
	}
	return json.RawMessage(*s)
}

type tickState int

const (
	tickIdle tickState = iota
	tickRan
	tickBusy
)

// tick is one pass over the due jobs, earliest first. The gate, for every
// job: outside quiet hours, or with too little of them left, it waits for the
// next night; while the crawler is behind, it waits BehindRecheckHours.
// Otherwise the first due job runs. Only the jobs in names are looked at
// (rows of jobs since removed never are). Says whether one ran, none was
// due, or one was due but another job is running.
func tick(ctx, stop context.Context, cfg Config, names []string, out io.Writer) (tickState, error) {
	due, err := db.Select[string](ctx, "select job from crawl.discover_state where next_run_at <= ? and job = any(?::text[]) order by next_run_at", time.Now(), pg.Strings(names))
	if err != nil || len(due) == 0 {
		return tickIdle, err
	}
	now := time.Now()
	_, nightEnd, inNight := quietWindow(cfg, now)
	quiet := ""
	if cfg.QuietHours != nil {
		quiet = fmt.Sprintf("%d:00–%d:00 UTC", cfg.QuietHours.From, cfg.QuietHours.To)
	}
	var why string
	var until time.Time
	switch {
	case !inNight:
		why = fmt.Sprintf("waiting for quiet hours (%s)", quiet)
		until = nextQuietStart(cfg, now)
	case nightEnd.Sub(now) < time.Duration(cfg.MinQuietMinutesLeft)*time.Minute:
		why = fmt.Sprintf("less than %d minutes of quiet hours left; waiting for the next (%s)", cfg.MinQuietMinutesLeft, quiet)
		until = nextQuietStart(cfg, now)
	default:
		unchecked, err := uncheckedBoards(ctx)
		if err != nil {
			return tickIdle, err
		}
		if unchecked > cfg.MaxUnchecked {
			why = fmt.Sprintf("the crawler has %s watched boards never checked (limit %s)", thousands(unchecked), thousands(cfg.MaxUnchecked))
			until = now.Add(time.Duration(cfg.BehindRecheckHours) * time.Hour)
		}
	}
	if why != "" {
		for _, job := range due {
			if err := putOff(ctx, cfg, job, until, why); err != nil {
				return tickIdle, err
			}
		}
		return tickIdle, nil
	}
	j := JobNamed(due[0])
	if j == nil || stop.Err() != nil {
		return tickIdle, nil
	}
	ran, err := runJob(ctx, stop, cfg, j, nightEnd, out)
	if err != nil {
		return tickIdle, err
	}
	if ran {
		return tickRan, nil
	}
	return tickBusy, nil
}

// idleWait is the wait until the next of names is due (at most IdleSeconds).
func idleWait(ctx context.Context, cfg Config, names []string) time.Duration {
	limit := time.Duration(cfg.IdleSeconds) * time.Second
	next, err := db.SelectOne[*time.Time](ctx, "select min(next_run_at) from crawl.discover_state where job = any(?::text[])", pg.Strings(names))
	if err != nil || next == nil {
		return limit
	}
	return max(time.Second, min(time.Until(*next), limit))
}

// Daemon runs scheduled discovery until stop ends. ctx runs the database and
// must outlive stop, so a cut run still saves its cursor; cancel stop with
// ErrStopped. once: make the named jobs (or all) due now, run them as the
// gate allows (waiting while another job runs, even in another process), then return.
func Daemon(ctx, stop context.Context, cfg Config, once bool, named []string, out io.Writer) error {
	all := make([]string, len(Jobs))
	for i, j := range Jobs {
		all[i] = j.Name
	}
	for _, n := range named {
		if JobNamed(n) == nil {
			return fmt.Errorf("unknown job: %s (jobs: %s)", n, strings.Join(all, ", "))
		}
	}
	var quietHours any
	if cfg.QuietHours != nil {
		quietHours = map[string]int{"from": cfg.QuietHours.From, "to": cfg.QuietHours.To}
	}
	log("up", map[string]any{"jobs": all, "quietHoursUtc": quietHours, "maxUnchecked": cfg.MaxUnchecked})
	if err := addNewJobs(ctx, cfg); err != nil {
		return err
	}
	names := all
	if once && len(named) > 0 {
		names = named
	}
	if once {
		// A job in a run is left alone.
		made, err := db.Select[string](ctx, "update crawl.discover_state set next_run_at = ? where job = any(?::text[]) and "+notRunning(cfg)+" and next_run_at > now() returning job", time.Now(), pg.Strings(names))
		if err != nil {
			return err
		}
		if made == nil {
			made = []string{}
		}
		log("once", map[string]any{"due": made})
	}
	for stop.Err() == nil {
		state, err := tick(ctx, stop, cfg, names, out)
		if err != nil {
			// The database was away, say: try again after the idle wait.
			log("error", map[string]any{"error": errMessage(err)})
			if once {
				break
			}
		}
		if once && state == tickIdle {
			break
		}
		if state == tickRan || stop.Err() != nil {
			continue
		}
		// Busy: another job runs (its lease ends it); look again after the idle wait.
		wait := time.Duration(cfg.IdleSeconds) * time.Second
		if state != tickBusy {
			wait = idleWait(ctx, cfg, names)
		}
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-stop.Done():
			t.Stop()
		}
	}
	return nil
}
