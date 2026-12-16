package commands

// The crawler's repair commands: boards listed twice (crawl:case-duplicates,
// crawl:twin-boards), employers joined wrongly (crawl:rebuild-employers), stale
// job keys (crawl:rekey-moved) and employers' websites (crawl:websites). Each
// only reports what it would do until asked to write (--apply; crawl:websites
// writes unless --dry), and prints the same report as the TypeScript command.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/crawl/employers"
	"app/crawl/fetch"
	"app/crawl/identity"
	"app/crawl/job"
	"app/crawl/locks"
	"app/crawl/site"
	"app/crawl/sources"
	"app/pg"
)

var repairCommands = []laravel.Command{
	&CaseDuplicates{},
	&TwinBoards{},
	&RebuildEmployers{},
	&RekeyMoved{},
	&FillWebsites{},
}

// ── shared ─────────────────────────────────────────────────────────────────

// repairLimit: 0 (or none given) means no limit, as `Number(flag) || Infinity` does.
func repairLimit(n int) int {
	if n <= 0 {
		return math.MaxInt
	}
	return n
}

func dryNote(dry bool, how string) string {
	if dry {
		return " (dry run: nothing is written" + how + ")"
	}
	return ""
}

// repairTotals prints counters in their order, as `k.padEnd(22) v`.
type repairTotals struct {
	keys []string
	n    map[string]int
}

func newRepairTotals(keys ...string) *repairTotals {
	return &repairTotals{keys: keys, n: map[string]int{}}
}

func (t *repairTotals) add(key string, n int) { t.n[key] += n }

func (t *repairTotals) print(c *console.Console) {
	c.Line("\ndone:")
	for _, k := range t.keys {
		c.Linef("  %-22s %d", k, t.n[k])
	}
}

func repairRetireBoard(b repairBoard) employers.RetiringBoard {
	return employers.RetiringBoard{ID: b.ID, Source: b.Source, Slug: b.Slug, EmployerID: repairDeref(b.EmployerID)}
}

func repairDeref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// repairBoard is a board as the retiring commands compare them.
type repairBoard struct {
	ID           string    `db:"id"`
	Source       string    `db:"source"`
	Slug         string    `db:"slug"`
	EmployerID   *string   `db:"employer_id"`
	EmployerName *string   `db:"employer_name"`
	Website      *string   `db:"website"`
	OpenJobs     int       `db:"open_jobs"`
	CreatedAt    time.Time `db:"created_at"`
	// List: twin-boards' open (id, title) set, hashed.
	List string `db:"list"`
}

func repairCountJobs(ctx context.Context, feedID string) (int, error) {
	return db.SelectOne[int](ctx, `select count(*)::int from app.jobs where feed_id = ?::uuid`, feedID)
}

// repairRetire retires one board for case-duplicates and twin-boards alike, counting it in totals.
func repairRetire(ctx context.Context, c *console.Console, totals *repairTotals, dry bool, loser, keep repairBoard, how employers.RetireHow, v *identity.Verdict, jobsThere int) error {
	if dry {
		totals.add("retired", 1)
		totals.add("jobsDeleted", jobsThere)
		if v != nil && v.Join {
			totals.add("employersMerged", 1)
		} else if v != nil {
			totals.add("employersKeptApart", 1)
		}
		return nil
	}
	done, err := db.TransactionValue(ctx, func(ctx context.Context) (employers.Retired, error) {
		return employers.RetireBoard(ctx, repairRetireBoard(loser), repairRetireBoard(keep), how)
	})
	if err != nil {
		return err
	}
	if done.Held > 0 {
		c.Linef("    held after all: %d prepared applications have no twin (changed meanwhile)", done.Held)
		totals.add("heldForApplications", 1)
		return nil
	}
	totals.add("retired", 1)
	totals.add("jobsDeleted", jobsThere)
	totals.add("peopleRowsMoved", done.Moved)
	totals.add("peopleRowsToPages", done.ToPages)
	if done.Merged {
		totals.add("employersMerged", 1)
	} else if done.KeptApart {
		totals.add("employersKeptApart", 1)
	}
	if done.EmptyDeleted {
		totals.add("emptyEmployersDeleted", 1)
	}
	return nil
}

// repairVerdict: the two boards' employers judged as one company sharing `shared`, when they have two different ones.
func repairVerdict(ctx context.Context, loser, keep repairBoard, shared string) (*identity.Verdict, error) {
	from, into := repairDeref(loser.EmployerID), repairDeref(keep.EmployerID)
	if from == "" || into == "" || from == into {
		return nil, nil
	}
	v, ok, err := employers.EmployersVerdict(ctx, shared, from, into)
	if err != nil || !ok {
		return nil, err
	}
	return &v, nil
}

func verdictNote(v *identity.Verdict) string {
	if v == nil {
		return ""
	}
	how := "kept apart"
	if v.Join {
		how = "merged"
	}
	return "; employers " + how + ": " + identity.Describe(*v)
}

// ── crawl:case-duplicates ──────────────────────────────────────────────────

// CaseDuplicates removes boards that exist twice, differing only in the letter
// case of their company id (SmartRecruiters' AbbVie / abbvie: the ATS reads ids
// caselessly, so both list the same postings).
//
// For each pair (each set, if more than two), the board kept is the one whose
// employer has a website, else has an employer, else lists more open jobs,
// else is older. Each other board is retired in one transaction
// (employers.RetireBoard); a board with a prepared application that can't move
// is held and reported, never deleted. The board is deleted with its jobs (a
// status wouldn't do: its jobs would stay open, and the unique index on
// (source, lower(slug)) needs the row gone). Workday and Oracle are left out:
// their site names keep their case, and the unique index leaves them out too.
type CaseDuplicates struct {
	apply bool
	limit int
}

// casedSlugSources keep their ids' letter case (Workday's and Oracle's site names): never case duplicates.
var casedSlugSources = []string{string(job.Workday), string(job.Oracle)}

func (*CaseDuplicates) Name() string { return "crawl:case-duplicates" }
func (*CaseDuplicates) Description() string {
	return "Retire boards listed twice under ids differing only in letter case (report only without --apply)"
}

func (cmd *CaseDuplicates) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Write the changes (without it, only report)")
	f.IntVar(&cmd.limit, "limit", 0, "At most this many duplicate sets")
}

