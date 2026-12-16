package resumes

// Tailoring: a CV version for one job, written by our AI from the person's
// real profile (tasks.TailorCV: three calls, so a queued job). The CV row is
// made at once with status "writing"; clients ask again until it is null
// (written: content, no file yet, see build.go) or "failed". Truth is the
// task's: entries, dates and education are rebuilt from the profile by id,
// and skills must be the person's own, so nothing is invented.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/ai/generate"
	"app/ai/tasks"
	"app/api"
	"app/limits"
	"app/plans"
	"app/services"
)

// StatusWriting: a generated CV our AI is still writing.
const StatusWriting = "writing"

// writingLost is how long a CV may stay "writing" before we take the job for
// lost (a worker stopped mid-job) and mark it failed.
const writingLost = "30 minutes"

// TailorRequest is a CV to tailor: for a job in the directory (JobID) or a
// posting's text (JobText, the extension on a page), with the person's note
// (what to emphasize; used for this CV only, never saved to the profile).
type TailorRequest struct {
	JobID      *uuid.UUID
	JobText    string
	Note       string
	TemplateID string
}

// TailoringCap controls job-specific CVs only. Building a master CV stays free.
var TailoringCap = limits.Daily{Bucket: "resumes.tailor", Free: plans.All[plans.Free].DailyCVs, Paid: plans.All[plans.Pro].DailyCVs}

// StartTailoring makes the CV (status writing) and queues its writing.
// AI_UNAVAILABLE without an AI key; a profile without work is refused
// (a CV is built only from real entries); RATE_LIMITED past TailoringCap.
func StartTailoring(ctx context.Context, userID uuid.UUID, in TailorRequest) (Detail, error) {
	if services.From(ctx).AI == nil {
		return Detail{}, api.Fail(api.AIUnavailable, "AI is not configured on this server")
	}
	p, err := savedProfile(ctx, userID)
	if err != nil {
		return Detail{}, err
	}
	if len(p.Work) == 0 {
		return Detail{}, api.Invalid("profile", "The profile has no work experience: a CV is built only from real entries")
	}
	label := ""
	if in.JobID != nil {
		job, err := PostingOf(ctx, *in.JobID)
		if err != nil {
			return Detail{}, err
		}
		label = job.label()
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (Detail, error) {
		// Refused past the cap: nothing is written.
		if err := TailoringCap.Take(ctx, userID); err != nil {
			return Detail{}, err
		}
		cv, err := insertGenerated(ctx, generated{
			UserID: userID, Label: label, TemplateID: in.TemplateID, JobID: in.JobID, Status: ptr(StatusWriting),
		})
		if err != nil {
			return Detail{}, err
		}
		// Pushed once the transaction commits.
		_, err = queue.Dispatch(ctx, Tailoring{ResumeID: cv.ID, UserID: userID, JobText: in.JobText, Note: in.Note})
		return cv, err
	})
}

// Tailoring is the queued job that writes a tailored CV's content.
type Tailoring struct {
	ResumeID uuid.UUID `json:"resumeId"`
	UserID   uuid.UUID `json:"userId"`
	// JobText is the posting as pasted or read off a page; empty when the CV
	// names a job in the directory (its text is read when the job runs).
	JobText string `json:"jobText,omitempty"`
	Note    string `json:"note,omitempty"`
}

// tailoringTimeout covers TailorCV's three model calls, each allowed one
// repair (the client's request timeout is 2 minutes a call); the queue's
// default minute is far too short.
const tailoringTimeout = 6 * time.Minute

func (Tailoring) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: tailoringTimeout}
}

