package commands

import (
	"context"
	"flag"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/crawl/audit"
	"app/crawl/config"
	"app/crawl/counts"
	"app/crawl/months"
)

var statsCommands = []laravel.Command{&CrawlStats{}, &CrawlMonths{}}

// CrawlStats is the one way to count what we watch:
//
//	company       = an app.employers row (one per website, merged across ATSs)
//	watched board = an active crawl.feeds row (one company board on one ATS)
//
// Then how much of each company detail the enricher has filled in, and last,
// how accurate the job data was in the last truth audit. The queries are
// crawl/counts (the admin area shows the same numbers); every number comes
// straight from the database, so every session answers the same.
type CrawlStats struct{}

func (*CrawlStats) Name() string { return "crawl:stats" }
func (*CrawlStats) Description() string {
	return "How many companies, watched boards and open jobs we have, discovery runs, company details, audit accuracy"
}

func (*CrawlStats) Run(ctx context.Context, c *console.Console) error {
	companies, err := counts.CountCompanies(ctx)
	if err != nil {
		return err
	}
	boards, err := counts.CountBoards(ctx)
	if err != nil {
		return err
	}
	jobs, err := counts.CountJobs(ctx)
	if err != nil {
		return err
	}

	c.Line("companies (app.employers)")
	c.Linef("  total                 %s", thousands(companies.Total))
	c.Linef("  with open jobs        %s", thousands(companies.Open))
	c.Linef("  added in last 7 days  %s", thousands(companies.Week))
	c.Line("\nboards (crawl.feeds; watched = active)")
	c.Linef("  total                 %s", thousands(boards.Total))
	c.Linef("  watched (active)      %s", thousands(boards.Active))
	c.Linef("  with open jobs        %s", thousands(boards.Open))
	c.Linef("  watched, never checked %s", thousands(boards.Never))
	c.Linef("  added in last 7 days  %s", thousands(boards.Week))
	c.Line("\nopen jobs (app.jobs)")
	c.Linef("  total                 %s", thousands(jobs.Open))
	c.Linef("  first seen in 7 days  %s", thousands(jobs.Week))

	bySource, err := counts.BoardsBySource(ctx)
	if err != nil {
		return err
	}
	c.Line("\nboards by ATS        active     moved      dead    paused   w/ jobs  unchecked   open jobs")
	for _, r := range bySource {
		c.Linef("  %-16s%s%12s", r.Source, columns(10, r.Active, r.Moved, r.Dead, r.Paused, r.OpenBoards, r.Never), thousands(r.OpenJobs))
	}

	backlog, err := counts.BacklogBySource(ctx)
	if err != nil {
		return err
	}
	c.Line("\nbacklog by ATS (watched boards due now)   new     known  oldest (h)")
	for _, r := range backlog {
		c.Linef("  %-16s%s", r.Source, columns(10, r.Fresh, r.Known, orZero(r.OldestHours)))
	}

	failing, err := counts.FailingBySource(ctx)
	if err != nil {
		return err
	}
	c.Line("\nhealth: watched boards failing now, by ATS and error kind")
	if len(failing) == 0 {
		c.Line("  none")
	}
	for _, source := range distinct(failing, func(r counts.SourceFailing) string { return r.Source }) {
		var kinds []string
		for _, r := range failing {
			if r.Source == source {
				kinds = append(kinds, r.Kind+" "+thousands(r.Boards))
			}
		}
		c.Linef("  %-16s%s", source, strings.Join(kinds, ", "))
	}

	emptied, err := counts.EmptiedBoards(ctx)
	if err != nil {
		return err
	}
	c.Line("\nhealth: boards where more than half the open jobs closed in the last day")
	if len(emptied) == 0 {
		c.Line("  none")
	}
	for _, source := range distinct(emptied, func(r counts.EmptiedBoard) string { return r.Source }) {
		var mine []counts.EmptiedBoard
		for _, r := range emptied {
			if r.Source == source {
				mine = append(mine, r)
			}
		}
		var shown []string
		for _, r := range mine[:min(5, len(mine))] {
			shown = append(shown, fmt.Sprintf("%s (%s closed, %s open)", r.Slug, thousands(r.Closed), thousands(r.Open)))
		}
		more := ""
		if len(mine) > 5 {
			more = ", …"
		}
		c.Linef("  %-16s%s: %s%s", source, thousands(int64(len(mine))), strings.Join(shown, ", "), more)
	}

	byWay, err := counts.BoardsByWay(ctx)
	if err != nil {
		return err
	}
	c.Line("\nboards by how found    total    active   w/ jobs  last 7 days")
	for _, r := range byWay {
		c.Linef("  %-16s%s", r.FoundVia, columns(10, r.Total, r.Active, r.Open, r.Week))
	}

	sites, err := counts.CountSites(ctx)
	if err != nil {
		return err
	}
	c.Line("\ncompany websites looked at (crawl.sites)")
	c.Linef("  total %s, with boards %s, unreadable %s", thousands(sites.Total), thousands(sites.WithBoards), thousands(sites.Failed))

	scheduled, err := counts.DiscoveryJobs(ctx)
	if err != nil {
		return err
	}
	c.Line("\nscheduled discovery (crawl.discover_state; discoverer)")
	if len(scheduled) == 0 {
		c.Line("  never ran")
	}
	when := func(t *time.Time) string {
		if t == nil {
			return "—"
		}
		return t.UTC().Format("2006-01-02 15:04")
	}
	for _, r := range scheduled {
		last := "never"
		if r.LastStartedAt != nil {
			last = when(r.LastStartedAt) + " (running or cut off)"
			if r.Minutes != nil {
				last = fmt.Sprintf("%s (%d min)", when(r.LastStartedAt), *r.Minutes)
			}
		}
		c.Linef("  %-30s last %s, found %s, new %s; next %s UTC", r.Job, last, thousands(orZero(r.LastFound)), thousands(orZero(r.LastNew)), when(&r.NextRunAt))
		if r.Note != nil && *r.Note != "" {
			c.Linef("  %-30s %s", "", *r.Note)
		}
		if r.WaitingFor != nil && *r.WaitingFor != "" {
			c.Linef("  %-30s waiting: %s", "", *r.WaitingFor)
		}
		if r.LastError != nil && *r.LastError != "" {
			inARow := ""
			if r.Failures > 1 {
				inARow = fmt.Sprintf(" (%d in a row)", r.Failures)
			}
			c.Linef("  %-30s error%s: %s", "", inARow, *r.LastError)
		}
	}

	d, err := counts.DetailsFilled(ctx)
	if err != nil {
		return err
	}
	total := d["total"]
	line := func(label string, key string) {
		v := d[key]
		pct := ""
		if total > 0 {
			// Half up, as the TS's Math.round (all values here are ≥ 0).
			pct = fmt.Sprintf("%5s", strconv.Itoa(int(math.Floor(100*float64(v)/float64(total)+0.5)))+"%")
		}
		c.Linef("  %-26s%10s %s", label, thousands(v), pct)
	}
	c.Line("\ncompany details filled (of all companies)")
	line("website", "website")
	line("logo", "logo")
	line("description", "description")
	line("industry", "industry")
	line("kind known (agency…)", "kind")
	line("size, stated", "size_stated")
	line("size, estimated", "size_estimated")
	line("employee count", "employees")
	line("founded year", "founded")
	line("any profile link", "links")
	line("linkedin", "linkedin")
	line("stated address", "address")
	line("country (stated or jobs)", "country")
	line("focus categories", "focus")
	line("typical pay", "pay")
	line("job facts counted", "facts_at")
	line("homepage tried", "homepage_tried")
	line("homepage read", "homepage_read")
	line("industry asked", "industry_asked")

	return audit.PrintAccuracy(ctx, c)
}