func (cmd *CaseDuplicates) Run(ctx context.Context, c *console.Console) error {
	const reason = "crawl:case-duplicates"
	dry := !cmd.apply
	totals := newRepairTotals("sets", "retired", "heldForApplications", "employersMerged", "employersKeptApart",
		"emptyEmployersDeleted", "jobsDeleted", "peopleRowsMoved", "peopleRowsToPages")
	c.Line("crawl:case-duplicates" + dryNote(dry, "; --apply writes"))

	// Boards sharing (source, lower(slug)), outside the case-keeping ATSs.
	type row struct {
		repairBoard
		Key string `db:"key"`
	}
	rows, err := db.Select[row](ctx, `
		select f.id::text, f.source::text, f.slug, f.employer_id::text, e.website, f.open_jobs, f.created_at,
		  f.source || ':' || lower(f.slug) as key
		from crawl.feeds f left join app.employers e on e.id = f.employer_id
		where f.source::text not in (?) and (f.source, lower(f.slug)) in (
		  select source, lower(slug) from crawl.feeds group by 1, 2 having count(*) > 1)
		order by f.source, f.slug`, db.In(casedSlugSources))
	if err != nil {
		return err
	}
	var order []string
	sets := map[string][]repairBoard{}
	for _, r := range rows {
		if _, seen := sets[r.Key]; !seen {
			order = append(order, r.Key)
		}
		sets[r.Key] = append(sets[r.Key], r.repairBoard)
	}
	var sources []string
	bySource := map[string]int{}
	for _, k := range order {
		s := sets[k][0].Source
		if _, seen := bySource[s]; !seen {
			sources = append(sources, s)
		}
		bySource[s]++
	}
	parts := make([]string, len(sources))
	for i, s := range sources {
		parts[i] = fmt.Sprintf("%s %d", s, bySource[s])
	}
	list := strings.Join(parts, ", ")
	if list == "" {
		list = "none"
	}
	c.Linef("%d boards in more than one letter case: %s", len(order), list)

	// The board to keep sorts first: an employer with a website, an employer, more open jobs, older.
	better := func(a, b repairBoard) int {
		if d := repairBool(b.Website != nil) - repairBool(a.Website != nil); d != 0 {
			return d
		}
		if d := repairBool(b.EmployerID != nil) - repairBool(a.EmployerID != nil); d != 0 {
			return d
		}
		if d := b.OpenJobs - a.OpenJobs; d != 0 {
			return d
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	}
	for _, k := range order[:min(len(order), repairLimit(cmd.limit))] {
		totals.add("sets", 1)
		set := slices.Clone(sets[k])
		slices.SortStableFunc(set, better)
		keep := set[0]
		// The board's company id on its ATS, any letter case: "smartrecruiters:abbvie".
		companyID := keep.Source + ":" + strings.ToLower(keep.Slug)
		// Case twins are one ATS account: the retired row goes (the unique index on lower(slug) needs it gone).
		how := employers.RetireHow{Reason: reason, Shared: companyID, End: employers.EndDelete}
		for _, loser := range set[1:] {
			jobsThere, err := repairCountJobs(ctx, loser.ID)
			if err != nil {
				return err
			}
			stuck, err := employers.StuckApplications(ctx, repairRetireBoard(loser), repairRetireBoard(keep))
			if err != nil {
				return err
			}
			v, err := repairVerdict(ctx, loser, keep, companyID)
			if err != nil {
				return err
			}
			site := ""
			if keep.Website != nil {
				site = ", " + *keep.Website
			}
			head := fmt.Sprintf("  %s: keep %s (%d open%s), ", loser.Source, keep.Slug, keep.OpenJobs, site)
			if stuck > 0 {
				c.Linef("%sHOLD %s: %d prepared applications have no twin to move to", head, loser.Slug, stuck)
				totals.add("heldForApplications", 1)
				continue
			}
			c.Linef("%sretire %s (%d open, %d jobs)%s", head, loser.Slug, loser.OpenJobs, jobsThere, verdictNote(v))
			if err := repairRetire(ctx, c, totals, dry, loser, keep, how, v, jobsThere); err != nil {
				return err
			}
		}
	}
	totals.print(c)
	return nil
}

func repairBool(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ── crawl:twin-boards ──────────────────────────────────────────────────────

// TwinBoards retires boards that list exactly the jobs another board of the
// same ATS lists (one account under several ids: Recruitee's transperfect /
// transperfect4 / tgs, each with the same 806 jobs), so each job is stored once.
//
// A twin set is the active boards of one ATS whose open jobs are the same set
// of (id on the ATS, title), at least employers.MinTwinJobs of them, on an ATS
// whose job ids are platform-wide (Source.GlobalJobIDs). Where ids restart per
// company (BambooHR, iCIMS, Oracle) or are paths (Workday), two unrelated
// companies can share "12 Office Manager", so those ATSs are left out. The
// board kept is the one whose id best names its employer (the website's label,
// then the employer's name), then as crawl:case-duplicates keeps one. Every
// other board is retired as case-duplicates retires one, except that its row
// stays, moved and without an employer, with last_error "duplicate: <ats>:<kept
// id>", so discovery can't add it again and its monthly moved re-check finds it
// a duplicate still. A board with a prepared application that can't move is
// held and reported.
type TwinBoards struct {
	apply bool
	limit int
}

func (*TwinBoards) Name() string { return "crawl:twin-boards" }
func (*TwinBoards) Description() string {
	return "Retire boards listing exactly the jobs another board of the same ATS lists (report only without --apply)"
}

func (cmd *TwinBoards) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Write the changes (without it, only report)")
	f.IntVar(&cmd.limit, "limit", 0, "At most this many twin sets")
}

func (cmd *TwinBoards) Run(ctx context.Context, c *console.Console) error {
	const reason = "crawl:twin-boards"
	dry := !cmd.apply
	totals := newRepairTotals("sets", "boardsInSets", "retired", "heldForApplications", "employersMerged", "employersKeptApart",
		"emptyEmployersDeleted", "jobsDeleted", "peopleRowsMoved", "peopleRowsToPages")
	c.Line("crawl:twin-boards" + dryNote(dry, "; --apply writes"))

	global := make([]string, 0)
	for _, s := range employers.GlobalJobIDSources() {
		global = append(global, string(s))
	}
	// Active boards of one ATS with the same open (id, title) set, two or more.
	rows, err := db.Select[repairBoard](ctx, `
		select f.id::text, f.source::text, f.slug, f.employer_id::text, e.name as employer_name, e.website, f.created_at,
		  count(*)::int as open_jobs,
		  string_agg(j.identifier || chr(31) || lower(j.title), chr(30) order by j.identifier, lower(j.title)) as list
		from crawl.feeds f
		join app.jobs j on j.feed_id = f.id and j.status = 'open'
		left join app.employers e on e.id = f.employer_id
		where f.status = 'active' and f.source::text in (?)
		group by f.id, e.id
		having count(*) >= ?`, db.In(global), employers.MinTwinJobs)
	if err != nil {
		return err
	}
	var order []string
	byKey := map[string][]repairBoard{}
	for _, b := range rows {
		sum := sha256.Sum256([]byte(b.List))
		b.List = hex.EncodeToString(sum[:])
		key := b.Source + ":" + b.List
		if _, seen := byKey[key]; !seen {
			order = append(order, key)
		}
		byKey[key] = append(byKey[key], b)
	}
	var sets [][]repairBoard
	for _, k := range order {
		if len(byKey[k]) > 1 {
			sets = append(sets, byKey[k])
		}
	}
	slices.SortStableFunc(sets, func(a, b []repairBoard) int {
		if d := strings.Compare(a[0].Source, b[0].Source); d != 0 {
			return d
		}
		return b[0].OpenJobs - a[0].OpenJobs
	})

	type perSource struct{ sets, boards, jobs int }
	var sourceOrder []string
	bySource := map[string]*perSource{}
	for _, set := range sets {
		s := bySource[set[0].Source]
		if s == nil {
			s = &perSource{}
			bySource[set[0].Source] = s
			sourceOrder = append(sourceOrder, set[0].Source)
		}
		s.sets++
		s.boards += len(set)
		s.jobs += set[0].OpenJobs * (len(set) - 1)
	}
	c.Linef("%d job lists on more than one board (ATS: lists / boards / duplicate open jobs):", len(sets))
	slices.SortStableFunc(sourceOrder, func(a, b string) int { return bySource[b].jobs - bySource[a].jobs })
	for _, source := range sourceOrder {
		s := bySource[source]
		c.Linef("  %-16s %d / %d / %d", source, s.sets, s.boards, s.jobs)
	}
	c.Line("")

	// How well the board's id names its employer: 2 = the website's label ("transperfect" on transperfect.com), 1 = its name.
	namesEmployer := func(b repairBoard) int {
		id := repairNotWord.ReplaceAllString(strings.ToLower(b.Slug), "")
		if b.Website != nil {
			if name := site.SiteName(*b.Website); id == site.SiteLabel(*b.Website) || (name != "" && id == name) {
				return 2
			}
		}
		if b.EmployerName != nil && identity.SameCompanyName(b.Slug, *b.EmployerName, identity.NameRule{}) {
			return 1
		}
		return 0
	}
	// The board to keep sorts first: its id names its employer, then an employer with a website, an employer, older.
	better := func(a, b repairBoard) int {
		if d := namesEmployer(b) - namesEmployer(a); d != 0 {
			return d
		}
		if d := repairBool(b.Website != nil) - repairBool(a.Website != nil); d != 0 {
			return d
		}
		if d := repairBool(b.EmployerID != nil) - repairBool(a.EmployerID != nil); d != 0 {
			return d
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	}
	describe := func(b repairBoard) string {
		name := "no employer"
		if b.EmployerName != nil {
			name = *b.EmployerName
		}
		site := ""
		if b.Website != nil {
			site = ", " + *b.Website
		}
		return fmt.Sprintf("%s (\"%s\"%s)", b.Slug, name, site)
	}

	for _, set := range sets[:min(len(sets), repairLimit(cmd.limit))] {
		totals.add("sets", 1)
		totals.add("boardsInSets", len(set))
		set = slices.Clone(set)
		slices.SortStableFunc(set, better)
		keep := set[0]
		how := employers.RetireHow{Reason: reason, Shared: keep.Source + ":jobs " + keep.List[:12], End: employers.EndMoved}
		c.Linef("%s %d open: keep %s", keep.Source, keep.OpenJobs, describe(keep))
		for _, loser := range set[1:] {
			stuck, err := employers.StuckApplications(ctx, repairRetireBoard(loser), repairRetireBoard(keep))
			if err != nil {
				return err
			}
			if stuck > 0 {
				c.Linef("  HOLD %s: %d prepared applications have no twin to move to", describe(loser), stuck)
				totals.add("heldForApplications", 1)
				continue
			}
			v, err := repairVerdict(ctx, loser, keep, how.Shared)
			if err != nil {
				return err
			}
			c.Linef("  retire %s%s", describe(loser), verdictNote(v))
			jobsThere, err := repairCountJobs(ctx, loser.ID)
			if err != nil {
				return err
			}
			if err := repairRetire(ctx, c, totals, dry, loser, keep, how, v, jobsThere); err != nil {
				return err
			}
		}
	}
	totals.print(c)
	return nil
}

var repairNotWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// ── crawl:rekey-moved ──────────────────────────────────────────────────────

// RekeyMoved is a one-off repair: saved jobs and applications a board
// retirement (before it rekeyed) left on a stale job key. Two kinds, per table
// (one row per person and job_key):
//   - moved: job_id is the twin job, job_key still names the retired one. It
//     takes the twin's key, unless the person already has a row there (or
//     another moved row of theirs takes it first, the older wins);
//   - dangling: job_key names a deleted job (job_id null, or a moved row that
//     couldn't take its twin's key). As the hourly deletion leaves them
//     (jobkeys.RekeyToPages): job_id null, back on the page's key when the
//     person has no other row there, else kept as it is. Never deleted.
//
// One transaction; safe to rerun.
type RekeyMoved struct {
	apply bool
}

func (*RekeyMoved) Name() string { return "crawl:rekey-moved" }
func (*RekeyMoved) Description() string {
	return "Fix saved jobs and applications left on a retired board's job key (count only without --apply)"
}

func (cmd *RekeyMoved) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Write the changes (without it, only count)")
}

func (cmd *RekeyMoved) Run(ctx context.Context, c *console.Console) error {
	c.Line("crawl:rekey-moved" + dryNote(!cmd.apply, "; --apply writes"))
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, t := range []struct{ name, table string }{{"applications", "app.applications"}, {"saved_jobs", "app.saved_jobs"}} {
			type count struct {
				Moved    int `db:"moved"`
				Dangling int `db:"dangling"`
			}
			n, err := db.SelectOne[count](ctx, `
				select count(*) filter (where r.job_id is not null)::int as moved,
				       count(*) filter (where r.job_id is null)::int as dangling
				from `+t.table+` r
				where r.job_key like 'job:%' and r.job_key is distinct from 'job:' || r.job_id::text`)
			if err != nil {
				return err
			}
			c.Linef("  %-13s moved with a stale key %d, dangling %d", t.name, n.Moved, n.Dangling)
			if !cmd.apply {
				continue
			}
			changed := func(query string) (int64, error) {
				r, err := db.Exec(ctx, strings.ReplaceAll(query, "%[1]s", t.table))
				if err != nil {
					return 0, err
				}
				return r.RowsAffected()
			}
			rekeyed, err := changed(`
				update %[1]s r set job_key = 'job:' || r.job_id::text
				where r.job_id is not null and r.job_key like 'job:%' and r.job_key <> 'job:' || r.job_id::text
				  and not exists (select 1 from %[1]s o where o.user_id = r.user_id and o.job_key = 'job:' || r.job_id::text)
				  and not exists (select 1 from %[1]s o where o.user_id = r.user_id and o.job_id = r.job_id
				                    and o.job_key like 'job:%' and o.job_key <> 'job:' || o.job_id::text and o.id < r.id)`)
			if err != nil {
				return err
			}
			// What's left names a deleted job: off the twin, back on its page where free.
			const stale = `r.job_key like 'job:%' and r.job_key is distinct from 'job:' || r.job_id::text`
			toPage, err := changed(`
				update %[1]s r set job_key = r.url_key, job_id = null
				where ` + stale + `
				  and not exists (select 1 from %[1]s o where o.user_id = r.user_id and o.job_key = r.url_key)
				  and not exists (select 1 from %[1]s o where o.user_id = r.user_id and o.url_key = r.url_key
				                    and o.job_key like 'job:%' and o.job_key is distinct from 'job:' || o.job_id::text and o.id < r.id)`)
			if err != nil {
				return err
			}
			unlinked, err := changed(`update %[1]s r set job_id = null where ` + stale + ` and r.job_id is not null`)
			if err != nil {
				return err
			}
			c.Linef("    rekeyed to the twin %d, back on the page %d, kept (page taken) %d", rekeyed, toPage, unlinked)
		}
		return nil
	})
}

