package audit

// The "accuracy (last audit)" section of crawl:stats: per ATS, its latest
// finished run. The number to quote is "live and correct": the share of
// sampled open jobs that their ATS still lists, whose links work, and whose
// checked fields are neither wrong nor missing. Every sampled job counts,
// unreachable included (a job we couldn't verify isn't a verified job), with
// a Wilson 95% interval. The overall figure weights each ATS by its open jobs
// today (a stratified estimate). It measures the jobs we hold, not how many
// of the world's jobs we hold.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/crawl/counts"
)

type statRow struct {
	Source  string          `db:"source"`
	FeedID  string          `db:"feed_id"`
	Day     string          `db:"day"`
	Sample  string          `db:"sample"`
	Verdict string          `db:"verdict"`
	Detail  db.JSON[Detail] `db:"detail"`
}

// latestAuditRows are each ATS's jobs in its latest finished run that audited it.
func latestAuditRows(ctx context.Context) ([]statRow, error) {
	return db.Select[statRow](ctx, `
		with last as (
			select distinct on (r.source) r.source, r.run_id, u.day
			from crawl.audit_results r join crawl.audit_runs u on u.id = r.run_id
			where u.finished_at is not null
			order by r.source, u.started_at desc
		)
		select r.source, r.feed_id::text, l.day::text as day, r.sample, r.verdict, r.detail
		from crawl.audit_results r join last l on l.source = r.source and l.run_id = r.run_id`)
}

// ATSAccuracy is one ATS's open sample in its latest audit: counts by
// verdict, and the share of fields that had an independent reference.
type ATSAccuracy struct {
	Source         string  `json:"source"`
	Day            string  `json:"day"`
	Sampled        int     `json:"sampled"`
	Boards         int     `json:"boards"`
	OK             int     `json:"ok"`
	Low            float64 `json:"low"` // Wilson 95% interval of OK / Sampled
	High           float64 `json:"high"`
	Stale          int     `json:"stale"`
	Wrong          int     `json:"wrong"`
	Missing        int     `json:"missing"`
	Unreachable    int     `json:"unreachable"`
	FieldsChecked  int     `json:"fieldsChecked"`
	FieldsPossible int     `json:"fieldsPossible"`
}

func summarize(source string, all []statRow) ATSAccuracy {
	a := ATSAccuracy{Source: source, Day: all[0].Day}
	boards := map[string]bool{}
	for _, r := range all {
		if r.Sample != string(SampleOpen) {
			continue
		}
		a.Sampled++
		boards[r.FeedID] = true
		switch Verdict(r.Verdict) {
		case VerdictOK:
			a.OK++
		case VerdictGoneButOpenHere:
			a.Stale++
		case VerdictFieldMismatch:
			a.Wrong++
		case VerdictFieldMissing:
			a.Missing++
		case VerdictUnreachable:
			a.Unreachable++
		}
		// Of the value fields that could be checked on listed jobs, how many had an independent reference.
		if r.Detail.V.ATS == ATSListed {
			a.FieldsChecked += len(r.Detail.V.Checks)
			a.FieldsPossible += len(ValueFields)
		}
	}
	a.Boards = len(boards)
	a.Low, a.High = counts.Wilson(int64(a.OK), int64(a.Sampled))
	return a
}

// openJobsByATS is each ATS's open jobs today, the weights of the overall figure.
func openJobsByATS(ctx context.Context) (map[string]int64, error) {
	type row struct {
		Source string `db:"source"`
		N      int    `db:"n"`
	}
	rows, err := db.Select[row](ctx, `select f.source, count(*)::int as n
		from app.jobs j join crawl.feeds f on f.id = j.feed_id where j.status = 'open' group by f.source`)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Source] = int64(r.N)
	}
	return out, nil
}

func perSource(rows []statRow) []ATSAccuracy {
	var out []ATSAccuracy
	for _, g := range bySourceName(rows) {
		out = append(out, summarize(g[0].Source, g))
	}
	return out
}

// bySourceName groups rows by ATS, in name order.
func bySourceName(rows []statRow) [][]statRow {
	gs := groupBy(rows, func(r statRow) string { return r.Source })
	slices.SortFunc(gs, func(a, b []statRow) int { return strings.Compare(a[0].Source, b[0].Source) })
	return gs
}

func pct(k, n int) string {
	if n == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(k)/float64(n))
}

// padStart / padEnd pad to a width in characters (the interval's dash is one).
func padStart(s string, w int) string {
	return strings.Repeat(" ", max(0, w-utf8.RuneCountInString(s))) + s
}

func padEnd(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-utf8.RuneCountInString(s)))
}

