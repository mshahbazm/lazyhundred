package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/crawl/config"
	"app/crawl/employers"
	"app/crawl/identity"
	"app/crawl/job"
	"app/crawl/jobkeys"
	"app/crawl/locks"
	"app/crawl/months"
	"app/crawl/normalize"
	"app/crawl/schedule"
	"app/crawl/site"
	"app/crawl/sources"
)

// Rows per statement.
const chunk = 500

// SaveResult: Added new rows; Updated rows whose job changed (or reopened);
// Removed jobs closed; Missed open jobs not listed and not closed yet; Total jobs listed.
type SaveResult struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
	Updated int `json:"updated"`
	Missed  int `json:"missed"`
	Total   int `json:"total"`
}

// SaveOptions is what a check knows besides the jobs it saves.
type SaveOptions struct {
	// Partial: the list was cut short on purpose (CRAWL_MAX_JOBS_PER_COMPANY, a list a
	// source couldn't read whole), so jobs not in it are not counted as missing.
	Partial bool
	// Unchanged: ids of jobs still listed that aren't in the jobs saved: not fetched
	// again, or listed exactly as last time. They count as seen; their rows stay as they are.
	Unchanged []string
	// ListETag: the list's ETag to keep for the next check ("" clears it), saved with the jobs.
	ListETag string
	// Hashes: each listed job's listing hash, stored with its row.
	Hashes map[string]string
	// Stated: each saved job's site-stated workplace, pay and places.
	Stated map[string]normalize.Stated
	// Descriptions: every listed job's text, read only when something changed (the employer's kind).
	Descriptions func() []string
	// Website, WebsiteJoins, Logo, Name: what the crawler found for a feed that makes its employer (sources.FindCompany).
	Website      string
	WebsiteJoins bool
	Logo         string
	Name         string
	// PreExisting: new jobs were on the board before we watched it (schedule.ReadsBacklog).
	PreExisting bool
}

// OpenJobs is this feed's open jobs: identifier → listing hash ("" for a row
// saved before hashes). Not closed ones: cleanup may delete them mid-check,
// and one that reopens is worth fetching and saving again anyway.
func OpenJobs(ctx context.Context, c schedule.Company) (map[string]string, error) {
	where, args := feedWhere(c)
	type row struct {
		Identifier  string  `db:"identifier"`
		ListingHash *string `db:"listing_hash"`
	}
	rows, err := db.Select[row](ctx, `select j.identifier, j.listing_hash from app.jobs j
		where j.status = 'open' and j.feed_id = (select id from crawl.feeds where `+where+` limit 1)`, args...)
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Identifier] = str(r.ListingHash)
	}
	return out, err
}

// StatedFields is what the site stated last for fields a check may not read, for these jobs.
func StatedFields(ctx context.Context, c schedule.Company, ids []string) (map[string]normalize.Stated, error) {
	out := map[string]normalize.Stated{}
	if len(ids) == 0 {
		return out, nil
	}
	where, args := feedWhere(c)
	type row struct {
		Identifier string `db:"identifier"`
		Stated     []byte `db:"stated"`
	}
	rows, err := db.Select[row](ctx, `select j.identifier, j.stated::text as stated from app.jobs j
		where j.stated is not null and j.identifier in (?) and j.feed_id = (select id from crawl.feeds where `+where+` limit 1)`,
		append([]any{db.In(ids)}, args...)...)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		var s normalize.Stated
		if json.Unmarshal(r.Stated, &s) == nil {
			out[r.Identifier] = s
		}
	}
	return out, nil
}