// ── crawl:rebuild-employers ────────────────────────────────────────────────

// RebuildEmployers rebuilds which employer each board belongs to, for every
// employer holding more than one board, under the two-signal rule
// (identity.Judge), and re-checks every logged merge.
//
// An employer with one board can't hold a wrong join, so only multi-board
// employers are rebuilt. For each, from scratch:
//   - each board shows what is known of it: its name (its own, else read off
//     its ATS id), its ATS account (tenant), and the employer's website when
//     site.WebsiteFrom still accepts it (every board here got it from its own
//     jobs or ATS, or is a site of an account that did);
//   - a board that joins the employer itself (Judge with its name, website and
//     LinkedIn, as the crawler compares a new board) on the employer's ATS
//     account, or with names agreeing by more than the loose prefix
//     (identity.NamesAgreeClosely), stays; such boards needn't agree with each
//     other (huaweisweden, huaweiaustria), and no other board joins them;
//   - the others are grouped by Judge (a board passes with the group's given
//     names, or all its boards if none has one, and disagrees with none), those
//     whose name matches the employer's first, then by open jobs;
//   - the staying group keeps the employer and its id (no board joins it: the
//     group whose first board matches the employer's name, else the biggest,
//     reported). Every other group goes to the employer a logged merge folded
//     it out of (restored from crawl.employer_merges with its id, so that id
//     works again), else to a new employer named by its first board;
//   - boards, jobs (with fingerprints), prepared applications and, on a
//     restore, the merge's sites move; a website site.WebsiteFrom now refuses
//     is cleared; every moved board is a 'split' or 'unmerge' row in
//     crawl.employer_joins. To undo one, merge the two back (employers.Merge).
//
// An employer whose boards all stay together is left exactly as it is. One
// transaction per employer, holding its lock as a merge does.
type RebuildEmployers struct {
	apply    bool
	employer string
	limit    int
}

func (*RebuildEmployers) Name() string { return "crawl:rebuild-employers" }
func (*RebuildEmployers) Description() string {
	return "Re-check which employer each board of a multi-board employer belongs to (report only without --apply)"
}

func (cmd *RebuildEmployers) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Write the changes (without it, only report)")
	f.StringVar(&cmd.employer, "employer", "", "Only these employers (`id,…`)")
	f.IntVar(&cmd.limit, "limit", 0, "At most this many employers")
}

type rebuildEmployer struct {
	ID       string  `db:"id"`
	Name     string  `db:"name"`
	Website  *string `db:"website"`
	LinkedIn *string `db:"linkedin"`
}

type rebuildBoard struct {
	identity.Evidence
	ID       string
	Source   job.ATS
	Slug     string
	OpenJobs int
}

type rebuildGroup struct {
	boards   []*rebuildBoard
	why      []string
	openJobs int
}

type rebuildMerge struct {
	ID           string     `db:"id"`
	FromID       string     `db:"from_id"`
	IntoID       string     `db:"into_id"`
	Website      *string    `db:"website"`
	Reason       string     `db:"reason"`
	FromEmployer string     `db:"from_employer"`
	FeedIDs      pg.Strings `db:"feed_ids"`
	SiteIDs      pg.Strings `db:"site_ids"`
	Jobs         int        `db:"jobs"`
}

// rebuildSnapshot is what a merge kept of the employer it folded away (camelCase, as written).
type rebuildSnapshot struct {
	Name    string  `json:"name"`
	Website *string `json:"website"`
	Links   *struct {
		LinkedIn string `json:"linkedin"`
	} `json:"links"`
}

func (m rebuildMerge) snapshot() rebuildSnapshot {
	var s rebuildSnapshot
	_ = json.Unmarshal([]byte(m.FromEmployer), &s)
	return s
}

type rebuildAway struct {
	group   *rebuildGroup
	restore *rebuildMerge
}

type rebuildPlan struct {
	keep         *rebuildGroup
	nameMatched  bool
	away         []rebuildAway
	clearWebsite bool
}

func (cmd *RebuildEmployers) Run(ctx context.Context, c *console.Console) error {
	dry := !cmd.apply
	totals := newRepairTotals("employers", "kept", "split", "newEmployers", "restoredEmployers", "boardsMoved",
		"jobsMoved", "websitesCleared", "noBoardMatchesName")
	c.Line("crawl:rebuild-employers" + dryNote(dry, "; --apply writes"))

	var ids []string
	var err error
	if cmd.employer != "" {
		var only []string
		for _, s := range strings.Split(cmd.employer, ",") {
			if s = strings.TrimSpace(s); s != "" {
				only = append(only, s)
			}
		}
		ids, err = db.Select[string](ctx, `select employer_id::text from crawl.feeds where employer_id = any(?::uuid[])
			group by employer_id having count(*) > 1 order by employer_id`, pg.Strings(only))
	} else {
		ids, err = db.Select[string](ctx, `select employer_id::text from crawl.feeds where employer_id is not null
			group by employer_id having count(*) > 1 order by employer_id`)
	}
	if err != nil {
		return err
	}
	ids = ids[:min(len(ids), repairLimit(cmd.limit))]
	c.Linef("%d employers with more than one board\n", len(ids))
	for _, id := range ids {
		totals.add("employers", 1)
		if dry {
			err = cmd.rebuild(ctx, c, totals, dry, id)
		} else {
			err = db.Transaction(ctx, func(ctx context.Context) error {
				if err := locks.Employers(ctx, []string{id}, locks.Exclusive); err != nil {
					return err
				}
				return cmd.rebuild(ctx, c, totals, dry, id)
			})
		}
		if err != nil {
			return err
		}
	}
	if err := rebuildReportMerges(ctx, c); err != nil {
		return err
	}
	totals.print(c)
	return nil
}

