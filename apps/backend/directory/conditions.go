package directory

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/company"
	"app/models"
	"app/plans"
)

// Reader is who reads the directory: their id (saved and dismissed jobs, the
// reports; the zero id is nobody, whose marks are none) and whether their
// plan shows jobs the day they are posted. A free account sees a job
// plans.FreeJobDelay after it was posted (or found, if undated).
// Guests wait plans.GuestJobDelay. Their reads are bounded by guestTimeout.
type Reader struct {
	ID    uuid.UUID
	Fresh bool
	Guest bool
	Now   time.Time
	board bool // select only the fields displayed by the dashboard list
}

// ReaderOf is the signed-in person reading at now. Nobody signed in is a
// bug in the route (a /v1 route that lost its sign-in), never a guest: a
// guest's reader is chosen on purpose (GuestReader), so no route serves
// guest results without meaning to.
func ReaderOf(user *models.User, now time.Time) Reader {
	if user == nil {
		panic("directory: ReaderOf needs a signed-in person; a guest reads with GuestReader")
	}
	plan := user.PlanDates().At(now).Plan
	return Reader{ID: user.ID, Fresh: plan == plans.Pro, Now: now}
}

// GuestReader is someone not signed in, reading the public board at now.
func GuestReader(now time.Time) Reader { return Reader{Guest: true, Now: now} }

// guestTimeout bounds each read a guest makes (a list, one job), so a heavy
// search fails fast instead of piling up behind others. Postgres stops the
// statements too (limitStatements), not only the wait for them.
// guestRelevanceTimeout is the same for a search by relevance only: it runs
// the words and the meaning lanes (up to 2 s) and then the reranker, and at
// launch a slow answer is better than none.
const (
	guestTimeout          = 2 * time.Second
	guestRelevanceTimeout = 2800 * time.Millisecond
)

// listTimeout is the time a guest's read of the list q has.
func listTimeout(q Query) time.Duration {
	if q.Sort == Relevance {
		return guestRelevanceTimeout
	}
	return guestTimeout
}

// ErrTooSlow marks a read cut off by its time limit. The board offers
// a retry, and API callers receive a 503 with code TOO_SLOW.
var ErrTooSlow error = &web.Error{Status: http.StatusServiceUnavailable, Message: "TOO_SLOW"}

// bound is ctx with the reader's time limit (guestTimeout for a guest, none
// for anyone else), and done, deferred with the read's error: it ends the
// limit and turns a read the limit cut off into ErrTooSlow.
func (r Reader) bound(ctx context.Context) (_ context.Context, done func(*error)) {
	return r.boundFor(ctx, guestTimeout)
}