// SaveJobs saves one check's result for a feed (called only after a successful
// fetch): jobs are the listed jobs that are new or changed, in full;
// opts.Unchanged the rest of the list. Every open job in neither is missing
// from this check. One transaction.
func SaveJobs(ctx context.Context, cfg config.Crawl, c schedule.Company, list []job.Posting, opts SaveOptions) (SaveResult, error) {
	// One row per identifier (ON CONFLICT can't touch a row twice in one statement).
	var unique []job.Posting
	at := map[string]int{}
	for _, j := range list {
		if i, ok := at[j.Identifier]; ok {
			unique[i] = j
			continue
		}
		at[j.Identifier] = len(unique)
		unique = append(unique, j)
	}
	var unchanged []string
	seenUnchanged := map[string]bool{}
	for _, id := range opts.Unchanged {
		if _, fetched := at[id]; !fetched && !seenUnchanged[id] {
			seenUnchanged[id] = true
			unchanged = append(unchanged, id)
		}
	}

	var res SaveResult
	err := db.Transaction(ctx, func(ctx context.Context) error {
		where, args := feedWhere(c)
		feeds, err := db.Select[feedRow](ctx, "select "+feedColumns+" from crawl.feeds where "+where+" limit 1", args...)
		if err != nil {
			return err
		}
		if len(feeds) == 0 {
			return fmt.Errorf("feed %s is not in crawl.feeds", c.Key())
		}
		feed := feeds[0]
		feedEmployer := str(feed.EmployerID)

		// The feed's employer, held (shared) until commit so a merge or a split can't move
		// the board mid-save; a board moved just before is followed to its new employer.
		employerID := feedEmployer
		for attempt := 0; ; attempt++ {
			if employerID == "" && len(unique) > 0 {
				name := str(feed.Name)
				if name == "" {
					name = opts.Name
				}
				if name == "" {
					name = c.Name
				}
				if employerID, err = employerFor(ctx, c, feed.ID, unique, name, opts); err != nil {
					return err
				}
			}
			if employerID == "" {
				break
			}
			if err := locks.Employers(ctx, []string{employerID}, locks.Shared); err != nil {
				return err
			}
			// Held now, so no merge or split can move the board: where is it?
			now, err := db.Select[*string](ctx, "select employer_id::text from crawl.feeds where id = ?::uuid", feed.ID)
			if err != nil {
				return err
			}
			alive, err := employerExists(ctx, employerID)
			if err != nil {
				return err
			}
			var nowID string
			if len(now) > 0 {
				nowID = str(now[0])
			}
			if alive && (nowID == "" || nowID == employerID) {
				break
			}
			if attempt >= 2 {
				return fmt.Errorf("employer of %s keeps moving (merges, splits?)", c.Key())
			}
			employerID = nowID
		}
		if employerID != "" && employerID != feedEmployer {
			if _, err := db.Exec(ctx, "update crawl.feeds set employer_id = ?::uuid, updated_at = now() where id = ?::uuid", employerID, feed.ID); err != nil {
				return err
			}
		}
		// The ATS's name for the company, asked once: kept as the board's name.
		if opts.Name != "" && feed.Name == nil {
			if _, err := db.Exec(ctx, "update crawl.feeds set name = ?, updated_at = now() where id = ?::uuid and name is null", opts.Name, feed.ID); err != nil {
				return err
			}
		}
		// The list's ETag goes with the job state it describes: one transaction (ListUnchanged relies on the pair).
		if opts.ListETag != str(feed.ListETag) {
			if _, err := db.Exec(ctx, "update crawl.feeds set list_etag = ?, updated_at = now() where id = ?::uuid", nullable(opts.ListETag), feed.ID); err != nil {
				return err
			}
		}

		// New and changed jobs. A row is rewritten only when something in it changes.
		placesChanged := false
		for i := 0; i < len(unique); i += chunk {
			part := unique[i:min(i+chunk, len(unique))]
			records := make([]jobRecord, len(part))
			for k, j := range part {
				records[k] = recordOf(j, feed.ID, employerID, opts)
			}
			type result struct {
				Inserted bool `db:"inserted"`
				Places   bool `db:"places"`
			}
			rows, err := db.Select[result](ctx, upsertSQL, string(normalize.JSJSON(records)))
			if err != nil {
				return err
			}
			for _, r := range rows {
				if r.Inserted {
					res.Added++
				} else {
					res.Updated++
				}
				if r.Places {
					placesChanged = true
				}
			}
		}

		// Still listed, row left as it is. Only one missed last time is written (its count back to 0).
		for i := 0; i < len(unchanged); i += chunk {
			if _, err := db.Exec(ctx, `update app.jobs set missed_checks = 0, last_seen_at = now()::timestamptz(3)
				where feed_id = ?::uuid and status = 'open' and missed_checks > 0 and identifier in (?)`,
				feed.ID, db.In(unchanged[i:min(i+chunk, len(unchanged))])); err != nil {
				return err
			}
		}

		// Open jobs this check didn't list. A partial list says nothing about the jobs it left out.
		var missed []string
		if !opts.Partial {
			listed := make([]string, 0, len(unique)+len(unchanged))
			for _, j := range unique {
				listed = append(listed, j.Identifier)
			}
			listed = append(listed, unchanged...)
			set, setArgs := missedOnce(cfg.CloseAfterMisses, deref(feed.LastOkAt))
			b, _ := json.Marshal(listed)
			missed, err = db.Select[string](ctx, `update app.jobs set `+set+`
				where feed_id = ?::uuid and status = 'open'
				  and identifier not in (select jsonb_array_elements_text(?::jsonb)) returning status`,
				append(setArgs, feed.ID, string(b))...)
			if err != nil {
				return err
			}
		}
		for _, s := range missed {
			if s == "closed" {
				res.Removed++
			}
		}
		res.Missed = len(missed) - res.Removed
		res.Total = len(unique) + len(unchanged)

		// What follows from the feed's jobs, worked out again only when they changed.
		if res.Added > 0 || res.Updated > 0 || res.Removed > 0 || employerID != feedEmployer {
			var descriptions []string
			if opts.Descriptions != nil {
				descriptions = opts.Descriptions()
			} else {
				for _, j := range unique {
					descriptions = append(descriptions, j.Description)
				}
			}
			if descriptions == nil {
				descriptions = []string{}
			}
			return refreshAfterChange(ctx, feed.ID, employerID, placesChanged || res.Removed > 0 || employerID != feedEmployer, descriptions)
		}
		return nil
	})
	return res, err
}