// rebuild plans one employer, prints it, and (not dry) carries it out.
func (cmd *RebuildEmployers) rebuild(ctx context.Context, c *console.Console, totals *repairTotals, dry bool, id string) error {
	es, err := db.Select[rebuildEmployer](ctx, `select id::text, name, website, links->>'linkedin' as linkedin from app.employers where id = ?::uuid`, id)
	if err != nil || len(es) == 0 {
		return err
	}
	e := es[0]
	boards, err := rebuildBoardsOf(ctx, e)
	if err != nil {
		return err
	}
	merges, err := db.Select[rebuildMerge](ctx, `
		select m.id::text, m.from_id::text, m.into_id::text, m.website, m.reason, m.from_employer::text, m.feed_ids::text[], m.site_ids::text[], m.jobs
		from crawl.employer_merges m
		where m.feed_ids && (select coalesce(array_agg(f.id), '{}') from crawl.feeds f where f.employer_id = ?::uuid)
		  and not exists (select 1 from app.employers x where x.id = m.from_id)
		order by m.created_at desc`, id)
	if err != nil {
		return err
	}
	plan := rebuildPlanFor(e, boards, merges)
	jobsMoved := 0
	if len(plan.away) > 0 {
		if dry {
			var boardIDs []string
			for _, a := range plan.away {
				for _, b := range a.group.boards {
					boardIDs = append(boardIDs, b.ID)
				}
			}
			jobsMoved, err = db.SelectOne[int](ctx, `select count(*)::int from app.jobs where feed_id = any(?::uuid[]) and employer_id = ?::uuid`,
				pg.Strings(boardIDs), e.ID)
		} else {
			jobsMoved, err = rebuildApply(ctx, e, plan)
		}
	} else if plan.clearWebsite && !dry {
		_, err = db.Exec(ctx, `update app.employers set website = null, updated_at = now() where id = ?::uuid`, e.ID)
	}
	if err != nil {
		return err
	}
	rebuildReport(c, totals, dry, e, plan, jobsMoved)
	return nil
}

func rebuildBoardsOf(ctx context.Context, e rebuildEmployer) ([]*rebuildBoard, error) {
	type row struct {
		ID       string  `db:"id"`
		Source   string  `db:"source"`
		Slug     string  `db:"slug"`
		Name     *string `db:"name"`
		OpenJobs int     `db:"open_jobs"`
	}
	rows, err := db.Select[row](ctx, `select id::text, source::text, slug, name, open_jobs from crawl.feeds
		where employer_id = ?::uuid order by created_at, id`, e.ID)
	if err != nil {
		return nil, err
	}
	website := ""
	if e.Website != nil && site.WebsiteFrom(*e.Website) == *e.Website {
		website = *e.Website
	}
	out := make([]*rebuildBoard, len(rows))
	for i, f := range rows {
		source := job.ATS(f.Source)
		tenant := ""
		if s, err := sources.For(source); err == nil && s.TenantOf != nil {
			if t := s.TenantOf(f.Slug); t != "" {
				tenant = f.Source + ":" + t
			}
		}
		name := ""
		if f.Name != nil {
			name = *f.Name
		} else {
			name = identity.BoardIDName(source, f.Slug)
		}
		out[i] = &rebuildBoard{
			ID: f.ID, Source: source, Slug: f.Slug, OpenJobs: f.OpenJobs,
			Evidence: identity.Evidence{
				Name: name, NameFromID: f.Name == nil || *f.Name == "", Tenant: tenant,
				Host: identity.BoardHost(f.Slug), Website: website,
			},
		}
	}
	return out, nil
}

func hasSignal(v identity.Verdict, s identity.Signal) bool { return slices.Contains(v.Matched, s) }

func rebuildPlanFor(e rebuildEmployer, boards []*rebuildBoard, merges []rebuildMerge) rebuildPlan {
	// The employer itself, as the crawler compares a new board with it: its own name, website, LinkedIn.
	self := identity.Evidence{Name: e.Name, LinkedIn: repairDeref(e.LinkedIn), Tenant: rebuildEmployerTenant(e, boards)}
	if len(boards) > 0 {
		self.Website = boards[0].Website
	}
	// On the employer's own ATS account, compared as the crawler's account path compares a new site:
	// the employer's name counts as read off the id (it can agree, never disagree: Mellanox on NVIDIA's).
	verdictWithEmployer := func(b *rebuildBoard) identity.Verdict {
		other := self
		if b.Tenant != "" && b.Tenant == self.Tenant {
			other.NameFromID = true
		}
		return identity.Judge(b.Evidence, other)
	}
	// A board that joins the employer stays with it; such boards needn't agree with each other. Every board
	// here has the employer's website, so beyond it: the employer's ATS account (Workday's "Jpmc" sites of
	// JPMorgan Chase), or names agreeing by more than the loose prefix ("huaweisweden" / "Huawei" on huawei.com).
	var staying []*rebuildBoard
	for _, b := range boards {
		v := verdictWithEmployer(b)
		if v.Join && (hasSignal(v, identity.SignalTenant) || identity.NamesAgreeClosely(b.Evidence, self)) {
			staying = append(staying, b)
		}
	}
	matchesName := func(b *rebuildBoard) bool {
		return identity.NamesAgree(b.Evidence, identity.Evidence{Name: e.Name}, identity.NameRule{})
	}
	var ordered []*rebuildBoard
	for _, b := range boards {
		if !slices.Contains(staying, b) {
			ordered = append(ordered, b)
		}
	}
	slices.SortStableFunc(ordered, func(a, b *rebuildBoard) int {
		if d := repairBool(matchesName(b)) - repairBool(matchesName(a)); d != 0 {
			return d
		}
		return b.OpenJobs - a.OpenJobs
	})
	var groups []*rebuildGroup
	if len(staying) > 0 {
		g := &rebuildGroup{boards: staying}
		for _, b := range staying {
			g.why = append(g.why, "joins the employer: "+identity.Describe(verdictWithEmployer(b)))
			g.openJobs += b.OpenJobs
		}
		groups = append(groups, g)
	}
	for _, b := range ordered {
		// A board joins the first group it passes with as the crawler would: with every board that has a
		// given name (the group's identity; all of them if none has), and disagreeing with none. Two names
		// read off ids ("charliehealthepd", "charliehealthoutreach") are guesses that needn't agree.
		// The staying group takes no one else: a board left out of it doesn't join it another way.
		joined := false
		from := 0
		if len(staying) > 0 {
			from = 1
		}
		for _, g := range groups[min(from, len(groups)):] {
			var named []*rebuildBoard
			for _, m := range g.boards {
				if !m.NameFromID {
					named = append(named, m)
				}
			}
			if len(named) == 0 {
				named = g.boards
			}
			verdicts := make([]identity.Verdict, len(named))
			all := true
			for i, m := range named {
				verdicts[i] = identity.Judge(b.Evidence, m.Evidence)
				all = all && verdicts[i].Join
			}
			for _, m := range g.boards {
				all = all && identity.Judge(b.Evidence, m.Evidence).Conflict == ""
			}
			if all {
				g.boards = append(g.boards, b)
				g.why = append(g.why, identity.Describe(verdicts[0]))
				g.openJobs += b.OpenJobs
				joined = true
				break
			}
		}
		if !joined {
			why := "first of its group"
			if matchesName(b) {
				why = "name matches the employer"
			}
			groups = append(groups, &rebuildGroup{boards: []*rebuildBoard{b}, why: []string{why}, openJobs: b.OpenJobs})
		}
	}
	nameMatched := len(staying) > 0 || matchesName(groups[0].boards[0])
	keep := groups[0]
	if !nameMatched {
		for _, g := range groups[1:] {
			if g.openJobs > keep.openJobs {
				keep = g
			}
		}
	}
	used := map[string]bool{}
	var away []rebuildAway
	for _, g := range groups {
		if g == keep {
			continue
		}
		// The smallest logged merge that moved all of this group's boards in: that employer comes back.
		var restore *rebuildMerge
		for i := range merges {
			m := &merges[i]
			if used[m.FromID] {
				continue
			}
			all := true
			for _, b := range g.boards {
				all = all && slices.Contains(m.FeedIDs, b.ID)
			}
			if all && (restore == nil || len(m.FeedIDs) < len(restore.FeedIDs)) {
				restore = m
			}
		}
		if restore != nil {
			used[restore.FromID] = true
		}
		away = append(away, rebuildAway{group: g, restore: restore})
	}
	return rebuildPlan{
		keep: keep, nameMatched: nameMatched, away: away,
		clearWebsite: e.Website != nil && site.WebsiteFrom(*e.Website) != *e.Website,
	}
}

