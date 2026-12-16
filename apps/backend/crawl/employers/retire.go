package employers

// Retiring a board that lists what another board of the same ATS already lists
// (crawl:case-duplicates, crawl:twin-boards): people's rows on its jobs move to the
// kept board's job with the same id on the ATS (a saved job or application with its
// job key, unless the person already has one there: that one, and any on a job with
// no twin, goes back to its page's key, never deleted), its jobs are deleted, and its
// employer is folded into the kept board's when identity.Judge agrees (the shared
// ATS account or job list counts as the tenant signal), otherwise kept apart and
// deleted if nothing is left on it. A board with a prepared application that can't
// move is held, never retired. Each retirement is a 'retired' row in
// crawl.employer_joins.

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	"app/crawl/identity"
	"app/crawl/jobkeys"
	"app/crawl/locks"
	"app/pg"
)

// RetiringBoard is one board of a pair: the one retired, or the one kept.
type RetiringBoard struct {
	ID         string
	Source     string
	Slug       string
	EmployerID string // "" when it has none
}

// RetireEnd is what becomes of the retired board's row.
type RetireEnd int

const (
	// EndDelete: the board goes (its case twin takes its id).
	EndDelete RetireEnd = iota
	// EndMoved: the row stays, moved, without an employer, noting the board kept
	// (last_error "duplicate: recruitee:transperfect"), so discovery can't add it
	// again and the crawler's re-check finds it a duplicate still.
	EndMoved
)

// RetireHow says who retires a board and why.
type RetireHow struct {
	// Reason: who retires it: "crawl:case-duplicates", "crawl:twin-boards".
	Reason string
	// Shared: what the two boards share, the tenant signal and the log's evidence: "smartrecruiters:abbvie", "recruitee:jobs 9f3a…".
	Shared string
	End    RetireEnd
}

// Retired is what a retirement did.
type Retired struct {
	Moved int
	// ToPages: saved jobs and applications that couldn't move (no twin job, or the person has it already): back on their page's key.
	ToPages      int
	Held         int
	Merged       bool
	KeptApart    bool
	EmptyDeleted bool
}

// StuckApplications counts the prepared applications on the board's jobs that
// can't move to the twin board: no job with the same id there, or the person
// already has one on it.
func StuckApplications(ctx context.Context, loser, keep RetiringBoard) (int, error) {
	return db.SelectOne[int](ctx, `
		select count(*)::int from app.prepared_applications t join app.jobs l on l.id = t.job_id
		where l.feed_id = ?::uuid and not exists (
		  select 1 from app.jobs k where k.feed_id = ?::uuid and k.identifier = l.identifier
		    and not exists (select 1 from app.prepared_applications o where o.user_id = t.user_id and o.job_id = k.id))`,
		loser.ID, keep.ID)
}

func rowsChanged(ctx context.Context, query string, args ...any) (int, error) {
	r, err := db.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	return int(n), err
}

// feedEmployer is a board's employer now: ok false when the board is gone, "" when it has none.
func feedEmployer(ctx context.Context, feedID string) (id string, ok bool, err error) {
	rows, err := db.Select[*string](ctx, `select employer_id::text from crawl.feeds where id = ?::uuid`, feedID)
	if err != nil || len(rows) == 0 {
		return "", false, err
	}
	return deref(rows[0]), true, nil
}

