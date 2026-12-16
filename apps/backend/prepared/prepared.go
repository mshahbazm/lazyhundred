// Package prepared is the apply queue (app.prepared_applications):
// applications prepared ahead of time (the form read from the ATS, filled
// from the profile and answer bank, the rest answered by the person's AI),
// then applied in batches by the extension in front of the person, who
// presses the site's own submit. States:
//
//	preparing --queue--> ready --start--> applying --submitted--> submitted
//	applying --skip--> skipped | --later/login/multi-page--> needs_you | --gone--> failed
//	applying --release, or left 30 min--> ready;  needs_you --queue--> ready
//
// The extension, the dashboard and the MCP call these same functions.
package prepared

import (
	"context"
	"slices"
	"strings"
	"time"
	"uuid"

	"app/agents"
	"app/api"
	"app/apply"
	"app/models"
	"app/plans"
)

// Pacing: how fast applications may be queued, so a person (or their AI)
// never sprays one company or the whole market.
const (
	// EmployerLimit applications at one employer…
	EmployerLimit = 3
	// …queued within EmployerWindow.
	EmployerWindow = 30 * 24 * time.Hour
	// DailyLimit is applications queued per person per UTC day.
	DailyLimit = plans.QueuePerDay
	// StaleApplying: an application left applying this long (the tab or
	// browser went away) goes back to ready.
	StaleApplying = 30 * time.Minute
	// listMax caps the queue list, so a long history never pushes open items out.
	listMax = 200
)

var (
	// editable: answers may still change.
	editable = []apply.Status{apply.Preparing, apply.Ready, apply.NeedsYou}
	// paced: counted against the per-employer pace.
	paced = []apply.Status{apply.Ready, apply.Applying, apply.Submitted, apply.NeedsYou}
	// capturable: the extension may send the form it found on the page.
	capturable = []apply.Status{apply.Preparing, apply.Ready, apply.NeedsYou, apply.Applying}
	// open: an unfinished outcome (skipped, needs you, failed) applies only from these.
	open = []apply.Status{apply.Ready, apply.Applying, apply.NeedsYou}
	// unfinished are listed first.
	unfinished = []apply.Status{apply.Preparing, apply.Ready, apply.Applying, apply.NeedsYou}
)

// Statuses are every state, for checking input.
var Statuses = []apply.Status{apply.Preparing, apply.Ready, apply.Applying, apply.Submitted, apply.NeedsYou, apply.Skipped, apply.Failed}

// NeedsYouReasons and FailReasons are why an application stopped.
var (
	NeedsYouReasons = []string{"gaps", "login_required", "multi_page", "later", "form_changed"}
	FailReasons     = []string{"job_closed", "page_not_found", "no_form"}
)

const (
	noteNoForm    = "We couldn't read this form ahead of time. The LazyHundred extension reads it when it opens the page and fills what it can; the person fills the rest."
	noteFormRetry = "We couldn't read this form just now (the job site was busy or slow). Try get_application_form again shortly; if it still fails, the LazyHundred extension reads the form when it opens the page."
)

// Summary is one row of the queue, for lists.
type Summary struct {
	ID       uuid.UUID    `json:"id"`
	JobID    uuid.UUID    `json:"jobId"`
	Title    *string      `json:"title"`
	Company  *string      `json:"company"`
	ATS      *string      `json:"ats"`
	URL      string       `json:"url"`
	Status   apply.Status `json:"status"`
	Reason   *string      `json:"reason"`
	Gaps     int          `json:"gaps"`
	QueuedAt *time.Time   `json:"queuedAt"`
	// UpdatedAt also keys the dashboard's editor: it starts again from the saved answers when it moves.
	UpdatedAt time.Time `json:"updatedAt"`
}

// PlanQuestion is a question with its answer so far.
type PlanQuestion struct {
	apply.Question
	Answer *apply.Answer `json:"answer"`
	// NeedsAnswer: no answer yet, not demographic, not a file; an agent may answer it.
	NeedsAnswer bool `json:"needsAnswer"`
}

