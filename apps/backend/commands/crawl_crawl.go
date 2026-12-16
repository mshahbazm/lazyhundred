package commands

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/crawl/audit"
	"app/crawl/config"
	"app/crawl/crawler"
	"app/crawl/employers"
	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/logline"
	"app/crawl/normalize"
	"app/crawl/rules"
	"app/crawl/sources"
	"app/crawl/store"
	"app/pg"
)

var crawlCommands = []laravel.Command{
	&Crawler{}, &CrawlOne{}, &CrawlSeed{}, &CrawlPlaces{}, &CrawlRefill{}, &CrawlRefetch{}, &CrawlRecategorize{},
	&CrawlIndexSkills{},
}

// Crawler is the crawl loop over crawl.feeds (`crawler`): runs until stopped,
// finishing in-flight checks before it exits. Shard 0 also runs the daily
// truth audit on the same fetch client.
type Crawler struct{}

func (*Crawler) Name() string        { return "crawler" }
func (*Crawler) Description() string { return "Crawl the feeds in crawl.feeds until stopped" }
func (*Crawler) LongRunning() bool   { return true }

func (*Crawler) Run(ctx context.Context, c *console.Console) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	h := fetch.New(fetch.Config{})
	if cfg.ShardIndex == 0 {
		stop := audit.StartDaily(ctx, h, logline.Write)
		defer stop()
	}
	crawler.New(cfg, h, logline.Write).Run(ctx)
	return nil
}

// CrawlOne fetches one feed's jobs by hand, to try a source (`crawl workable pavago [--json]`).
type CrawlOne struct{ json bool }

func (*CrawlOne) Name() string { return "crawl" }
func (*CrawlOne) Description() string {
	return "Fetch one company's jobs from its ATS (nothing is saved)"
}
func (o *CrawlOne) Flags(f *flag.FlagSet) {
	f.BoolVar(&o.json, "json", false, "Print every job as JSON")
}
func (*CrawlOne) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "ATS", Description: "The ATS: " + atsList(), Required: true},
		{Name: "COMPANY", Description: "The company's id on that ATS", Required: true},
	}
}

func atsList() string {
	names := make([]string, len(job.AllATS))
	for i, a := range job.AllATS {
		names[i] = string(a)
	}
	return strings.Join(names, "|")
}

func (o *CrawlOne) Run(ctx context.Context, c *console.Console) error {
	id, company := job.ATS(c.Args[0]), c.Args[1]
	started := time.Now()
	jobs, err := crawler.FetchCompany(ctx, fetch.New(fetch.Config{}), id, company)
	if err != nil {
		c.Errorf("%s/%s failed (%s): %v", id, company, fail.Kind(err), err)
		return console.Exit(1)
	}
	if o.json {
		out := json.NewEncoder(c.Stdout())
		out.SetEscapeHTML(false)
		out.SetIndent("", "  ")
		return out.Encode(jobs)
	}
	count := func(pick func(j job.Posting) bool) int {
		n := 0
		for _, j := range jobs {
			if pick(j) {
				n++
			}
		}
		return n
	}
	c.Linef("%d jobs from %s/%s in %dms", len(jobs), id, company, time.Since(started).Milliseconds())
	c.Linef("filled in: type %d, pay %d, hours %d, remote %d, who-can-apply %d, category %d, seniority %d",
		count(func(j job.Posting) bool { return len(j.EmploymentType) > 0 }),
		count(func(j job.Posting) bool { return j.BaseSalary != nil }),
		count(func(j job.Posting) bool { return j.WorkHours != "" }),
		count(func(j job.Posting) bool { return j.WorkplaceType != "" }),
		count(func(j job.Posting) bool { return len(j.ApplicantLocationRequirements) > 0 }),
		count(func(j job.Posting) bool { return j.Category != "" }),
		count(func(j job.Posting) bool { return j.Seniority != "" }))
	if len(jobs) > 0 {
		first := jobs[0]
		if r := []rune(first.Description); len(r) > 400 {
			first.Description = string(r[:400]) + "…"
		}
		b, _ := json.MarshalIndent(first, "", "  ")
		c.Line(string(b))
	}
	return nil
}

