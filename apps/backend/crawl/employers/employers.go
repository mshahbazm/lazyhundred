// Package employers gives an employer its website, merges two employers that
// turn out to be one company, and retires a board that lists what another
// board already lists (retire.go). employers.website is unique: when the
// website found for one employer already belongs to another, they are the
// same company on two boards, so the first is folded into the second (when
// the caller allows it). A shared website merges only with a second signal
// agreeing and none against (identity.Judge); otherwise both stay as they are
// ("refused"). Every merge is written to crawl.employer_merges, to be checked
// and undone, and, like every join, to crawl.employer_joins.
//
// Locks (app/crawl/locks), always in this order (no path takes them the other way round):
//  1. website <domain>   advisory, exclusive: SetWebsite only
//  2. tenant <ats:id>    advisory, exclusive: a crawler save of a new board of
//     a multi-board account (the store's employerFor)
//  3. employer <id>      advisory: shared by every crawler save once it knows
//     its employer (the store's saveJobs), exclusive here, several in id order
//  4. rows (jobs, employers, feeds, …), only after 3.
//
// A save and a merge of the same employer never hold rows at once (3 keeps
// them apart), so they can't deadlock on rows; a save that finds its employer
// merged away follows its feed to the employer it was merged into.
// A crawler save that makes a new employer inserts its website without lock 1:
// it only ever inserts, and on a unique conflict reads the owner instead, so
// here a website's owner can still appear (or a merge elsewhere remove it)
// between reading it and locking it. The owner is read again under lock 3, and
// a change starts the transaction over.
// Job rows: a merge locks the ones it moves (LockJobs); the hourly deletion of
// long-closed jobs skips rows someone holds (SKIP LOCKED) and never waits, so
// the order either locks in doesn't matter and the two can't deadlock; a
// deadlock or a unique conflict anyway (a race above) is retried, the whole
// transaction.
package employers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/crawl/identity"
	"app/crawl/job"
	"app/crawl/locks"
	"app/crawl/months"
	"app/models"
	"app/pg"
)

const (
	chunk = 500
	tries = 3
)

// WebsiteResult says what SetWebsite did. set / merged / unchanged / gone: as
// said; taken: another employer has it and merging wasn't allowed; refused:
// another employer has it but no second signal agrees, or one disagrees
// (identity.Judge; logged).
type WebsiteResult string

const (
	WebsiteSet       WebsiteResult = "set"
	WebsiteMerged    WebsiteResult = "merged"
	WebsiteUnchanged WebsiteResult = "unchanged"
	WebsiteGone      WebsiteResult = "gone"
	WebsiteTaken     WebsiteResult = "taken"
	WebsiteRefused   WebsiteResult = "refused"
)

// WebsiteOptions say how SetWebsite treats a website another employer has, or one already set.
type WebsiteOptions struct {
	// Reason: what found the website, for the merge log ("crawl:websites jobs").
	Reason string
	// Replace a website already set (tidying one stored in an older form).
	Replace bool
	// NoMerge: when another employer has the website, leave both as they are ("taken") instead of merging into it.
	NoMerge bool
}

// errOwnerChanged: the owner changed between reading it and locking it: start over.
var errOwnerChanged = errors.New("employers: the website's owner changed meanwhile")

// SetWebsite sets an employer's website (a bare domain, see site.WebsiteFrom),
// in one transaction. If another employer already has it, this one is merged
// into that one ("merged"), or left alone when NoMerge ("taken"). An employer
// that already has a website keeps it unless Replace.
func SetWebsite(ctx context.Context, employerID, website string, opts WebsiteOptions) (WebsiteResult, error) {
	for attempt := 1; ; attempt++ {
		result, err := db.TransactionValue(ctx, func(ctx context.Context) (WebsiteResult, error) {
			return setOnce(ctx, employerID, website, opts)
		})
		if err == nil || attempt >= tries || !retryable(err) {
			return result, err
		}
		time.Sleep(time.Duration(100*attempt) * time.Millisecond)
	}
}

// retryable: the owner changed, a deadlock, or a unique conflict (a crawler save inserted the website meanwhile).
func retryable(err error) bool {
	return errors.Is(err, errOwnerChanged) || db.IsUniqueViolation(err) || db.FailureOf(err) == db.Deadlock
}

