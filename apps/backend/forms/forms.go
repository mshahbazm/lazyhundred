// Package forms reads a job's application form ahead of time, from its ATS:
// one file per ATS, each turning that ATS's form into []apply.Question. An
// ATS we can't read gives Unsupported; a failure that may pass (busy host,
// timeout, 5xx, 429) gives Failed, so the next call tries again. Either way
// the extension can read the form on the page. ForJob is the way in: a read
// is shared by everyone who prepares the job, kept in app.job_forms.
package forms

import (
	"context"

	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"

	"app/apply"
	"app/crawl/fail"
	"app/crawl/fetch"
)

// Job is what finding a job's form needs: its ATS (the feed's source), the
// company's slug there, and the job's id there.
type Job struct {
	Source     string
	Slug       string
	Identifier string
	URL        string
	ApplyURL   *string
}

// Outcome is how a read went.
type Outcome int

const (
	// Read: the questions are in Result.Questions.
	Read Outcome = iota
	// Unsupported: this form can't be read ahead of time (an ATS we don't
	// read, the job gone, no public form). No point asking again soon.
	Unsupported
	// Failed: reading failed this time; worth trying again.
	Failed
)

// Result is one read of a form.
type Result struct {
	Outcome   Outcome
	Questions []apply.Question
	// ReadAt is when the ATS was read (zero for a failed read).
	ReadAt time.Time
}

// client is its own, apart from the crawler's pacing. A person waits on it:
// short timeouts, and when a host's turn is over 10 s off the read fails
// rather than queue.
var client = fetch.New(fetch.Config{
	Timeout:      15 * time.Second,
	Retries:      1,
	MaxBytes:     8 << 20,
	MaxQueueWait: 10 * time.Second,
})

// readBudget is the most one read may take, retries and waits included: it
// ends well inside the route's 30 s, so a slow ATS is "failed, try again",
// not a timed-out request.
const readBudget = 20 * time.Second

// readForm reads the job's form from its ATS; ForJob, which keeps the read
// for everyone, is the way in. When ctx ends (the caller left) it returns
// ctx's error instead of a result.
func readForm(ctx context.Context, job Job) (Result, error) {
	readCtx, cancel := context.WithTimeout(ctx, readBudget)
	defer cancel()
	now := date.Now(ctx)
	questions, err := readFrom(readCtx, job)
	switch {
	case err == nil && questions == nil:
		return Result{Outcome: Unsupported, ReadAt: now}, nil
	case err == nil:
		return Result{Outcome: Read, Questions: questions, ReadAt: now}, nil
	case ctx.Err() != nil:
		return Result{}, ctx.Err()
	case fail.Is404(err):
		return Result{Outcome: Unsupported, ReadAt: now}, nil
	}
	slog.WarnContext(ctx, "form-read-failed", "source", job.Source, "error", err.Error())
	return Result{Outcome: Failed}, nil
}

// readFrom is nil questions (and no error) for a form we can't find.
func readFrom(ctx context.Context, job Job) ([]apply.Question, error) {
	switch job.Source {
	case "greenhouse":
		return readGreenhouse(ctx, job.Slug, job.Identifier)
	case "lever":
		return readLever(ctx, job.Slug, job.Identifier)
	case "ashby":
		return readAshby(ctx, job.Slug, job.Identifier)
	case "workable":
		return readWorkable(ctx, job.Identifier)
	}
	return nil, nil
}

// ApplyPageURL is the page the extension opens to apply: the ATS's own
// application page where we know it.
func ApplyPageURL(job Job) string {
	slug, id := url.PathEscape(job.Slug), url.PathEscape(job.Identifier)
	switch job.Source {
	case "greenhouse":
		return "https://job-boards.greenhouse.io/" + slug + "/jobs/" + id
	case "lever":
		if rest, eu := strings.CutPrefix(job.Slug, "eu:"); eu {
			return "https://jobs.eu.lever.co/" + url.PathEscape(rest) + "/" + id + "/apply"
		}
		return "https://jobs.lever.co/" + slug + "/" + id + "/apply"
	case "ashby":
		return "https://jobs.ashbyhq.com/" + slug + "/" + id + "/application"
	case "workable":
		return "https://apply.workable.com/" + slug + "/j/" + id + "/apply/"
	}
	// The crawled apply link only when it is a plain https address: it is
	// opened by the extension and linked from the dashboard.
	if job.ApplyURL != nil {
		if u, err := url.Parse(*job.ApplyURL); err == nil && u.Scheme == "https" && u.Host != "" {
			return *job.ApplyURL
		}
	}
	return job.URL
}

// str is a JSON scalar as text: ATSs give option values as strings or numbers.
func str(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}
