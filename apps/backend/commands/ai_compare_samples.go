package commands

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/tasks"
)

// aiSample is one purpose's sample: who it runs for and the task that makes
// that purpose's call, on the generator it is given.
type aiSample struct {
	// userID is the person the calls are for (the ledger's user and plan);
	// "" for a background call.
	userID string
	meta   map[string]any
	run    func(ctx context.Context, g generate.Generator, caller *generate.Caller) error
}

// caller is the sample's caller, its meta marked as ai:compare's run.
func (s aiSample) caller(route generate.Route, run int) *generate.Caller {
	meta := map[string]any{"compare": route.String(), "run": run}
	for k, v := range s.meta {
		meta[k] = v
	}
	if s.userID == "" {
		return generate.Background(meta)
	}
	return generate.ForUser(s.userID, meta)
}

// aiSampleData is the real data a sample reads from the local database: the
// newest profile with work, a recent open job of ordinary length, a company
// with a description, read only when a purpose needs it.
type aiSampleData struct {
	userID  string
	profile *ai.Profile
	jobID   string
	jobText string
}

// sampleFor builds purpose's sample from the local database.
func sampleFor(ctx context.Context, purpose prompts.Purpose) (aiSample, error) {
	d := &aiSampleData{}
	needs := func(profile, job bool) error {
		if profile {
			if err := d.loadProfile(ctx); err != nil {
				return err
			}
		}
		if job {
			return d.loadJob(ctx)
		}
		return nil
	}
	var s aiSample
	switch purpose {
	case prompts.PurposeReadResume:
		if err := needs(true, false); err != nil {
			return s, err
		}
		text, err := d.cvText(ctx)
		if err != nil {
			return s, err
		}
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.ReadResume(ctx, g, caller, text)
			return err
		}
	case prompts.PurposeRateRelevance:
		if err := needs(true, true); err != nil {
			return s, err
		}
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.RateRelevance(ctx, g, caller, *d.profile, d.jobText)
			return err
		}
	case prompts.PurposeReadJob:
		if err := needs(true, true); err != nil {
			return s, err
		}
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.ReadJob(ctx, g, caller, d.jobText)
			return err
		}
	case prompts.PurposeRateRequirements:
		if err := needs(true, true); err != nil {
			return s, err
		}
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.RateRequirements(ctx, g, caller, *d.profile, d.jobText)
			return err
		}
	case prompts.PurposeMatchProfile, prompts.PurposeTailorCV:
		if err := needs(true, true); err != nil {
			return s, err
		}
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.TailorCV(ctx, g, caller, *d.profile, d.jobText, "Lead with the most recent role.")
			return err
		}
	case prompts.PurposeWriteCoverLetter, prompts.PurposeAdaptCoverLetter:
		if err := needs(true, true); err != nil {
			return s, err
		}
		profile := d.withLetter(purpose == prompts.PurposeAdaptCoverLetter)
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.WriteCoverLetter(ctx, g, caller, profile, d.jobText)
			return err
		}
	case prompts.PurposeAnswerQuestions, prompts.PurposeAnswerQuestionsWithLetter:
		if err := needs(true, true); err != nil {
			return s, err
		}
		profile := d.withLetter(purpose == prompts.PurposeAnswerQuestionsWithLetter)
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.AnswerQuestions(ctx, g, caller, &profile, sampleQuestions(profile, d.jobText))
			return err
		}
	case prompts.PurposePolishAnswer:
		if err := needs(true, false); err != nil {
			return s, err
		}
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.PolishAnswer(ctx, g, caller, "What is your notice period?", "i can join in 2 weeks after giving notice, maybe less if needed")
			return err
		}
	case prompts.PurposeClassifyCompany:
		id, company, err := sampleCompany(ctx)
		if err != nil {
			return s, err
		}
		s.meta = map[string]any{"employerId": id}
		s.run = func(ctx context.Context, g generate.Generator, caller *generate.Caller) error {
			_, err := tasks.ClassifyCompany(ctx, g, caller, company)
			return err
		}
		return s, nil
	default:
		return s, fmt.Errorf("no sample for the purpose %q", purpose)
	}
	s.userID = d.userID
	if d.jobID != "" {
		s.meta = map[string]any{"jobId": d.jobID}
	}
	return s, nil
}

func (d *aiSampleData) loadProfile(ctx context.Context) error {
	type row struct {
		UserID string `db:"user_id"`
		Data   string `db:"data"`
	}
	rows, err := db.Select[row](ctx, `select user_id::text, data::text from app.profiles
		where jsonb_array_length(data->'work') > 0 order by updated_at desc limit 1`)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("no profile with work in the local database: save one in the dashboard first")
	}
	profile, err := ai.DecodeProfile([]byte(rows[0].Data))
	if err != nil {
		return err
	}
	d.userID, d.profile = rows[0].UserID, &profile
	return nil
}