// boundFor is bound with a guest's limit given (listTimeout).
func (r Reader) boundFor(ctx context.Context, limit time.Duration) (_ context.Context, done func(*error)) {
	if !r.Guest {
		return ctx, func(*error) {}
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	return ctx, func(err *error) {
		if *err != nil && (errors.Is(ctx.Err(), context.DeadlineExceeded) || tookTooLong(*err)) {
			*err = ErrTooSlow
		}
		cancel()
	}
}

// somebody says the reader has marks of their own (saved, dismissed): not a
// guest.
func (r Reader) somebody() bool { return r.ID != uuid.Nil() }

// Delay is also shown when a date filter asks only for jobs that are too recent.
func (r Reader) Delay() time.Duration {
	if r.Fresh {
		return 0
	}
	if r.Guest {
		return plans.GuestJobDelay
	}
	return plans.FreeJobDelay
}

func (r Reader) cutoff() time.Time { return r.Now.Add(-r.Delay()) }

// clause is a piece of SQL with its ? arguments.
type clause struct {
	sql  string
	args []any
}

func cond(sql string, args ...any) clause { return clause{sql, args} }

func (c clause) not() clause { return clause{"not (" + c.sql + ")", c.args} }

// joined is clauses combined with AND, as one clause.
func joined(cs []clause) clause {
	if len(cs) == 0 {
		return cond("true")
	}
	parts := make([]string, len(cs))
	var args []any
	for i, c := range cs {
		parts[i] = "(" + c.sql + ")"
		args = append(args, c.args...)
	}
	return clause{strings.Join(parts, " and "), args}
}

// where adds the clauses to a query.
func where(q *db.Query, cs []clause) *db.Query {
	for _, c := range cs {
		q = q.WhereRaw(c.sql, c.args...)
	}
	return q
}

// tables are the aliases a filter reads: a job, its board and its employer.
// The duplicate check runs the same filters over a second set.
type tables struct{ job, feed, employer string }

var (
	mainT = tables{"j", "f", "e"}
	copyT = tables{"c", "cf", "ce"}
)

// col names a column of one of the tables.
func (t tables) j(column string) string { return t.job + "." + column }
func (t tables) e(column string) string { return t.employer + "." + column }

// from is the tables joined: every job read joins its board (the name
// fallback) and its employer, when known.
func (t tables) from() *db.Query {
	return db.Table("app.jobs as "+t.job).
		Join("crawl.feeds as "+t.feed, t.feed+".id", "=", t.j("feed_id")).
		LeftJoin("app.employers as "+t.employer, t.e("id"), "=", t.j("employer_id"))
}

// companyCountry is where a company is based: its own stated address when it
// gives one, else what the crawler worked out from its jobs.
func (t tables) companyCountry() string { return company.CountrySQL(t.employer) }

// postedAt matches the date shown on the card and jobs_posted_idx. An old
// first sighting must not make a job reposted today visible to guests.
func (t tables) postedAt() string {
	return "coalesce(" + t.j("date_posted") + ", " + t.j("first_seen_at") + ")"
}

// visible keeps the jobs the reader's plan shows.
func (t tables) visible(r Reader) []clause {
	if r.Fresh {
		return nil
	}
	return []clause{cond(t.postedAt()+" <= ?", r.cutoff())}
}

// marked is the reader's mark on a job (saved or dismissed); nobody has none.
func (t tables) marked(r Reader, status string) clause {
	if !r.somebody() {
		return cond("false")
	}
	return cond("exists (select 1 from app.saved_jobs s where s.job_id = "+t.j("id")+" and s.user_id = ? and s.status = '"+status+"')", r.ID)
}

// conditions are the reader's filters on t. Not the open status, the
// visibility, dismissed jobs or duplicates: callers add those.
func (t tables) conditions(f Filters, now time.Time) []clause {
	var out []clause
	add := func(sql string, args ...any) { out = append(out, cond(sql, args...)) }

	if len(f.Category) > 0 {
		add(t.j("category")+" in (?)", db.In(f.Category))
	}
	if len(f.WorkplaceType) > 0 {
		add(t.j("workplace_type")+" in (?)", db.In(f.WorkplaceType))
	}
	if len(f.Seniority) > 0 {
		add(t.j("seniority")+" in (?)", db.In(f.Seniority))
	}
	if len(f.EmploymentType) > 0 {
		add(t.j("employment_type")+" && ?::text[]", textArray(f.EmploymentType))
	}
	if c, ok := t.placeAndFrom(f); ok {
		out = append(out, c)
	}
	if f.Worldwide != nil {
		open := cond(t.j("applicant_locations") + " && '{WORLDWIDE}'::text[]")
		if !*f.Worldwide {
			open = open.not()
		}
		out = append(out, open)
	}
	if len(f.Country) > 0 {
		add("app.job_countries("+t.j("locations")+") && ?::text[]", textArray(f.Country))
	}
	if len(f.Region) > 0 {
		add("app.job_countries("+t.j("locations")+") && ?::text[]", textArray(countriesIn(f.Region)))
	}
	if f.City != "" {
		add("exists (select 1 from jsonb_array_elements("+t.j("locations")+") l where lower(l->>'addressLocality') = lower(?))", f.City)
	}
	// Amounts are compared as written, never converted: clients send payCurrency with them.
	if f.MinPay != nil && f.PayUnit != "" {
		add(t.j("salary_unit")+" = ?", f.PayUnit)
		add("coalesce("+t.j("salary_max")+", "+t.j("salary_min")+") >= ?", *f.MinPay)
	}
	if f.HasPay != nil {
		stated := cond("coalesce(" + t.j("salary_max") + ", " + t.j("salary_min") + ") is not null")
		if !*f.HasPay {
			stated = stated.not()
		}
		out = append(out, stated)
	}
	if len(f.PayCurrency) > 0 {
		add(t.j("salary_currency")+" in (?)", db.In(f.PayCurrency))
	}
	if f.Q != "" {
		add(wordsClause(t, f.Q))
	}
	// The same expression as jobs_title_words_idx.
	if f.Title != "" {
		add("to_tsvector('simple', "+t.j("title")+") @@ plainto_tsquery('simple', ?)", f.Title)
	}
	if len(f.Language) > 0 {
		add(t.j("language")+" in (?)", db.In(f.Language))
	}
	// Every language the job requires is one the reader speaks (none required counts).
	if len(f.Speaks) > 0 {
		add(t.j("required_languages")+" <@ ?::text[]", textArray(f.Speaks))
	}
	// jobs_skills_idx (GIN) serves `&&`.
	if len(f.Skill) > 0 {
		add(t.j("skills")+" && ?::text[]", textArray(f.Skill))
	}
	if f.PostedDays > 0 {
		add(t.postedAt()+" >= ?", now.Add(-time.Duration(f.PostedDays)*day))
	}
	switch {
	case len(f.Kind) > 0:
		add("coalesce("+t.e("kind")+", 'unknown') in (?)", db.In(f.Kind))
	case f.hidesMarketplaces():
		add(t.e("kind") + " is distinct from 'marketplace'")
	}
	if len(f.Employer) > 0 {
		add(t.j("employer_id")+" in (?)", db.In(f.Employer))
	}
	if len(f.NotEmployer) > 0 {
		add(t.j("employer_id")+" is null or "+t.j("employer_id")+" not in (?)", db.In(f.NotEmployer))
	}
	if len(f.BasedIn) > 0 {
		add(t.companyCountry()+" in (?)", db.In(f.BasedIn))
	}
	if f.Visa != "" {
		add(t.j("visa_sponsorship")+" = ?", f.Visa)
	}
	// Jobs that don't say are kept: most postings name no number of years or schooling.
	if f.MaxYears != nil {
		add(t.j("experience_years")+" is null or "+t.j("experience_years")+" <= ?", *f.MaxYears)
	}
	if f.Education != "" {
		for i, level := range educations {
			if level == f.Education {
				add(t.j("education_level")+" is null or "+t.j("education_level")+" in (?)", db.In(educations[:i+1]))
			}
		}
	}
	if len(f.Source) > 0 {
		add(t.feed+".source in (?)", db.In(f.Source))
	}
	return out
}

// placeAndFrom is "I live in" (From) and "Job location" (Location) read
// together, or false when neither is set:
//   - From alone: jobs open to applicants from that country (its own, a
//     region with it, or worldwide). A job that doesn't say who may apply
//     has an empty array, so `&&` leaves it out.
//   - Location alone: remote jobs (REMOTE) or jobs in the places picked.
//   - Both: remote jobs open to them, and jobs in the places picked that are
//     open to them or aren't remote (an on-site job abroad is one to move for).
func (t tables) placeAndFrom(f Filters) (clause, bool) {
	var open clause
	if f.From != "" {
		open = cond(t.j("applicant_locations")+" && ?::text[]", textArray(applicantTokens(f.From)))
	}
	if len(f.Location) == 0 {
		return open, f.From != ""
	}
	notRemote := cond(t.j("workplace_type") + " is distinct from 'REMOTE'")

	var remote bool
	var places []string
	for _, l := range f.Location {
		switch {
		case l == RemoteLocation:
			remote = true
		case slices.Contains(regionNames, l):
			places = union(places, regionCountries[l])
		default:
			places = union(places, []string{l})
		}
	}
	var parts []clause
	if remote {
		c := cond(t.j("workplace_type") + " = 'REMOTE'")
		if f.From != "" {
			c = joined([]clause{c, open})
		}
		parts = append(parts, c)
	}
	if len(places) > 0 {
		c := cond("app.job_countries("+t.j("locations")+") && ?::text[]", textArray(places))
		if f.From != "" {
			c = joined([]clause{c, anyOf(open, notRemote)})
		}
		parts = append(parts, c)
	}
	return anyOf(parts...), true
}

// anyOf is clauses combined with OR.
func anyOf(cs ...clause) clause {
	parts := make([]string, len(cs))
	var args []any
	for i, c := range cs {
		parts[i] = "(" + c.sql + ")"
		args = append(args, c.args...)
	}
	return clause{strings.Join(parts, " or "), args}
}

// matching are the open jobs matching the reader's filters, less the ones
// they dismissed (and older copies with hideDuplicates). The list, the newer
// count and the duplicate check share it, so all count the same jobs.
// Visibility is the caller's; visibleCopies says whether a newer copy must be
// one the reader's plan shows to hide an older one.
func matching(r Reader, f Filters, visibleCopies bool) []clause {
	out := []clause{cond("j.status = 'open'"), mainT.marked(r, "dismissed").not()}
	out = append(out, mainT.conditions(f, r.Now)...)
	if f.HideDuplicates {
		out = append(out, newerCopy(r, f, visibleCopies).not())
	}
	return out
}

// newerCopy is true when a newer open copy of the job (same fingerprint,
// later by (first_seen_at, id)) is one the reader would get instead: it
// matches the filters, they haven't dismissed it, and, with visibleOnly,
// their plan shows it. So dismissing the newest copy brings the next one back
// rather than hiding the job, and paging stays exact. The fingerprint index
// makes it one probe per row.
func newerCopy(r Reader, f Filters, visibleOnly bool) clause {
	t := copyT
	cs := []clause{
		cond("c.fingerprint = j.fingerprint"),
		cond("c.status = 'open'"),
		cond("(c.first_seen_at, c.id) > (j.first_seen_at, j.id)"),
		t.marked(r, "dismissed").not(),
	}
	if visibleOnly {
		cs = append(cs, t.visible(r)...)
	}
	cs = append(cs, t.conditions(f, r.Now)...)
	inner := joined(cs)
	return clause{
		"exists (select 1 from app.jobs c join crawl.feeds cf on cf.id = c.feed_id left join app.employers ce on ce.id = c.employer_id where " + inner.sql + ")",
		inner.args,
	}
}

// currentEmployers replaces merged-away employer ids in the filters with the
// employer each was folded into (crawl.employer_merges), so an id a client
// kept from before a merge still finds the company.
func currentEmployers(ctx context.Context, f Filters) (Filters, error) {
	if len(f.Employer) == 0 && len(f.NotEmployer) == 0 {
		return f, nil
	}
	current, err := limited(ctx, func(ctx context.Context) (map[uuid.UUID]uuid.UUID, error) {
		return company.Resolve(ctx, append(append([]uuid.UUID{}, f.Employer...), f.NotEmployer...))
	})
	if err != nil {
		return f, err
	}
	swap := func(ids []uuid.UUID) []uuid.UUID {
		var out []uuid.UUID
		for _, id := range ids {
			if to := current[id]; !slices.Contains(out, to) {
				out = append(out, to)
			}
		}
		return out
	}
	f.Employer, f.NotEmployer = swap(f.Employer), swap(f.NotEmployer)
	return f, nil
}

// Condition is one filter as SQL with its ? arguments.
type Condition struct {
	SQL  string
	Args []any
}

// Conditions are the filters as SQL over app.jobs j, crawl.feeds f and
// app.employers e, for a list of jobs outside the directory (the admin's
// every job, open or closed): the directory's own filters, so one added here
// is there too. Merged-away employer ids are followed. Not the open status,
// a plan's delay, a reader's marks or duplicates.
func Conditions(ctx context.Context, f Filters, now time.Time) ([]Condition, error) {
	f, err := currentEmployers(ctx, f)
	if err != nil {
		return nil, err
	}
	var out []Condition
	for _, c := range mainT.conditions(f, now) {
		out = append(out, Condition{SQL: c.sql, Args: c.args})
	}
	return out, nil
}

// EmployerName is what the board calls an employer (an id from outside,
// followed through merges), for a filter that names one; "" when there is
// no such employer. Within the reader's limit, as their other reads.
func EmployerName(ctx context.Context, r Reader, id uuid.UUID) (_ string, err error) {
	ctx, done := r.bound(ctx)
	defer done(&err)
	current, err := limited(ctx, func(ctx context.Context) (uuid.UUID, error) { return company.ResolveOne(ctx, id) })
	if err != nil {
		return "", err
	}
	names, err := limited(ctx, func(ctx context.Context) ([]string, error) {
		return db.Select[string](ctx, "select "+company.NameSQL("e")+" from app.employers e where e.id = ?", current)
	})
	if err != nil || len(names) == 0 {
		return "", err
	}
	return names[0], nil
}

// AccessLimit is the last posting time a signed-in request can open. SQL
// consumers outside the directory use NULL for unrestricted Pro access.
func AccessLimit(ctx context.Context) *time.Time {
	r := ReaderOf(models.CurrentUser(ctx), date.Now(ctx))
	if r.Fresh {
		return nil
	}
	cutoff := r.cutoff()
	return &cutoff
}

// AccessibleJobSQL is for reads of a job aliased j by ID. Related records
// (saved jobs and queue items) must also respect an expired subscription.
var AccessibleJobSQL = mainT.postedAt() + " <= coalesce(?::timestamptz, 'infinity'::timestamptz)"
var AccessibleRecordSQL = "exists (select 1 from app.jobs j where j.id = job_id and " + AccessibleJobSQL + ")"

// CanOpen checks a job reference without loading the posting.
func CanOpen(ctx context.Context, id uuid.UUID) (bool, error) {
	return db.Table("app.jobs as j").WhereEq("j.id", id).
		WhereRaw(AccessibleJobSQL, AccessLimit(ctx)).Exists(ctx)
}
