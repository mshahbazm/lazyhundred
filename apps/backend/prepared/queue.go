package prepared

import (
	"context"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/api"
	"app/apply"
	"app/directory"
	"app/forms"
	"app/joburl"
	"app/models"
	"app/profile"
)

// Refusal is why a job wasn't queued.
type Refusal string

const (
	RefusedNotFound       Refusal = "not_found"
	RefusedJobClosed      Refusal = "job_closed"
	RefusedAlreadyApplied Refusal = "already_applied"
	RefusedEmployerLimit  Refusal = "employer_limit"
	RefusedDailyLimit     Refusal = "daily_limit"
)

// QueueResult is one job's answer: queued (with its item), or refused (with why).
type QueueResult struct {
	JobID  uuid.UUID `json:"jobId"`
	OK     bool      `json:"ok"`
	Item   *Summary  `json:"item,omitzero"`
	Reason Refusal   `json:"reason,omitzero"`
}

func queued(jobID uuid.UUID, r models.PreparedApplication) QueueResult {
	item := summaryOf(r)
	return QueueResult{JobID: jobID, OK: true, Item: &item}
}

func refused(jobID uuid.UUID, why Refusal) QueueResult {
	return QueueResult{JobID: jobID, Reason: why}
}

// Queue queues jobs for the extension to apply to. A job not prepared yet is
// queued unread (its form is captured on the page); jobs with unanswered
// questions can be queued (the person fills those on the page). Refused, per
// job: not found, closed, already applied, too many at one employer lately,
// or today's limit.
func Queue(ctx context.Context, userID uuid.UUID, jobIDs []uuid.UUID) ([]QueueResult, error) {
	now := date.Now(ctx)
	ids := unique(jobIDs)
	if err := releaseStale(ctx, userID, now); err != nil {
		return nil, err
	}
	jobs, err := loadJobs(ctx, ids)
	if err != nil {
		return nil, err
	}

	// Counting and queueing under one per-person lock: two queue calls at once can't both pass the limits.
	return db.TransactionValue(ctx, func(ctx context.Context) ([]QueueResult, error) {
		if _, err := db.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended(?, 0))`, "apply_queue:"+userID.String()); err != nil {
			return nil, err
		}
		existing, err := db.Select[models.PreparedApplication](ctx,
			`select * from app.prepared_applications where user_id = ? and job_id in (?)`, userID, db.In(ids))
		if err != nil {
			return nil, err
		}
		rows := map[uuid.UUID]*models.PreparedApplication{}
		for i := range existing {
			rows[existing[i].JobID] = &existing[i]
		}
		applied, err := appliedTo(ctx, userID, ids, jobs)
		if err != nil {
			return nil, err
		}

		dayStart := now.UTC().Truncate(24 * time.Hour)
		windowStart := now.Add(-EmployerWindow)
		queuedToday, err := db.SelectOne[int](ctx,
			`select count(*) from app.prepared_applications where user_id = ? and queued_at >= ?`, userID, dayStart)
		if err != nil {
			return nil, err
		}
		perEmployer, err := employerCounts(ctx, userID, jobs, windowStart)
		if err != nil {
			return nil, err
		}

		results := make([]QueueResult, 0, len(ids))
		for _, jobID := range ids {
			j, found := jobs[jobID]
			row := rows[jobID]
			switch {
			case !found:
				results = append(results, refused(jobID, RefusedNotFound))
				continue
			case row != nil && (row.Status == apply.Ready || row.Status == apply.Applying):
				results = append(results, queued(jobID, *row))
				continue
			case (row != nil && row.Status == apply.Submitted) || applied(j):
				results = append(results, refused(jobID, RefusedAlreadyApplied))
				continue
			case j.Status != "open":
				results = append(results, refused(jobID, RefusedJobClosed))
				continue
			}
			// A row queued before (needs you, then queued again) already counts where it was counted.
			wasQueued := row != nil && row.QueuedAt != nil
			countedForEmployer := wasQueued && isIn(row.Status, paced) && !row.QueuedAt.Before(windowStart)
			countedToday := wasQueued && !row.QueuedAt.Before(dayStart)
			if j.EmployerID != nil && !countedForEmployer && perEmployer[*j.EmployerID] >= EmployerLimit {
				results = append(results, refused(jobID, RefusedEmployerLimit))
				continue
			}
			if !countedToday && queuedToday >= DailyLimit {
				results = append(results, refused(jobID, RefusedDailyLimit))
				continue
			}

			item, err := markReady(ctx, userID, j, row, now)
			if err != nil {
				return nil, err
			}
			if item == nil {
				current, err := findRow(ctx, userID, "job_id", jobID)
				if err != nil {
					return nil, err
				}
				switch {
				case current != nil && current.Status != apply.Submitted:
					results = append(results, queued(jobID, *current))
				case current != nil:
					results = append(results, refused(jobID, RefusedAlreadyApplied))
				default:
					results = append(results, refused(jobID, RefusedNotFound))
				}
				continue
			}
			if j.EmployerID != nil && !countedForEmployer {
				perEmployer[*j.EmployerID]++
			}
			if !countedToday {
				queuedToday++
			}
			results = append(results, queued(jobID, *item))
		}
		return results, nil
	})
}

// markReady puts the job's row in the queue, making it when the job was
// never prepared (without reading the form: that could take a while for 25
// jobs; the extension captures it on the page). Nil when it couldn't: sent,
// or started by the extension meanwhile.
func markReady(ctx context.Context, userID uuid.UUID, j job, row *models.PreparedApplication, now time.Time) (*models.PreparedApplication, error) {
	if row == nil {
		made, err := selectRow(ctx, `
			insert into app.prepared_applications (user_id, job_id, employer_id, url, ats, title, company, status, queued_at)
			values (?, ?, ?, ?, ?, ?, ?, 'ready', ?) on conflict do nothing returning *`,
			userID, j.ID, j.EmployerID, forms.ApplyPageURL(j.form()), j.Source, j.Title, j.Company, now)
		if err != nil || made != nil {
			return made, err
		}
		// A form read made the row meanwhile (that doesn't take this lock): queue that one.
		if row, err = findRow(ctx, userID, "job_id", j.ID); err != nil || row == nil {
			return nil, err
		}
	}
	return selectRow(ctx, `
		update app.prepared_applications
		set status = 'ready', reason = null, queued_at = ?, started_at = null, finished_at = null, updated_at = now()
		where id = ? and status not in ('submitted', 'applying') returning *`, now, row.ID)
}

// appliedTo tells the jobs already applied to: an application (not a draft)
// on the job, or one saved by page only (no job id) on one of its pages. A
// page row of another job doesn't count: two jobs can share a page.
func appliedTo(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, jobs map[uuid.UUID]job) (func(job) bool, error) {
	var keys []string
	for _, j := range jobs {
		for u := range j.pageURLs() {
			keys = append(keys, joburl.Key(u))
		}
	}
	query := `select job_id, url_key from app.applications where user_id = ? and status <> 'draft' and (job_id in (?)`
	args := []any{userID, db.In(ids)}
	if len(keys) > 0 {
		query += ` or (job_id is null and url_key in (?))`
		args = append(args, db.In(keys))
	}
	type appliedRow struct {
		JobID  *uuid.UUID `db:"job_id"`
		URLKey string     `db:"url_key"`
	}
	rows, err := db.Select[appliedRow](ctx, query+`)`, args...)
	if err != nil {
		return nil, err
	}
	byJob, byKey := map[uuid.UUID]bool{}, map[string]bool{}
	for _, r := range rows {
		// A row of another job that shares this page isn't this job.
		if r.JobID != nil {
			byJob[*r.JobID] = true
		} else {
			byKey[r.URLKey] = true
		}
	}
	return func(j job) bool {
		if byJob[j.ID] {
			return true
		}
		for u := range j.pageURLs() {
			if byKey[joburl.Key(u)] {
				return true
			}
		}
		return false
	}, nil
}

// employerCounts are applications queued lately at each of these jobs' employers.
func employerCounts(ctx context.Context, userID uuid.UUID, jobs map[uuid.UUID]job, since time.Time) (map[uuid.UUID]int, error) {
	counts := map[uuid.UUID]int{}
	var employers []uuid.UUID
	for _, j := range jobs {
		if j.EmployerID != nil && !slices.Contains(employers, *j.EmployerID) {
			employers = append(employers, *j.EmployerID)
		}
	}
	if len(employers) == 0 {
		return counts, nil
	}
	type count struct {
		EmployerID uuid.UUID `db:"employer_id"`
		N          int       `db:"n"`
	}
	rows, err := db.Select[count](ctx, `
		select employer_id, count(*) as n from app.prepared_applications
		where user_id = ? and employer_id in (?) and status in (?) and queued_at >= ?
		group by employer_id`, userID, db.In(employers), db.In(paced), since)
	for _, r := range rows {
		counts[r.EmployerID] = r.N
	}
	return counts, err
}

// List is the queue: unfinished items first, oldest queued first (never
// queued last), then finished ones newest first. Capped, so a long history
// of sent applications never pushes open items out.
func List(ctx context.Context, userID uuid.UUID, statuses []apply.Status) ([]Summary, error) {
	if err := releaseStale(ctx, userID, date.Now(ctx)); err != nil {
		return nil, err
	}
	isOpen := `status in ('` + strings.Join(statusNames(unfinished), `', '`) + `')`
	query := `select * from app.prepared_applications where user_id = ? and ` + directory.AccessibleRecordSQL
	args := []any{userID, directory.AccessLimit(ctx)}
	if len(statuses) > 0 {
		query += ` and status in (?)`
		args = append(args, db.In(statuses))
	}
	rows, err := db.Select[models.PreparedApplication](ctx, query+`
		order by case when `+isOpen+` then 0 else 1 end,
			case when `+isOpen+` then queued_at end asc nulls last,
			case when `+isOpen+` then created_at end asc,
			updated_at desc, id asc
		limit ?`, append(args, listMax)...)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = summaryOf(r)
	}
	return out, nil
}

// GetPlan is everything the extension needs to fill one application.
func GetPlan(ctx context.Context, userID, id uuid.UUID) (Plan, error) {
	if err := releaseStale(ctx, userID, date.Now(ctx)); err != nil {
		return Plan{}, err
	}
	row, err := ownRow(ctx, userID, id)
	if err != nil {
		return Plan{}, err
	}
	resumes, err := loadResumes(ctx, userID)
	if err != nil {
		return Plan{}, err
	}
	return refreshedPlan(ctx, row, resumes)
}

// A form may have been prepared before the person completed their profile.
// Refresh direct fields for the live form only. Keep any explicit answer
// and leave the submitted application history unchanged.
func refreshedPlan(ctx context.Context, row models.PreparedApplication, resumes []resume) (Plan, error) {
	if (!isIn(row.Status, editable) && row.Status != apply.Applying) || !slices.ContainsFunc(row.Questions.V, apply.IsDirect) {
		return planOf(row, resumes), nil
	}
	p, err := profile.ForFilling(ctx, row.UserID)
	if err != nil {
		return Plan{}, err
	}
	answers := slices.Clone(row.Answers.V)
	for _, q := range row.Questions.V {
		if !apply.IsDirect(q) {
			continue
		}
		idx := slices.IndexFunc(answers, func(a apply.Answer) bool { return a.QuestionID == q.ID })
		if idx >= 0 {
			if answers[idx].Source != apply.ByProfile && answers[idx].Source != apply.ByAI {
				continue
			}
			answers = slices.Delete(answers, idx, idx+1)
		}
		if value, _ := apply.DirectValue(q, p); value != "" {
			answers = append(answers, apply.Answer{QuestionID: q.ID, Value: apply.TextValue(value), Source: apply.ByProfile})
		}
	}
	row.Answers.V = answers
	row.Gaps = int16(apply.CountGaps(row.Questions.V, answers, len(resumes) > 0, row.CoverLetter))
	return planOf(row, resumes), nil
}

// Start: the extension opened the page, so the item is being applied to now.
// Starting one already applying is allowed on purpose: that is the same
// batch picking up again. Two browsers could both start it; the submission
// itself is claimed once (RecordOutcome).
func Start(ctx context.Context, userID, id uuid.UUID) (Plan, error) {
	now := date.Now(ctx)
	if err := releaseStale(ctx, userID, now); err != nil {
		return Plan{}, err
	}
	row, err := selectRow(ctx, `
		update app.prepared_applications set status = 'applying', started_at = ?, reason = null, updated_at = now()
		where id = ? and user_id = ? and status in ('ready', 'needs_you', 'applying') and `+directory.AccessibleRecordSQL+` returning *`, now, id, userID, directory.AccessLimit(ctx))
	if err != nil {
		return Plan{}, err
	}
	if row == nil {
		current, err := ownRow(ctx, userID, id)
		if err != nil {
			return Plan{}, err
		}
		return Plan{}, api.Invalid("id", "This application is "+strings.ReplaceAll(string(current.Status), "_", " ")+", not ready to apply")
	}
	resumes, err := loadResumes(ctx, userID)
	if err != nil {
		return Plan{}, err
	}
	return refreshedPlan(ctx, *row, resumes)
}

// Capture takes the fields the extension found on the page (the form
// couldn't be read ahead of time, or changed) and prefills them again; our
// AI is then asked for what that left blank (answering.go).
func Capture(ctx context.Context, userID, id uuid.UUID, found []apply.Question) (Plan, error) {
	now := date.Now(ctx)
	first, err := ownRow(ctx, userID, id)
	if err != nil {
		return Plan{}, err
	}
	// Built again here, so role and demographic follow our rules; the page's own demographic flag can only add.
	questions := make([]apply.Question, 0, len(found))
	for _, q := range found {
		in := apply.QuestionInput{ID: q.ID, Label: q.Label, Type: q.Type, Required: q.Required, Options: q.Options, Demographic: q.Demographic}
		if q.Description != nil {
			in.Description = *q.Description
		}
		if q.MaxLength != nil {
			in.MaxLength = *q.MaxLength
		}
		questions = append(questions, apply.NewQuestion(in))
	}
	jobs, err := loadJobs(ctx, []uuid.UUID{first.JobID})
	if err != nil {
		return Plan{}, err
	}
	known, err := loadFacts(ctx, userID)
	if err != nil {
		return Plan{}, err
	}
	urls := map[string]bool{first.URL: true}
	if j, ok := jobs[first.JobID]; ok {
		urls = j.pageURLs()
	}
	// Locked from read to write, so answers saved meanwhile are merged, not lost.
	saved, err := db.TransactionValue(ctx, func(ctx context.Context) (models.PreparedApplication, error) {
		row, err := lockRow(ctx, userID, "id", id)
		if err != nil {
			return models.PreparedApplication{}, err
		}
		if row == nil {
			return models.PreparedApplication{}, notInQueue()
		}
		if !isIn(row.Status, capturable) {
			return models.PreparedApplication{}, notEditable(row.Status)
		}
		letter := prefillLetter(ctx, row, questions, known)
		answers, gaps := apply.Prefill(questions, row.Answers.V, known.forJob(urls), letter)
		return updateRow(ctx, row.ID, `questions = ?, form_source = 'page', form_read_at = ?, answers = ?, gaps = ?, cover_letter = ?, updated_at = now()`,
			db.NewJSON(questions), now, db.NewJSON(answers), gaps, letter)
	})
	if err != nil {
		return Plan{}, err
	}
	askAILater(ctx, saved)
	return planOf(saved, known.resumes), nil
}

// Remove takes an application out of the queue. One already sent stays (it
// is in the person's applications); one being applied to right now stays too.
func Remove(ctx context.Context, userID, id uuid.UUID) error {
	res, err := db.Exec(ctx, `
		delete from app.prepared_applications
		where id = ? and user_id = ? and status not in ('submitted', 'applying')`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	current, err := ownRow(ctx, userID, id) // not found when it isn't theirs
	if err != nil {
		return err
	}
	if current.Status == apply.Applying {
		return api.Invalid("id", "It is open in the extension right now: skip it there first")
	}
	return api.Invalid("id", "Already sent: it stays in your applications")
}

func unique(ids []uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func statusNames(set []apply.Status) []string {
	out := make([]string, len(set))
	for i, s := range set {
		out[i] = string(s)
	}
	return out
}

// Detail is one application with the CVs to choose from: the dashboard's
// side panel, where the person checks and changes what was prepared.
func Detail(ctx context.Context, userID, id uuid.UUID) (Form, error) {
	if err := releaseStale(ctx, userID, date.Now(ctx)); err != nil {
		return Form{}, err
	}
	row, err := ownRow(ctx, userID, id)
	if err != nil {
		return Form{}, err
	}
	resumes, err := loadResumes(ctx, userID)
	if err != nil {
		return Form{}, err
	}
	return formOf(row, resumes), nil
}