// CrawlSeed loads the company list into crawl.feeds (`crawl:seed [file]`).
// Safe to run again: existing feeds keep their schedule and state.
type CrawlSeed struct{}

func (*CrawlSeed) Name() string { return "crawl:seed" }
func (*CrawlSeed) Description() string {
	return "Load the company list (crawl/store/companies.json, or a file) into crawl.feeds"
}
func (*CrawlSeed) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "FILE", Description: "A list file (default CRAWL_SEED_FILE, else the list built into the app)"}}
}

func (*CrawlSeed) Run(ctx context.Context, c *console.Console) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	file := cfg.SeedFile
	if len(c.Args) > 0 {
		file = c.Args[0]
	}
	raw, name := store.Companies, "the built-in list"
	if file != "" {
		if raw, err = os.ReadFile(file); err != nil {
			return err
		}
		name = file
	}
	rows, err := store.ParseSeed(raw)
	if err != nil {
		return err
	}
	added, updated, err := store.SeedFeeds(ctx, rows)
	if err != nil {
		return err
	}
	c.Linef("%s: %d feeds (%d new, %d already there)", name, len(rows), added, updated)
	return nil
}

// CrawlRecategorize moves held tech jobs whose title is physical engineering to
// engineering (`crawl:recategorize [--dry]`). A tech job got there because no
// rule before tech matched its title, and the engineering rule sits just before
// the tech rules, so a tech job whose title it matches is engineering now. Only
// category changes. Safe next to a running crawler and safe to rerun.
type CrawlRecategorize struct{ dry bool }

func (*CrawlRecategorize) Name() string { return "crawl:recategorize" }
func (*CrawlRecategorize) Description() string {
	return "Move held tech jobs that are physical engineering to engineering"
}
func (r *CrawlRecategorize) Flags(f *flag.FlagSet) { f.BoolVar(&r.dry, "dry", false, "Write nothing") }

func (r *CrawlRecategorize) Run(ctx context.Context, c *console.Console) error {
	const batch = 1000
	type row struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}
	read, moved := 0, 0
	after := "00000000-0000-0000-0000-000000000000"
	var examples []string
	for {
		rows, err := db.Select[row](ctx, `select id::text as id, title from app.jobs where category = 'tech' and id > ?::uuid order by id limit ?`, after, batch)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		after = rows[len(rows)-1].ID
		read += len(rows)
		var ids []string
		shown := 0
		for _, x := range rows {
			if rules.IsEngineering(x.Title) {
				ids = append(ids, x.ID)
				if len(examples) < 15 && shown < 3 {
					examples = append(examples, x.Title)
					shown++
				}
			}
		}
		if len(ids) > 0 && !r.dry {
			if _, err := db.Exec(ctx, `update app.jobs set category = 'engineering' where id = any(?::uuid[]) and category = 'tech'`, pg.Strings(ids)); err != nil {
				return err
			}
		}
		moved += len(ids)
		if read%20000 < batch {
			c.Linef("tech jobs: %d read, %d to engineering", read, moved)
		}
	}
	dry := ""
	if r.dry {
		dry = " (dry run, nothing written)"
	}
	c.Linef("done%s: %d of %d tech jobs are engineering", dry, moved, read)
	for _, t := range examples {
		c.Line("   " + t)
	}
	return nil
}

// CrawlRefetch reads again, in full, the open jobs of a per-job ATS
// (Source.FetchNew) that are missing a field (or all of them), and saves them
// through the crawler's own path: such an ATS never fetches a job it holds
// again, so a mapping fix would otherwise reach only new postings. A board is
// asked again until every target is read. A board with no employer yet is
// skipped (its first crawl check makes one). Safe to rerun.
type CrawlRefetch struct {
	missing     string
	all, dry    bool
	limit, conc int
}