func (j Tailoring) Handle(ctx context.Context) error {
	err := Tailor(ctx, j)
	if err == nil {
		return nil
	}
	if coded, ok := errors.AsType[*api.Error](err); ok && coded.Code == api.NotFound {
		// The CV (or the account) was deleted before we got to it.
		return nil
	}
	if markErr := markFailed(ctx, "update app.resumes set status = ?, updated_at = now() where id = ? and user_id = ? and status = ?",
		StatusFailed, j.ResumeID, j.UserID, StatusWriting); markErr != nil {
		return errors.Join(err, markErr)
	}
	if errors.Is(err, generate.ErrFailed) || errors.Is(err, tasks.ErrInvalid) || errors.Is(err, generate.ErrUnavailable) {
		// The person sees "couldn't write it"; nothing for us to retry.
		slog.InfoContext(ctx, "CV not tailored", "resume", j.ResumeID, "error", err)
		return nil
	}
	return err
}

// Tailor writes the CV's content: the profile as saved now, the job's text,
// the note. The label is the model's ("Role — Company"); the tags the job's
// role and company.
func Tailor(ctx context.Context, j Tailoring) error {
	model, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		return err
	}
	row, err := find(ctx, j.UserID, j.ResumeID, false)
	if err != nil {
		return err
	}
	jobText := j.JobText
	if row.JobID != nil {
		job, err := PostingOf(ctx, *row.JobID)
		if err != nil {
			return err
		}
		jobText = job.text()
	}
	if strings.TrimSpace(jobText) == "" {
		return errors.Join(tasks.ErrInvalid, errors.New("no job text to tailor for"))
	}
	p, err := savedProfile(ctx, j.UserID)
	if err != nil {
		return err
	}
	caller := generate.ForUser(j.UserID.String(), map[string]any{"resumeId": j.ResumeID.String()})
	result, err := tasks.TailorCV(ctx, model, caller, p, jobText, j.Note)
	if err != nil {
		return err
	}
	content, err := json.Marshal(Content{TailoredResume: result.Resume, Gaps: result.Gaps})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `update app.resumes set content = ?::jsonb, label = ?, status = null,
			tags = case when cardinality(tags) = 0 then ?::text[] else tags end, updated_at = now()
		where id = ? and user_id = ? and status = ?`,
		string(content), clipLabel(result.Resume.Label), pgStrings(nonBlankTags(result.Job.Role, result.Job.Company)),
		j.ResumeID, j.UserID, StatusWriting)
	return err
}

// FailLostWritings marks CVs whose writing was lost (a worker stopped
// mid-job) as failed, so no client waits on them for ever. The scheduler
// runs it with ReadWaiting.
func FailLostWritings(ctx context.Context) (int64, error) {
	res, err := db.Exec(ctx, `update app.resumes set status = ?, updated_at = now()
		where source = 'generated' and status = ? and updated_at < now() - ?::interval`,
		StatusFailed, StatusWriting, writingLost)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Posting is a directory job's words, for tailoring.
type Posting struct {
	Title       string `db:"title"`
	Company     string `db:"company"`
	Description string `db:"description"`
}

func (p Posting) text() string {
	head := p.Title
	if p.Company != "" {
		head += " at " + p.Company
	}
	return head + "\n\n" + p.Description
}

// PostingOf is a job of the directory; VALIDATION_FAILED on jobId when there is none.
func PostingOf(ctx context.Context, jobID uuid.UUID) (Posting, error) {
	rows, err := db.Select[Posting](ctx, `select j.title, coalesce(e.name, j.hiring_for, '') as company, j.description
		from app.jobs j left join app.employers e on e.id = j.employer_id where j.id = ?`, jobID)
	if err != nil {
		return Posting{}, err
	}
	if len(rows) == 0 {
		return Posting{}, api.Invalid("jobId", "No such job")
	}
	return rows[0], nil
}

// label names a CV for this job until the writing names it: "Role — Company",
// the company left out when the title already says it.
func (p Posting) label() string {
	title, company := strings.TrimSpace(p.Title), strings.TrimSpace(p.Company)
	if company == "" || strings.Contains(strings.ToLower(title), strings.ToLower(company)) {
		return clipLabel(title)
	}
	return clipLabel(title + " — " + company)
}

// labelMax is the longest CV name (the routes' max).
const labelMax = 120

func clipLabel(s string) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > labelMax {
		return strings.TrimSpace(string(r[:labelMax]))
	}
	return strings.TrimSpace(s)
}
