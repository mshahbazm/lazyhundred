package directory

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/company"
	"app/crawl/rules"
	"app/pg"
	"app/posting"
)

// Filters are the job filters GET /v1/jobs and /v1/jobs/newer
// share (jobFilters in packages/shared/src/contracts/jobs.ts).
// Every one is optional and they combine with AND; values inside one are OR.
// The zero value of a field means "not set".
type Filters struct {
	Category       []posting.Category       `json:"category,omitzero"`
	WorkplaceType  []posting.WorkplaceType  `json:"workplaceType,omitzero"`
	Seniority      []posting.Seniority      `json:"seniority,omitzero"`
	EmploymentType []posting.EmploymentType `json:"employmentType,omitzero"`
	// From is the country the person lives in: jobs open to applicants from it.
	From      string `json:"from,omitzero"`
	Worldwide *bool  `json:"worldwide,omitzero"`
	// Country and Region are where the job is located, not who may apply.
	Country []string `json:"country,omitzero"`
	Region  []string `json:"region,omitzero"`
	City    string   `json:"city,omitzero"`
	// Location is where the job is, any of: REMOTE (a remote job, wherever
	// it is listed), a region or a country. With From, a remote job must
	// still be open to that country, but an on-site or hybrid job in a
	// picked place counts whoever may apply: the person would move there.
	Location    []string                `json:"location,omitzero"`
	MinPay      *float64                `json:"minPay,omitzero"`
	PayUnit     posting.SalaryUnit      `json:"payUnit,omitzero"`
	HasPay      *bool                   `json:"hasPay,omitzero"`
	PayCurrency []string                `json:"payCurrency,omitzero"`
	Q           string                  `json:"q,omitzero"`
	Title       string                  `json:"title,omitzero"`
	Language    []string                `json:"language,omitzero"`
	PostedDays  int                     `json:"postedWithinDays,omitzero"`
	Kind        []company.Kind          `json:"employerKind,omitzero"`
	Marketplace bool                    `json:"includeMarketplaces,omitzero"`
	Employer    []uuid.UUID             `json:"employer,omitzero"`
	NotEmployer []uuid.UUID             `json:"excludeEmployer,omitzero"`
	BasedIn     []string                `json:"employerCountry,omitzero"`
	Visa        posting.VisaSponsorship `json:"visaSponsorship,omitzero"`
	MaxYears    *int                    `json:"maxExperienceYears,omitzero"`
	Education   posting.EducationLevel  `json:"education,omitzero"`
	Source      []posting.ATS           `json:"source,omitzero"`
	// HideDuplicates shows one job per set of copies (same employer, title
	// and country): the newest the reader would get.
	HideDuplicates bool `json:"hideDuplicates,omitzero"`
	// Skill is skills the job asks for, by the names the crawler stores.
	Skill []string `json:"skill,omitzero"`
	// Speaks is the spoken languages the reader speaks (ISO 639-1): jobs
	// whose required languages are all among them. A job that requires none
	// counts.
	Speaks []string `json:"speaks,omitzero"`
}

// Sort is the list's order.
type Sort string

const (
	// Newest is the employer's posting date (our first sighting without one).
	Newest Sort = "newest"
	// ForYou promotes the closest profile matches, then uses saved-search order.
	ForYou Sort = "forYou"
	// Relevance is the jobs that best fit the search words (q), by meaning as
	// well as by the words (relevance.go): the default when q is given.
	Relevance Sort = "relevance"
)

// Query is the list's query: the filters, the order and the page.
type Query struct {
	Filters
	Sort Sort
	// HomeCountry stands in for forYou when the profile names no country.
	HomeCountry string
	// NewestMatches orders forYou's profile matches newest first instead of
	// best fit first ("matchOrder=newest"); they still come before the rest.
	NewestMatches bool
	// MatchesOnly ends forYou's list after its profile matches
	// ("matchesOnly=true"): a job that isn't one isn't shown.
	MatchesOnly bool
	Cursor      string
	Limit       int
}