func (*CrawlRefetch) Name() string { return "crawl:refetch" }
func (*CrawlRefetch) Description() string {
	return "Read held jobs of a per-job ATS again in full after a mapping fix"
}
func (r *CrawlRefetch) Flags(f *flag.FlagSet) {
	f.StringVar(&r.missing, "missing", "", "Only open jobs missing this field: workplace|pay")
	f.BoolVar(&r.all, "all", false, "Every open job")
	f.IntVar(&r.limit, "limit", 0, "At most this many boards")
	f.IntVar(&r.conc, "concurrency", 0, "Boards at once (default: the ATS's MaxInFlight, else 1)")
	f.BoolVar(&r.dry, "dry", false, "Only count")
}
func (*CrawlRefetch) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ATS", Description: "The ATS", Required: true}}
}

var refetchColumns = map[string]string{"workplace": "workplace_type", "pay": "salary_min"}

func (r *CrawlRefetch) Run(ctx context.Context, c *console.Console) error {
	ats := job.ATS(c.Args[0])
	src, err := sources.For(ats)
	column := refetchColumns[r.missing]
	if err != nil || (!r.all && column == "") {
		c.Error("usage: crawl:refetch (--missing workplace|pay | --all) [--limit N] [--concurrency N] [--dry] <ats>")
		return console.Exit(1)
	}
	if src.FetchNew == nil {
		c.Errorf("%s lists every job in full on each check: its next check re-derives them, nothing to refetch", ats)
		return console.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	conc := r.conc
	if conc == 0 {
		conc = max(1, src.MaxInFlight)
	}
	// Boards with open jobs missing the field (or every open job), and those jobs.
	which := "f.source = ? and f.status = 'active' and j.status = 'open'"
	what := "open jobs"
	if !r.all {
		which += " and j." + column + " is null"
		what = "open jobs missing " + r.missing
	}
	type row struct {
		FeedID     string `db:"feed_id"`
		Identifier string `db:"identifier"`
	}
	rows, err := db.Select[row](ctx, `select j.feed_id::text as feed_id, j.identifier from app.jobs j join crawl.feeds f on f.id = j.feed_id where `+which, string(ats))
	if err != nil {
		return err
	}
	byFeed := map[string]map[string]bool{}
	var feedIDs []string
	for _, x := range rows {
		if byFeed[x.FeedID] == nil {
			byFeed[x.FeedID] = map[string]bool{}
			feedIDs = append(feedIDs, x.FeedID)
		}
		byFeed[x.FeedID][x.Identifier] = true
	}
	boards := len(feedIDs)
	if r.limit > 0 && r.limit < len(feedIDs) {
		feedIDs = feedIDs[:r.limit]
	}
	doing := ""
	if r.limit > 0 {
		doing = fmt.Sprintf(" (doing %d)", len(feedIDs))
	}
	c.Linef("%d %s %s, on %d boards%s", len(rows), ats, what, boards, doing)
	if r.dry {
		return nil
	}

	h := fetch.New(fetch.Config{})
	if src.PaceByDomain {
		h = h.ByDomain()
	}
	var mu sync.Mutex
	saved, failed, noEmployer := 0, 0, 0
	queue := make(chan string, len(feedIDs))
	for _, id := range feedIDs {
		queue <- id
	}
	close(queue)
	var wg sync.WaitGroup
	for range conc {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for feedID := range queue {
				n, skipped, err := refetchBoard(ctx, cfg, h, src, feedID, byFeed[feedID])
				mu.Lock()
				saved += n
				if skipped {
					noEmployer++
				}
				if err != nil {
					failed++
					logline.Write("refetch-failed", map[string]any{"board": feedID, "error": err.Error()})
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if noEmployer > 0 {
		c.Linef("%d boards skipped: no employer yet (their next crawl check makes one)", noEmployer)
	}
	if r.all {
		c.Linef("re-read and saved %d jobs; %d boards failed", saved, failed)
		return nil
	}
	left := 0
	if len(feedIDs) > 0 {
		if left, err = db.SelectOne[int](ctx, `select count(*)::int from app.jobs where feed_id = any(?::uuid[]) and status = 'open' and `+column+` is null`, pg.Strings(feedIDs)); err != nil {
			return err
		}
	}
	c.Linef("re-read and saved %d jobs; %d boards failed; %d still missing %s on those boards (their ATS states none)", saved, failed, left, r.missing)
	return nil
}

// refetchBoard reads one board's targets in full (every other id counts as known), again until each
// is read or a call reads none of them, and saves what changed. skipped: the board has no employer yet.
func refetchBoard(ctx context.Context, cfg config.Crawl, h *fetch.Client, src *sources.Source, feedID string, targets map[string]bool) (saved int, skipped bool, err error) {
	feed, ok, err := store.FeedByID(ctx, feedID)
	if err != nil || !ok {
		return 0, false, err
	}
	if feed.EmployerID == "" {
		return 0, true, nil
	}
	held, err := store.OpenJobs(ctx, feed)
	if err != nil {
		return 0, false, err
	}
	left := map[string]bool{}
	for id := range targets {
		left[id] = true
	}
	for len(left) > 0 {
		heldIDs := make([]string, 0, len(held))
		for id := range held {
			heldIDs = append(heldIDs, id)
		}
		found, err := src.FetchNew(ctx, h, feed.Company, sources.KnownExcept(heldIDs, left), 0)
		if err != nil {
			return saved, false, err
		}
		// Read = returned with nothing left unread.
		var read []string
		for _, j := range found.Jobs {
			if left[j.Identifier] && len(j.Unread) == 0 {
				read = append(read, j.Identifier)
			}
		}
		kept, err := crawler.KeepStored(ctx, feed, normalize.Listed(found.Jobs))
		if err != nil {
			return saved, false, err
		}
		if src.SettlePlaces != nil {
			if kept, err = src.SettlePlaces(ctx, h, feed.Company, kept); err != nil {
				return saved, false, err
			}
		}
		located := rules.LocateJobs(kept)
		hashes := map[string]string{}
		var changed []job.Posting
		unchanged := append([]string{}, found.Unchanged...)
		for _, j := range located {
			hashes[j.Identifier] = normalize.ListingHash(j)
			if held[j.Identifier] != hashes[j.Identifier] {
				changed = append(changed, rules.Enrich(j))
			} else {
				unchanged = append(unchanged, j.Identifier)
			}
		}
		// Only what changed is written; partial: this read names only some jobs, so none counts as missing.
		if _, err := store.SaveJobs(ctx, cfg, feed, changed, store.SaveOptions{Partial: true, Unchanged: unchanged, Hashes: hashes,
			Stated: normalize.StatedOf(kept, src.SettlePlaces != nil)}); err != nil {
			return saved, false, err
		}
		saved += len(changed)
		for _, j := range changed {
			held[j.Identifier] = hashes[j.Identifier]
		}
		before := len(left)
		for _, id := range read {
			delete(left, id)
		}
		if len(left) == before {
			break
		}
	}
	return saved, false, nil
}

// CrawlIndexSkills builds jobs_skills_idx, the GIN index the directory's
// skill filter (`skills && …`) uses (`crawl:index-skills`). A command, not a
// migration: an index on app.jobs is built CONCURRENTLY so the crawlers keep
// writing, and such a build waits for every older transaction to end, which
// includes the one `migrate` holds its lock in, so inside migrate it never
// finishes. Safe to rerun: an invalid index left by a cut-short build is
// dropped first, a valid one is kept.
type CrawlIndexSkills struct{}

func (*CrawlIndexSkills) Name() string { return "crawl:index-skills" }
func (*CrawlIndexSkills) Description() string {
	return "Build the index on app.jobs (skills) the skill filter uses, CONCURRENTLY"
}

func (*CrawlIndexSkills) Run(ctx context.Context, c *console.Console) error {
	valid, err := db.Select[bool](ctx, `select i.indisvalid from pg_index i where i.indexrelid = to_regclass('app.jobs_skills_idx')`)
	if err != nil {
		return err
	}
	if len(valid) == 1 && valid[0] {
		c.Line("jobs_skills_idx is already there")
		return nil
	}
	if _, err := db.Unprepared(ctx, `drop index concurrently if exists app.jobs_skills_idx`); err != nil {
		return err
	}
	if _, err := db.Unprepared(ctx, `create index concurrently jobs_skills_idx on app.jobs using gin (skills)`); err != nil {
		return err
	}
	c.Line("jobs_skills_idx built")
	return nil
}

// CrawlRefill runs today's extraction rules over the jobs already stored
// (`crawl:refill`). Every fact but who may apply, skills and spoken languages
// is filled only where empty (a stored value may have come from the ATS, which
// we can't tell from a rule's). Who may apply is replaced by the rules' value,
// except on JazzHR, whose own value (country codes only) is kept; skills and
// spoken languages, which no ATS gives, are always the rules' value. A stored
// value is replaced only if it is still what this run read. Then tells agencies among the employers still
// 'unknown'. Safe next to a running crawler and safe to rerun: jobs are read in
// id order, 1000 at a time, each batch one short UPDATE that keeps any value
// already there, retried on a deadlock or serialization failure. --only reads
// the jobs of some ATSs only: after a RulesVersion bump, the per-job ATSs,
// whose held jobs the crawler never reads again.
type CrawlRefill struct {
	only string
}

func (*CrawlRefill) Name() string { return "crawl:refill" }

func (r *CrawlRefill) Flags(flags *flag.FlagSet) {
	flags.StringVar(&r.only, "only", "", "Only the jobs of these ATSs (comma-separated `ats,…`)")
}
func (*CrawlRefill) Description() string {
	return "Run today's extraction rules over stored jobs, filling only empty fields"
}

type refillRow struct {
	ID                 string   `db:"id"`
	Source             string   `db:"source"`
	Identifier         string   `db:"identifier"`
	Title              string   `db:"title"`
	Description        string   `db:"description"`
	URL                string   `db:"url"`
	Locations          []byte   `db:"locations"`
	Department         *string  `db:"department"`
	Industry           *string  `db:"industry"`
	EmploymentType     []byte   `db:"employment_type"`
	SalaryMin          *float64 `db:"salary_min"`
	SalaryMax          *float64 `db:"salary_max"`
	SalaryCurrency     *string  `db:"salary_currency"`
	SalaryUnit         *string  `db:"salary_unit"`
	ApplicantLocations []byte   `db:"applicant_locations"`
	WorkHours          *string  `db:"work_hours"`
	WorkplaceType      *string  `db:"workplace_type"`
	Category           *string  `db:"category"`
	Seniority          *string  `db:"seniority"`
	Language           *string  `db:"language"`
	VisaSponsorship    *string  `db:"visa_sponsorship"`
	ExperienceYears    *int     `db:"experience_years"`
	EducationLevel     *string  `db:"education_level"`
	Skills             []byte   `db:"skills"`
	RequiredLanguages  []byte   `db:"required_languages"`
	PreferredLanguages []byte   `db:"preferred_languages"`
	Employer           *string  `db:"employer"`
}

// refillFill is what the rules add to one row: only fields it has empty.
type refillFill struct {
	ID              string    `json:"id"`
	EmploymentType  []string  `json:"employment_type,omitempty"`
	SalaryMin       *float64  `json:"salary_min,omitempty"`
	SalaryMax       *float64  `json:"salary_max,omitempty"`
	SalaryCurrency  string    `json:"salary_currency,omitempty"`
	SalaryUnit      string    `json:"salary_unit,omitempty"`
	WorkHours       string    `json:"work_hours,omitempty"`
	WorkplaceType   string    `json:"workplace_type,omitempty"`
	Applicants      *[]string `json:"applicant_locations,omitempty"`
	ApplicantsRedo  bool      `json:"applicants_redone,omitempty"`
	OldApplicants   *[]string `json:"old_applicants,omitempty"`
	Category        string    `json:"category,omitempty"`
	Seniority       string    `json:"seniority,omitempty"`
	Language        string    `json:"language,omitempty"`
	VisaSponsorship string    `json:"visa_sponsorship,omitempty"`
	ExperienceYears *int      `json:"experience_years,omitempty"`
	EducationLevel  string    `json:"education_level,omitempty"`
	// Rule-made only: redone, each with what was read, so a newer value isn't overwritten.
	Skills       *[]string `json:"skills,omitempty"`
	OldSkills    *[]string `json:"old_skills,omitempty"`
	Required     *[]string `json:"required_languages,omitempty"`
	Preferred    *[]string `json:"preferred_languages,omitempty"`
	OldRequired  *[]string `json:"old_required,omitempty"`
	OldPreferred *[]string `json:"old_preferred,omitempty"`
}

var twoLetters = regexp.MustCompile(`^[A-Z]{2}$`)

// atsGivenApplicants: JazzHR's own mapping only yields country codes; anything else was the rules'.
func atsGivenApplicants(source string, applicants []string) bool {
	if source != string(job.JazzHR) || len(applicants) == 0 {
		return false
	}
	for _, a := range applicants {
		if !twoLetters.MatchString(a) {
			return false
		}
	}
	return true
}

func pgArray(b []byte) []string {
	var out []string
	if json.Unmarshal(b, &out) != nil || out == nil {
		return []string{}
	}
	return out
}

func (r refillRow) fill() (refillFill, bool) {
	var places []job.Place
	json.Unmarshal(r.Locations, &places)
	types := pgArray(r.EmploymentType)
	applicants := pgArray(r.ApplicantLocations)
	before := job.Posting{Source: job.Workable, Identifier: r.Identifier, Title: r.Title, Description: r.Description, URL: r.URL,
		JobLocation: places, OccupationalCategory: value(r.Department), WorkHours: value(r.WorkHours), Industry: value(r.Industry),
		WorkplaceType: job.WorkplaceType(value(r.WorkplaceType)), Category: job.Category(value(r.Category)), Seniority: job.Seniority(value(r.Seniority)),
		Language: value(r.Language), VisaSponsorship: job.VisaSponsorship(value(r.VisaSponsorship)), ExperienceYears: r.ExperienceYears,
		EducationLevel:     job.EducationLevel(value(r.EducationLevel)),
		HiringOrganization: job.Organization{Name: value(r.Employer)}}
	if before.JobLocation == nil {
		before.JobLocation = []job.Place{}
	}
	for _, t := range types {
		before.EmploymentType = append(before.EmploymentType, job.EmploymentType(t))
	}
	if r.SalaryMin != nil || r.SalaryMax != nil || value(r.SalaryCurrency) != "" || value(r.SalaryUnit) != "" {
		before.BaseSalary = &job.Salary{MinValue: value(r.SalaryMin), MaxValue: value(r.SalaryMax), Currency: value(r.SalaryCurrency), UnitText: job.SalaryUnit(value(r.SalaryUnit))}
	}
	// Rule-made unless the ATS gave it: left out, so the rules work it out again.
	given := atsGivenApplicants(r.Source, applicants)
	if given {
		before.ApplicantLocationRequirements = applicants
	}
	in := before
	in.EmploymentType = append([]job.EmploymentType(nil), before.EmploymentType...)
	j := rules.Enrich(in)
	f := refillFill{ID: r.ID}
	filled := false
	if len(before.EmploymentType) == 0 && len(j.EmploymentType) > 0 {
		for _, t := range j.EmploymentType {
			f.EmploymentType = append(f.EmploymentType, string(t))
		}
		filled = true
	}
	if before.BaseSalary == nil && j.BaseSalary != nil {
		s := j.BaseSalary
		if s.MinValue != 0 {
			f.SalaryMin = &s.MinValue
		}
		if s.MaxValue != 0 {
			f.SalaryMax = &s.MaxValue
		}
		f.SalaryCurrency, f.SalaryUnit = s.Currency, string(s.UnitText)
		filled = true
	}
	set := func(dst *string, had, now string) {
		if had == "" && now != "" {
			*dst = now
			filled = true
		}
	}
	set(&f.WorkHours, before.WorkHours, j.WorkHours)
	set(&f.WorkplaceType, string(before.WorkplaceType), string(j.WorkplaceType))
	if !given {
		now := j.ApplicantLocationRequirements
		if strings.Join(now, ",") != strings.Join(applicants, ",") {
			redone := append([]string{}, now...)
			f.Applicants = &redone
			f.ApplicantsRedo = true
			f.OldApplicants = &applicants
			filled = true
		}
	}
	set(&f.Category, string(before.Category), string(j.Category))
	set(&f.Seniority, string(before.Seniority), string(j.Seniority))
	set(&f.Language, before.Language, j.Language)
	set(&f.VisaSponsorship, string(before.VisaSponsorship), string(j.VisaSponsorship))
	if before.ExperienceYears == nil && j.ExperienceYears != nil {
		f.ExperienceYears = j.ExperienceYears
		filled = true
	}
	set(&f.EducationLevel, string(before.EducationLevel), string(j.EducationLevel))
	// Left out of before, so the rules worked them out again.
	if skills, now := pgArray(r.Skills), orEmpty(j.Skills); !slices.Equal(skills, now) {
		f.Skills, f.OldSkills = &now, &skills
		filled = true
	}
	required, preferred := pgArray(r.RequiredLanguages), pgArray(r.PreferredLanguages)
	nowRequired, nowPreferred := orEmpty(j.RequiredLanguages), orEmpty(j.PreferredLanguages)
	if !slices.Equal(required, nowRequired) || !slices.Equal(preferred, nowPreferred) {
		f.Required, f.Preferred, f.OldRequired, f.OldPreferred = &nowRequired, &nowPreferred, &required, &preferred
		filled = true
	}
	return f, filled
}

// orEmpty is a list never nil, so it is stored as '{}'.
func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// pgCode is a Postgres error's SQLSTATE ("" for any other error).
func pgCode(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

func (r *CrawlRefill) Run(ctx context.Context, c *console.Console) error {
	const batch = 1000
	only := pg.Strings{}
	if r.only != "" {
		for _, s := range strings.Split(r.only, ",") {
			id := job.ATS(strings.TrimSpace(s))
			if !slices.Contains(job.AllATS, id) {
				return fmt.Errorf("unknown ATS: %s", id)
			}
			only = append(only, string(id))
		}
	}
	fields := []string{"employment_type", "salary_min", "work_hours", "workplace_type", "applicant_locations", "category",
		"seniority", "language", "visa_sponsorship", "experience_years", "education_level", "skills", "required_languages"}
	counts := map[string]int{}
	read, changed := 0, 0
	after := "00000000-0000-0000-0000-000000000000"
	for {
		rows, err := db.Select[refillRow](ctx, `select j.id::text as id, f.source, j.identifier, j.title, j.description, j.url,
			j.locations::text as locations, j.department, j.industry, to_json(j.employment_type)::text as employment_type,
			j.salary_min::float8 as salary_min, j.salary_max::float8 as salary_max, j.salary_currency, j.salary_unit,
			to_json(j.applicant_locations)::text as applicant_locations, j.work_hours, j.workplace_type, j.category, j.seniority,
			j.language, j.visa_sponsorship, j.experience_years::int as experience_years, j.education_level,
			to_json(j.skills)::text as skills, to_json(j.required_languages)::text as required_languages,
			to_json(j.preferred_languages)::text as preferred_languages, e.name as employer
			from app.jobs j join crawl.feeds f on f.id = j.feed_id left join app.employers e on e.id = j.employer_id
			where j.id > ?::uuid and (cardinality(?::text[]) = 0 or f.source = any(?::text[])) order by j.id limit ?`, after, only, only, batch)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		after = rows[len(rows)-1].ID
		read += len(rows)
		var fills []refillFill
		for _, r := range rows {
			if f, ok := r.fill(); ok {
				fills = append(fills, f)
			}
		}
		if len(fills) > 0 {
			b, _ := json.Marshal(fills)
			if err := retried(ctx, c, func() error {
				_, err := db.Exec(ctx, refillSQL, string(b))
				return err
			}); err != nil {
				return err
			}
			changed += len(fills)
			for _, f := range fills {
				var m map[string]any
				fb, _ := json.Marshal(f)
				json.Unmarshal(fb, &m)
				for _, k := range fields {
					if _, ok := m[k]; ok {
						counts[k]++
					}
				}
			}
		}
		c.Linef("jobs: %d read, %d filled", read, changed)
	}
	c.Line("changed per field (empty ones filled; who may apply, skills and spoken languages redone):")
	for _, k := range fields {
		c.Linef("  %-20s %d", k, counts[k])
	}

	// Employers still unknown: their name, or "our client…" across their open jobs.
	employersRead, agencies, staffing := 0, 0, 0
	afterEmployer := "00000000-0000-0000-0000-000000000000"
	for {
		ids, err := db.Select[string](ctx, `select id::text from app.employers where kind = 'unknown' and id > ?::uuid order by id limit ?`, afterEmployer, batch)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			break
		}
		afterEmployer = ids[len(ids)-1]
		for _, id := range ids {
			texts, err := db.Select[string](ctx, `select left(description, 2500) from app.jobs where employer_id = ?::uuid and status = 'open' limit 50`, id)
			if err != nil {
				return err
			}
			kind, err := employers.RefreshKind(ctx, id, texts)
			if err != nil {
				return err
			}
			switch kind {
			case "agency":
				agencies++
			case "staffing":
				staffing++
			}
		}
		employersRead += len(ids)
		c.Linef("employers: %d read, %d agencies, %d staffing firms", employersRead, agencies, staffing)
	}
	c.Linef("done: %d of %d jobs filled; %d agencies and %d staffing firms told", changed, read, agencies, staffing)
	return nil
}

// retried runs a batch again after a deadlock or serialization failure with the crawler (safe: running it twice changes nothing).
func retried(ctx context.Context, c *console.Console, run func() error) error {
	const tries = 5
	for attempt := 1; ; attempt++ {
		err := run()
		code := pgCode(err)
		if err == nil || (code != "40P01" && code != "40001") || attempt >= tries {
			return err
		}
		c.Linef("batch hit %s, retrying (%d/%d)", code, attempt, tries-1)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(200*attempt) * time.Millisecond):
		}
	}
}

// Every column keeps what it has: coalesce for single values, an empty array is empty.
const refillSQL = `
update app.jobs j set
	employment_type = case when cardinality(j.employment_type) = 0 and v.employment_type is not null then v.employment_type else j.employment_type end,
	salary_min = case when j.salary_min is null and j.salary_max is null and j.salary_currency is null and j.salary_unit is null then v.salary_min else j.salary_min end,
	salary_max = case when j.salary_min is null and j.salary_max is null and j.salary_currency is null and j.salary_unit is null then v.salary_max else j.salary_max end,
	salary_currency = case when j.salary_min is null and j.salary_max is null and j.salary_currency is null and j.salary_unit is null then v.salary_currency else j.salary_currency end,
	salary_unit = case when j.salary_min is null and j.salary_max is null and j.salary_currency is null and j.salary_unit is null then v.salary_unit else j.salary_unit end,
	work_hours = coalesce(j.work_hours, v.work_hours),
	workplace_type = coalesce(j.workplace_type, v.workplace_type),
	applicant_locations = case when v.applicants_redone and j.applicant_locations = v.old_applicants then v.applicant_locations
		else j.applicant_locations end,
	category = coalesce(j.category, v.category),
	seniority = coalesce(j.seniority, v.seniority),
	language = coalesce(j.language, v.language),
	visa_sponsorship = coalesce(j.visa_sponsorship, v.visa_sponsorship),
	experience_years = coalesce(j.experience_years, v.experience_years),
	education_level = coalesce(j.education_level, v.education_level),
	skills = case when v.skills is not null and j.skills = v.old_skills then v.skills else j.skills end,
	required_languages = case when v.required_languages is not null and j.required_languages = v.old_required
		and j.preferred_languages = v.old_preferred then v.required_languages else j.required_languages end,
	preferred_languages = case when v.preferred_languages is not null and j.required_languages = v.old_required
		and j.preferred_languages = v.old_preferred then v.preferred_languages else j.preferred_languages end
from jsonb_to_recordset(?::jsonb) as v(
	id uuid, employment_type text[], salary_min numeric, salary_max numeric, salary_currency text,
	salary_unit text, work_hours text, workplace_type text, applicant_locations text[], applicants_redone boolean, old_applicants text[], category text,
	seniority text, language text, visa_sponsorship text, experience_years smallint, education_level text, skills text[], old_skills text[],
	required_languages text[], preferred_languages text[], old_required text[], old_preferred text[])
where j.id = v.id`