// PrintAccuracy prints crawl:stats' "accuracy" section (the same text as the TypeScript crawl:stats).
func PrintAccuracy(ctx context.Context, c *console.Console) error {
	rows, err := latestAuditRows(ctx)
	if err != nil {
		return err
	}
	c.Line("\naccuracy (last finished audit per ATS; of the jobs we hold, not of all jobs out there)")
	if len(rows) == 0 {
		c.Line("  no finished audit yet (`crawl:audit` runs one)")
		return nil
	}
	openJobs, err := openJobsByATS(ctx)
	if err != nil {
		return err
	}
	groups := bySourceName(rows)

	c.Line("  open sample        day          n boards  live+correct  95% CI    stale   wrong  missing  unreach  fields checked")
	perATS := perSource(rows)
	for _, a := range perATS {
		n := a.Sampled
		ci := "-"
		if n > 0 {
			ci = fmt.Sprintf("%.0f–%.0f%%", 100*a.Low, 100*a.High)
		}
		c.Line("  " + padEnd(a.Source, 16) + " " + a.Day + padStart(fmt.Sprint(n), 5) + padStart(fmt.Sprint(a.Boards), 7) +
			padStart(pct(a.OK, n), 14) + padStart(ci, 10) +
			padStart(pct(a.Stale, n), 8) + padStart(pct(a.Wrong, n), 8) + padStart(pct(a.Missing, n), 9) +
			padStart(pct(a.Unreachable, n), 9) + padStart(pct(a.FieldsChecked, a.FieldsPossible), 16))
	}
	weights := make([]counts.AtsAccuracy, len(perATS))
	for i, a := range perATS {
		weights[i] = counts.AtsAccuracy{Source: a.Source, Sampled: int64(a.Sampled), OK: int64(a.OK)}
	}
	if w, ok := counts.WeightedAccuracy(weights, openJobs); ok {
		c.Line(fmt.Sprintf("  overall, weighted by open jobs: %.1f%% live and correct (95%% CI %.1f–%.1f%%), over ATSs holding %.1f%% of our open jobs",
			100*w.P, 100*w.Low, 100*w.High, 100*w.Covered))
	}

	// Per field, only where an independent reference stated a value: wrong / missing / unverified of those checked.
	c.Line("\n  fields, of those checked (wrong / missing / unverified, how many, against what):")
	for _, g := range groups {
		var cells []string
		for _, f := range ValueFields {
			var cs []Check
			for _, r := range g {
				if ch, ok := r.Detail.V.Checks[f]; ok {
					cs = append(cs, ch)
				}
			}
			if len(cs) == 0 {
				continue
			}
			k := func(o Outcome) int {
				n := 0
				for _, x := range cs {
					if x.Outcome == o {
						n++
					}
				}
				return n
			}
			var refs []string
			for _, x := range cs {
				if !slices.Contains(refs, string(x.Ref)) {
					refs = append(refs, string(x.Ref))
				}
			}
			cells = append(cells, fmt.Sprintf("%s %s / %s / %s of %d by %s", f, pct(k(Wrong), len(cs)), pct(k(Missing), len(cs)), pct(k(Unverified), len(cs)), len(cs), strings.Join(refs, "+")))
		}
		line := "not verified (no JobPosting on its pages, no raw reader)"
		if len(cells) > 0 {
			line = strings.Join(cells, "; ")
		}
		c.Line("  " + padEnd(g[0].Source, 16) + " " + line)
	}
	c.Line("  (ats_raw = the ATS's own job record read by the audit (raw.go), only for fields our mapping doesn't read")
	c.Line("   from it: Greenhouse's workplace custom field. Workday's open/gone is its job")
	c.Line("   record's answer (404, or 403 S22 = gone), not its list.)")

	var closedRows []statRow
	for _, r := range rows {
		if r.Sample == string(SampleClosed) {
			closedRows = append(closedRows, r)
		}
	}
	if closed := bySourceName(closedRows); len(closed) > 0 {
		c.Line("\n  closed sample (closed here lately)    n  really gone  still open there  unreach")
		for _, rs := range closed {
			count := func(v Verdict) int {
				n := 0
				for _, r := range rs {
					if Verdict(r.Verdict) == v {
						n++
					}
				}
				return n
			}
			c.Line("  " + padEnd(rs[0].Source, 34) + padStart(fmt.Sprint(len(rs)), 5) + padStart(pct(count(VerdictOK), len(rs)), 13) +
				padStart(pct(count(VerdictOpenButClosedHere), len(rs)), 18) + padStart(pct(count(VerdictUnreachable), len(rs)), 9))
		}
	} else {
		c.Line("\n  closed sample: no jobs closed here lately")
	}

	// How each ATS's job pages answer once the ATS no longer lists the job: a page that stays "up" can't tell a buyer it closed.
	c.Line("\n  job pages of jobs their ATS no longer lists (both samples):")
	for _, g := range groups {
		var goneRows []statRow
		for _, r := range g {
			if gone(r.Detail.V.ATS) {
				goneRows = append(goneRows, r)
			}
		}
		if len(goneRows) == 0 {
			continue
		}
		var parts []string
		for _, s := range groupBy(goneRows, func(r statRow) string {
			if r.Detail.V.Page == "" {
				return "not read"
			}
			return string(r.Detail.V.Page)
		}) {
			state := string(s[0].Detail.V.Page)
			if state == "" {
				state = "not read"
			}
			parts = append(parts, fmt.Sprintf("%s %d", state, len(s)))
		}
		c.Line("  " + padEnd(g[0].Source, 16) + " " + strings.Join(parts, ", "))
	}
	expired, listed := 0, 0
	for _, r := range rows {
		if r.Detail.V.Expired {
			expired++
			if r.Detail.V.ATS == ATSListed {
				listed++
			}
		}
	}
	if expired > 0 {
		c.Line(fmt.Sprintf("\n  open here with validThrough past: %d (%d still listed by their ATS)", expired, listed))
	}
	return nil
}