func setOnce(ctx context.Context, employerID, website string, opts WebsiteOptions) (WebsiteResult, error) {
	// 1. One website writer at a time, so two employers can't both take it here.
	if err := locks.Take(ctx, locks.EmployerWebsite, website, locks.Exclusive); err != nil {
		return "", err
	}
	ownerOf := func() (string, error) {
		ids, err := db.Select[string](ctx, `select id::text from app.employers where website = ?`, website)
		if err != nil || len(ids) == 0 {
			return "", err
		}
		return ids[0], nil
	}
	owner, err := ownerOf()
	if err != nil {
		return "", err
	}
	// 3. Both employers, exclusive: waits for crawler saves of either to commit, and holds new ones off.
	ids := []string{employerID}
	if owner != "" {
		ids = append(ids, owner)
	}
	if err := locks.Employers(ctx, ids, locks.Exclusive); err != nil {
		return "", err
	}
	// A crawler save may have made the owner, or a merge removed it, before the lock: start over.
	if now, err := ownerOf(); err != nil {
		return "", err
	} else if now != owner {
		return "", errOwnerChanged
	}
	self, ok, err := identity.EmployerOf(ctx, employerID)
	if err != nil {
		return "", err
	}
	if !ok {
		return WebsiteGone, nil
	}
	if self.Website == website || (self.Website != "" && !opts.Replace) {
		return WebsiteUnchanged, nil
	}
	if owner != "" {
		if opts.NoMerge {
			return WebsiteTaken, nil
		}
		// The website found for this one is one signal; a second must agree, and none disagree.
		into, _, err := identity.EmployerOf(ctx, owner)
		if err != nil {
			return "", err
		}
		withSite := self.Evidence
		withSite.Website = website
		v := identity.Judge(withSite, into.Evidence)
		if !v.Join {
			// crawl:websites asks again on every run: one row per refusal, not one per run.
			before, err := identity.RefusedBefore(ctx, employerID, owner, website)
			if err != nil {
				return "", err
			}
			if !before {
				err := identity.Log(ctx, identity.Join{
					Kind:         identity.KindRefused,
					EmployerID:   employerID,
					OtherID:      owner,
					Evidence:     identity.Describe(v) + " " + website,
					BoardName:    self.Name,
					EmployerName: into.Name,
					Reason:       opts.Reason,
				})
				if err != nil {
					return "", err
				}
			}
			return WebsiteRefused, nil
		}
		if err := Merge(ctx, employerID, owner, Why{Website: website, Reason: opts.Reason, Signals: identity.Describe(v)}); err != nil {
			return "", err
		}
		return WebsiteMerged, nil
	}
	if _, err := db.Exec(ctx, `update app.employers set website = ?, updated_at = now() where id = ?::uuid`, website, employerID); err != nil {
		return "", err
	}
	// The website's country domain says where the company is based.
	return WebsiteSet, RefreshPlaces(ctx, employerID)
}

// Why a merge happens, for its log.
type Why struct {
	Website string
	Reason  string
	// Signals: the signals that agreed (identity.Describe).
	Signals string
}

