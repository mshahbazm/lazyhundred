package enrich

// The industry step: one model call per company (ai/tasks ClassifyCompany)
// for its industry, from our fixed list, and whether it is an agency or a
// staffing firm. Asked only with enough to go on (a homepage description, or
// at least minJobs open jobs), after its facts are counted and its homepage
// was tried.
//
// Asked again only when what it reads changed, and only on stable inputs:
// industry_key is "<hash of prompt version, name, description>:<top focus
// category>". A new name, description or prompt version re-asks at once; a
// new top category (which moves with the job mix) only after reaskDays.
// Job titles and the rest of the focus categories churn too often to count.
//
// A failed call backs off (1, 2, 4, 8 days) and stops after maxFailures in a
// row; industry_failures and industry_error say why. A new description from
// the homepage (site.go) starts the count again.
//
// The model's kind is written only when it says agency or staffing, and only
// while kind is 'unknown': 'direct' is never written, so the crawler's rules
// can still tell an agency later.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"unicode/utf16"

	"go.laravel.com/db"

	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/tasks"
)

const (
	minJobs     = 3
	maxTitles   = 15
	maxAbout    = 2
	aboutChars  = 400
	reaskDays   = 30 // least days between two answers when only the top category moved
	maxFailures = 5  // failures in a row before it stops asking (until the homepage gives a new description)
)

var (
	// textKey is the stable part of the key: prompt version, name, description, as SQL over e (app.employers).
	textKey = fmt.Sprintf(`md5(concat_ws('|', '%d'::text, e.name, coalesce(e.description, '')))`, prompts.ClassifyCompany.Version)
	// inputKey is the whole key: the text part and the top focus category.
	inputKey = fmt.Sprintf(`(%s || ':' || coalesce(e.focus_categories[1], ''))`, textKey)
	// answeredText is the text part of what it last answered on.
	answeredText = `split_part(e.industry_key, ':', 1)`

	industryDue = fmt.Sprintf(`(e.facts_at is not null
  and (e.website is null or e.homepage_read_at is not null)
  and (length(e.description) >= %[1]d or e.open_jobs >= %[2]d)
  and (
    -- Never answered, or the name or description changed: ask, unless failing.
    ((e.industry_key is null or %[3]s <> %[4]s)
      and (e.industry_failures = 0
        or (e.industry_failures < %[5]d
          and e.industry_at < now() - make_interval(days => (2 ^ (e.industry_failures - 1))::int))))
    -- Answered on this text, only the top category moved: once a month at most.
    or (e.industry_key is not null and %[3]s = %[4]s and e.industry_key <> %[6]s
      and e.industry_failures < %[5]d and e.industry_at < now() - make_interval(days => %[7]d))
  ))`, minDescription, minJobs, answeredText, textKey, maxFailures, inputKey, reaskDays)
)

// CountIndustryDue is how many employers the industry step would ask about.
func CountIndustryDue(ctx context.Context) (int, error) {
	return db.SelectOne[int](ctx, "select count(*)::int from app.employers e where "+industryDue)
}

// IndustryResult is one employer's input and, when asked, its answer.
type IndustryResult struct {
	ID       string                  `json:"id"`
	Name     string                  `json:"name"`
	Input    tasks.CompanyClassInput `json:"input"`
	Industry *string                 `json:"industry,omitempty"`
	Kind     *string                 `json:"kind,omitempty"`
	Failed   bool                    `json:"failed,omitempty"`
}

type industryRow struct {
	ID          string  `db:"id"`
	Name        string  `db:"name"`
	Website     *string `db:"website"`
	Description *string `db:"description"`
	Key         string  `db:"key"`
	Failures    int     `db:"failures"`
}

// ClassifyCompanies asks about one batch of due employers, cfg.AIConcurrency
// at a time. g nil (or dry) builds the inputs only, to see what would be
// asked. Returns one result per employer (empty = none due).
func (e *Enricher) ClassifyCompanies(ctx context.Context, g generate.Generator, batch int, dry bool) ([]IndustryResult, error) {
	due, err := db.Select[industryRow](ctx, fmt.Sprintf(`
    select e.id::text as id, e.name, e.website, e.description, %s as key, e.industry_failures as failures
    from app.employers e where %s
    order by e.industry_at nulls first, e.open_jobs desc, e.id
    limit ?`, inputKey, industryDue), batch)
	if err != nil {
		return nil, fmt.Errorf("industries due: %w", err)
	}
	var mu sync.Mutex
	results := make([]IndustryResult, 0, len(due))
	err = pool(ctx, due, e.Cfg.AIConcurrency, func(r industryRow) error {
		input, err := inputFor(ctx, r)
		if err != nil {
			return err
		}
		res := IndustryResult{ID: r.ID, Name: r.Name, Input: input}
		if !dry && g != nil {
			answer, err := tasks.ClassifyCompany(ctx, g, generate.Background(map[string]any{"employerId": r.ID}), input)
			if ctx.Err() != nil {
				return nil // stopped mid-call: not the company's failure, it stays due
			}
			if err != nil {
				res.Failed = true
				if err := saveIndustryFailure(ctx, r, err); err != nil {
					return err
				}
			} else {
				res.Industry, res.Kind = answer.Industry, answer.Kind
				if err := saveIndustry(ctx, r, answer); err != nil {
					return err
				}
			}
		}
		mu.Lock()
		results = append(results, res)
		mu.Unlock()
		return nil
	})
	return results, err
}