// ListUnchanged: the site answered that the feed's list is as it was at the
// last check that saved it whole (a 304): the jobs it listed stay as they are,
// and the open jobs it didn't list (each already missed at least once) are missed again.
func ListUnchanged(ctx context.Context, cfg config.Crawl, c schedule.Company) (SaveResult, error) {
	var res SaveResult
	err := db.Transaction(ctx, func(ctx context.Context) error {
		where, args := feedWhere(c)
		feeds, err := db.Select[feedRow](ctx, "select "+feedColumns+" from crawl.feeds where "+where+" limit 1", args...)
		if err != nil {
			return err
		}
		if len(feeds) == 0 {
			return fmt.Errorf("feed %s is not in crawl.feeds", c.Key())
		}
		feed := feeds[0]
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
		// The last whole list set every job it listed to missed_checks 0, so the rest are the ones above 0.
		set, setArgs := missedOnce(cfg.CloseAfterMisses, deref(feed.LastOkAt))
		missed, err := db.Select[string](ctx, `update app.jobs set `+set+`
			where feed_id = ?::uuid and status = 'open' and missed_checks > 0 returning status`, append(setArgs, feed.ID)...)
		if err != nil {
			return err
		}
		for _, s := range missed {
			if s == "closed" {
				res.Removed++
			}
		}
		res.Missed = len(missed) - res.Removed
		if res.Removed > 0 {
			if err := refreshAfterChange(ctx, feed.ID, employerID, true, nil); err != nil {
				return err
			}
		}
		res.Total, err = db.SelectOne[int](ctx, `select count(*)::int from app.jobs where feed_id = ?::uuid and status = 'open' and missed_checks = 0`, feed.ID)
		return err
	})
	return res, err
}

// missedOnce is the SET for one more check that didn't list the job: closed at
// CRAWL_CLOSE_AFTER_MISSES. lastOkAt: the board's good read before this check.
func missedOnce(closeAfterMisses int, lastOkAt time.Time) (string, []any) {
	seen, seenArgs := seenAtLastRead(lastOkAt)
	set := `missed_checks = missed_checks + 1,
		status = case when missed_checks + 1 >= ? then 'closed' else 'open' end,
		closed_at = case when missed_checks + 1 >= ? then now() else null end,
		last_seen_at = ` + seen
	return set, append([]any{closeAfterMisses, closeAfterMisses}, seenArgs...)
}

// refreshAfterChange: after a feed's jobs changed, its employer's places
// (places: only when its open jobs' places may have changed) and kind
// (descriptions: every listed job's text; nil = kind left as it is), and the
// feed's open-job count.
func refreshAfterChange(ctx context.Context, feedID, employerID string, places bool, descriptions []string) error {
	if employerID != "" {
		if places {
			if err := employers.RefreshPlaces(ctx, employerID); err != nil {
				return err
			}
		}
		if descriptions != nil {
			if _, err := employers.RefreshKind(ctx, employerID, descriptions); err != nil {
				return err
			}
		}
	}
	_, err := db.Exec(ctx, `update crawl.feeds set open_jobs = (select count(*)::int from app.jobs where feed_id = ?::uuid and status = 'open'),
		updated_at = now() where id = ?::uuid`, feedID, feedID)
	return err
}