// RetireBoard retires one board in favour of its twin, unless a prepared
// application can't move (Held). Call inside a transaction.
func RetireBoard(ctx context.Context, loser, keep RetiringBoard, how RetireHow) (Retired, error) {
	// Lock order (package comment): both employers, exclusive, so no crawler save of either runs meanwhile.
	from, ok, err := feedEmployer(ctx, loser.ID)
	if err != nil || !ok {
		return Retired{}, err
	}
	into, _, err := feedEmployer(ctx, keep.ID)
	if err != nil {
		return Retired{}, err
	}
	var ids []string
	for _, id := range []string{from, into} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if err := locks.Employers(ctx, ids, locks.Exclusive); err != nil {
		return Retired{}, err
	}
	held, err := StuckApplications(ctx, loser, keep)
	if err != nil || held > 0 {
		return Retired{Held: held}, err
	}

	// Each of the loser's jobs → the kept board's job with the same id on the ATS.
	twin := `(select l.id as old_id, k.id as new_id from app.jobs l join app.jobs k
		on k.feed_id = ?::uuid and k.identifier = l.identifier where l.feed_id = ?::uuid)`
	moved := 0
	step := func(query string, args ...any) error {
		n, err := rowsChanged(ctx, query, args...)
		moved += n
		return err
	}
	if err := step(`update app.resumes t set job_id = m.new_id from `+twin+` m where t.job_id = m.old_id`, keep.ID, loser.ID); err != nil {
		return Retired{}, err
	}
	// Saved jobs and applications are one per person and job key: each moves with its key, unless the
	// person already has one on the twin. That one stays and goes back to its page's key with the job, below.
	for _, table := range []string{"app.applications", "app.saved_jobs"} {
		err := step(fmt.Sprintf(`update %[1]s t set job_id = m.new_id, job_key = 'job:' || m.new_id::text from `+twin+` m
			where t.job_id = m.old_id and not exists (select 1 from %[1]s o where o.user_id = t.user_id and o.job_key = 'job:' || m.new_id::text)`, table),
			keep.ID, loser.ID)
		if err != nil {
			return Retired{}, err
		}
	}
	// One row per person and job: move only where the person has none on the twin already.
	err = step(`update app.prepared_applications t set job_id = m.new_id, employer_id = coalesce(?::uuid, t.employer_id) from `+twin+` m
		where t.job_id = m.old_id and not exists (select 1 from app.prepared_applications o where o.user_id = t.user_id and o.job_id = m.new_id)`,
		null(into), keep.ID, loser.ID)
	if err != nil {
		return Retired{}, err
	}
	err = step(`update app.job_reports t set job_id = m.new_id from `+twin+` m
		where t.job_id = m.old_id and not exists (select 1 from app.job_reports o where o.user_id = t.user_id and o.job_id = m.new_id)`,
		keep.ID, loser.ID)
	if err != nil {
		return Retired{}, err
	}

	// Saved jobs and applications left on the board's jobs (no twin, or the person has the twin already).
	left, err := db.SelectOne[int](ctx, `
		select ((select count(*) from app.applications t join app.jobs l on l.id = t.job_id where l.feed_id = ?::uuid)
		      + (select count(*) from app.saved_jobs t join app.jobs l on l.id = t.job_id where l.feed_id = ?::uuid))::int`,
		loser.ID, loser.ID)
	if err != nil {
		return Retired{}, err
	}

	// The board's jobs in id order, as the hourly deletion takes them (package comment), then the board.
	// Rows still keyed on them go back to their page's key first, as there (jobkeys.RekeyToPages).
	doomed, err := LockJobs(ctx, `feed_id = ?::uuid`, loser.ID)
	if err != nil {
		return Retired{}, err
	}
	for i := 0; i < len(doomed); i += 1000 {
		part := doomed[i:min(i+1000, len(doomed))]
		jobIDs := make([]string, len(part))
		for k, j := range part {
			jobIDs[k] = j.ID
		}
		if err := jobkeys.RekeyToPages(ctx, jobIDs); err != nil {
			return Retired{}, err
		}
		if _, err := db.Exec(ctx, `delete from app.jobs where id = any(?::uuid[])`, pg.Strings(jobIDs)); err != nil {
			return Retired{}, err
		}
	}
	if how.End == EndDelete {
		_, err = db.Exec(ctx, `delete from crawl.feeds where id = ?::uuid`, loser.ID)
	} else {
		_, err = db.Exec(ctx, `update crawl.feeds set status = 'moved', employer_id = null, open_jobs = 0, list_etag = null, last_error = ?
			where id = ?::uuid`, "duplicate: "+keep.Source+":"+keep.Slug, loser.ID)
	}
	if err != nil {
		return Retired{}, err
	}

	employerID := into
	result := Retired{Moved: moved, ToPages: left}
	switch {
	case from != "" && into != "" && from != into:
		// One ATS company id is one account: they merge unless something disagrees (their names, websites, LinkedIn).
		v, _, err := EmployersVerdict(ctx, how.Shared, from, into)
		if err != nil {
			return Retired{}, err
		}
		if v.Join {
			if err := Merge(ctx, from, into, Why{Reason: how.Reason, Signals: identity.Describe(v)}); err != nil {
				return Retired{}, err
			}
			result.Merged = true
			break
		}
		result.KeptApart = true
		fromName, err := Name(ctx, from)
		if err != nil {
			return Retired{}, err
		}
		if result.EmptyDeleted, err = DeleteIfEmpty(ctx, from); err != nil {
			return Retired{}, err
		}
		evidence := identity.Describe(v) + " " + how.Shared
		if result.EmptyDeleted {
			evidence += " (left empty: deleted)"
		}
		intoName, err := Name(ctx, into)
		if err != nil {
			return Retired{}, err
		}
		err = identity.Log(ctx, identity.Join{
			Kind: identity.KindRefused, EmployerID: from, OtherID: into, Evidence: evidence,
			BoardName: fromName, EmployerName: intoName, Reason: how.Reason,
		})
		if err != nil {
			return Retired{}, err
		}
	case from != "" && into == "":
		// The kept board has no employer yet: it takes the retired one's (a moved row lets go of it above).
		if _, err := db.Exec(ctx, `update crawl.feeds set employer_id = ?::uuid where id = ?::uuid`, from, keep.ID); err != nil {
			return Retired{}, err
		}
		employerID = from
	}
	// The retired board's jobs are gone: its employer's places and open-job count follow (a merge did it already).
	if from != "" && !result.Merged && !result.EmptyDeleted {
		if err := RefreshPlaces(ctx, from); err != nil {
			return Retired{}, err
		}
	}
	if employerID != "" {
		other := ""
		if from != employerID {
			other = from
		}
		name, err := Name(ctx, employerID)
		if err != nil {
			return Retired{}, err
		}
		err = identity.Log(ctx, identity.Join{
			Kind: identity.KindRetired, FeedID: loser.ID, EmployerID: employerID, OtherID: other,
			Evidence: how.Shared, BoardName: loser.Slug, EmployerName: name, Reason: how.Reason,
		})
		if err != nil {
			return Retired{}, err
		}
	}
	return result, nil
}

