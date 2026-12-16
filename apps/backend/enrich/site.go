package enrich

// The homepage step: read each due employer's homepage (robots.txt honoured,
// through crawl/fetch) and keep what it says about the company (homepage.go).
// One read serves the careers-page check too: when the site is due there
// (crawl.sites, not looked at for careers.RescanDays), the same check follows on
// to its careers pages, saves the boards it finds and records the site, so
// the careers_page discovery way won't fetch it again that month. A site read
// lately by that way is read here again (its homepage wasn't kept), once.
//
// Due: never read, read HomepageDays ago, or failed RetryDays ago. What a
// read finds is added to what we had (a page that loses its description for
// a day doesn't lose ours); a stated headcount sets the size as 'stated'; the
// homepage's logo is used only when the ATS gave none, and the site's icon
// (favicon.go, logo_source 'favicon') only when neither did: a better logo
// always replaces it.
//
// MissingLogo (enrich:backfill --missing-logo) picks instead every employer
// with a website and no logo whose homepage wasn't read in the last
// missingLogoRereadHours, to fill icons now rather than at the next monthly
// read (a stopped run resumes: those it read are skipped).

import (
	"context"
	"fmt"
	"net/url"
	"sync"

	"go.laravel.com/db"

	"app/crawl/careers"
)

const (
	// careersPages: pages after the homepage when the site is due for the careers-page check.
	careersPages = 4
	// missingLogoRereadHours: a homepage read this recently already looked for an icon.
	missingLogoRereadHours = 24
)

// Pick says which employers the homepage step takes.
type Pick struct {
	// MissingLogo: every employer with a website and no logo, due or not.
	MissingLogo bool
}

func homepageDue(cfg Config, pick Pick) (string, []any) {
	if pick.MissingLogo {
		return fmt.Sprintf(`(e.website is not null and e.logo_url is null
  and (e.homepage_read_at is null or e.homepage_read_at < now() - make_interval(hours => %d)))`, missingLogoRereadHours), nil
	}
	return `(e.website is not null and (
  e.homepage_read_at is null
  or (e.homepage_error is null and e.homepage_read_at < now() - make_interval(days => ?::int))
  or (e.homepage_error is not null and e.homepage_read_at < now() - make_interval(days => ?::int))))`, []any{cfg.HomepageDays, cfg.RetryDays}
}

// CountHomepagesDue is how many employers the homepage step would take.
func CountHomepagesDue(ctx context.Context, cfg Config, pick Pick) (int, error) {
	due, args := homepageDue(cfg, pick)
	return db.SelectOne[int](ctx, "select count(*)::int from app.employers e where "+due, args...)
}

// SiteResult is what one homepage showed. Icon is the site's icon, confirmed,
// when the company has no better logo.
type SiteResult struct {
	ID     string         `json:"id"`
	Domain string         `json:"domain"`
	Read   bool           `json:"read"`
	Facts  *HomepageFacts `json:"facts,omitempty"`
	Icon   string         `json:"icon,omitempty"`
	Error  string         `json:"error,omitempty"`
	Boards int            `json:"boards"`
}

// ReadHomepages reads one batch of due homepages, cfg.Concurrency at a time.
// dry reads them and reports, writing nothing. Returns what each showed
// (empty = none due).
func (e *Enricher) ReadHomepages(ctx context.Context, batch int, pick Pick, dry bool) ([]SiteResult, error) {
	type due struct {
		ID         string  `db:"id"`
		Website    string  `db:"website"`
		LogoURL    *string `db:"logo_url"`
		LogoSource *string `db:"logo_source"`
		SiteDue    bool    `db:"site_due"`
	}
	cond, args := homepageDue(e.Cfg, pick)
	rows, err := db.Select[due](ctx, fmt.Sprintf(`
    select e.id::text as id, e.website, e.logo_url, e.logo_source,
      (s.id is null or s.checked_at < now() - make_interval(days => %d)) as site_due
    from app.employers e left join crawl.sites s on s.domain = e.website
    where %s
    order by e.homepage_read_at nulls first, e.id
    limit ?`, careers.RescanDays, cond), append(args, batch)...)
	if err != nil {
		return nil, fmt.Errorf("homepages due: %w", err)
	}
	saver := &careers.Saver{FoundVia: "careers_page", IntervalMinutes: e.Cfg.CrawlIntervalMinutes, Dry: dry}
	var mu sync.Mutex
	results := make([]SiteResult, 0, len(rows))
	err = pool(ctx, rows, e.Cfg.Concurrency, func(r due) error {
		pages := 0
		if r.SiteDue {
			pages = careersPages
		}
		checked := careers.Check(ctx, e.HTTP, r.Website, pages)
		if ctx.Err() != nil {
			return nil // cut short by a stop: partial, so it stays due
		}
		if r.SiteDue && !dry {
			if _, err := saver.Save(ctx, checked.Found); err != nil {
				return err
			}
			if err := careers.RecordSite(ctx, r.Website, &r.ID, checked); err != nil {
				return fmt.Errorf("record site: %w", err)
			}
		}
		res := SiteResult{ID: r.ID, Domain: r.Website}
		if r.SiteDue {
			res.Boards = len(checked.Found)
		}
		if h := checked.Home; h != nil {
			facts := ReadHomepage(h.HTML, h.URL, r.Website)
			res.Read, res.Facts = true, &facts
			// The icon only for a company left without a better logo (one request, two at most).
			if facts.Logo == "" && (r.LogoURL == nil || (r.LogoSource != nil && *r.LogoSource == "favicon")) {
				if u, err := url.Parse(h.URL); err == nil {
					res.Icon = confirmIcon(ctx, e.HTTP, facts.Icons, u.Scheme+"://"+u.Host, h.Robots)
				}
			}
		} else {
			res.Error = checked.Error
			if res.Error == "" {
				res.Error = "unreadable"
			}
		}
		mu.Lock()
		results = append(results, res)
		mu.Unlock()
		if dry {
			return nil
		}
		return saveHomepage(ctx, res)
	})
	return results, err
}

