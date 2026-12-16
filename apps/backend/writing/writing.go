// Package writing is what our AI writes for applications: answers to the
// form fields nothing we know fills (on a page the person has open, and
// ahead of time for a prepared application, prepared.Answering) and cover
// letters. Every answer comes only from the person's profile, through the
// applying view (ai.ForApplying: no demographics), their saved letter and
// their saved answers; demographic questions and their answers never reach
// a model. The person always checks what we wrote and presses submit.
package writing

import (
	"context"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/ai"
	"app/ai/tasks"
	"app/api"
	"app/directory"
	"app/joburl"
	"app/profile"
)

// Facts is what our AI may write from.
type Facts struct {
	// Profile is nil before the person's first save.
	Profile *ai.Profile
	// Saved are the saved answers that fit this job: for any job, or
	// written for one of its pages.
	Saved []tasks.SavedAnswer
}

// Empty says there is nothing to write from: no profile worth the name,
// no saved letter, no saved answer.
func (f Facts) Empty() bool {
	if len(f.Saved) > 0 {
		return false
	}
	p := f.Profile
	return p == nil || (len(p.Work) == 0 && len(p.Education) == 0 && len(p.Skills) == 0 &&
		strings.TrimSpace(p.Summary) == "" && strings.TrimSpace(p.Headline) == "" &&
		strings.TrimSpace(p.AboutCandidate) == "" && strings.TrimSpace(p.CoverLetter) == "")
}

// LoadFacts reads the person's profile and the saved answers that fit a job
// on pages (an answer saved for one job page only goes to that job).
func LoadFacts(ctx context.Context, userID uuid.UUID, pages []string) (Facts, error) {
	var f Facts
	saved, err := profile.Find(ctx, userID)
	if err != nil {
		return f, err
	}
	if saved != nil {
		p, err := ai.DecodeProfile(saved.Data)
		if err != nil {
			return f, err
		}
		f.Profile = &p
	}
	keys := map[string]bool{}
	for _, u := range pages {
		if u != "" {
			keys[joburl.Key(u)] = true
		}
	}
	rows, err := db.Select[struct {
		Question  string `db:"question"`
		Answer    string `db:"answer"`
		ForJobURL string `db:"for_job_url"`
	}](ctx, `select question, answer, for_job_url from app.answers where user_id = ?
		order by last_used_at desc nulls last, updated_at desc`, userID)
	if err != nil {
		return f, err
	}
	for _, r := range rows {
		if r.ForJobURL == "" || keys[joburl.Key(r.ForJobURL)] {
			// Demographic ones are left out by the task itself.
			f.Saved = append(f.Saved, tasks.SavedAnswer{Question: r.Question, Answer: r.Answer})
		}
	}
	return f, nil
}

// Job is a directory job as our AI reads it.
type Job struct {
	// Text is its posting: title, employer, description.
	Text string
	// Pages are its addresses (page, apply link), for the saved answers written for it.
	Pages []string
}

// LoadJob checks the signed-in reader before using a directory posting in a draft.
func LoadJob(ctx context.Context, jobID uuid.UUID) (Job, error) {
	return loadJob(ctx, jobID, directory.AccessLimit(ctx))
}

// LoadQueuedJob is used by background workers for already authorized jobs.
func LoadQueuedJob(ctx context.Context, jobID uuid.UUID) (Job, error) {
	return loadJob(ctx, jobID, nil)
}

func loadJob(ctx context.Context, jobID uuid.UUID, until *time.Time) (Job, error) {
	rows, err := db.Select[struct {
		Title       string  `db:"title"`
		Company     *string `db:"company"`
		Description string  `db:"description"`
		URL         string  `db:"url"`
		ApplyURL    *string `db:"apply_url"`
	}](ctx, `select j.title, coalesce(j.hiring_for, e.name) as company, j.description, j.url, j.apply_url
		from app.jobs j left join app.employers e on e.id = j.employer_id where j.id = ? and `+directory.AccessibleJobSQL, jobID, until)
	if err != nil {
		return Job{}, err
	}
	if len(rows) == 0 {
		return Job{}, api.Invalid("jobId", "No such job")
	}
	r := rows[0]
	head := r.Title
	if r.Company != nil && *r.Company != "" {
		head += " at " + *r.Company
	}
	j := Job{Text: head + "\n\n" + strings.TrimSpace(r.Description), Pages: []string{r.URL}}
	if r.ApplyURL != nil {
		j.Pages = append(j.Pages, *r.ApplyURL)
	}
	return j, nil
}