// Merge folds employer fromID into intoID: its boards, jobs (with their
// duplicate fingerprints, which include the employer), checked sites and
// prepared applications move over, its company months fold into intoID's
// (months.Fold); what intoID lacks (logo, industry, size, kind, the
// homepage's company details) is taken from it, and its job facts are due a
// recount; then it is deleted, and the merge logged (crawl.employer_merges,
// with what moved, and crawl.employer_joins). Callers decide it is one
// company (identity.Judge); this doesn't check. Call inside a transaction
// holding both employers' locks (locks.Employers, exclusive).
func Merge(ctx context.Context, fromID, intoID string, why Why) error {
	if fromID == intoID {
		return nil
	}
	froms, err := db.Select[models.Employer](ctx, `select * from app.employers where id = ?::uuid`, fromID)
	if err != nil || len(froms) == 0 {
		return err
	}
	// The row as it was, for crawl.employer_merges (camelCase keys, as the TypeScript crawler writes it).
	snapshot, err := json.Marshal(froms[0])
	if err != nil {
		return err
	}
	moving, err := LockJobs(ctx, `employer_id = ?::uuid`, fromID)
	if err != nil {
		return err
	}
	move := func(table string) ([]string, error) {
		return db.Select[string](ctx, `update `+table+` set employer_id = ?::uuid where employer_id = ?::uuid returning id::text`, intoID, fromID)
	}
	movedFeeds, err := move("crawl.feeds")
	if err != nil {
		return err
	}
	movedSites, err := move("crawl.sites")
	if err != nil {
		return err
	}
	movedApplications, err := move("app.prepared_applications")
	if err != nil {
		return err
	}
	if err := MoveJobs(ctx, moving, intoID); err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		update app.employers e set
		  -- The kept one's logo, unless it has none or only its site's icon and the other has a better one.
		  logo_url = case when e.logo_url is null or (e.logo_source = 'favicon' and f.logo_url is not null) then f.logo_url else e.logo_url end,
		  logo_source = case when e.logo_url is null or (e.logo_source = 'favicon' and f.logo_url is not null) then f.logo_source else e.logo_source end,
		  industry = coalesce(e.industry, f.industry),
		  size = case when e.size_source = 'stated' or f.size_source is distinct from 'stated' then e.size else f.size end,
		  size_source = case when e.size_source = 'stated' or f.size_source is distinct from 'stated' then e.size_source else f.size_source end,
		  kind = case when e.kind = 'unknown' then f.kind else e.kind end,
		  description = coalesce(e.description, f.description),
		  links = f.links || e.links,
		  founded_year = coalesce(e.founded_year, f.founded_year),
		  employee_count = coalesce(e.employee_count, f.employee_count),
		  address = coalesce(e.address, f.address),
		  facts_at = null, -- its jobs changed: recount (the enricher's facts)
		  updated_at = now()
		from app.employers f
		where e.id = ?::uuid and f.id = ?::uuid`, intoID, fromID)
	if err != nil {
		return err
	}
	if err := months.Fold(ctx, fromID, intoID); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `delete from app.employers where id = ?::uuid`, fromID); err != nil {
		return err
	}
	if err := RefreshPlaces(ctx, intoID); err != nil {
		return err
	}
	_, err = db.Exec(ctx, `insert into crawl.employer_merges
		(from_id, into_id, website, reason, from_employer, feed_ids, site_ids, application_ids, jobs)
		values (?::uuid, ?::uuid, ?, ?, ?::jsonb, ?::uuid[], ?::uuid[], ?::uuid[], ?)`,
		fromID, intoID, null(why.Website), why.Reason, string(snapshot),
		pg.Strings(movedFeeds), pg.Strings(movedSites), pg.Strings(movedApplications), len(moving))
	if err != nil {
		return err
	}
	evidence := why.Signals
	if why.Website != "" {
		evidence += " " + why.Website
	}
	intoName, err := Name(ctx, intoID)
	if err != nil {
		return err
	}
	return identity.Log(ctx, identity.Join{
		Kind:         identity.KindMerge,
		EmployerID:   intoID,
		OtherID:      fromID,
		Evidence:     evidence,
		BoardName:    froms[0].Name,
		EmployerName: intoName,
		Reason:       why.Reason,
	})
}

// MovingJob is a job about to change employer: what its fingerprint is made of.
type MovingJob struct {
	ID        string               `db:"id"`
	Title     string               `db:"title"`
	Locations db.JSON[[]job.Place] `db:"locations"`
}

// LockJobs reads the jobs matching where (SQL over app.jobs, with its
// arguments), row-locked in id order. The hourly deletion of closed jobs skips
// locked rows, so it never waits on these (see the package comment).
func LockJobs(ctx context.Context, where string, args ...any) ([]MovingJob, error) {
	return db.Select[MovingJob](ctx, `select id::text, title, locations from app.jobs where `+where+` order by id for update`, args...)
}

// MoveJobs gives jobs (locked by LockJobs) to another employer, with their
// duplicate fingerprints, which include it.
func MoveJobs(ctx context.Context, moving []MovingJob, intoID string) error {
	for i := 0; i < len(moving); i += chunk {
		part := moving[i:min(i+chunk, len(moving))]
		values := make([]string, len(part))
		args := []any{intoID}
		for k, j := range part {
			values[k] = "(?::uuid, ?)"
			args = append(args, j.ID, Fingerprint(intoID, j.Title, j.Locations.V))
		}
		_, err := db.Exec(ctx, `update app.jobs set employer_id = ?::uuid, fingerprint = v.fp
			from (values `+strings.Join(values, ", ")+`) as v(id, fp)
			where app.jobs.id = v.id`, args...)
		if err != nil {
			return err
		}
	}
	return nil
}

// Name is an employer's name ("" when there is no such employer).
func Name(ctx context.Context, id string) (string, error) {
	e, _, err := identity.EmployerOf(ctx, id)
	return e.Name, err
}