// rebuildEmployerTenant is the employer's ATS account: the only one among its
// boards, else the one of a board whose name agrees with the employer's.
// Several accounts and none named so (OCLC, BSMH, Volaris once joined on a
// shared host) = none, so an account alone keeps no board.
func rebuildEmployerTenant(e rebuildEmployer, boards []*rebuildBoard) string {
	var tenants []string
	for _, b := range boards {
		if b.Tenant != "" && !slices.Contains(tenants, b.Tenant) {
			tenants = append(tenants, b.Tenant)
		}
	}
	if len(tenants) <= 1 {
		if len(tenants) == 1 {
			return tenants[0]
		}
		return ""
	}
	for _, b := range boards {
		if b.Tenant != "" && identity.NamesAgree(b.Evidence, identity.Evidence{Name: e.Name}, identity.NameRule{}) {
			return b.Tenant
		}
	}
	return ""
}

// rebuildApply carries out a split, inside the employer's transaction; returns the jobs moved.
func rebuildApply(ctx context.Context, e rebuildEmployer, plan rebuildPlan) (int, error) {
	const reason = "crawl:rebuild-employers"
	moved := 0
	anchor := plan.keep.boards[0]
	for _, a := range plan.away {
		var into string
		var err error
		if a.restore != nil {
			into, err = rebuildRestore(ctx, *a.restore)
		} else {
			into, err = db.SelectOne[string](ctx, `insert into app.employers (name) values (?) returning id::text`, a.group.boards[0].Name)
		}
		if err != nil {
			return 0, err
		}
		boardIDs := make([]string, len(a.group.boards))
		for i, b := range a.group.boards {
			boardIDs[i] = b.ID
		}
		if _, err := db.Exec(ctx, `update crawl.feeds set employer_id = ?::uuid where id = any(?::uuid[])`, into, pg.Strings(boardIDs)); err != nil {
			return 0, err
		}
		moving, err := employers.LockJobs(ctx, `feed_id = any(?::uuid[]) and employer_id = ?::uuid`, pg.Strings(boardIDs), e.ID)
		if err != nil {
			return 0, err
		}
		if err := employers.MoveJobs(ctx, moving, into); err != nil {
			return 0, err
		}
		_, err = db.Exec(ctx, `update app.prepared_applications set employer_id = ?::uuid
			where employer_id = ?::uuid and job_id in (select id from app.jobs where feed_id = any(?::uuid[]))`,
			into, e.ID, pg.Strings(boardIDs))
		if err != nil {
			return 0, err
		}
		if a.restore != nil && len(a.restore.SiteIDs) > 0 {
			_, err := db.Exec(ctx, `update crawl.sites set employer_id = ?::uuid where id = any(?::uuid[]) and employer_id = ?::uuid`,
				into, pg.Strings(a.restore.SiteIDs), e.ID)
			if err != nil {
				return 0, err
			}
		}
		kind := identity.KindSplit
		if a.restore != nil {
			kind = identity.KindUnmerge
		}
		for _, b := range a.group.boards {
			err := identity.Log(ctx, identity.Join{
				Kind: kind, FeedID: b.ID, EmployerID: into, OtherID: e.ID,
				Evidence:  fmt.Sprintf("vs %s:%s: %s", anchor.Source, anchor.Slug, identity.Describe(identity.Judge(b.Evidence, anchor.Evidence))),
				BoardName: b.Name, EmployerName: e.Name, Reason: reason,
			})
			if err != nil {
				return 0, err
			}
		}
		if _, err := db.Exec(ctx, `update app.employers set facts_at = null where id = ?::uuid`, into); err != nil {
			return 0, err
		}
		if err := employers.RefreshPlaces(ctx, into); err != nil {
			return 0, err
		}
		moved += len(moving)
	}
	// Its jobs changed: recount its facts (the enricher's); a website site.WebsiteFrom refuses now goes.
	clear := ""
	if plan.clearWebsite {
		clear = ", website = null"
	}
	if _, err := db.Exec(ctx, `update app.employers set facts_at = null, updated_at = now()`+clear+` where id = ?::uuid`, e.ID); err != nil {
		return 0, err
	}
	return moved, employers.RefreshPlaces(ctx, e.ID)
}

// rebuildRestore brings back an employer a merge deleted, with its id and what
// it was (its company details), so its old id works again. Its website only if
// site.WebsiteFrom accepts it and nobody has it now. Job facts and places are recomputed.
func rebuildRestore(ctx context.Context, m rebuildMerge) (string, error) {
	s := m.snapshot()
	var website any
	if s.Website != nil && site.WebsiteFrom(*s.Website) == *s.Website {
		taken, err := db.Select[string](ctx, `select id::text from app.employers where website = ?`, *s.Website)
		if err != nil {
			return "", err
		}
		if len(taken) == 0 {
			website = *s.Website
		}
	}
	_, err := db.Exec(ctx, `
		insert into app.employers (id, name, website, logo_url, logo_source, kind, industry, description, links,
		  founded_year, employee_count, address, size, size_source, created_at)
		select ?::uuid, s->>'name', ?, s->>'logoUrl', s->>'logoSource', coalesce(s->>'kind', 'unknown'), s->>'industry',
		  s->>'description', coalesce(nullif(s->'links', 'null'::jsonb), '{}'::jsonb), (s->>'foundedYear')::smallint,
		  (s->>'employeeCount')::int, nullif(s->'address', 'null'::jsonb), s->>'size', s->>'sizeSource',
		  coalesce((s->>'createdAt')::timestamptz, now())
		from (select ?::jsonb as s) x`, m.FromID, website, m.FromEmployer)
	return m.FromID, err
}

func rebuildReport(c *console.Console, totals *repairTotals, dry bool, e rebuildEmployer, plan rebuildPlan, jobsMoved int) {
	split := len(plan.away) > 0
	if split {
		totals.add("split", 1)
	} else {
		totals.add("kept", 1)
	}
	for _, a := range plan.away {
		if a.restore != nil {
			totals.add("restoredEmployers", 1)
		} else {
			totals.add("newEmployers", 1)
		}
		totals.add("boardsMoved", len(a.group.boards))
	}
	totals.add("jobsMoved", jobsMoved)
	if plan.clearWebsite {
		totals.add("websitesCleared", 1)
	}
	if !plan.nameMatched {
		totals.add("noBoardMatchesName", 1)
	}
	line := func(b *rebuildBoard, why string) string {
		fromID := ""
		if b.NameFromID {
			fromID = " (name from its id)"
		}
		return fmt.Sprintf("    %s:%s  \"%s\"%s  %d open  [%s]", b.Source, b.Slug, b.Name, fromID, b.OpenJobs, why)
	}
	group := func(g *rebuildGroup) string {
		lines := make([]string, len(g.boards))
		for i, b := range g.boards {
			lines[i] = line(b, g.why[i])
		}
		return strings.Join(lines, "\n")
	}
	var out strings.Builder
	head := "KEEP "
	if split {
		head = "SPLIT"
	}
	website := "no website"
	if e.Website != nil {
		website = *e.Website
	}
	fmt.Fprintf(&out, "%s %s \"%s\"  %s", head, e.ID, e.Name, website)
	if plan.clearWebsite {
		out.WriteString(" (refused by domain.ts: cleared)")
	}
	if !plan.nameMatched {
		out.WriteString("  (no board matches its name: the biggest group stays)")
	}
	out.WriteString("\n  stays:\n" + group(plan.keep))
	for _, a := range plan.away {
		if a.restore != nil {
			fmt.Fprintf(&out, "\n  → restored \"%s\" %s (merge %s)", a.restore.snapshot().Name, a.restore.FromID, a.restore.Reason)
		} else {
			fmt.Fprintf(&out, "\n  → new \"%s\"", a.group.boards[0].Name)
		}
		fmt.Fprintf(&out, "  vs \"%s\": %s\n%s", plan.keep.boards[0].Name,
			identity.Describe(identity.Judge(a.group.boards[0].Evidence, plan.keep.boards[0].Evidence)), group(a.group))
	}
	if split {
		would := "moved"
		if dry {
			would = "would move"
		}
		fmt.Fprintf(&out, "\n  %d jobs %s", jobsMoved, would)
	}
	out.WriteString("\n")
	c.Line(out.String())
}

