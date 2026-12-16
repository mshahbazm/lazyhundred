// Package store is where the crawler keeps feeds and jobs: crawl.feeds are the
// feeds it checks; their jobs land in app.jobs, linked to an employer.
//
// Job lifecycle, all inside one transaction per checked feed (each timestamp
// means one thing, as CLAUDE.md → "Job timestamps" spells out):
//
//	new        → inserted: first_seen_at now, pre_existing (SaveOptions.PreExisting),
//	             repost_of its latest closed earlier posting (same fingerprint)
//	changed (its listing hash differs, or it was closed)
//	           → upserted: open, missed_checks 0, last_seen_at now; a closed job
//	             reopens (closed_at cleared, reopened_at now);
//	             updated_at moves only when what the posting says changed
//	listed as last time → left alone (only a missed_checks above 0 goes back to 0),
//	           so an unchanged board writes no job rows
//	not listed → missed_checks + 1, and on the first miss last_seen_at = the
//	           board's previous good read; at CRAWL_CLOSE_AFTER_MISSES it is closed
//	closed for CRAWL_DELETE_CLOSED_AFTER_DAYS → deleted once its month's
//	           company summary is written (months), unless someone saved it
//
// SaveJobs only runs after a successful fetch, so a failed fetch never counts
// as a miss; the miss threshold is the guard against one odd empty answer.
package store

import (
	"context"
	"time"

	"go.laravel.com/db"

	"app/crawl/job"
	"app/crawl/locks"
	"app/crawl/schedule"
)

// The feed columns a Company is read from.
const feedColumns = `id::text as id, source, slug, employer_id::text as employer_id, name, status, interval_minutes,
	next_check_at, last_checked_at, last_changed_at, last_ok_at, failures, last_error, list_etag, catching_up`

type feedRow struct {
	ID              string     `db:"id"`
	Source          string     `db:"source"`
	Slug            string     `db:"slug"`
	EmployerID      *string    `db:"employer_id"`
	Name            *string    `db:"name"`
	Status          string     `db:"status"`
	IntervalMinutes *int       `db:"interval_minutes"`
	NextCheckAt     time.Time  `db:"next_check_at"`
	LastCheckedAt   *time.Time `db:"last_checked_at"`
	LastChangedAt   *time.Time `db:"last_changed_at"`
	LastOkAt        *time.Time `db:"last_ok_at"`
	Failures        int        `db:"failures"`
	LastError       *string    `db:"last_error"`
	ListETag        *string    `db:"list_etag"`
	CatchingUp      bool       `db:"catching_up"`
}

func (f feedRow) company() schedule.Company {
	return schedule.Company{
		ID:              f.ID,
		Source:          job.ATS(f.Source),
		Company:         f.Slug,
		Name:            str(f.Name),
		Status:          schedule.Status(f.Status),
		IntervalMinutes: deref(f.IntervalMinutes),
		NextCheckAt:     f.NextCheckAt,
		LastCheckedAt:   deref(f.LastCheckedAt),
		LastChangedAt:   deref(f.LastChangedAt),
		LastOkAt:        deref(f.LastOkAt),
		Failures:        f.Failures,
		LastError:       str(f.LastError),
		EmployerID:      str(f.EmployerID),
		ListETag:        str(f.ListETag),
		CatchingUp:      f.CatchingUp,
	}
}

func str(s *string) string { return deref(s) }

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// nullable is "" or a zero time as SQL null.
func nullable[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}

// feedWhere picks a feed by id, else by (source, slug); its args follow.
func feedWhere(c schedule.Company) (string, []any) {
	if c.ID != "" {
		return "id = ?::uuid", []any{c.ID}
	}
	return "source = ? and slug = ?", []any{string(c.Source), c.Company}
}

// Feed reads one feed by (source, slug); ok false when it isn't in crawl.feeds.
func Feed(ctx context.Context, source job.ATS, slug string) (schedule.Company, bool, error) {
	rows, err := db.Select[feedRow](ctx, "select "+feedColumns+" from crawl.feeds where source = ? and slug = ? limit 1", string(source), slug)
	if err != nil || len(rows) == 0 {
		return schedule.Company{}, false, err
	}
	return rows[0].company(), true, nil
}

