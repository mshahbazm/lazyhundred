package fit

import (
	"context"
	"errors"
	"strings"
	"uuid"

	"app/api"
	"app/directory"
	"app/joburl"
)

// Target is the job a fit is for: a directory job, or a page the person is
// on (or text they pasted) that we don't list.
type Target struct {
	jobID *uuid.UUID
	// key is what the fit is stored under: joburl.JobKey's "job:<id>" for a
	// directory job, the page's URL key, or "text:<hash>" for pasted text.
	key string
	// text is what the AI reads.
	text string
}

// ForJob is a directory job the person can see.
func ForJob(job directory.Detail) Target {
	parts := []string{job.Title, job.Employer.Name}
	if job.HiringFor != nil {
		parts = append(parts, "Hiring for "+*job.HiringFor)
	}
	parts = append(parts, job.Description)
	return Target{jobID: &job.ID, key: joburl.JobKey(&job.ID, job.URL), text: strings.Join(parts, "\n\n")}
}

// ForPage is a job page by its address and the text on it, or pasted text
// (pageURL empty). A page that is a directory job the reader can see is
// scored as that job, from our copy of its text, so the extension and the
// dashboard show the same fit.
func ForPage(ctx context.Context, reader directory.Reader, pageURL, text string) (Target, error) {
	if pageURL == "" {
		return Target{key: "text:" + hash(text), text: text}, nil
	}
	found, err := joburl.FindJob(ctx, pageURL)
	if err != nil {
		return Target{}, err
	}
	if found != nil {
		job, err := directory.Find(ctx, reader, *found)
		if err == nil {
			return ForJob(job), nil
		}
		// Not one this reader sees yet (a free plan's delay): the page it is.
		if coded, ok := errors.AsType[*api.Error](err); !ok || coded.Code != api.NotFound {
			return Target{}, err
		}
	}
	return Target{key: joburl.Key(pageURL), text: text}, nil
}
