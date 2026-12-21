// Package jobpages is the public job board: the directory with its filters
// (the site's front door, /) and one job (/jobs/{id}-{slug}), for guests and signed-in people
// alike, on the same pages. Filters live in the address, so a search can be
// shared and survives a reload; the list pages in as the person scrolls
// (Inertia's infinite scroll).
//
// A guest (not signed in) sees the first directory.GuestMax jobs of a search,
// shared by every guest from a cache, and a job without its posting's links,
// the Save button or their fit: applying starts with signing in.
package jobpages

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"app/api"
	"app/company"
	"app/directory"
	"app/fit"
	"app/handlers/jobs"
	signinpage "app/handlers/signin"
	"app/models"
	"app/posting"
	"app/previews"
	"app/profile"
)

// Index is the job list.
func Index(r *web.Request) *web.Response {
	reader := readerOf(r)
	in, home := r.URL.Query(), HomeGuess(r)
	// A guest landing on / starts with open listings. Their country is a
	// ranking hint, never a hard filter. Explicit URLs and Back keep the search.
	if !reader.Guest && len(in) == 0 && r.Header.Get("X-Inertia") == "" {
		if open := arrival(r, reader.Delay()); len(open) > 0 {
			return web.Redirect("/?" + open.Encode())
		}
	}
	// Keep searches and scroll pages out of results. A tracking parameter
	// alone still points to the front door.
	meta := head.Head{Canonical: head.CurrentURL()}
	for key := range in {
		if searchKey(key) {
			meta = head.Head{Robots: "noindex"}
			break
		}
	}
	head.Merge(r, meta)
	return board(r, reader, addressQuery(in, home))
}

func searchKey(key string) bool {
	return slices.Contains(searchKeys, key) || key == "cursor" || key == "employer" || key == "region" || key == "country"
}

func board(r *web.Request, reader directory.Reader, q directory.Query) *web.Response {
	props := inertia.Props{
		"delayHours": int(reader.Delay().Hours()),
		// Filter and scroll requests skip the extra profile read.
		"savedSearch": inertia.Lazy(func(ctx context.Context) (map[string]any, error) {
			if reader.Guest {
				return savedSearchProp(profile.JobSearch{}), nil
			}
			saved, err := directory.SavedSearch(ctx, reader.ID)
			return savedSearchProp(saved), err
		}),
		// Not requested while filtering or paging. A reading in progress polls this prop alone.
		"matchSetup": inertia.Lazy(func(ctx context.Context) (string, error) {
			if reader.Guest {
				return "", nil
			}
			return directory.MatchSetup(ctx, reader.ID)
		}),
		// One employer's jobs (a job page's "See all jobs at …"): the chip names it. Lazy, so scroll
		// pages don't ask again.
		"employer": inertia.Lazy(func(ctx context.Context) (*employerRef, error) {
			if len(q.Filters.Employer) != 1 {
				return nil, nil
			}
			id := q.Filters.Employer[0]
			name, err := directory.EmployerName(ctx, reader, id)
			if errors.Is(err, directory.ErrTooSlow) {
				return nil, nil // the chip says "…"; the list is what matters
			}
			if err != nil || name == "" {
				return nil, err
			}
			return &employerRef{ID: id, Name: name}, nil
		}),
		"jobs": inertia.Scroll(func(ctx context.Context) (any, error) {
			requested := q
			page, err := directory.BoardList(ctx, reader, q)
			var bad *web.InputError
			if q.Cursor != "" && errors.As(err, &bad) {
				// A cursor from an older page (another order): start again from the top.
				q.Cursor = ""
				page, err = directory.BoardList(ctx, reader, q)
			}
			if errors.Is(err, directory.ErrTooSlow) {
				// Appending an empty page must not signal the end. Keep the failed
				// cursor available for a manual retry, without loading it in a loop.
				out := jobsPage{Data: []any{}, TooSlow: true, cursor: q.Cursor}
				if q.Cursor != "" {
					out.NextCursor = &out.cursor
				}
				return out, nil
			}
			if err != nil {
				return nil, err
			}
			jobs.CountSearch(r, requested, reader.Now)
			return listed(page), nil
		}),
	}
	if reader.Guest {
		props["providers"] = signinpage.FormProps(r)["providers"]
	}
	return inertia.Render("Jobs/Index", props)
}