// rebuildReportMerges re-checks every logged merge: would Judge still merge them, and is the merged-away employer back?
func rebuildReportMerges(ctx context.Context, c *console.Console) error {
	rows, err := db.Select[rebuildMerge](ctx, `select id::text, from_id::text, into_id::text, website, reason, from_employer::text,
		feed_ids::text[], site_ids::text[], jobs from crawl.employer_merges order by created_at`)
	if err != nil || len(rows) == 0 {
		return err
	}
	c.Linef("logged merges (%d), re-checked:", len(rows))
	pass := 0
	for _, m := range rows {
		from := m.snapshot()
		into, intoFound, err := identity.EmployerOf(ctx, m.IntoID)
		if err != nil {
			return err
		}
		back, err := db.Select[string](ctx, `select id::text from app.employers where id = ?::uuid`, m.FromID)
		if err != nil {
			return err
		}
		website := ""
		if m.Website != nil && site.WebsiteFrom(*m.Website) == *m.Website {
			website = *m.Website
		}
		// crawl:case-duplicates merges two employers of one ATS company id (AbbVie / abbvie): a tenant signal.
		tenant := ""
		if m.Reason == "crawl:case-duplicates" {
			tenant = "one ATS company id"
		}
		fromLinkedIn := ""
		if from.Links != nil {
			fromLinkedIn = from.Links.LinkedIn
		}
		v := identity.Judge(
			identity.Evidence{Name: from.Name, Website: website, LinkedIn: fromLinkedIn, Tenant: tenant},
			identity.Evidence{Name: into.Name, Website: website, LinkedIn: into.LinkedIn, Tenant: tenant},
		)
		verdict := "FAIL"
		if v.Join {
			pass++
			verdict = "PASS"
		}
		intoName := "(gone)"
		if intoFound {
			intoName = into.Name
		}
		isBack := ""
		if len(back) > 0 {
			isBack = "  (employer is back)"
		}
		c.Linef("  %s \"%s\" → \"%s\"  %s  %s  %d boards, %d jobs: %s%s", verdict, from.Name, intoName, repairDeref(m.Website), m.Reason,
			len(m.FeedIDs), m.Jobs, identity.Describe(v), isBack)
	}
	c.Linef("  %d pass, %d fail (a failing one is undone above when its boards group apart)", pass, len(rows)-pass)
	return nil
}

// ── crawl:websites ─────────────────────────────────────────────────────────

// FillWebsites fills employers.website for employers that lack one, and from
// their ATS the logo, and the name of one named by its board id.
//
// Passes, surest first:
//  1. tidy: a website stored in an older form ("careers.acme.com", or a shared
//     host like linkedin.com) is rewritten as site.WebsiteFrom reads it now.
//  2. its jobs, no network: the host most of the employer's jobs live on, when
//     that is the company's own (a board behind careers.acme.com).
//  3. its ATS: Source.Profile for each of its boards that can give what the
//     employer lacks (one request each, paced per host): the website, the logo
//     (an employer without one, or with only its site's icon; logo_source
//     'ats'), the name (an employer still named by its board id, "sanjel" →
//     "Sanjel Energy Services Inc", also kept as the board's name). Skipped
//     with --offline.
//  4. its jobs' text, no network: the one domain its latest ads mention whose
//     label names one of its boards (site.WebsiteFromText; never for an agency
//     or staffing firm).
//  5. a website whose careers page links exactly one board, this employer's
//     (crawl.sites, from discovery's careers_page). Last, since an acquired
//     company's site often links its parent's board (hotjar.com → Contentsquare).
//
// When the website already belongs to another employer, passes 1 and 2 take
// the two for one company when a second signal agrees and none disagrees
// (identity.Judge) and merge this one into that one (employers.SetWebsite,
// logged in crawl.employer_merges); otherwise both stay, logged in
// crawl.employer_joins. Passes 3 to 5 are weaker evidence (a domain an ad
// mentions, an ATS's logo link, a careers page linking a board): they only give
// a website nobody has yet, and leave a taken one alone (counted, and printed).
// Never replaces a website, logo or name already set (but pass 1's tidying and
// a name that is the board id). Safe to rerun; an employer whose ATS shows
// nothing is asked again on the next run.
type FillWebsites struct {
	dry         bool
	offline     bool
	only        string
	limit       int
	concurrency int

	onlyList []string
	http     *fetch.Client
	mu       sync.Mutex
	results  map[string]int
	asked    map[job.ATS]*websitesAsked
	askOrder []job.ATS
	c        *console.Console
}

type websitesAsked struct{ asked, found int }

const (
	websitesBatch = 200
	// Ads read per employer in pass 4: its latest open ones.
	websitesTextJobs = 5
	// An employer named by its board id ("sanjel" for sanjel.bamboohr.com): its name is the id, caselessly.
	websitesNamedByID = `exists (select 1 from crawl.feeds f where f.employer_id = e.id and lower(f.slug) = lower(e.name))`
	// Its logo, unless that is only its site's icon (the enricher's favicon), which the ATS's replaces.
	websitesLogoOfOwn = `case when e.logo_source = 'favicon' then null else e.logo_url end`
)

func (*FillWebsites) Name() string { return "crawl:websites" }
func (*FillWebsites) Description() string {
	return "Fill employers' websites (and from their ATS, logos and names)"
}

func (cmd *FillWebsites) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.dry, "dry", false, "Write nothing, only report")
	f.BoolVar(&cmd.offline, "offline", false, "Skip the ATS lookups (no network)")
	f.StringVar(&cmd.only, "only", "", "Only employers with a board on these ATSs (`ats,…`)")
	f.IntVar(&cmd.limit, "limit", 0, "At most this many employers")
	f.IntVar(&cmd.concurrency, "concurrency", 8, "Employers asked of their ATSs at once")
}

func (cmd *FillWebsites) tally(what string) {
	cmd.mu.Lock()
	cmd.results[what]++
	cmd.mu.Unlock()
}

func (cmd *FillWebsites) Run(ctx context.Context, c *console.Console) error {
	if cmd.limit < 0 {
		return fmt.Errorf("--limit must be a whole number, got %d", cmd.limit)
	}
	if cmd.concurrency < 0 {
		return fmt.Errorf("--concurrency must be a whole number, got %d", cmd.concurrency)
	}
	cmd.concurrency = max(1, cmd.concurrency)
	cmd.onlyList = nil
	for _, s := range strings.Split(cmd.only, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if !slices.Contains(job.AllATS, job.ATS(s)) {
			return fmt.Errorf("unknown ATS in --only: %s", s)
		}
		cmd.onlyList = append(cmd.onlyList, s)
	}
	cmd.c = c
	cmd.results = map[string]int{}
	cmd.asked = map[job.ATS]*websitesAsked{}
	cmd.askOrder = nil
	// Pages of a few MB (Personio's) are fine; past 8 MB something is off.
	cmd.http = fetch.New(fetch.Config{Gap: time.Second, Timeout: 20 * time.Second, Retries: 1, MaxBytes: 8 << 20})

	c.Line("crawl:websites" + dryNote(cmd.dry, ""))
	if err := cmd.tidy(ctx); err != nil {
		return err
	}
	if err := cmd.fill(ctx); err != nil {
		return err
	}
	c.Line("\ndone:")
	// Sorted as JavaScript sorts [what, n] pairs: by "what,n".
	keys := make([]string, 0, len(cmd.results))
	for k := range cmd.results {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i]+","+strconv.Itoa(cmd.results[keys[i]]) < keys[j]+","+strconv.Itoa(cmd.results[keys[j]])
	})
	for _, k := range keys {
		c.Linef("  %-28s %d", k, cmd.results[k])
	}
	if len(cmd.askOrder) > 0 {
		c.Line("ATS lookups (boards asked → gave something wanted):")
		order := slices.Clone(cmd.askOrder)
		slices.SortStableFunc(order, func(a, b job.ATS) int { return cmd.asked[b].asked - cmd.asked[a].asked })
		for _, ats := range order {
			c.Linef("  %-16s %d → %d", ats, cmd.asked[ats].asked, cmd.asked[ats].found)
		}
	}
	return nil
}

// tidy is pass 1: websites stored in a form site.WebsiteFrom no longer gives.
func (cmd *FillWebsites) tidy(ctx context.Context) error {
	type row struct {
		ID      string `db:"id"`
		Website string `db:"website"`
	}
	rows, err := db.Select[row](ctx, `select id::text, website from app.employers where website is not null`)
	if err != nil {
		return err
	}
	for _, r := range rows {
		clean := site.WebsiteFrom(r.Website)
		if clean == r.Website {
			continue
		}
		switch {
		case cmd.dry && clean != "":
			cmd.tally("tidy: would rewrite")
		case cmd.dry:
			cmd.tally("tidy: would clear")
		case clean == "":
			if _, err := db.Exec(ctx, `update app.employers set website = null, updated_at = now() where id = ?::uuid`, r.ID); err != nil {
				return err
			}
			cmd.tally("tidy: cleared")
		default:
			result, err := cmd.save(ctx, r.ID, clean, employers.WebsiteOptions{Reason: "crawl:websites tidy", Replace: true})
			if err != nil {
				return err
			}
			cmd.tally("tidy: " + result)
		}
	}
	return nil
}

