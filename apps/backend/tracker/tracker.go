// Package tracker is the person's application tracker (app.applications).
// One row per job (by job_key: the directory job, else the page's key), so
// recording the same application twice (extension, then MCP) updates one
// row. Every status change is also kept in app.application_events, written
// in the same transaction as the change.
package tracker

import (
	"context"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/api"
	"app/cursor"
	"app/joburl"
	"app/models"
)

// Statuses are where an application can stand, in the order people move through them.
var Statuses = []models.ApplicationStatus{
	models.Draft, models.Applied, models.Interviewing, models.Offer, models.Hired, models.Rejected, models.Withdrawn,
}

// Sources say how an application was sent. "auto": sent for the person by
// auto-apply (counts against the plan's allowance).
var Sources = []string{"extension", "mcp", "manual", "auto"}

// Application is an application as clients see it (packages/shared/src/contracts/applications.ts).
type Application struct {
	ID              uuid.UUID                `json:"id"`
	JobID           *uuid.UUID               `json:"jobId"`
	URL             string                   `json:"url"`
	Title           *string                  `json:"title"`
	Company         *string                  `json:"company"`
	ATS             *string                  `json:"ats"`
	Status          models.ApplicationStatus `json:"status"`
	Source          string                   `json:"source"`
	ResumeID        *uuid.UUID               `json:"resumeId"`
	CoverLetter     *string                  `json:"coverLetter"`
	Answers         []models.QuestionAnswer  `json:"answers"`
	Notes           *string                  `json:"notes"`
	AppliedAt       *time.Time               `json:"appliedAt"`
	StatusChangedAt time.Time                `json:"statusChangedAt"`
	CreatedAt       time.Time                `json:"createdAt"`
	UpdatedAt       time.Time                `json:"updatedAt"`
}

// Event is one status change.
type Event struct {
	ID     uuid.UUID                `json:"id"`
	Status models.ApplicationStatus `json:"status"`
	Note   *string                  `json:"note"`
	At     time.Time                `json:"at"`
}

// Detail is an application and its history, oldest first.
type Detail struct {
	Application
	Events []Event `json:"events"`
}