func (d *aiSampleData) loadJob(ctx context.Context) error {
	type row struct {
		ID   string `db:"id"`
		Text string `db:"text"`
	}
	rows, err := db.Select[row](ctx, `select id::text, title || E'\n\n' || description as text from app.jobs
		where status = 'open' and length(description) between 2000 and 6000 order by first_seen_at desc limit 1`)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("no open job of 2,000-6,000 characters in the local database: run the crawler first")
	}
	d.jobID, d.jobText = rows[0].ID, rows[0].Text
	return nil
}

// cvText is the person's newest uploaded CV's text, else a plain-text CV
// written from their profile (most local accounts never uploaded one).
func (d *aiSampleData) cvText(ctx context.Context) (string, error) {
	texts, err := db.Select[string](ctx, `select text from app.resumes
		where user_id = ?::uuid and source = 'uploaded' and text is not null order by created_at desc limit 1`, d.userID)
	if err != nil {
		return "", err
	}
	if len(texts) > 0 && strings.TrimSpace(texts[0]) != "" {
		return texts[0], nil
	}
	p := d.profile
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("%s %s", p.Identity.FirstName, p.Identity.LastName)
	line("%s", p.Headline)
	line("%s | %s | %s", p.Identity.Email, p.Identity.Phone, p.Identity.Location)
	line("\nSUMMARY\n%s", p.Summary)
	line("\nEXPERIENCE")
	for _, w := range p.Work {
		end := "present"
		if !w.IsCurrent && w.EndYear > 0 {
			end = fmt.Sprintf("%02d/%d", w.EndMonth, w.EndYear)
		}
		line("%s, %s (%02d/%d - %s)", w.Title, w.Company, w.StartMonth, w.StartYear, end)
		for _, h := range w.Highlights {
			line("- %s", h)
		}
	}
	line("\nEDUCATION")
	for _, e := range p.Education {
		line("%s, %s, %s (%d - %d)", e.Degree, e.FieldOfStudy, e.School, e.StartYear, e.EndYear)
	}
	skills := make([]string, len(p.Skills))
	for i, s := range p.Skills {
		skills[i] = s.Name
	}
	line("\nSKILLS\n%s", strings.Join(skills, ", "))
	return b.String(), nil
}

// sampleLetter stands in for a saved cover letter when the profile has none:
// a style to adapt, with no facts that could clash with the profile.
const sampleLetter = `Dear Hiring Manager,

I enjoy building things people rely on every day, and I do my best work in small teams that ship often and talk plainly. I like to understand the problem before writing code, and I care about leaving a codebase easier to work in than I found it.

I would be glad to talk about how I could help your team.

Kind regards`

// withLetter is the profile with a saved cover letter (its own, else the
// sample) or without one: the purposes with and without a letter are
// different prompts.
func (d *aiSampleData) withLetter(letter bool) ai.Profile {
	p := *d.profile
	switch {
	case !letter:
		p.CoverLetter = ""
	case strings.TrimSpace(p.CoverLetter) == "":
		p.CoverLetter = sampleLetter
	}
	return p
}

// sampleQuestions is a small form: free text, an option field, a demographic
// question (which never reaches the model) and a filled field to check.
func sampleQuestions(p ai.Profile, jobText string) tasks.AnswerQuestionsRequest {
	return tasks.AnswerQuestionsRequest{
		Fields: []tasks.QuestionField{
			{ID: 1, Question: "Why do you want to work here?", Kind: "textarea", MaxLength: 1000},
			{ID: 2, Question: "Years of experience with Python", Kind: "select", Options: []string{"0-1", "2-4", "5+"}, Required: true},
			{ID: 3, Question: "What is your gender?", Kind: "select", Options: []string{"Male", "Female", "Prefer not to say"}},
			{ID: 5, Question: "When can you start?", Kind: "text"},
		},
		Verify:       []tasks.FilledField{{ID: 4, Question: "Country of residence", Kind: "text", CurrentValue: p.Identity.Country}},
		SavedAnswers: []tasks.SavedAnswer{{Question: "Notice period", Answer: "Two weeks"}},
		JobContext:   jobText,
	}
}

// sampleCompany is the company with the most open jobs that has a description.
func sampleCompany(ctx context.Context) (string, tasks.CompanyClassInput, error) {
	type row struct {
		ID          string  `db:"id"`
		Name        string  `db:"name"`
		Website     *string `db:"website"`
		Description *string `db:"description"`
	}
	rows, err := db.Select[row](ctx, `select id::text, name, website, description from app.employers
		where length(description) > 200 and open_jobs >= 5 order by open_jobs desc limit 1`)
	if err != nil {
		return "", tasks.CompanyClassInput{}, err
	}
	if len(rows) == 0 {
		return "", tasks.CompanyClassInput{}, fmt.Errorf("no company with a description and 5+ open jobs in the local database")
	}
	r := rows[0]
	titles, err := db.Select[string](ctx, `select title from app.jobs where employer_id = ?::uuid and status = 'open' limit 20`, r.ID)
	if err != nil {
		return "", tasks.CompanyClassInput{}, err
	}
	return r.ID, tasks.CompanyClassInput{Name: r.Name, Website: r.Website, Description: r.Description, JobTitles: titles}, nil
}