// thousands writes n as en-US does ("1,234,567").
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}

// columns writes each number right-aligned in width.
func columns(width int, vs ...int64) string {
	var b strings.Builder
	for _, v := range vs {
		fmt.Fprintf(&b, "%*s", width, thousands(v))
	}
	return b.String()
}

func orZero(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// distinct lists each key once, in first-seen order.
func distinct[T any](rows []T, key func(T) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range rows {
		if k := key(r); !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// CrawlMonths writes company months by hand: without --month, every month
// that is over and not built yet (what the crawler's hourly cleanup does);
// --month YYYY-MM rebuilds one already built, or the next one due. A month
// that ended more than CRAWL_DELETE_CLOSED_AFTER_DAYS ago is refused: its
// closed jobs may be deleted, so a rebuild would undercount it.
type CrawlMonths struct {
	month string
}

func (*CrawlMonths) Name() string { return "crawl:months" }
func (*CrawlMonths) Description() string {
	return "Write the company months that are due, or rebuild one still held (--month YYYY-MM)"
}

func (m *CrawlMonths) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.month, "month", "", "Rebuild this `YYYY-MM` (one already built, or the next one due)")
}

var monthArg = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

func (m *CrawlMonths) Run(ctx context.Context, c *console.Console) error {
	asked := m.month
	if asked != "" && !monthArg.MatchString(asked) {
		c.Error("usage: crawl:months [--month YYYY-MM]")
		return console.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	now := time.Now()
	if asked == "" {
		built, err := months.BuildDue(ctx, now)
		if err != nil {
			return err
		}
		if len(built) == 0 {
			c.Line("nothing due: every month that is over is built")
			return nil
		}
		shown := make([]string, len(built))
		for i, b := range built {
			shown[i] = b[:7]
		}
		c.Line("built " + strings.Join(shown, ", "))
		return nil
	}
	month := asked + "-01"
	last, err := months.LastBuiltMonth(ctx)
	if err != nil {
		return err
	}
	endedDaysAgo := now.Sub(months.StartAt(months.Next(month))).Hours() / 24
	if month >= months.MonthOf(now) {
		return fmt.Errorf("%s isn't over yet", asked)
	}
	if last == "" || month > months.Next(last) {
		return fmt.Errorf("months are built in order: run without --month first")
	}
	if endedDaysAgo > float64(cfg.DeleteClosedAfterDays) {
		return fmt.Errorf("%s ended %d days ago: jobs closed since may be deleted (CRAWL_DELETE_CLOSED_AFTER_DAYS %d)",
			asked, int(math.Floor(endedDaysAgo)), cfg.DeleteClosedAfterDays)
	}
	n, err := months.BuildMonth(ctx, month)
	if err != nil {
		return err
	}
	c.Linef("%s: %d companies", asked, n)
	return nil
}