// The values the filters take.
var (
	categories      = []posting.Category{posting.Sales, posting.Marketing, posting.Support, posting.Finance, posting.Admin, posting.Design, posting.Tech, posting.Engineering, posting.Other}
	workplaces      = []posting.WorkplaceType{posting.Remote, posting.Hybrid, posting.Onsite}
	seniorities     = []posting.Seniority{posting.InternLevel, posting.Entry, posting.Mid, posting.Senior, posting.Lead, posting.Executive}
	employmentTypes = []posting.EmploymentType{posting.FullTime, posting.PartTime, posting.Contractor, posting.Temporary, posting.Intern, posting.PerDiem, posting.Volunteer, posting.OtherType}
	salaryUnits     = []posting.SalaryUnit{posting.Hour, posting.Day, posting.Week, posting.Month, posting.Year}
	kinds           = []company.Kind{company.Direct, company.Agency, company.Staffing, company.Marketplace, company.Unknown}
	visas           = []posting.VisaSponsorship{posting.SponsorsVisa, posting.DoesntSponsorVisa}
	// educations is lowest first: a job asking for a bachelor's takes a master's too.
	educations = []posting.EducationLevel{posting.HighSchool, posting.Bachelor, posting.Master, posting.Doctorate}
	sorts      = []Sort{Newest, ForYou, Relevance}
)

// ParseFilters reads the filters from a query string, strictly: a value that
// isn't one the filter takes is a VALIDATION_FAILED naming the field, as
// the API always answered. Several values come repeated
// (`?country=PK&country=IN`) or comma-separated (`?country=PK,IN`).
func ParseFilters(values url.Values) (Filters, error) {
	p := parser{values: values}
	f := p.filters()
	return f, p.err()
}

// ParseQuery reads the list's query: the filters, sort, homeCountry, cursor
// and limit.
func ParseQuery(values url.Values) (Query, error) {
	p := parser{values: values}
	q := Query{Filters: p.filters(), Sort: Newest, Limit: 25}
	if q.Q != "" {
		q.Sort = Relevance
	}
	if sort, ok := p.one("sort"); ok {
		if sort == "posted" {
			sort = string(Newest) // the name this order had before it was the only newest
		}
		if !slices.Contains(sorts, Sort(sort)) {
			p.fail("sort", "Use newest, forYou or relevance")
		}
		q.Sort = Sort(sort)
	}
	if q.Sort == Relevance && q.Q == "" {
		p.fail("sort", "relevance needs search words (q)")
	}
	q.HomeCountry = p.code("homeCountry", 2, strings.ToUpper)
	if order, ok := p.one("matchOrder"); ok {
		if order != "newest" && order != "fit" {
			p.fail("matchOrder", "Use newest or fit")
		}
		q.NewestMatches = order == "newest"
	}
	if only := p.boolean("matchesOnly"); only != nil {
		q.MatchesOnly = *only
	}
	if cursor, ok := p.one("cursor"); ok {
		if len(cursor) > 1024 {
			p.fail("cursor", "Invalid cursor")
		}
		q.Cursor = cursor
	}
	if limit, ok := p.integer("limit", 1, 100); ok {
		q.Limit = limit
	}
	return q, p.err()
}

type parser struct {
	values url.Values
	errs   validation.Errors
}