func saveIndustry(ctx context.Context, r industryRow, answer tasks.CompanyClass) error {
	var kind *string
	if answer.Kind != nil && (*answer.Kind == "agency" || *answer.Kind == "staffing") {
		kind = answer.Kind
	}
	_, err := db.Exec(ctx, `
    update app.employers set
      industry = ?,
      kind = case when kind = 'unknown' and ?::text is not null then ?::text else kind end,
      industry_key = ?,
      industry_at = now(),
      industry_failures = 0,
      industry_error = null
    where id = ?::uuid`, answer.Industry, kind, kind, r.Key, r.ID)
	return err
}

// saveIndustryFailure counts a failed call. It is in app.ai_calls (tokens,
// reason); here only the count and a code.
func saveIndustryFailure(ctx context.Context, r industryRow, cause error) error {
	code := "Error"
	switch {
	case errors.Is(cause, generate.ErrFailed):
		code = "AI_FAILED"
	case errors.Is(cause, generate.ErrUnavailable):
		code = "AI_UNAVAILABLE"
	case errors.Is(cause, tasks.ErrInvalid):
		code = "VALIDATION_FAILED"
	default:
		slog.Error("enrich_industry_failed", "employer", r.ID, "error", cause.Error())
	}
	_, err := db.Exec(ctx, `
    update app.employers set industry_at = now(), industry_failures = ?, industry_error = ?
    where id = ?::uuid`, r.Failures+1, code, r.ID)
	return err
}

// inputFor is what the model reads: the homepage's description, a sample of
// job titles, and what the jobs say about the company.
func inputFor(ctx context.Context, r industryRow) (tasks.CompanyClassInput, error) {
	type job struct {
		Title       string `db:"title"`
		Description string `db:"description"`
	}
	jobs, err := db.Select[job](ctx, `
    select distinct on (lower(title)) title, description
    from app.jobs where employer_id = ?::uuid and status = 'open'
    order by lower(title), first_seen_at desc
    limit 60`, r.ID)
	if err != nil {
		return tasks.CompanyClassInput{}, fmt.Errorf("jobs for the industry: %w", err)
	}
	titles := []string{}
	about := []string{}
	seen := map[string]bool{}
	for _, j := range jobs {
		if len(titles) < maxTitles {
			titles = append(titles, j.Title)
		}
		if a := aboutPart(j.Description, r.Name); a != "" && !seen[a] && len(about) < maxAbout {
			seen[a] = true
			about = append(about, a)
		}
	}
	return tasks.CompanyClassInput{Name: r.Name, Website: r.Website, Description: r.Description, JobTitles: titles, AboutFromJobs: about}, nil
}

// aboutPart is a job's "about us" section, cut short; else "" (the rest is about the role).
func aboutPart(description, name string) string {
	heading := regexp.MustCompile(`(?im)^## *(about( us| the (company|team|organi[sz]ation)| ` + regexp.QuoteMeta(name) +
		`)?|who we are|company (overview|description|profile)|our (company|story|mission)|über uns|qui sommes[- ]nous|sobre nosotros|quiénes somos|over ons)\b.*$`)
	loc := heading.FindStringIndex(description)
	if loc == nil {
		return ""
	}
	body, _, _ := strings.Cut(description[loc[1]:], "\n## ")
	body = collapse(body)
	if jsLen(body) < minDescription {
		return ""
	}
	units := utf16.Encode([]rune(body))
	if len(units) <= aboutChars {
		return body
	}
	// As JS's body.slice(0, body.lastIndexOf(' ', aboutChars)).
	end := lastIndex(units[:aboutChars+1], " ")
	if end < 0 {
		end = len(units) - 1
	}
	return string(utf16.Decode(units[:end])) + "…"
}
