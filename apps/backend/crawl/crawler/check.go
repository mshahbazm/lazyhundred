// Package crawler is the crawl loop: every tick it takes the feeds that are
// due, fetches up to CRAWL_CONCURRENCY of them at once, saves their jobs and
// schedules each feed's next check.
//
// Work is I/O-bound (waiting on job sites), so one process with goroutines
// uses a core well. For more, run several processes with CRAWL_SHARDS /
// CRAWL_SHARD_INDEX: each owns whole sites (schedule.SiteOf), so a site is
// only ever read, and paced, by one process, from one address.
package crawler

import (
	"context"
	"errors"
	"fmt"
	"time"

	"app/crawl/config"
	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/normalize"
	"app/crawl/rules"
	"app/crawl/schedule"
	"app/crawl/sources"
	"app/crawl/store"
)

// FetchCompany fetches one feed's open jobs in full, with the text-derived fields filled in (crawl, by hand).
func FetchCompany(ctx context.Context, h *fetch.Client, id job.ATS, company string) ([]job.Posting, error) {
	s, err := sources.For(id)
	if err != nil {
		return nil, err
	}
	if err := s.Validate(company); err != nil {
		return nil, err
	}
	if s.PaceByDomain {
		h = h.ByDomain()
	}
	listed, err := s.FetchJobs(ctx, h, company)
	if err != nil {
		return nil, err
	}
	jobs := normalize.Listed(listed)
	for i := range jobs {
		jobs[i].Unread = nil
	}
	if s.SettlePlaces != nil {
		if jobs, err = s.SettlePlaces(ctx, h, company, jobs); err != nil {
			return nil, err
		}
	}
	return normalize.Derive(jobs), nil
}

// fetchForCheck is what one scheduled check fetches: new jobs only, for a site
// that can skip the ones we hold (Source.FetchNew), otherwise every job. Jobs
// as listed: places and rules come later, only for the jobs that changed.
func fetchForCheck(ctx context.Context, s *sources.Source, c schedule.Company, h *fetch.Client, open map[string]string, cap, firstCheckDetails int) (sources.NewJobs, error) {
	if err := s.Validate(c.Company); err != nil {
		return sources.NewJobs{}, err
	}
	if s.FetchNew == nil {
		jobs, err := s.FetchJobs(ctx, h, c.Company)
		if err != nil {
			return sources.NewJobs{}, err
		}
		return sources.NewJobs{Jobs: normalize.Listed(jobs)}, nil
	}
	// A dev cap means "keep at most N": known jobs kept as unchanged would pile up past it.
	known := sources.IDs{}
	if cap == 0 {
		for id := range open {
			known[id] = true
		}
	}
	// A board never read yet takes a small turn: proven (or found gone) fast, its other jobs read in the turns after.
	maxDetails := 0
	if schedule.IsUnproven(c) {
		maxDetails = firstCheckDetails
	}
	found, err := s.FetchNew(ctx, h, c.Company, known, maxDetails)
	if err != nil {
		return found, err
	}
	found.Jobs = normalize.Listed(found.Jobs)
	// Under the cap nothing is known, so coming back would only read the same first jobs again.
	found.More = cap == 0 && found.More
	return found, nil
}

// KeepStored puts back each job's unread fields as its site last stated them
// (jobs.stated), where we hold one, and drops Unread, so the listing hash is
// the job as it stands. crawl:refetch saves through it too.
func KeepStored(ctx context.Context, c schedule.Company, jobs []job.Posting) ([]job.Posting, error) {
	var ids []string
	for _, j := range jobs {
		if len(j.Unread) > 0 {
			ids = append(ids, j.Identifier)
		}
	}
	stored := map[string]normalize.Stated{}
	if len(ids) > 0 {
		var err error
		if stored, err = store.StatedFields(ctx, c, ids); err != nil {
			return nil, err
		}
	}
	return normalize.KeepStated(jobs, stored), nil
}

// DuplicateBoard: the check found the board a duplicate of another ("recruitee:transperfect").
type DuplicateBoard struct{ Of string }

func (d *DuplicateBoard) Error() string { return "duplicate of " + d.Of }

// listed is one check's fetch and save. notModified: the site said the list is
// as it was (a 304); more: new jobs were left for the next turn; openBefore:
// the feed's open jobs before this save. backlog: the jobs it finds new were
// on the board before we watched it.
type listed struct {
	saved       store.SaveResult
	partial     bool
	notModified bool
	more        bool
	openBefore  int
}

