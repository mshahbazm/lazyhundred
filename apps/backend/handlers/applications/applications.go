// Package applications is the application tracker over /v1/applications.
package applications

import (
	"slices"
	"strconv"
	"time"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/tracker"
)

// Index is a page of the person's applications, newest first:
// ?cursor&limit (1-100, 25)&status. A bad filter is refused, not ignored.
func Index(r *web.Request) *web.Response {
	q := r.URL.Query()
	var refused validation.Errors
	limit := 25
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			refused.Add("limit", "A number from 1 to 100")
		}
		limit = n
	}
	var status *models.ApplicationStatus
	if v := q.Get("status"); v != "" {
		s := models.ApplicationStatus(v)
		if !slices.Contains(tracker.Statuses, s) {
			refused.Add("status", "Unknown status")
		}
		status = &s
	}
	if len(q.Get("cursor")) > 200 {
		refused.Add("cursor", "Not a cursor from this list")
	}
	if len(refused) > 0 {
		return web.InvalidErrors(refused)
	}
	items, next, err := tracker.List(r, models.CurrentUser(r).ID, status, q.Get("cursor"), limit)
	if err != nil {
		return web.Fail(err)
	}
	return api.Page(items, next)
}

// NewApplication is an application to record. The same job again (found by
// address, or the same page) updates the one row: fields sent overwrite,
// fields left out stay.
type NewApplication struct {
	URL         string                    `json:"url"`
	Title       *string                   `json:"title"`
	Company     *string                   `json:"company"`
	ATS         *string                   `json:"ats"`
	Status      *models.ApplicationStatus `json:"status"`
	Source      string                    `json:"source"`
	ResumeID    *uuid.UUID                `json:"resumeId"`
	CoverLetter *string                   `json:"coverLetter"`
	Answers     *[]Answer                 `json:"answers"`
	Notes       *string                   `json:"notes"`
	AppliedAt   *time.Time                `json:"appliedAt"`
}

// Answer is one question and what was answered.
type Answer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

func (a *Answer) Rules() validation.Rules {
	return validation.For(a, rule.Field(&a.Question, rule.Max(2000)), rule.Field(&a.Answer, rule.Max(20_000)))
}

func (f *NewApplication) Rules() validation.Rules {
	return validation.For(f,
		// A web page only: a javascript: or data: address would run when someone opens it.
		rule.Field(&f.URL, rule.Required, rule.URL, rule.Max(2000)),
		rule.Field(&f.Title, rule.Max(500)),
		rule.Field(&f.Company, rule.Max(500)),
		rule.Field(&f.ATS, rule.Max(50)),
		rule.Field(&f.Status, rule.In(tracker.Statuses...)),
		rule.Field(&f.Source, rule.Required, rule.In(tracker.Sources...)),
		rule.Field(&f.CoverLetter, rule.Max(20_000)),
		rule.Field(&f.Answers, rule.Max(200)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

// Store records an application, or updates the one already recorded for the job.
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[NewApplication]()
	if err != nil {
		return web.Fail(err)
	}
	in := tracker.RecordInput{
		URL: f.URL, Title: f.Title, Company: f.Company, ATS: f.ATS, Status: f.Status, Source: f.Source,
		ResumeID: f.ResumeID, CoverLetter: f.CoverLetter, Notes: f.Notes, AppliedAt: f.AppliedAt,
	}
	if f.Answers != nil {
		answers := make([]models.QuestionAnswer, len(*f.Answers))
		for i, a := range *f.Answers {
			answers[i] = models.QuestionAnswer{Question: a.Question, Answer: a.Answer}
		}
		in.Answers = &answers
	}
	app, err := tracker.Record(r, models.CurrentUser(r).ID, in, nil)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(app)
}

// Show is one application with its history.
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	detail, err := tracker.Get(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(detail)
}

// Edit changes an application; null clears a field.
type Edit struct {
	Status      *models.ApplicationStatus     `json:"status"`
	Notes       validation.Sometimes[*string] `json:"notes"`
	ResumeID    validation.Sometimes[*string] `json:"resumeId"`
	CoverLetter validation.Sometimes[*string] `json:"coverLetter"`
}

func (f *Edit) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.In(tracker.Statuses...)),
		rule.Field(&f.Notes, rule.Max(20_000)),
		rule.Field(&f.ResumeID, rule.UUID),
		rule.Field(&f.CoverLetter, rule.Max(20_000)),
	)
}

// Update changes the application; a status change is recorded as an event.
func Update(r *web.Request) *web.Response {
	f, err := r.Validate[Edit]()
	if err != nil {
		return web.Fail(err)
	}
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	app, err := tracker.Update(r, models.CurrentUser(r).ID, id, ChangeOf(f))
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(app)
}

// ChangeOf turns a validated edit into the tracker's change.
func ChangeOf(f Edit) tracker.Change {
	c := tracker.Change{Status: f.Status}
	if v, ok := f.Notes.Get(); ok {
		c.Notes = tracker.Field[string]{Set: true, Value: v}
	}
	if v, ok := f.CoverLetter.Get(); ok {
		c.CoverLetter = tracker.Field[string]{Set: true, Value: v}
	}
	if v, ok := f.ResumeID.Get(); ok {
		c.ResumeID = tracker.Field[uuid.UUID]{Set: true}
		if v != nil {
			id, _ := uuid.Parse(*v)
			c.ResumeID.Value = &id
		}
	}
	return c
}

// Destroy deletes an application.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := tracker.Delete(r, models.CurrentUser(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}