// employerRef is the employer a search is narrowed to, by name.
type employerRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// readerOf is who reads the board: the person signed in, else a guest.
func readerOf(r *web.Request) directory.Reader { return jobs.Viewer(r) }

// HomeCookie holds the browser's guess at the country the person lives in
// (from its time zone, written by the page: lib/places.ts), so even a
// page's first load puts jobs open to it first. Plain text: the page
// writes it (EncryptCookies leaves it alone, bootstrap/app.go).
const HomeCookie = "home_country"

// HomeGuess is the browser's guess at the person's country (ISO alpha-2), or "".
func HomeGuess(r *web.Request) string {
	c, err := r.Cookie(HomeCookie)
	if err != nil || len(c.Value) != 2 || strings.ToUpper(c.Value) != c.Value || !directory.IsLocation(c.Value) {
		return ""
	}
	return c.Value
}

// SearchCookie holds the board's last search on this browser, as its
// address's query (written by the page: lib/jobs.ts; plain, as HomeCookie).
// Empty = the person cleared every filter; missing = never searched here.
const SearchCookie = "jobs_search"

// searchKeys are the board's own filters and order in its address: what an
// arrival may open with (not a cursor, and not one employer, which only a
// job page's link opens).
// phrase and auto restore the input and its editable filters on the board only.
var searchKeys = []string{"q", "phrase", "auto", "sort", "forMe", "category", "workplaceType", "seniority", "employmentType", "from",
	"location", "hasPay", "minPay", "payUnit", "payCurrency", "postedWithinDays", "visa",
	"maxExperienceYears", "language", "speaks", "hideAgencies", "marketplaces", "hideDuplicates"}

// Restore a member's filters, except a date window that can only show
// locked jobs. Direct searches with that window still return previews.
func arrival(r *web.Request, delay time.Duration) url.Values {
	if c, err := r.Cookie(SearchCookie); err == nil {
		last, _ := url.ParseQuery(c.Value)
		open := url.Values{}
		for _, k := range searchKeys {
			if v := last.Get(k); v != "" {
				open.Set(k, v)
			}
		}
		if delay > 0 && open.Has("postedWithinDays") {
			if days := AddressFilters(open).PostedDays; days > 0 && time.Duration(days)*24*time.Hour <= delay {
				open.Del("postedWithinDays")
				if slices.Contains(strings.Split(open.Get("auto"), ","), "postedWithinDays") {
					open.Del("phrase")
					open.Del("auto")
				}
			}
		}
		return open
	}
	return nil
}