func listAndSave(ctx context.Context, cfg config.Crawl, h *fetch.Client, c schedule.Company, backlog bool) (listed, error) {
	var out listed
	s, err := sources.For(c.Source)
	if err != nil {
		return out, err
	}
	cap := cfg.MaxJobsPerCompany
	// Ask with the last whole list's ETag, when that list was saved with these rules and made the employer.
	tag := fmt.Sprintf("%d:", normalize.RulesVersion)
	ask := ""
	if s.OneRequest && cap == 0 && c.EmployerID != "" && len(c.ListETag) > len(tag) && c.ListETag[:len(tag)] == tag {
		ask = c.ListETag[len(tag):]
	}
	paced := h
	if s.PaceByDomain {
		paced = h.ByDomain()
	}
	reader := paced
	var answer *fetch.Answer
	if s.OneRequest {
		reader, answer = paced.Revalidating(ask)
	}

	var open map[string]string
	if s.FetchNew != nil {
		if open, err = store.OpenJobs(ctx, c); err != nil {
			return out, storeFailed(err)
		}
	}
	found, err := fetchForCheck(ctx, s, c, reader, open, cap, cfg.FirstCheckDetails)
	if errors.Is(err, fetch.ErrNotModified) {
		saved, err := store.ListUnchanged(ctx, cfg, c)
		return listed{saved: saved, notModified: true, openBefore: saved.Total}, storeFailed(err)
	}
	if err != nil {
		return out, err
	}
	if open == nil {
		if open, err = store.OpenJobs(ctx, c); err != nil {
			return out, storeFailed(err)
		}
	}
	if found.Jobs, err = KeepStored(ctx, c, found.Jobs); err != nil {
		return out, storeFailed(err)
	}
	if s.SettlePlaces != nil {
		if found.Jobs, err = s.SettlePlaces(ctx, reader, c.Company, found.Jobs); err != nil {
			return out, err
		}
	}
	all := found.Jobs
	if cap > 0 && len(all) > cap {
		all = all[:cap]
	}
	partial := found.Partial || len(all) < len(found.Jobs)
	// A job listed exactly as last time is only seen: no rules, no row written. A feed without an
	// employer has every job saved again, so they all get the one this save makes.
	located := rules.LocateJobs(all)
	hashes := make(map[string]string, len(located))
	wanted := map[string]bool{}
	for _, j := range located {
		hashes[j.Identifier] = normalize.ListingHash(j)
	}
	for _, j := range located {
		if c.EmployerID == "" || open[j.Identifier] != hashes[j.Identifier] {
			wanted[j.Identifier] = true
		}
	}
	var jobs []job.Posting
	for _, j := range located {
		if wanted[j.Identifier] {
			jobs = append(jobs, rules.Enrich(j))
		}
	}
	var seen []string
	for _, j := range all {
		if !wanted[j.Identifier] {
			seen = append(seen, j.Identifier)
		}
	}
	// A board with nothing stored whose whole list is exactly another board's open jobs (one account
	// under several ids; only where job ids are platform-wide, 3+ jobs) is saved as that board's
	// duplicate, never as copies of its jobs.
	if len(open) == 0 && len(all) > 0 && !partial {
		twin, err := store.TwinBoard(ctx, c, all)
		if err != nil {
			return out, storeFailed(err)
		}
		if twin != "" {
			return out, &DuplicateBoard{Of: twin}
		}
	}
	// A feed's first jobs make its employer: find the company's website, logo (and, if its site needs asking,
	// its name) first, so it joins the right one. Not for a board whose account's other boards already have one.
	makesEmployer := c.EmployerID == "" && len(all) > 0
	if makesEmployer && s.TenantOf != nil {
		owner, err := store.TenantEmployer(ctx, c)
		if err != nil {
			return out, storeFailed(err)
		}
		makesEmployer = owner == ""
	}
	var company sources.Company
	if makesEmployer {
		company = sources.FindCompany(ctx, h, s, c.Company, all, c.Name == "")
	}
	opts := store.SaveOptions{
		Partial:   partial,
		Unchanged: append(append([]string{}, found.Unchanged...), seen...),
		Hashes:    hashes,
		Stated:    normalize.StatedOf(all, s.SettlePlaces != nil),
		Descriptions: func() []string {
			out := make([]string, len(all))
			for i, j := range all {
				out[i] = j.Description
			}
			return out
		},
		Website:      company.Website,
		WebsiteJoins: company.WebsiteJoins,
		Logo:         company.Logo,
		Name:         company.Name,
		PreExisting:  backlog,
	}
	// Only a list saved whole can stand in for the next one (ListUnchanged relies on it).
	if answer != nil && answer.ETag != "" && !partial {
		opts.ListETag = tag + answer.ETag
	}
	saved, err := store.SaveJobs(ctx, cfg, c, jobs, opts)
	return listed{saved: saved, partial: partial, more: found.More, openBefore: len(open)}, storeFailed(err)
}