type websitesWant struct {
	id    string
	name  string
	lacks map[sources.ProfileField]bool
}

// fill runs passes 2 to 5, a batch of employers lacking a website, a logo or a name of their own at a time.
func (cmd *FillWebsites) fill(ctx context.Context) error {
	limit := repairLimit(cmd.limit)
	after := ""
	done := 0
	for done < limit {
		type row struct {
			ID        string  `db:"id"`
			Name      string  `db:"name"`
			Website   *string `db:"website"`
			Logo      *string `db:"logo"`
			NamedByID bool    `db:"named_by_id"`
		}
		var where []string
		var args []any
		// A logo or a name only from the ATS (skipped offline), only for one with open jobs.
		if cmd.offline {
			where = append(where, `e.website is null`)
		} else {
			where = append(where, `(e.website is null or (e.open_jobs > 0 and ((`+websitesLogoOfOwn+`) is null or `+websitesNamedByID+`)))`)
		}
		if after != "" {
			where = append(where, `e.id > ?::uuid`)
			args = append(args, after)
		}
		if len(cmd.onlyList) > 0 {
			where = append(where, `exists (select 1 from crawl.feeds f where f.employer_id = e.id and f.source::text in (?))`)
			args = append(args, db.In(cmd.onlyList))
		}
		args = append(args, min(websitesBatch, limit-done))
		batch, err := db.Select[row](ctx, `select e.id::text, e.name, e.website, `+websitesLogoOfOwn+` as logo, `+websitesNamedByID+` as named_by_id
			from app.employers e where `+strings.Join(where, " and ")+` order by e.id limit ?`, args...)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		after = batch[len(batch)-1].ID
		done += len(batch)
		var ids []string
		for _, b := range batch {
			if b.Website == nil {
				ids = append(ids, b.ID)
			}
		}

		var left []string
		if len(ids) > 0 {
			found, err := cmd.fromJobs(ctx, ids)
			if err != nil {
				return err
			}
			if left, err = cmd.apply(ctx, "jobs", ids, found, true); err != nil {
				return err
			}
		}
		if !cmd.offline {
			var wants []websitesWant
			for _, b := range batch {
				lacks := map[sources.ProfileField]bool{}
				if slices.Contains(left, b.ID) {
					lacks[sources.GivesWebsite] = true
				}
				if b.Logo == nil {
					lacks[sources.GivesLogo] = true
				}
				if b.NamedByID {
					lacks[sources.GivesName] = true
				}
				if len(lacks) > 0 {
					wants = append(wants, websitesWant{id: b.ID, name: b.Name, lacks: lacks})
				}
			}
			if left, err = cmd.fromAts(ctx, wants); err != nil {
				return err
			}
		}
		if len(left) > 0 {
			found, err := cmd.fromText(ctx, left)
			if err != nil {
				return err
			}
			if left, err = cmd.apply(ctx, "job text", left, found, false); err != nil {
				return err
			}
		}
		if len(left) > 0 {
			found, err := cmd.fromSites(ctx, left)
			if err != nil {
				return err
			}
			if left, err = cmd.apply(ctx, "careers page", left, found, false); err != nil {
				return err
			}
		}
		for range left {
			cmd.tally("none found")
		}
		cmd.c.Linef("  %d employers lacking a website, logo or name looked at", done)
	}
	return nil
}

// apply saves the websites found for some of ids (merging into an owner only if merge); returns the rest.
func (cmd *FillWebsites) apply(ctx context.Context, pass string, ids []string, found map[string]string, merge bool) ([]string, error) {
	var left []string
	for _, id := range ids {
		site, ok := found[id]
		if !ok {
			left = append(left, id)
			continue
		}
		result, err := cmd.save(ctx, id, site, employers.WebsiteOptions{Reason: "crawl:websites " + pass, NoMerge: !merge})
		if err != nil {
			return nil, err
		}
		cmd.tally(pass + ": " + result)
	}
	return left, nil
}

// fromJobs is pass 2: each employer's website from its jobs' hosts.
func (cmd *FillWebsites) fromJobs(ctx context.Context, ids []string) (map[string]string, error) {
	type row struct {
		ID   string  `db:"id"`
		Host *string `db:"host"`
		N    int     `db:"n"`
	}
	hosts, err := db.Select[row](ctx, `
		select employer_id::text as id, lower(substring(url from '^[a-zA-Z]+://([^/?#:]+)')) as host, count(*)::int as n
		from app.jobs where employer_id = any(?::uuid[])
		group by employer_id, 2`, pg.Strings(ids))
	if err != nil {
		return nil, err
	}
	// Per employer, the company-looking domain most of its jobs are on.
	type pick struct {
		domain string
		n      int
	}
	best := map[string]pick{}
	perDomain := map[string]int{}
	for _, h := range hosts {
		domain := site.BareDomain(repairDeref(h.Host))
		if domain == "" {
			continue
		}
		key := h.ID + " " + domain
		n := perDomain[key] + h.N // two hosts (www., careers.) can be one domain
		perDomain[key] = n
		if n > best[h.ID].n {
			best[h.ID] = pick{domain, n}
		}
	}
	out := make(map[string]string, len(best))
	for id, b := range best {
		out[id] = b.domain
	}
	return out, nil
}

// fromSites is pass 5: a website whose careers page links exactly one board, this employer's.
func (cmd *FillWebsites) fromSites(ctx context.Context, ids []string) (map[string]string, error) {
	type row struct {
		ID     string `db:"id"`
		Domain string `db:"domain"`
	}
	linked, err := db.Select[row](ctx, `
		select f.employer_id::text as id, s.domain
		from crawl.sites s join crawl.feeds f on s.found[1] = f.source || ':' || f.slug
		where cardinality(s.found) = 1 and f.employer_id = any(?::uuid[])`, pg.Strings(ids))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, l := range linked {
		if domain := site.BareDomain(l.Domain); domain != "" {
			if _, ok := out[l.ID]; !ok {
				out[l.ID] = domain
			}
		}
	}
	return out, nil
}

// fromText is pass 4: each employer's website from the domains its latest ads mention, when one names one of its boards.
func (cmd *FillWebsites) fromText(ctx context.Context, ids []string) (map[string]string, error) {
	type row struct {
		ID    string     `db:"id"`
		Name  string     `db:"name"`
		Kind  string     `db:"kind"`
		Slugs pg.Strings `db:"slugs"`
		Texts pg.Strings `db:"texts"`
	}
	rows, err := db.Select[row](ctx, `
		select e.id::text, e.name, e.kind,
		  (select array_agg(f.slug) from crawl.feeds f where f.employer_id = e.id) as slugs,
		  (select array_agg(j.description) from (
		    select j.description from app.jobs j where j.employer_id = e.id and j.status = 'open'
		    order by j.first_seen_at desc limit ?) j) as texts
		from app.employers e where e.id = any(?::uuid[])`, websitesTextJobs, pg.Strings(ids))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		if r.Kind == "agency" || r.Kind == "staffing" || len(r.Texts) == 0 {
			continue
		}
		found := map[string]bool{}
		var first string
		for _, slug := range r.Slugs {
			if d := site.WebsiteFromText(r.Texts, slug, r.Name); d != "" {
				if len(found) == 0 {
					first = d
				}
				found[d] = true
			}
		}
		if len(found) == 1 {
			out[r.ID] = first
		}
	}
	return out, nil
}