// CleanupResult: company months written ("YYYY-MM-01"), long-closed jobs deleted.
type CleanupResult struct {
	Months  []string
	Deleted int
}

// Cleanup writes the company months that are due (shard 0), then deletes jobs
// closed longer than CRAWL_DELETE_CLOSED_AFTER_DAYS that nobody saved, only from built months.
func Cleanup(ctx context.Context, cfg config.Crawl, now time.Time) (CleanupResult, error) {
	var out CleanupResult
	if cfg.ShardIndex == 0 {
		m, err := months.BuildDue(ctx, now)
		if err != nil {
			return out, err
		}
		out.Months = m
	}
	n, err := DeleteClosedJobs(ctx, now, cfg.DeleteClosedAfterDays)
	out.Deleted = n
	return out, err
}

const deleteBatch = 5000

// DeleteClosedJobs deletes jobs closed `days` ago that nobody saved, in
// batches, a batch per transaction; only jobs closed in a month whose company
// months are written, so none is lost to them. People's rows on them go back
// to their page's key. Rows another transaction holds (a merge moving them)
// are skipped, never waited for, so the two can't deadlock; skipped ones go next hour.
func DeleteClosedJobs(ctx context.Context, now time.Time, days int) (int, error) {
	built, ok, err := months.DeletableBefore(ctx)
	if err != nil || !ok {
		return 0, err
	}
	before := now.Add(-time.Duration(days) * 24 * time.Hour)
	deleted := 0
	for {
		var gone int
		err := db.Transaction(ctx, func(ctx context.Context) error {
			ids, err := db.Select[string](ctx, `delete from app.jobs where id in (
				select j.id from app.jobs j
				where j.status = 'closed' and j.closed_at <= ? and j.closed_at < ?
				  and not exists (select 1 from app.saved_jobs s where s.job_id = j.id and s.status = 'saved')
				limit ? for update skip locked)
				returning id::text`, before, built, deleteBatch)
			if err != nil {
				return err
			}
			gone = len(ids)
			return jobkeys.RekeyToPages(ctx, ids)
		})
		if err != nil {
			return deleted, err
		}
		deleted += gone
		if gone < deleteBatch {
			return deleted, nil
		}
	}
}

// TenantEmployer: for a board of a multi-board account (Source.TenantOf), the
// employer another board of that account already has. A hint only: the save
// decides under its lock.
func TenantEmployer(ctx context.Context, c schedule.Company) (string, error) {
	s, err := sources.For(c.Source)
	if err != nil || s.TenantOf == nil {
		return "", nil
	}
	tenant := s.TenantOf(c.Company)
	if tenant == "" {
		return "", nil
	}
	return tenantEmployerOf(ctx, c.Source, tenant)
}

func tenantEmployerOf(ctx context.Context, source job.ATS, tenant string) (string, error) {
	ids, err := db.Select[string](ctx, `select employer_id::text from crawl.feeds
		where source = ? and slug like ? and employer_id is not null limit 1`, string(source), likeEscaped(tenant)+"/%")
	if err != nil || len(ids) == 0 {
		return "", err
	}
	return ids[0], nil
}