func (p *parser) filters() Filters {
	f := Filters{
		Category:       enumList(p, "category", categories),
		WorkplaceType:  enumList(p, "workplaceType", workplaces),
		Seniority:      enumList(p, "seniority", seniorities),
		EmploymentType: enumList(p, "employmentType", employmentTypes),
		From:           p.code("from", 2, strings.ToUpper),
		Worldwide:      p.boolean("worldwide"),
		Country:        p.codes("country", 2, 50, strings.ToUpper),
		Region:         enumList(p, "region", regionNames),
		City:           p.words("city", 100),
		Location:       p.locations("location", MaxLocations),
		HasPay:         p.boolean("hasPay"),
		PayCurrency:    p.codes("payCurrency", 3, 20, strings.ToUpper),
		Q:              p.words("q", 200),
		Title:          p.words("title", 200),
		Language:       p.codes("language", 2, 20, strings.ToLower),
		Speaks:         p.codes("speaks", 2, 20, strings.ToLower),
		Skill:          p.skills("skill", 20),
		Kind:           enumList(p, "employerKind", kinds),
		Employer:       p.ids("employer"),
		NotEmployer:    p.ids("excludeEmployer"),
		BasedIn:        p.codes("employerCountry", 2, 50, strings.ToUpper),
		Visa:           enumOne(p, "visaSponsorship", visas),
		Education:      enumOne(p, "education", educations),
		Source:         enumList(p, "source", posting.ATSs),
	}
	if days, ok := p.integer("postedWithinDays", 1, 365); ok {
		f.PostedDays = days
	}
	if years, ok := p.integer("maxExperienceYears", 0, 20); ok {
		f.MaxYears = &years
	}
	if raw, ok := p.one("minPay"); ok {
		pay, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(pay) || pay <= 0 || pay > 100_000_000 {
			p.fail("minPay", "Use a positive number")
		} else {
			f.MinPay = &pay
		}
	}
	f.PayUnit = enumOne(p, "payUnit", salaryUnits)
	if (f.MinPay == nil) != (f.PayUnit == "") {
		p.fail("payUnit", "Send minPay and payUnit together")
	}
	if market := p.boolean("includeMarketplaces"); market != nil {
		f.Marketplace = *market
	}
	if dupes := p.boolean("hideDuplicates"); dupes != nil {
		f.HideDuplicates = *dupes
	}
	return f
}

func (p *parser) err() error {
	if len(p.errs) == 0 {
		return nil
	}
	return &web.InputError{Fields: p.errs}
}

func (p *parser) fail(field, message string) { p.errs.Add(field, message) }

// one is a single value; an empty one counts as not sent.
func (p *parser) one(key string) (string, bool) {
	v := strings.TrimSpace(p.values.Get(key))
	return v, v != ""
}