// fromAts is pass 3: ask each employer's boards' ATSs for what it lacks,
// `concurrency` employers at a time, each board whose ATS can give some of it,
// until nothing is left; returns the employers still without a website.
func (cmd *FillWebsites) fromAts(ctx context.Context, wants []websitesWant) ([]string, error) {
	var leftOrder []string
	left := map[string]bool{}
	for _, w := range wants {
		if w.lacks[sources.GivesWebsite] {
			leftOrder = append(leftOrder, w.id)
			left[w.id] = true
		}
	}
	if len(wants) == 0 {
		return nil, nil
	}
	type board struct {
		ID         string  `db:"id"`
		EmployerID string  `db:"employer_id"`
		Source     string  `db:"source"`
		Slug       string  `db:"slug"`
		Status     string  `db:"status"`
		Name       *string `db:"name"`
	}
	wantIDs := make([]string, len(wants))
	for i, w := range wants {
		wantIDs[i] = w.id
	}
	boards, err := db.Select[board](ctx, `select id::text, employer_id::text, source::text, slug, status::text, name
		from crawl.feeds where employer_id = any(?::uuid[])`, pg.Strings(wantIDs))
	if err != nil {
		return nil, err
	}
	byEmployer := map[string][]board{}
	for _, b := range boards {
		if len(cmd.onlyList) > 0 && !slices.Contains(cmd.onlyList, b.Source) {
			continue
		}
		byEmployer[b.EmployerID] = append(byEmployer[b.EmployerID], b)
	}
	var queue []websitesWant
	for _, w := range wants {
		if _, ok := byEmployer[w.id]; ok {
			queue = append(queue, w)
		}
	}
	var (
		next     int
		firstErr error
		wg       sync.WaitGroup
	)
	take := func() (websitesWant, bool) {
		cmd.mu.Lock()
		defer cmd.mu.Unlock()
		if next >= len(queue) || firstErr != nil {
			return websitesWant{}, false
		}
		next++
		return queue[next-1], true
	}
	fail := func(err error) {
		cmd.mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		cmd.mu.Unlock()
	}
	worker := func() error {
		for want, ok := take(); ok; want, ok = take() {
			lacks := want.lacks
			// Watched boards first: a moved or dead one mostly 404s.
			list := slices.Clone(byEmployer[want.id])
			slices.SortStableFunc(list, func(a, b board) int {
				return repairBool(b.Status == "active") - repairBool(a.Status == "active")
			})
			for _, b := range list {
				source, err := sources.For(job.ATS(b.Source))
				if err != nil {
					return err
				}
				// The name only from the board it is the id of.
				var useful []sources.ProfileField
				if source.Profile != nil {
					for _, f := range source.Profile.Gives {
						if lacks[f] && (f != sources.GivesName || strings.EqualFold(b.Slug, want.name)) {
							useful = append(useful, f)
						}
					}
				}
				if len(useful) == 0 {
					continue
				}
				cmd.mu.Lock()
				count := cmd.asked[source.ID]
				if count == nil {
					count = &websitesAsked{}
					cmd.asked[source.ID] = count
					cmd.askOrder = append(cmd.askOrder, source.ID)
				}
				count.asked++
				cmd.mu.Unlock()
				p := sources.ReadProfile(ctx, cmd.http, source, b.Slug)
				gave := false
				for _, f := range useful {
					gave = gave || (f == sources.GivesWebsite && p.Website != "") || (f == sources.GivesLogo && p.Logo != "") || (f == sources.GivesName && p.Name != "")
				}
				if gave {
					cmd.mu.Lock()
					count.found++
					cmd.mu.Unlock()
				}
				if p.Website != "" && lacks[sources.GivesWebsite] {
					delete(lacks, sources.GivesWebsite)
					cmd.mu.Lock()
					delete(left, want.id)
					cmd.mu.Unlock()
					result, err := cmd.save(ctx, want.id, p.Website, employers.WebsiteOptions{Reason: "crawl:websites ATS", NoMerge: true})
					if err != nil {
						return err
					}
					cmd.tally("ATS website: " + result)
				}
				if logo := goodImageURL(p.Logo); logo != "" && lacks[sources.GivesLogo] {
					delete(lacks, sources.GivesLogo)
					result, err := cmd.saveLogo(ctx, want.id, logo)
					if err != nil {
						return err
					}
					cmd.tally("ATS logo: " + result)
				}
				if p.Name != "" && lacks[sources.GivesName] && slices.Contains(useful, sources.GivesName) {
					delete(lacks, sources.GivesName)
					result, err := cmd.saveName(ctx, want.id, b.ID, b.Slug, b.Name, p.Name)
					if err != nil {
						return err
					}
					cmd.tally("ATS name: " + result)
				}
				if len(lacks) == 0 {
					break
				}
			}
		}
		return nil
	}
	for range min(cmd.concurrency, len(queue)) {
		wg.Go(func() {
			if err := worker(); err != nil {
				fail(err)
			}
		})
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	var out []string
	for _, id := range leftOrder {
		if left[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// save writes one website (or, dry, says what would happen). A website another
// employer has, in a pass that may not merge, is printed. A failure (a race
// with the crawler) is counted, not fatal.
func (cmd *FillWebsites) save(ctx context.Context, employerID, website string, opts employers.WebsiteOptions) (string, error) {
	if cmd.dry {
		owners, err := db.Select[string](ctx, `select id::text from app.employers where website = ? limit 1`, website)
		if err != nil {
			return "", err
		}
		ownerID := ""
		if len(owners) > 0 {
			ownerID = owners[0]
		}
		owner, ok, err := identity.EmployerOf(ctx, ownerID)
		if err != nil {
			return "", err
		}
		if !ok || owner.ID == employerID {
			return "would set", nil
		}
		if opts.NoMerge {
			cmd.c.Linef("  %s: %s → %s is %s's, not merged", opts.Reason, employerID, website, owner.ID)
			return "would skip (taken)", nil
		}
		self, ok, err := identity.EmployerOf(ctx, employerID)
		if err != nil {
			return "", err
		}
		if ok {
			withSite := self.Evidence
			withSite.Website = website
			if v := identity.Judge(withSite, owner.Evidence); !v.Join {
				cmd.c.Linef("  %s: \"%s\" → %s is \"%s\"'s: %s", opts.Reason, self.Name, website, owner.Name, identity.Describe(v))
				return "would refuse", nil
			}
		}
		return "would merge", nil
	}
	result, err := employers.SetWebsite(ctx, employerID, website, opts)
	if err != nil {
		cmd.c.Errorf("  %s → %s: %v", employerID, website, err)
		return "failed", nil
	}
	switch result {
	case employers.WebsiteTaken:
		cmd.c.Linef("  %s: %s → %s is another employer's, not merged", opts.Reason, employerID, website)
	case employers.WebsiteRefused:
		cmd.c.Linef("  %s: %s → %s is another employer's, no second signal agrees: not merged", opts.Reason, employerID, website)
	}
	return string(result), nil
}

// saveLogo: the ATS's logo for an employer without one, or with only its site's icon (the ATS's wins over the homepage's).
func (cmd *FillWebsites) saveLogo(ctx context.Context, employerID, logo string) (string, error) {
	if cmd.dry {
		return "would set", nil
	}
	r, err := db.Exec(ctx, `update app.employers set logo_url = ?, logo_source = 'ats', updated_at = now()
		where id = ?::uuid and (logo_url is null or logo_source = 'favicon')`, logo, employerID)
	if err != nil {
		return "", err
	}
	if n, _ := r.RowsAffected(); n > 0 {
		return "set", nil
	}
	return "unchanged", nil
}

// saveName: the ATS's name for an employer still named by this board's id,
// kept as the board's name too (as the crawler does for a new board, Source.Profile).
func (cmd *FillWebsites) saveName(ctx context.Context, employerID, boardID, slug string, boardName *string, name string) (string, error) {
	if cmd.dry {
		cmd.c.Linef("  name: %s → %s", slug, name)
		return "would set", nil
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (string, error) {
		if boardName == nil {
			if _, err := db.Exec(ctx, `update crawl.feeds set name = ? where id = ?::uuid and name is null`, name, boardID); err != nil {
				return "", err
			}
		}
		r, err := db.Exec(ctx, `update app.employers set name = ?, updated_at = now() where id = ?::uuid and lower(name) = lower(?)`,
			name, employerID, slug)
		if err != nil {
			return "", err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			return "set", nil
		}
		return "unchanged", nil
	})
}

// Hosts and paths that serve tracking pixels, not pictures.
var (
	imageTracking = regexp.MustCompile(`(?i)(^|\.)(facebook\.com|doubleclick\.net|google-analytics\.com|googletagmanager\.com|bat\.bing\.com|linkedin\.com/px|analytics\.|pixel\.|t\.co$)|/(pixel|spacer|blank|transparent|tracking|1x1)[^/]*\.(gif|png)$|/tr/?$`)
	imageTiny     = regexp.MustCompile(`[?&](w|width|h|height)=1(&|$)`)
	ipv4Host      = regexp.MustCompile(`^\d+(\.\d+){3}$`)
)

// goodImageURL is an image URL we may show: https, a public-looking host, no
// credentials, not a tracking pixel, and of sane length; "" otherwise (the
// image itself isn't fetched). As the API's enrich/homepage.ts goodImageUrl,
// which has no Go home yet.
func goodImageURL(raw string) string {
	if raw == "" || len(raw) > 500 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if !strings.Contains(host, ".") || ipv4Host.MatchString(host) || strings.Contains(host, ":") {
		return ""
	}
	if imageTracking.MatchString(host+u.EscapedPath()) || imageTracking.MatchString(u.EscapedPath()) {
		return ""
	}
	if u.RawQuery != "" && imageTiny.MatchString("?"+u.RawQuery) {
		return ""
	}
	u.Scheme, u.Host = "https", strings.ToLower(u.Host)
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}