// StoreFailed: the check read the board, but our own database work on it
// failed (the database away, a deadlock, a bug in a save). That is no failure
// of the board: counted as one, a save that keeps failing would back the feed
// off, move it or make it dead, and a feed saved dead closes every open job.
// Check returns it instead, so the feed stays due (Loop.run pauses it).
type StoreFailed struct{ Err error }

func (e *StoreFailed) Error() string { return "saving the check: " + e.Err.Error() }
func (e *StoreFailed) Unwrap() error { return e.Err }

func storeFailed(err error) error {
	if err == nil {
		return nil
	}
	return &StoreFailed{Err: err}
}

// Check runs one scheduled check of a feed and saves its outcome. The error
// is a check whose outcome couldn't be saved, or whose jobs couldn't be
// (StoreFailed), or one cut short by a stop: the feed stays due.
func Check(ctx context.Context, cfg config.Crawl, h *fetch.Client, c schedule.Company, log func(event string, fields map[string]any)) error {
	started := time.Now()
	// Were the jobs this check finds new already on the board before we watched it?
	backlog := schedule.ReadsBacklog(c, started, cfg)
	var outcome schedule.Outcome
	fields := map[string]any{}
	got, err := listAndSave(ctx, cfg, h, c, backlog)
	// Our own failure, or the check stopped (the crawler shutting down past its grace): nothing
	// about the board was learnt, so nothing is saved about it and it stays due.
	var sf *StoreFailed
	if errors.As(err, &sf) || ctx.Err() != nil {
		return err
	}
	// A long server pause says nothing about the board's health. Leave
	// failures, job state and last-check timestamps untouched.
	var busy *fail.HostBusy
	if errors.As(err, &busy) && !busy.Until.IsZero() {
		return store.DeferFeed(ctx, c, busy.Until)
	}
	var dup *DuplicateBoard
	switch {
	case err == nil:
		// Come back at once only when this turn stored a job: a board whose unread jobs give none
		// waits its interval instead of being checked again and again.
		more := got.more && got.saved.Added > 0
		outcome = schedule.Outcome{OK: true, Changed: got.saved.Added > 0 || got.saved.Removed > 0 || got.saved.Updated > 0,
			Empty: got.saved.Total == 0, Missed: got.saved.Missed, More: more, Backlog: backlog}
		fields = map[string]any{"added": got.saved.Added, "removed": got.saved.Removed, "updated": got.saved.Updated,
			"missed": got.saved.Missed, "total": got.saved.Total}
		if got.partial {
			fields["partial"] = true
		}
		if got.notModified {
			fields["notModified"] = true
		}
		if more {
			fields["more"] = true
		}
		if backlog && got.saved.Added > 0 {
			fields["backlog"] = true
		}
		if got.saved.Total == 0 && got.openBefore > 0 {
			fields["emptied"] = true
		}
	case errors.As(err, &dup):
		outcome = schedule.Outcome{DuplicateOf: dup.Of}
		fields["duplicateOf"] = dup.Of
	default:
		kind := fail.Kind(err)
		var nf *fail.NotFound
		// Stored with its kind first (feeds.last_error), so crawl:stats can group failing boards by it.
		outcome = schedule.Outcome{NotFound: errors.As(err, &nf), Shape: kind == fail.KindShape, Error: string(kind) + ": " + err.Error()}
		fields["errorKind"] = string(kind)
		fields["error"] = err.Error()
	}
	next := schedule.AfterCheck(c, outcome, time.Now().Truncate(time.Millisecond), cfg)
	closed, err := store.SaveFeed(ctx, next)
	if err != nil {
		return err
	}
	event := "failed"
	if outcome.OK {
		event = "checked"
	} else if outcome.DuplicateOf != "" {
		event = "duplicate"
	}
	fields["ats"] = string(c.Source)
	fields["company"] = c.Key()
	fields["ms"] = time.Since(started).Milliseconds()
	if next.Status != c.Status {
		fields["status"] = string(next.Status)
	}
	if closed > 0 {
		fields["closedJobs"] = closed
	}
	fields["next"] = next.NextCheckAt.UTC().Format("2006-01-02T15:04:05.000Z")
	log(event, fields)
	return nil
}