// Show is one job, with its company, at its own address: a missing or old
// slug moves for good to the right one.
func Show(r *web.Request) *web.Response {
	key := r.PathValue("job")
	id, err := uuid.Parse(key[:min(len(key), len(uuid.Nil().String()))])
	if err != nil {
		return web.Abort(404)
	}
	reader := readerOf(r)
	job, err := directory.Find(r, reader, id)
	switch {
	case isCode(err, api.NotFound):
		return web.Abort(404)
	case errors.Is(err, directory.ErrTooSlow):
		// The error page by hand: the framework's says only the status, and a 503 has other causes.
		return inertia.Render("Error", inertia.Props{"error": map[string]any{"status": http.StatusServiceUnavailable, "code": tooSlow}}).
			WithStatus(http.StatusServiceUnavailable)
	case err != nil:
		return web.Fail(err)
	}
	if path := Path(job.Summary); r.URL.Path != path {
		return web.Redirect(path).WithStatus(301)
	}
	// A saved link stays readable after the vacancy closes. Dropping it
	// from the sitemap alone wouldn't retire an already indexed result.
	meta := previews.Job(job.Summary, config.From(r).App.URL+r.URL.Path)
	if job.Status != posting.Open || (job.ValidThrough != nil && !job.ValidThrough.After(reader.Now)) ||
		strings.TrimSpace(job.Title) == "" || strings.TrimSpace(job.Description) == "" {
		meta.Robots = "noindex"
	} else {
		meta.Canonical = head.CurrentURL()
	}
	head.Merge(r, meta)
	if reader.Guest {
		job.Summary = withoutPosting(job.Summary)
		return inertia.Render("Jobs/Show", inertia.Props{"job": job})
	}
	if fit.Cap.LimitFor(r, models.CurrentUser(r)) == 0 {
		return inertia.Render("Jobs/Show", inertia.Props{"job": job})
	}
	// The person's fit, when they asked before and it is still current
	// (null: the page offers "How well do I fit?"), and a rating under way or
	// failed since (fitRun: the page asks again while it is rating). A guest
	// is asked to sign in instead.
	done, working, err := fit.Current(r, models.CurrentUser(r).ID, fit.ForJob(job))
	if err != nil {
		return web.Fail(err)
	}
	// The profile tells the page whether a CV can be built from it yet.
	saved, err := profile.Find(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Jobs/Show", inertia.Props{"job": job, "fit": done, "fitRun": working, "profile": saved})
}

// tooSlow is the code a guest's read cut off at its time limit reaches the
// page with (directory.ErrTooSlow).
const tooSlow = "TOO_SLOW"

// Moved sends the board's old addresses for good, query and all, so a shared
// search keeps its filters: the list (/jobs, /app/jobs) to /, and a job or the
// saved list under /app to the same place under /jobs.
func Moved(r *web.Request) *web.Response {
	to := *r.URL
	to.Path = strings.TrimPrefix(to.Path, "/app")
	if to.Path == "/jobs" {
		to.Path = "/"
	}
	to.RawPath = ""
	return web.Redirect(to.RequestURI()).WithStatus(301)
}

// Path is a job's page: /jobs/{id}-{title and company, as a slug}. The id
// alone finds the job; the words are for people (and search engines)
// reading the address.
func Path(job directory.Summary) string { return PathOf(job.ID, job.Title, job.Employer.Name) }

// PathOf is Path from a job's id, title and company.
func PathOf(id uuid.UUID, title, company string) string {
	path := "/jobs/" + id.String()
	if slug := slugOf(title + " " + company); slug != "" {
		path += "-" + slug
	}
	return path
}

// slugMax keeps addresses readable: a long title is cut at a word.
const slugMax = 80

func slugOf(words string) string {
	slug := str.Slug(str.ASCII(words))
	if len(slug) > slugMax {
		slug = slug[:slugMax]
		if cut := strings.LastIndexByte(slug, '-'); cut > 0 {
			slug = slug[:cut]
		}
	}
	return slug
}

// Only the fields JobRow displays. Posting links and full employer data
// belong on the detail page, never in the accumulating scroll payload.
type listedJob struct {
	EarlyAccessDays    int                    `json:"earlyAccessDays,omitzero"`
	Recommended        bool                   `json:"recommended,omitempty"`
	MatchedSkills      []string               `json:"matchedSkills,omitempty"`
	ID                 uuid.UUID              `json:"id"`
	Path               string                 `json:"path"`
	Title              string                 `json:"title"`
	Employer           listedEmployer         `json:"employer"`
	WorkplaceType      *posting.WorkplaceType `json:"workplaceType"`
	Salary             *directory.Salary      `json:"salary"`
	ApplicantLocations []string               `json:"applicantLocations"`
	Locations          []posting.Place        `json:"locations"`
	DatePosted         *time.Time             `json:"datePosted"`
	FirstSeenAt        time.Time              `json:"firstSeenAt"`
	LongOpen           bool                   `json:"longOpen"`
	Reposted           bool                   `json:"reposted"`
	Saved              bool                   `json:"saved"`
}

type listedEmployer struct {
	Name    string       `json:"name"`
	LogoURL *string      `json:"logoUrl"`
	Kind    company.Kind `json:"kind"`
}

func listed(page directory.BoardPage) jobsPage {
	out := jobsPage{NextCursor: page.Next, cursor: page.Cursor, SignInForMore: page.SignInForMore, MoreMatches: page.MoreMatches}
	var previews []directory.LockedJob
	if page.EarlyAccess != nil {
		out.EarlyAccess = &page.EarlyAccess.EarlyCount
		previews = page.EarlyAccess.Previews
	}
	out.Data = make([]any, len(page.Items)+len(previews))
	for _, preview := range previews {
		out.Data[preview.Position] = preview
	}
	pos := 0
	for i, s := range page.Items {
		for out.Data[pos] != nil {
			pos++
		}
		out.Data[pos] = listedJob{
			EarlyAccessDays: s.EarlyAccessDays,
			Recommended:     i < page.ProfileMatches, MatchedSkills: s.MatchedSkills,
			ID: s.ID, Path: Path(s), Title: s.Title,
			Employer:      listedEmployer{Name: s.Employer.Name, LogoURL: s.Employer.LogoURL, Kind: s.Employer.Kind},
			WorkplaceType: s.WorkplaceType, Salary: s.Salary, ApplicantLocations: s.ApplicantLocations, Locations: s.Locations,
			DatePosted: s.DatePosted, FirstSeenAt: s.FirstSeenAt, LongOpen: s.LongOpen, Reposted: s.Reposted, Saved: s.Saved,
		}
	}
	return out
}

// withoutPosting leaves out the employer's own job page and application
// form: a guest applies by signing in first.
func withoutPosting(s directory.Summary) directory.Summary { return jobs.WithoutPosting(s) }

// jobsPage is one page of the list for <InfiniteScroll>: the next page is
// asked for with ?cursor=. SignInForMore, on a guest's last page: more jobs
// match than a guest sees. TooSlow keeps the same page available for retry.
type jobsPage struct {
	EarlyAccess   *directory.EarlyCount `json:"earlyAccess"`
	Data          []any                 `json:"data"`
	NextCursor    *string               `json:"nextCursor"`
	SignInForMore bool                  `json:"signInForMore"`
	// MoreMatches: the person's matches shown end on this page; Pro shows more.
	MoreMatches bool `json:"moreMatches"`
	TooSlow     bool `json:"tooSlow"`
	cursor      string
}

func (p jobsPage) ScrollMetadata() pagination.ScrollMetadata {
	m := pagination.ScrollMetadata{PageName: "cursor", CurrentPage: 1}
	if p.cursor != "" {
		m.CurrentPage = p.cursor
	}
	if p.NextCursor != nil {
		m.NextPage = *p.NextCursor
	}
	return m
}

func isCode(err error, code api.Code) bool {
	var coded *api.Error
	return errors.As(err, &coded) && coded.Code == code
}

// savedSearchProp is the person's saved job search (kinds of work, a role in
// their own words, where they live): the page's first filters, the first time.
func savedSearchProp(s profile.JobSearch) map[string]any {
	categories := s.Categories
	if categories == nil {
		categories = []string{}
	}
	return map[string]any{"categories": categories, "role": s.Role, "country": s.Country}
}

// AddressFilters reads the filters in a page's address the way this page
// does (the admin's jobs list shares them).
func AddressFilters(in url.Values) directory.Filters {
	return addressQuery(in, "").Filters
}

// addressQuery reads the page's address into the directory's query. The
// address keeps the dashboard's own names (visa, hideAgencies, marketplaces),
// and anything a pasted link holds that can't be read is dropped,
// never an error.
//
// home is the browser's guess at where the person lives (HomeGuess): "for
// you" puts jobs open to it first when the profile names no country.
func addressQuery(in url.Values, home string) directory.Query {
	out := url.Values{}
	copyKeys := []string{"q", "category", "workplaceType", "seniority", "employmentType", "from",
		"postedWithinDays", "maxExperienceYears", "language", "speaks", "cursor"}
	for _, k := range copyKeys {
		if v := in.Get(k); v != "" {
			out.Set(k, v)
		}
	}
	// One employer, from a job page's link to all of its jobs.
	if id, err := uuid.Parse(in.Get("employer")); err == nil {
		out.Set("employer", id.String())
	}
	// Job location, a choice at a time as the page reads it (lib/jobs.ts), so one
	// bad choice doesn't drop the rest; links from before it had regions and
	// countries apart.
	var location []string
	for _, k := range []string{"location", "region", "country"} {
		for v := range strings.SplitSeq(in.Get(k), ",") {
			v = strings.ToUpper(strings.TrimSpace(v))
			if directory.IsLocation(v) && !slices.Contains(location, v) && len(location) < directory.MaxLocations {
				location = append(location, v)
			}
		}
	}
	if len(location) > 0 {
		out.Set("location", strings.Join(location, ","))
	}
	if in.Get("minPay") != "" && in.Get("payUnit") != "" && in.Get("payCurrency") != "" {
		out.Set("minPay", in.Get("minPay"))
		out.Set("payUnit", in.Get("payUnit"))
		out.Set("payCurrency", in.Get("payCurrency"))
	} else if in.Get("hasPay") == "true" {
		out.Set("hasPay", "true")
	}
	if in.Get("visa") == "true" {
		out.Set("visaSponsorship", "yes")
	}
	// Agencies and staffing firms out, employers we couldn't classify in; a named list overrides
	// leaving AI-training marketplaces out, so it names them when wanted.
	marketplaces := in.Get("marketplaces") == "true"
	switch {
	case in.Get("hideAgencies") == "true" && marketplaces:
		out.Set("employerKind", "direct,unknown,marketplace")
	case in.Get("hideAgencies") == "true":
		out.Set("employerKind", "direct,unknown")
	case marketplaces:
		out.Set("includeMarketplaces", "true")
	}
	if in.Get("hideDuplicates") == "true" {
		out.Set("hideDuplicates", "true")
	}
	// Two choices in the address: "sort=newest" (else the best match for search words, when
	// there are any) and "forMe=off" (else the person's own matches come first). Together:
	// words with newest and "for me" on is newest with matches first; words with the best
	// match ranks by the words alone. "For me" shows only the person's matches (every
	// job while there is no ranking, e.g. no profile yet): newest first, or best fit
	// first with "sort=best" and no words.
	sort := "newest"
	forMe := in.Get("forMe") != "off"
	switch {
	case out.Get("q") != "" && in.Get("sort") != "newest" && in.Get("sort") != "posted":
		sort = "relevance"
	case forMe:
		sort = "forYou"
	}
	out.Set("sort", sort)
	if sort == "forYou" {
		order := "newest"
		if in.Get("sort") == "best" && out.Get("q") == "" {
			order = "fit"
		}
		out.Set("matchOrder", order)
		out.Set("matchesOnly", "true")
		if home != "" {
			out.Set("homeCountry", home)
		}
	}

	// Drop what doesn't read, a field at a time.
	for range 10 {
		q, err := directory.ParseQuery(out)
		var input *web.InputError
		if !errors.As(err, &input) {
			return q
		}
		for field := range input.Fields.All() {
			out.Del(field)
			if field == "payUnit" || field == "minPay" {
				out.Del("minPay")
				out.Del("payUnit")
			}
		}
	}
	q, _ := directory.ParseQuery(url.Values{"sort": {"forYou"}})
	return q
}