// list is every value of a repeated or comma-separated parameter.
func (p *parser) list(key string, max int) []string {
	var out []string
	for _, v := range p.values[key] {
		for item := range strings.SplitSeq(v, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
	}
	if len(out) > max {
		p.fail(key, fmt.Sprintf("At most %d values", max))
		return nil
	}
	return out
}

func enumList[T ~string](p *parser, key string, allowed []T) []T {
	var out []T
	for _, v := range p.list(key, len(allowed)) {
		if !slices.Contains(allowed, T(v)) {
			p.fail(key, "Invalid value: "+v)
			return nil
		}
		if !slices.Contains(out, T(v)) {
			out = append(out, T(v))
		}
	}
	return out
}

func enumOne[T ~string](p *parser, key string, allowed []T) T {
	v, ok := p.one(key)
	if !ok {
		return ""
	}
	if !slices.Contains(allowed, T(v)) {
		p.fail(key, "Invalid value: "+v)
		return ""
	}
	return T(v)
}

var letters = regexp.MustCompile(`^[A-Za-z]+$`)

func (p *parser) code(key string, length int, norm func(string) string) string {
	v, ok := p.one(key)
	if !ok {
		return ""
	}
	if len(v) != length || !letters.MatchString(v) {
		p.fail(key, fmt.Sprintf("Use a %d-letter code", length))
		return ""
	}
	return norm(v)
}

func (p *parser) codes(key string, length, max int, norm func(string) string) []string {
	var out []string
	for _, v := range p.list(key, max) {
		if len(v) != length || !letters.MatchString(v) {
			p.fail(key, fmt.Sprintf("Use %d-letter codes", length))
			return nil
		}
		if v = norm(v); !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// MaxLocations is how many choices the location filter takes.
const MaxLocations = 50

// IsLocation says whether an upper-case token is a job-location choice
// (Filters.Location): REMOTE, a region or a 2-letter country code.
func IsLocation(v string) bool {
	return v == RemoteLocation || slices.Contains(regionNames, v) || (len(v) == 2 && letters.MatchString(v))
}

// locations are job-location tokens (Filters.Location), in any case.
func (p *parser) locations(key string, max int) []string {
	var out []string
	for _, v := range p.list(key, max) {
		if v = strings.ToUpper(v); !IsLocation(v) {
			p.fail(key, "Use REMOTE, a region or a 2-letter country code")
			return nil
		}
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func (p *parser) words(key string, max int) string {
	v, ok := p.one(key)
	if ok && len([]rune(v)) > max {
		p.fail(key, fmt.Sprintf("At most %d characters", max))
		return ""
	}
	return v
}

// skills are skill names, each turned into the name the crawler stores
// (rules.SkillName), so "golang" finds jobs stored with "Go".
func (p *parser) skills(key string, max int) []string {
	var out []string
	for _, v := range p.list(key, max) {
		if len([]rune(v)) > 60 {
			p.fail(key, "At most 60 characters each")
			return nil
		}
		if v = rules.SkillName(v); !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func (p *parser) boolean(key string) *bool {
	v, ok := p.one(key)
	if !ok {
		return nil
	}
	switch v {
	case "true", "1":
		return new(true)
	case "false", "0":
		return new(false)
	}
	p.fail(key, "Use true or false")
	return nil
}

func (p *parser) integer(key string, min, max int) (int, bool) {
	v, ok := p.one(key)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		p.fail(key, fmt.Sprintf("Use a whole number from %d to %d", min, max))
		return 0, false
	}
	return n, true
}

func (p *parser) ids(key string) []uuid.UUID {
	var out []uuid.UUID
	for _, v := range p.list(key, 50) {
		id, err := uuid.Parse(v)
		if err != nil {
			p.fail(key, "Use ids")
			return nil
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// hidesMarketplaces: AI-training marketplaces' gigs are left out unless the
// reader asks for them, names the kinds they want or names employers (one
// employer's jobs are all of them, a marketplace's too).
func (f Filters) hidesMarketplaces() bool {
	return len(f.Kind) == 0 && !f.Marketplace && len(f.Employer) == 0
}

// key is a stable text for equal queries: the filters, the order and the
// guessed home country (the cursor and limit are the caller's).
func (q Query) key() string {
	return q.Filters.key() + "|" + string(q.Sort) + "|" + q.HomeCountry
}

// key is a stable text for equal filters (the guests' cache key): lists
// sorted, so the order values came in doesn't matter, and the words in one
// case with single spaces, as the search reads them.
func (f Filters) key() string {
	f.Q = strings.ToLower(strings.Join(strings.Fields(f.Q), " "))
	f.Category, f.WorkplaceType, f.Seniority = sorted(f.Category), sorted(f.WorkplaceType), sorted(f.Seniority)
	f.EmploymentType, f.Kind, f.Source = sorted(f.EmploymentType), sorted(f.Kind), sorted(f.Source)
	f.Country, f.Region, f.PayCurrency = sorted(f.Country), sorted(f.Region), sorted(f.PayCurrency)
	f.Location = sorted(f.Location)
	f.Language, f.BasedIn, f.Skill, f.Speaks = sorted(f.Language), sorted(f.BasedIn), sorted(f.Skill), sorted(f.Speaks)
	f.Employer, f.NotEmployer = sortedIDs(f.Employer), sortedIDs(f.NotEmployer)
	out, _ := json.Marshal(f)
	return string(out)
}

func sorted[T cmp.Ordered](s []T) []T {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}

func sortedIDs(ids []uuid.UUID) []uuid.UUID {
	ids = slices.Clone(ids)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return ids
}

// textArray binds a list as one text[] parameter, so an index on an array
// column (applicant_locations' GIN, jobs_country_codes_idx) can serve `&&`.
func textArray[T ~string](values []T) pg.Strings {
	out := make(pg.Strings, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

// day is 24 hours.
const day = 24 * time.Hour