// likeEscaped is a literal for LIKE: its wildcards (and the escape character) escaped.
func likeEscaped(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// TwinBoard: another active board of the feed's ATS whose open jobs are
// exactly these (ids and titles): "recruitee:transperfect", or "". Only on an
// ATS with platform-wide job ids, and for MinTwinJobs or more.
func TwinBoard(ctx context.Context, c schedule.Company, list []job.Posting) (string, error) {
	s, err := sources.For(c.Source)
	if err != nil || !s.GlobalJobIDs {
		return "", nil
	}
	type entry struct {
		Identifier string `json:"identifier"`
		Title      string `json:"title"`
	}
	ids := map[string]bool{}
	entries := make([]entry, len(list))
	for i, j := range list {
		ids[j.Identifier] = true
		entries[i] = entry{j.Identifier, jsLower(jsTrim(j.Title))}
	}
	n := len(ids)
	if n < employers.MinTwinJobs {
		return "", nil
	}
	b, _ := json.Marshal(entries)
	slugs, err := db.Select[string](ctx, `
		select f.slug from jsonb_to_recordset(?::jsonb) as l(identifier text, title text)
		join app.jobs j on j.identifier = l.identifier and j.status = 'open' and lower(j.title) = l.title
		join crawl.feeds f on f.id = j.feed_id and f.source = ? and f.slug <> ? and f.status = 'active'
		group by f.id, f.slug having count(distinct l.identifier) = ?
		  and (select count(*) from app.jobs o where o.feed_id = f.id and o.status = 'open') = ?
		order by min(f.created_at) limit 1`, string(b), string(c.Source), c.Company, n, n)
	if err != nil || len(slugs) == 0 {
		return "", err
	}
	return schedule.Key(c.Source, slugs[0]), nil
}

func jsTrim(s string) string  { return strings.TrimSpace(s) }
func jsLower(s string) string { return strings.ToLower(s) }

// employerFor finds a new board's employer: another board's of its ATS
// account, an existing one with its website, or a new one. Joining needs two
// strong signals and none against (identity.Judge): tenant + name, or website
// + name. A near-miss gives the board an employer of its own (without the
// website), and is logged in crawl.employer_joins, as every join is.
// givenName: the board's name from the ATS or the seed list. A website that
// only names the board (WebsiteJoins false) is no evidence: kept only when no
// employer has it, and never joins.
func employerFor(ctx context.Context, c schedule.Company, feedID string, list []job.Posting, givenName string, known SaveOptions) (string, error) {
	src, err := sources.For(c.Source)
	if err != nil {
		return "", err
	}
	// One name across the feed's jobs is the company's; several means the board's own name fits better; none, its id.
	names := map[string]bool{}
	var only string
	for _, j := range list {
		if n := j.HiringOrganization.Name; n != "" {
			names[n] = true
			only = n
		}
	}
	host := identity.BoardHost(c.Company)
	var idName string
	switch {
	case host != "":
		idName = identity.BoardIDName(c.Source, c.Company)
	case src.NameOf != nil && src.NameOf(c.Company) != "":
		idName = src.NameOf(c.Company)
	default:
		idName = c.Company
	}
	name := only
	if len(names) != 1 {
		name = givenName
		if name == "" {
			name = idName
		}
	}
	tenant := ""
	if src.TenantOf != nil {
		tenant = src.TenantOf(c.Company)
	}
	sameAsList := make([]string, len(list))
	for i, j := range list {
		sameAsList[i] = site.WebsiteFrom(j.HiringOrganization.SameAs)
	}
	sameAs := site.MostCommon(sameAsList)
	website := sameAs
	if website == "" {
		website = site.WebsiteFrom(known.Website)
	}
	board := identity.Evidence{Name: name, NameFromID: len(names) != 1 && givenName == "", Host: host}
	if tenant != "" {
		board.Tenant = string(c.Source) + ":" + tenant
	}
	if sameAs != "" || known.WebsiteJoins {
		board.Website = website
	}
	logo := known.Logo
	for _, j := range list {
		if j.HiringOrganization.Logo != "" {
			logo = j.HiringOrganization.Logo
			break
		}
	}
	logJoin := func(kind identity.JoinKind, employerID string, other identity.EmployerEvidence, evidence string, v identity.Verdict) error {
		j := identity.Join{Kind: kind, FeedID: feedID, EmployerID: employerID, Evidence: identity.Describe(v) + " " + evidence,
			BoardName: name, EmployerName: other.Name, Reason: "crawler"}
		if kind == identity.KindRefused {
			j.OtherID = other.ID
		}
		return identity.Log(ctx, j)
	}
	// own makes a new employer for the board: with the website unless that belongs to an employer it didn't join ("" on a conflict).
	own := func(withWebsite bool) (string, error) {
		var w any
		if withWebsite {
			w = nullable(website)
		}
		ids, err := db.Select[string](ctx, `insert into app.employers (name, logo_url, website) values (?, ?, ?)
			on conflict (website) do nothing returning id::text`, name, nullable(logo), w)
		if err != nil || len(ids) == 0 {
			return "", err
		}
		return ids[0], nil
	}
	ownAnyway := func() (string, error) {
		id, err := own(true)
		if err != nil || id != "" {
			return id, err
		}
		return own(false)
	}

	if board.Tenant != "" {
		// Lock order: the tenant's lock, then the employers'. Held to commit, so two
		// boards of one account saved at once don't both make an employer.
		if err := locks.Take(ctx, locks.Tenant, board.Tenant, locks.Exclusive); err != nil {
			return "", err
		}
		ownerID, err := tenantEmployerOf(ctx, c.Source, tenant)
		if err != nil {
			return "", err
		}
		owner, ok, err := identity.EmployerOf(ctx, ownerID)
		if err != nil {
			return "", err
		}
		if ok {
			// The account's employer was named by one of its boards: from the same id, for an ATS whose jobs name no one.
			v := identity.Judge(board, identity.Evidence{Name: owner.Name, NameFromID: true, Tenant: board.Tenant, LinkedIn: owner.LinkedIn, Website: owner.Website})
			if v.Join {
				return owner.ID, logJoin(identity.KindTenant, owner.ID, owner, board.Tenant, v)
			}
			apart, err := ownAnyway()
			if err != nil {
				return "", err
			}
			return apart, logJoin(identity.KindRefused, apart, owner, board.Tenant, v)
		}
	}
	// No website, or one that is no evidence: kept when nobody has it.
	if board.Website == "" {
		if website != "" {
			if id, err := own(true); err != nil || id != "" {
				return id, err
			}
		}
		return own(false)
	}
	// Only ever an insert, so no website lock: on a conflict the owner is read instead,
	// and an owner merged away between the two is inserted again.
	for attempt := 0; attempt < 3; attempt++ {
		made, err := own(true)
		if err != nil || made != "" {
			return made, err
		}
		ownerIDs, err := db.Select[string](ctx, "select id::text from app.employers where website = ?", board.Website)
		if err != nil {
			return "", err
		}
		if len(ownerIDs) == 0 {
			continue
		}
		owner, ok, err := identity.EmployerOf(ctx, ownerIDs[0])
		if err != nil {
			return "", err
		}
		if !ok {
			continue
		}
		v := identity.Judge(board, owner.Evidence)
		if v.Join {
			return owner.ID, logJoin(identity.KindWebsite, owner.ID, owner, board.Website, v)
		}
		apart, err := own(false)
		if err != nil {
			return "", err
		}
		return apart, logJoin(identity.KindRefused, apart, owner, board.Website, v)
	}
	return "", fmt.Errorf("employer for %s keeps disappearing (merges?)", board.Website)
}

// jobRecord is one app.jobs row for the upsert, as JSON for jsonb_to_recordset (absent = null).
type jobRecord struct {
	FeedID             string            `json:"feed_id"`
	Identifier         string            `json:"identifier"`
	EmployerID         *string           `json:"employer_id"`
	Fingerprint        string            `json:"fingerprint"`
	Title              string            `json:"title"`
	Description        string            `json:"description"`
	URL                string            `json:"url"`
	ApplyURL           *string           `json:"apply_url"`
	DatePosted         *string           `json:"date_posted"`
	ValidThrough       *string           `json:"valid_through"`
	EmploymentType     []string          `json:"employment_type"`
	SalaryMin          *float64          `json:"salary_min"`
	SalaryMax          *float64          `json:"salary_max"`
	SalaryCurrency     *string           `json:"salary_currency"`
	SalaryUnit         *string           `json:"salary_unit"`
	WorkplaceType      *string           `json:"workplace_type"`
	Category           *string           `json:"category"`
	Seniority          *string           `json:"seniority"`
	Language           *string           `json:"language"`
	VisaSponsorship    *string           `json:"visa_sponsorship"`
	ExperienceYears    *int              `json:"experience_years"`
	EducationLevel     *string           `json:"education_level"`
	Skills             []string          `json:"skills"`
	RequiredLanguages  []string          `json:"required_languages"`
	PreferredLanguages []string          `json:"preferred_languages"`
	ApplicantLocations []string          `json:"applicant_locations"`
	Locations          []job.Place       `json:"locations"`
	WorkHours          *string           `json:"work_hours"`
	Department         *string           `json:"department"`
	Industry           *string           `json:"industry"`
	ContentHash        string            `json:"content_hash"`
	ListingHash        *string           `json:"listing_hash"`
	Stated             *normalize.Stated `json:"stated"`
	PreExisting        bool              `json:"pre_existing"`
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func recordOf(j job.Posting, feedID, employerID string, opts SaveOptions) jobRecord {
	r := jobRecord{
		FeedID:             feedID,
		Identifier:         j.Identifier,
		EmployerID:         ptr(employerID),
		Fingerprint:        employers.Fingerprint(employerID, j.Title, j.JobLocation),
		Title:              j.Title,
		Description:        j.Description,
		URL:                j.URL,
		ApplyURL:           ptr(j.ApplyURL),
		DatePosted:         jsDate(j.DatePosted),
		ValidThrough:       jsDate(j.ValidThrough),
		EmploymentType:     []string{},
		WorkplaceType:      ptr(string(j.WorkplaceType)),
		Category:           ptr(string(j.Category)),
		Seniority:          ptr(string(j.Seniority)),
		Language:           ptr(j.Language),
		VisaSponsorship:    ptr(string(j.VisaSponsorship)),
		ExperienceYears:    j.ExperienceYears,
		EducationLevel:     ptr(string(j.EducationLevel)),
		Skills:             append([]string{}, j.Skills...),
		RequiredLanguages:  append([]string{}, j.RequiredLanguages...),
		PreferredLanguages: append([]string{}, j.PreferredLanguages...),
		ApplicantLocations: []string{},
		Locations:          []job.Place{},
		WorkHours:          ptr(j.WorkHours),
		Department:         ptr(j.OccupationalCategory),
		Industry:           ptr(j.Industry),
		ContentHash:        ContentHash(j),
		ListingHash:        ptr(opts.Hashes[j.Identifier]),
		PreExisting:        opts.PreExisting,
	}
	for _, t := range j.EmploymentType {
		r.EmploymentType = append(r.EmploymentType, string(t))
	}
	r.ApplicantLocations = append(r.ApplicantLocations, j.ApplicantLocationRequirements...)
	r.Locations = append(r.Locations, j.JobLocation...)
	if s := j.BaseSalary; s != nil {
		r.SalaryMin, r.SalaryMax = money(s.MinValue), money(s.MaxValue)
		r.SalaryCurrency, r.SalaryUnit = ptr(s.Currency), ptr(string(s.UnitText))
	}
	if s, ok := opts.Stated[j.Identifier]; ok {
		r.Stated = &s
	}
	return r
}

// money: numeric(12,2); anything that won't fit is junk, not a salary (0 is unknown).
func money(n float64) *float64 {
	if n > 0 && n < 1e10 {
		return &n
	}
	return nil
}

// jsDate reads a date as JavaScript's Date.parse did for the dates sources give
// (ISO 8601: a date alone is UTC midnight), as an ISO time in UTC; nil when unreadable.
func jsDate(s string) *string {
	if s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z0700", "2006-01-02T15:04Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			out := t.UTC().Format("2006-01-02T15:04:05.000Z")
			return &out
		}
	}
	// A date-time without an offset is local time to JavaScript: the server runs in UTC.
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			out := t.UTC().Format("2006-01-02T15:04:05.000Z")
			return &out
		}
	}
	return nil
}