func saveHomepage(ctx context.Context, r SiteResult) error {
	if r.Facts == nil {
		_, err := db.Exec(ctx, "update app.employers set homepage_read_at = now(), homepage_error = ? where id = ?::uuid", clip(r.Error, 300), r.ID)
		return err
	}
	f := r.Facts
	var band *string
	if f.EmployeeCount != 0 {
		b := string(sizeBand(f.EmployeeCount))
		band = &b
	}
	var addr any
	if f.Address != nil {
		addr = db.NewJSON(*f.Address)
	}
	desc, logo, icon, name := orNil(f.Description), orNil(f.Logo), orNil(r.Icon), orNil(f.Name)
	var founded, employees *int
	if f.FoundedYear != 0 {
		founded = &f.FoundedYear
	}
	if f.EmployeeCount != 0 {
		employees = &f.EmployeeCount
	}
	_, err := db.Exec(ctx, `
    update app.employers set
      description = coalesce(?::text, description),
      -- A new description is new input for the industry call: failures start over (industry.go).
      industry_failures = case when ?::text is distinct from description and ?::text is not null then 0 else industry_failures end,
      links = links || ?::jsonb,
      founded_year = coalesce(?::smallint, founded_year),
      employee_count = coalesce(?::int, employee_count),
      address = coalesce(?::jsonb, address),
      size = case when ?::text is not null then ?::text else size end,
      size_source = case when ?::text is not null then 'stated' else size_source end,
      -- The homepage logo replaces its own or an icon, never one from the ATS; an icon replaces only none or an icon.
      logo_url = case
        when ?::text is not null and (logo_url is null or logo_source in ('homepage', 'favicon')) then ?::text
        when ?::text is not null and (logo_url is null or logo_source = 'favicon') then ?::text
        else logo_url end,
      logo_source = case
        when ?::text is not null and (logo_url is null or logo_source in ('homepage', 'favicon')) then 'homepage'
        when ?::text is not null and (logo_url is null or logo_source = 'favicon') then 'favicon'
        else logo_source end,
      -- The name the site gives replaces one read off a board id (as fill-websites does with the name from the ATS).
      name = case when ?::text is not null and (
        exists (select 1 from crawl.feeds b where b.employer_id = app.employers.id and b.slug = app.employers.name)
        or name ~* '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'
      ) then ?::text else name end,
      homepage_read_at = now(),
      homepage_error = null
    where id = ?::uuid`,
		desc, desc, desc, db.NewJSON(f.Links), founded, employees, addr, band, band, band,
		logo, logo, icon, icon, logo, icon, name, name, r.ID)
	return err
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// pool runs fn over items, at most n at a time; it takes no new item once
// ctx ends or an fn failed, and returns the first failure.
func pool[T any](ctx context.Context, items []T, n int, fn func(T) error) error {
	var (
		mu    sync.Mutex
		next  int
		first error
		wg    sync.WaitGroup
	)
	take := func() (T, bool) {
		mu.Lock()
		defer mu.Unlock()
		var zero T
		if next >= len(items) || first != nil || ctx.Err() != nil {
			return zero, false
		}
		next++
		return items[next-1], true
	}
	for range min(n, len(items)) {
		wg.Go(func() {
			for {
				item, ok := take()
				if !ok {
					return
				}
				if err := fn(item); err != nil {
					mu.Lock()
					if first == nil {
						first = err
					}
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return first
}