// DeleteIfEmpty deletes an employer nothing points at any more (no boards, jobs, sites, prepared applications).
func DeleteIfEmpty(ctx context.Context, id string) (bool, error) {
	n, err := rowsChanged(ctx, `
		delete from app.employers e where e.id = ?::uuid
		  and not exists (select 1 from crawl.feeds where employer_id = e.id)
		  and not exists (select 1 from app.jobs where employer_id = e.id)
		  and not exists (select 1 from crawl.sites where employer_id = e.id)
		  and not exists (select 1 from app.prepared_applications where employer_id = e.id)`, id)
	return n > 0, err
}

// EmployersVerdict says whether the retired board's employer and the kept
// one's are one company (identity.Judge), sharing `shared`. ok false: either is gone.
func EmployersVerdict(ctx context.Context, shared, fromID, intoID string) (v identity.Verdict, ok bool, err error) {
	from, okFrom, err := identity.EmployerOf(ctx, fromID)
	if err != nil {
		return v, false, err
	}
	into, okInto, err := identity.EmployerOf(ctx, intoID)
	if err != nil || !okFrom || !okInto {
		return v, false, err
	}
	a, b := from.Evidence, into.Evidence
	a.Tenant, b.Tenant = shared, shared
	return identity.Judge(a, b), true, nil
}