// ContentHash is everything a reader sees, in a fixed order, hashed exactly as
// the TypeScript crawler did. When it changes, a check rewrites the job's row
// even if its listing hash didn't. Sighting times are deliberately not in it,
// nor the facts read only from the text (language, visa, experience,
// schooling, skills, spoken languages): the text is already in it.
func ContentHash(j job.Posting) string {
	n := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	num := func(f float64) any {
		if f == 0 {
			return nil
		}
		return json.Number(strconv.FormatFloat(f, 'f', -1, 64))
	}
	o := j.HiringOrganization
	salary := []any{nil, nil, nil, nil}
	if s := j.BaseSalary; s != nil {
		salary = []any{n(s.Currency), num(s.MinValue), num(s.MaxValue), n(string(s.UnitText))}
	}
	places := make([]any, len(j.JobLocation))
	for i, p := range j.JobLocation {
		places[i] = []any{n(p.AddressLocality), n(p.AddressRegion), n(p.AddressCountry)}
	}
	types := make([]any, len(j.EmploymentType))
	for i, t := range j.EmploymentType {
		types[i] = string(t)
	}
	applicants := make([]any, len(j.ApplicantLocationRequirements))
	for i, a := range j.ApplicantLocationRequirements {
		applicants[i] = a
	}
	sum := sha256.Sum256(normalize.JSJSON([]any{
		j.Title,
		j.Description,
		j.URL,
		n(j.ApplyURL),
		n(j.DatePosted),
		n(j.ValidThrough),
		[]any{n(o.Name), n(o.SameAs), n(o.Logo)},
		types,
		salary,
		places,
		applicants,
		n(j.WorkHours),
		n(j.OccupationalCategory),
		n(j.Industry),
		n(string(j.WorkplaceType)),
		n(string(j.Category)),
		n(string(j.Seniority)),
	}))
	return hex.EncodeToString(sum[:])
}