func from(r models.Application) Application {
	answers := r.Answers.V
	if answers == nil {
		answers = []models.QuestionAnswer{}
	}
	return Application{
		ID: r.ID, JobID: r.JobID, URL: r.URL, Title: r.Title, Company: r.Company, ATS: r.ATS,
		Status: r.Status, Source: r.Source, ResumeID: r.ResumeID, CoverLetter: r.CoverLetter,
		Answers: answers, Notes: r.Notes, AppliedAt: r.AppliedAt, StatusChangedAt: r.StatusChangedAt,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// RecordInput is an application to record. Nil fields are left as they are
// on a row already recorded.
type RecordInput struct {
	URL         string
	Title       *string
	Company     *string
	ATS         *string
	Status      *models.ApplicationStatus
	Source      string
	ResumeID    *uuid.UUID
	CoverLetter *string
	Answers     *[]models.QuestionAnswer
	Notes       *string
	AppliedAt   *time.Time
}

// written is a row as written, with its status before the write (Postgres
// 18's old.status): nil when the row was just inserted. One statement tells
// whether the status changed, so there is no read-then-write race.
type written struct {
	models.Application
	PrevStatus *models.ApplicationStatus `db:"prev_status"`
}

const returning = ` returning app.applications.*, old.status as prev_status`

// Record records an application, or updates the one already recorded for
// this job page. Without a status, a new row is applied and a draft becomes
// applied; other statuses stay. knownJobID is the directory job when the
// caller knows it (a prepared application); else it is found by the address.
func Record(ctx context.Context, userID uuid.UUID, in RecordInput, knownJobID *uuid.UUID) (Application, error) {
	if in.ResumeID != nil {
		if err := assertOwnResume(ctx, userID, *in.ResumeID); err != nil {
			return Application{}, err
		}
	}
	jobID := knownJobID
	if jobID == nil {
		found, err := joburl.FindJob(ctx, in.URL)
		if err != nil {
			return Application{}, err
		}
		jobID = found
	}
	pageKey, key := joburl.Key(in.URL), joburl.JobKey(jobID, in.URL)
	insertStatus := models.Applied
	if in.Status != nil {
		insertStatus = *in.Status
	}
	appliedAt := in.AppliedAt
	if appliedAt == nil && insertStatus == models.Applied {
		appliedAt = new(date.Now(ctx))
	}

	cols := []string{"user_id", "job_id", "url", "url_key", "job_key", "status", "source", "applied_at"}
	args := []any{userID, jobID, in.URL, pageKey, key, insertStatus, in.Source, appliedAt}
	given := givenColumns(in)
	var updates []string
	for _, g := range given {
		cols = append(cols, g.column)
		args = append(args, g.value)
		updates = append(updates, g.column+" = excluded."+g.column)
	}
	next := `case when app.applications.status = 'draft' then 'applied' else app.applications.status end`
	if in.Status != nil {
		next = "excluded.status"
	}
	updates = append(updates,
		"url = excluded.url", "url_key = excluded.url_key",
		"status = "+next,
		"status_changed_at = case when "+next+" is distinct from app.applications.status then now() else app.applications.status_changed_at end",
		"updated_at = now()",
	)
	if in.AppliedAt != nil {
		updates = append(updates, "applied_at = excluded.applied_at")
	} else {
		updates = append(updates, "applied_at = case when "+next+" = 'applied' then coalesce(app.applications.applied_at, now()) else app.applications.applied_at end")
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (Application, error) {
		// Recorded by its page before the job was in the directory: that row becomes the job's.
		if jobID != nil {
			if _, err := db.Exec(ctx, `
				update app.applications set job_key = ?, job_id = ?, updated_at = now()
				where user_id = ? and job_key = ?
				  and not exists (select 1 from app.applications a where a.user_id = ? and a.job_key = ?)`,
				key, jobID, userID, pageKey, userID, key); err != nil {
				return Application{}, err
			}
		}
		row, err := db.SelectOne[written](ctx, `
			insert into app.applications (`+strings.Join(cols, ", ")+`)
			values (`+placeholders(len(cols))+`)
			on conflict (user_id, job_key) do update set `+strings.Join(updates, ", ")+returning, args...)
		if err != nil {
			return Application{}, err
		}
		return noteChange(ctx, row)
	})
}

// List is a page of the person's applications, newest first.
func List(ctx context.Context, userID uuid.UUID, status *models.ApplicationStatus, pageCursor string, limit int) ([]Application, *string, error) {
	after, err := cursor.Decode(pageCursor)
	if err != nil {
		return nil, nil, err
	}
	query := `select * from app.applications where user_id = ?`
	args := []any{userID}
	if status != nil {
		query += ` and status = ?`
		args = append(args, *status)
	}
	if after != nil {
		query += ` and (created_at, id) < (?, ?)`
		args = append(args, after.At, after.ID)
	}
	query += ` order by created_at desc, id desc limit ?`
	args = append(args, limit+1)
	rows, err := db.Select[models.Application](ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	rows, next := cursor.Trim(rows, limit, func(r models.Application) cursor.Key { return cursor.Key{At: r.CreatedAt, ID: r.ID} })
	out := make([]Application, len(rows))
	for i, r := range rows {
		out[i] = from(r)
	}
	return out, next, nil
}

// Get is one of the person's applications with its history.
func Get(ctx context.Context, userID, id uuid.UUID) (Detail, error) {
	rows, err := db.Select[models.Application](ctx, `select * from app.applications where id = ? and user_id = ?`, id, userID)
	if err != nil {
		return Detail{}, err
	}
	if len(rows) == 0 {
		return Detail{}, notFound()
	}
	events, err := db.Select[Event](ctx, `
		select id, status, note, created_at as at from app.application_events
		where application_id = ? order by created_at, id`, id)
	if err != nil {
		return Detail{}, err
	}
	if events == nil {
		events = []Event{}
	}
	return Detail{Application: from(rows[0]), Events: events}, nil
}

// Change is an edit of an application. A field's Set says it was sent; a nil
// value then clears it.
type Change struct {
	Status      *models.ApplicationStatus
	Notes       Field[string]
	ResumeID    Field[uuid.UUID]
	CoverLetter Field[string]
}

// Field is a field an edit may send, or leave out.
type Field[T any] struct {
	Set   bool
	Value *T
}

// Update changes the application; a status change is stamped and recorded as
// an event, in one transaction.
func Update(ctx context.Context, userID, id uuid.UUID, c Change) (Application, error) {
	if c.ResumeID.Set && c.ResumeID.Value != nil {
		if err := assertOwnResume(ctx, userID, *c.ResumeID.Value); err != nil {
			return Application{}, err
		}
	}
	var sets []string
	var args []any
	if c.Notes.Set {
		sets, args = append(sets, "notes = ?"), append(args, c.Notes.Value)
	}
	if c.ResumeID.Set {
		sets, args = append(sets, "resume_id = ?"), append(args, c.ResumeID.Value)
	}
	if c.CoverLetter.Set {
		sets, args = append(sets, "cover_letter = ?"), append(args, c.CoverLetter.Value)
	}
	if c.Status != nil {
		s := string(*c.Status)
		sets = append(sets,
			"status = ?",
			"status_changed_at = case when ?::text is distinct from status then now() else status_changed_at end",
			"applied_at = case when ?::text = 'applied' then coalesce(applied_at, now()) else applied_at end",
		)
		args = append(args, s, s, s)
	}
	if len(sets) == 0 {
		detail, err := Get(ctx, userID, id)
		return detail.Application, err
	}
	sets = append(sets, "updated_at = now()")
	args = append(args, id, userID)
	return db.TransactionValue(ctx, func(ctx context.Context) (Application, error) {
		rows, err := db.Select[written](ctx, `update app.applications set `+strings.Join(sets, ", ")+` where id = ? and user_id = ?`+returning, args...)
		if err != nil {
			return Application{}, err
		}
		if len(rows) == 0 {
			return Application{}, notFound()
		}
		return noteChange(ctx, rows[0])
	})
}

// Delete deletes one of the person's applications.
func Delete(ctx context.Context, userID, id uuid.UUID) error {
	res, err := db.Exec(ctx, `delete from app.applications where id = ? and user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return notFound()
	}
	return nil
}

// noteChange records a status change as an event.
func noteChange(ctx context.Context, row written) (Application, error) {
	if row.PrevStatus == nil || *row.PrevStatus != row.Status {
		if _, err := db.Exec(ctx, `insert into app.application_events (application_id, status) values (?, ?)`, row.ID, row.Status); err != nil {
			return Application{}, err
		}
	}
	return from(row.Application), nil
}

type givenColumn struct {
	column string
	value  any
}

func givenColumns(in RecordInput) []givenColumn {
	var out []givenColumn
	add := func(column string, set bool, value any) {
		if set {
			out = append(out, givenColumn{column, value})
		}
	}
	add("title", in.Title != nil, in.Title)
	add("company", in.Company != nil, in.Company)
	add("ats", in.ATS != nil, in.ATS)
	add("resume_id", in.ResumeID != nil, in.ResumeID)
	add("cover_letter", in.CoverLetter != nil, in.CoverLetter)
	if in.Answers != nil {
		out = append(out, givenColumn{"answers", db.NewJSON(*in.Answers)})
	}
	add("notes", in.Notes != nil, in.Notes)
	return out
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// assertOwnResume: a CV named on an application must be one of the person's.
func assertOwnResume(ctx context.Context, userID, resumeID uuid.UUID) error {
	owned, err := OwnsResume(ctx, userID, resumeID)
	if err != nil {
		return err
	}
	if !owned {
		return api.Invalid("resumeId", "No such resume")
	}
	return nil
}

// OwnsResume reports whether the CV is one of the person's (it may have been
// deleted since a client last saw it).
func OwnsResume(ctx context.Context, userID, resumeID uuid.UUID) (bool, error) {
	return db.SelectOne[bool](ctx, `select exists (select 1 from app.resumes where id = ? and user_id = ?)`, resumeID, userID)
}

func notFound() error { return api.Fail(api.NotFound, "Application not found") }