// Due returns up to limit feeds due now that accept agrees to take, oldest
// first, leaving out the ATSs skip names (no free slot) before accept sees
// them. skip is asked again per page, since accept can fill an ATS's slots.
// proven: nil = all; true = only feeds that had a good check; false = only those that haven't.
func Due(ctx context.Context, now time.Time, limit int, accept func(schedule.Company) bool, skip func() []job.ATS, proven *bool) ([]schedule.Company, error) {
	if limit <= 0 {
		return nil, nil
	}
	var out []schedule.Company
	// With shards most rows belong to other processes, so read in pages
	// (keyset on next_check_at, id) until this shard's limit is full.
	page := max(limit*4, 100)
	var afterAt time.Time
	var afterID string
	for len(out) < limit {
		// As feeds_due_idx: active feeds, and moved ones on their slow re-check.
		// Boards of a disabled source (paused) are never read.
		q := "select " + feedColumns + " from crawl.feeds where status <> 'dead' and status <> 'paused' and next_check_at <= ?"
		args := []any{now}
		if d := job.DisabledSources(); len(d) > 0 {
			q += " and source not in (?)"
			args = append(args, db.In(d))
		}
		if s := skip(); len(s) > 0 {
			names := make([]string, len(s))
			for i, id := range s {
				names[i] = string(id)
			}
			q += " and source not in (?)"
			args = append(args, db.In(names))
		}
		if proven != nil {
			if *proven {
				q += " and last_ok_at is not null"
			} else {
				q += " and last_ok_at is null"
			}
		}
		if afterID != "" {
			q += " and (next_check_at > ? or (next_check_at = ? and id > ?::uuid))"
			args = append(args, afterAt, afterAt, afterID)
		}
		q += " order by next_check_at, id limit ?"
		args = append(args, page)
		rows, err := db.Select[feedRow](ctx, q, args...)
		if err != nil {
			return out, err
		}
		for _, r := range rows {
			c := r.company()
			if accept(c) {
				out = append(out, c)
			}
			if len(out) >= limit {
				break
			}
		}
		if len(rows) < page {
			break
		}
		last := rows[len(rows)-1]
		afterAt, afterID = last.NextCheckAt, last.ID
	}
	return out, nil
}

// DeferFeed postpones a due board without treating a server pause as a failed check.
func DeferFeed(ctx context.Context, c schedule.Company, until time.Time) error {
	where, args := feedWhere(c)
	_, err := db.Exec(ctx, "update crawl.feeds set next_check_at = greatest(next_check_at, ?), updated_at = now() where "+where, append([]any{until}, args...)...)
	return err
}

// SaveFeed writes back what the schedule changed after a check. A feed that
// has gone away (moved or dead) lists nothing any more: its open jobs are
// closed. closed: how many this save closed.
func SaveFeed(ctx context.Context, c schedule.Company) (closed int, err error) {
	next := c.NextCheckAt
	if next.IsZero() {
		next = time.Now()
	}
	set := `status = ?, next_check_at = ?, last_checked_at = ?, last_changed_at = ?, last_ok_at = ?,
		failures = ?, last_error = ?, catching_up = ?, updated_at = now()`
	setArgs := []any{string(c.Status), next, nullable(c.LastCheckedAt), nullable(c.LastChangedAt), nullable(c.LastOkAt),
		c.Failures, nullable(c.LastError), c.CatchingUp}
	if c.Status == schedule.Active {
		where, args := feedWhere(c)
		_, err := db.Exec(ctx, "update crawl.feeds set "+set+" where "+where, append(setArgs, args...)...)
		return 0, err
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		where, args := feedWhere(c)
		type row struct {
			ID         string  `db:"id"`
			EmployerID *string `db:"employer_id"`
		}
		feeds, err := db.Select[row](ctx, "select id::text as id, employer_id::text as employer_id from crawl.feeds where "+where+" limit 1", args...)
		if err != nil || len(feeds) == 0 {
			return err
		}
		feed := feeds[0]
		// Lock order (employers): the employer, then rows. One merged away meanwhile is left to its merge.
		employerID := ""
		if feed.EmployerID != nil {
			if err := locks.Employers(ctx, []string{*feed.EmployerID}, locks.Shared); err != nil {
				return err
			}
			if alive, err := employerExists(ctx, *feed.EmployerID); err != nil {
				return err
			} else if alive {
				employerID = *feed.EmployerID
			}
		}
		if _, err := db.Exec(ctx, "update crawl.feeds set "+set+" where id = ?::uuid", append(setArgs, feed.ID)...); err != nil {
			return err
		}
		// Closed now, as a missed job is: closed_at is what the hourly cleanup counts from. One
		// the last good read listed (not missed yet) was last seen then.
		seen, seenArgs := seenAtLastRead(c.LastOkAt)
		gone, err := db.Select[string](ctx, `update app.jobs set status = 'closed', closed_at = now(), last_seen_at = `+seen+`
			where feed_id = ?::uuid and status = 'open' returning id::text`, append(seenArgs, feed.ID)...)
		if err != nil {
			return err
		}
		closed = len(gone)
		if closed > 0 {
			return refreshAfterChange(ctx, feed.ID, employerID, true, nil)
		}
		return nil
	})
	return closed, err
}

func employerExists(ctx context.Context, id string) (bool, error) {
	n, err := db.SelectOne[int](ctx, "select count(*)::int from app.employers where id = ?::uuid", id)
	return n > 0, err
}

// seenAtLastRead is last_seen_at for a job a check finds gone: one not missed
// before was listed by the board's last good read (lastOkAt), which writes
// nothing for a job listed unchanged; one missed before keeps the time it got then.
func seenAtLastRead(lastOkAt time.Time) (string, []any) {
	if lastOkAt.IsZero() {
		return "last_seen_at", nil
	}
	return "case when missed_checks = 0 then greatest(last_seen_at, ?::timestamptz) else last_seen_at end", []any{lastOkAt}
}

// FeedByID reads one feed by its id; ok false when it is gone.
func FeedByID(ctx context.Context, id string) (schedule.Company, bool, error) {
	rows, err := db.Select[feedRow](ctx, "select "+feedColumns+" from crawl.feeds where id = ?::uuid", id)
	if err != nil || len(rows) == 0 {
		return schedule.Company{}, false, err
	}
	return rows[0].company(), true, nil
}