// The upsert of one chunk of jobs (? = the rows as a JSON array of jobRecord).
// Only an inserted row takes pre_existing and repost_of (the latest closed job
// with its fingerprint: the posting a new one repeats). A row is rewritten only
// when its listing hash, content, status, misses or employer changed; updated_at
// moves only when what the posting says changed (its words, links and dates, and
// what its site stated), never the values our rules read from it.
const upsertSQL = `
insert into app.jobs as j (feed_id, identifier, employer_id, fingerprint, title, description, url, apply_url,
	date_posted, valid_through, employment_type, salary_min, salary_max, salary_currency, salary_unit,
	workplace_type, category, seniority, language, visa_sponsorship, experience_years, education_level, skills,
	required_languages, preferred_languages,
	applicant_locations, locations, work_hours, department, industry, content_hash, status, missed_checks,
	closed_at, listing_hash, stated, pre_existing, repost_of)
select r.feed_id, r.identifier, r.employer_id, r.fingerprint, r.title, r.description, r.url, r.apply_url,
	r.date_posted, r.valid_through, r.employment_type, r.salary_min, r.salary_max, r.salary_currency, r.salary_unit,
	r.workplace_type, r.category, r.seniority, r.language, r.visa_sponsorship, r.experience_years, r.education_level, r.skills,
	r.required_languages, r.preferred_languages,
	r.applicant_locations, r.locations, r.work_hours, r.department, r.industry, r.content_hash, 'open', 0,
	null, r.listing_hash, r.stated, r.pre_existing,
	(select o.id from app.jobs o where o.fingerprint = r.fingerprint and o.status = 'closed' order by o.closed_at desc limit 1)
from jsonb_to_recordset(?::jsonb) as r(feed_id uuid, identifier text, employer_id uuid, fingerprint text, title text,
	description text, url text, apply_url text, date_posted timestamptz, valid_through timestamptz, employment_type text[],
	salary_min numeric, salary_max numeric, salary_currency text, salary_unit text, workplace_type text, category text,
	seniority text, language text, visa_sponsorship text, experience_years smallint, education_level text, skills text[],
	required_languages text[], preferred_languages text[],
	applicant_locations text[], locations jsonb, work_hours text, department text, industry text, content_hash text,
	listing_hash text, stated jsonb, pre_existing boolean)
on conflict (feed_id, identifier) do update set
	employer_id = excluded.employer_id, fingerprint = excluded.fingerprint, title = excluded.title,
	description = excluded.description, url = excluded.url, apply_url = excluded.apply_url,
	date_posted = excluded.date_posted, valid_through = excluded.valid_through, employment_type = excluded.employment_type,
	salary_min = excluded.salary_min, salary_max = excluded.salary_max, salary_currency = excluded.salary_currency,
	salary_unit = excluded.salary_unit, workplace_type = excluded.workplace_type, category = excluded.category,
	seniority = excluded.seniority, language = excluded.language, visa_sponsorship = excluded.visa_sponsorship,
	experience_years = excluded.experience_years, education_level = excluded.education_level, skills = excluded.skills,
	required_languages = excluded.required_languages, preferred_languages = excluded.preferred_languages,
	applicant_locations = excluded.applicant_locations, locations = excluded.locations, work_hours = excluded.work_hours,
	department = excluded.department, industry = excluded.industry, content_hash = excluded.content_hash,
	listing_hash = excluded.listing_hash, stated = excluded.stated,
	status = 'open', missed_checks = 0, closed_at = null,
	reopened_at = case when j.status <> 'open' then now() else j.reopened_at end,
	last_seen_at = now()::timestamptz(3),
	updated_at = case when j.title is distinct from excluded.title
		or j.description is distinct from excluded.description
		or j.url is distinct from excluded.url
		or j.apply_url is distinct from excluded.apply_url
		or j.date_posted is distinct from excluded.date_posted
		or j.valid_through is distinct from excluded.valid_through
		or (j.stated is not null and j.stated is distinct from excluded.stated)
		then now() else j.updated_at end
where j.listing_hash is distinct from excluded.listing_hash
	or j.content_hash is distinct from excluded.content_hash
	or j.status <> 'open'
	or j.missed_checks <> 0
	or j.employer_id is distinct from excluded.employer_id
returning (xmax = 0) as inserted,
	(old.status is distinct from 'open' or old.locations is distinct from new.locations
	 or old.employer_id is distinct from new.employer_id) as places`