// AttachedResume is the CV to attach; nil = the person's default CV.
type AttachedResume struct {
	ID       uuid.UUID `json:"id"`
	Label    string    `json:"label"`
	FileName *string   `json:"fileName"`
}

// Plan is everything the extension needs to fill one application.
type Plan struct {
	Summary
	FormSource  apply.FormSource `json:"formSource"`
	Questions   []PlanQuestion   `json:"questions"`
	Resume      *AttachedResume  `json:"resume"`
	CoverLetter *string          `json:"coverLetter"`
}

// ResumeChoice is a CV the person may pick.
type ResumeChoice struct {
	ID        uuid.UUID `json:"id"`
	Label     string    `json:"label"`
	IsDefault bool      `json:"isDefault"`
}

// Form is the plan plus the CVs to choose from, and a note on why a form
// couldn't be read ahead of time.
type Form struct {
	Plan
	Resumes []ResumeChoice `json:"resumes"`
	Note    *string        `json:"note"`
}

// resume is a CV as the queue needs it.
type resume struct {
	ID        uuid.UUID `db:"id"`
	Label     string    `db:"label"`
	FileName  *string   `db:"file_name"`
	IsDefault bool      `db:"is_default"`
}

func summaryOf(r models.PreparedApplication) Summary {
	return Summary{
		ID: r.ID, JobID: r.JobID, Title: r.Title, Company: r.Company, ATS: r.ATS, URL: r.URL,
		Status: r.Status, Reason: r.Reason, Gaps: int(r.Gaps), QueuedAt: r.QueuedAt, UpdatedAt: r.UpdatedAt,
	}
}

func planOf(r models.PreparedApplication, resumes []resume) Plan {
	byID := map[string]apply.Answer{}
	for _, a := range r.Answers.V {
		byID[a.QuestionID] = a
	}
	questions := make([]PlanQuestion, 0, len(r.Questions.V))
	for _, q := range r.Questions.V {
		pq := PlanQuestion{Question: q}
		if a, ok := byID[q.ID]; ok {
			pq.Answer = &a
		}
		if apply.TakesLetter(q) {
			pq.Role = new("cover_letter")
		}
		pq.NeedsAnswer = pq.Answer == nil && !apply.IsLeftToPage(q) && !apply.FitsLetter(q, r.CoverLetter)
		questions = append(questions, pq)
	}
	p := Plan{Summary: summaryOf(r), FormSource: r.FormSource, Questions: questions, CoverLetter: r.CoverLetter}
	if r.ResumeID != nil {
		for _, cv := range resumes {
			if cv.ID == *r.ResumeID {
				p.Resume = &AttachedResume{ID: cv.ID, Label: cv.Label, FileName: cv.FileName}
			}
		}
	}
	return p
}

func formOf(r models.PreparedApplication, resumes []resume) Form {
	f := Form{Plan: planOf(r, resumes), Resumes: make([]ResumeChoice, 0, len(resumes))}
	for _, cv := range resumes {
		f.Resumes = append(f.Resumes, ResumeChoice{ID: cv.ID, Label: cv.Label, IsDefault: cv.IsDefault})
	}
	// Never stamped: the last read failed (or none was tried yet), so asking again may work.
	if r.FormSource == apply.NoForm {
		note := noteFormRetry
		if r.FormReadAt != nil {
			note = noteNoForm
		}
		f.Note = &note
	}
	return f
}

func isIn(s apply.Status, set []apply.Status) bool { return slices.Contains(set, s) }

func notInQueue() error { return api.Fail(api.NotFound, "Not in your queue") }

func notEditable(s apply.Status) error {
	words := strings.ReplaceAll(string(s), "_", " ")
	return api.Invalid("jobId", "This application is "+words+" and can't be changed now")
}

func apiNotFound(message string) error { return api.Fail(api.NotFound, message) }

// Answerer is who answers on ctx's request: the person's AI app (its token
// was checked by agents.Scope), or the person.
func Answerer(ctx context.Context) apply.AnswerSource {
	if agents.Is(ctx) {
		return apply.ByAgent
	}
	return apply.ByPerson
}
