package resumes

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/ai/generate"
	"app/ai/tasks"
	"app/api"
	"app/pg"
	"app/profile"
	"app/services"
)

// Reading is the queued job that reads an uploaded CV into the profile: the
// one reader of CVs (no client reads them).
type Reading struct {
	ResumeID uuid.UUID `json:"resumeId"`
	UserID   uuid.UUID `json:"userId"`
}

// readingTimeout covers ReadResume's one model call and its repair (the
// client's request timeout is 2 minutes a call), past the queue's default minute.
const readingTimeout = 5 * time.Minute

func (Reading) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: readingTimeout}
}

func (j Reading) Handle(ctx context.Context) error {
	err := Read(ctx, j.UserID, j.ResumeID)
	if err == nil {
		return nil
	}
	if coded, ok := errors.AsType[*api.Error](err); ok && coded.Code == api.NotFound {
		// The CV (or the account) was deleted before we got to it.
		return nil
	}
	if markErr := markFailed(ctx, "update app.resumes set status = ?, updated_at = now() where id = ? and user_id = ?", StatusFailed, j.ResumeID, j.UserID); markErr != nil {
		return errors.Join(err, markErr)
	}
	if errors.Is(err, generate.ErrFailed) || errors.Is(err, tasks.ErrInvalid) || errors.Is(err, generate.ErrUnavailable) {
		// The person sees "couldn't read it"; nothing for us to retry.
		slog.InfoContext(ctx, "CV not read", "resume", j.ResumeID, "error", err)
		return nil
	}
	return err
}

// Read reads the CV's text with our AI and adds what it says to the
// profile: additions only, never replacing what the person has (skills,
// jobs, schools, languages, certificates, links not there yet; a headline or
// summary only into an empty one). The CV's tags are set from it while it
// has none.
func Read(ctx context.Context, userID, id uuid.UUID) error {
	ai, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		return err
	}
	text, err := textOf(ctx, userID, id)
	if err != nil {
		return err
	}
	reading, err := tasks.ReadResume(ctx, ai, generate.ForUser(userID.String(), map[string]any{"resumeId": id.String()}), text)
	if err != nil {
		return err
	}

	// The profile may change while we read: retry the merge on a newer version.
	var added Added
	for range 3 {
		saved, err := profile.Find(ctx, userID)
		if err != nil {
			return err
		}
		doc := map[string]any{}
		var version *int
		if saved != nil {
			if err := json.Unmarshal(saved.Data, &doc); err != nil || doc == nil {
				return errors.New("stored profile is not a JSON object")
			}
			version = &saved.Version
		}
		added = addReading(doc, reading)
		data, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		_, err = profile.Save(ctx, userID, data, version)
		if coded, ok := errors.AsType[*api.Error](err); ok && coded.Code == api.VersionConflict {
			continue
		}
		if err != nil {
			return err
		}
		summary, err := json.Marshal(added)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, `update app.resumes set status = ?, tags = case when cardinality(tags) = 0 then ?::text[] else tags end,
			added = ?::jsonb, added_seen = false, updated_at = now() where id = ? and user_id = ?`, StatusDone, pgStrings(tagsOf(reading)), string(summary), id, userID)
		return err
	}
	return errors.New("the profile kept changing while the CV was read")
}

// textOf is the CV's text. A CV stored before we took the text on upload
// has none yet: it is taken from the file now and kept.
func textOf(ctx context.Context, userID, id uuid.UUID) (string, error) {
	row, err := find(ctx, userID, id, false)
	if err != nil {
		return "", err
	}
	if row.Text != nil && strings.TrimSpace(*row.Text) != "" {
		return *row.Text, nil
	}
	if row.FileKey == nil {
		return "", errors.Join(tasks.ErrInvalid, errors.New("the CV has no text"))
	}
	pdf, err := storage.Get(ctx, *row.FileKey)
	if err != nil {
		return "", unavailable(err)
	}
	text := readableText(pdf)
	if text == "" {
		return "", errors.Join(tasks.ErrInvalid, errors.New("the CV has no text"))
	}
	_, err = db.Exec(ctx, "update app.resumes set text = ?, text_redacted = ?, updated_at = now() where id = ? and user_id = ?",
		text, RedactContacts(text), id, userID)
	return text, err
}

// RetryReading queues the reading of an uploaded CV whose reading failed
// again. Any other CV is left as it is.
func RetryReading(ctx context.Context, userID, id uuid.UUID) error {
	if services.From(ctx).AI == nil {
		return api.Fail(api.AIUnavailable, "AI is not available right now")
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := find(ctx, userID, id, true)
		if err != nil {
			return err
		}
		if row.Source != "uploaded" || row.Status == nil || *row.Status != StatusFailed {
			return nil
		}
		if _, err := db.Exec(ctx, "update app.resumes set status = ?, updated_at = now() where id = ? and user_id = ?", StatusLearning, id, userID); err != nil {
			return err
		}
		// Pushed once the transaction commits.
		_, err = queue.Dispatch(ctx, Reading{ResumeID: id, UserID: userID})
		return err
	})
}

// MarkAddedSeen records that the person has looked at what a reading added.
func MarkAddedSeen(ctx context.Context, userID, id uuid.UUID) error {
	if _, err := find(ctx, userID, id, false); err != nil {
		return err
	}
	_, err := db.Exec(ctx, "update app.resumes set added_seen = true where id = ? and user_id = ?", id, userID)
	return err
}

// readingLost is how long a CV may stay "learning" before we take its
// reading for lost (a worker stopped mid-job) and queue it again.
const readingLost = "30 minutes"

// waitingPerPass caps the readings one pass queues, so a backlog (the day a
// key is added) is spread over a few minutes.
const waitingPerPass = 50

// ReadWaiting queues a reading for the uploaded CVs that wait on us: those
// stored while this server had no AI, and any whose reading was lost. The
// scheduler runs it every minute; without AI it does nothing.
func ReadWaiting(ctx context.Context) (int, error) {
	if services.From(ctx).AI == nil {
		return 0, nil
	}
	type waiting struct {
		ID     uuid.UUID `db:"id"`
		UserID uuid.UUID `db:"user_id"`
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (int, error) {
		rows, err := db.Select[waiting](ctx, `
			update app.resumes set status = ?, updated_at = now()
			where id in (
				select id from app.resumes
				where source = 'uploaded' and (status = ? or (status = ? and updated_at < now() - ?::interval))
				order by created_at limit ? for update skip locked)
			returning id, user_id`,
			StatusLearning, StatusPending, StatusLearning, readingLost, waitingPerPass)
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			// Pushed once the transaction commits.
			if _, err := queue.Dispatch(ctx, Reading{ResumeID: r.ID, UserID: r.UserID}); err != nil {
				return 0, err
			}
		}
		return len(rows), nil
	})
}

// addReading lays the CV's facts over the profile document, additions only.
// The document is a map so fields we don't know stay as they are.
func addReading(doc map[string]any, r tasks.ResumeReading) Added {
	var added Added
	added.Headline = fillEmpty(doc, "headline", r.Headline)
	added.Summary = fillEmpty(doc, "summary", r.Summary)

	industries := strs(doc["industries"])
	for _, i := range r.Industries {
		if i = strings.TrimSpace(i); i != "" && !hasFold(industries, i) {
			industries = append(industries, i)
			added.Industries = append(added.Industries, i)
		}
	}
	doc["industries"] = industries

	skills := list(doc["skills"])
	have := names(skills, "name")
	for _, s := range r.Skills {
		if s = strings.TrimSpace(s); s != "" && !hasFold(have, s) {
			skills = append(skills, map[string]any{"name": s})
			have = append(have, s)
			added.Skills = append(added.Skills, s)
		}
	}
	doc["skills"] = skills

	// Work: a known company gets the CV's new bullets; an unknown one is a new job.
	work := list(doc["work"])
	for _, w := range r.Work {
		company, title := strings.TrimSpace(w.Company), strings.TrimSpace(w.Title)
		if company == "" && title == "" {
			continue
		}
		bullets := nonEmpty(w.Highlights)
		if known := byField(work, "company", company); company != "" && known != nil {
			current := strs(known["highlights"])
			for _, b := range bullets {
				if !hasFold(current, b) {
					current = append(current, b)
					added.Bullets++
				}
			}
			known["highlights"] = current
			// What this CV says that the job lacks: empty fields filled, skills added, nothing replaced.
			for _, filled := range []bool{
				fillEmpty(known, "title", title),
				fillEmpty(known, "location", w.Location),
				fillEmptyInt(known, "startMonth", w.StartMonth),
				fillEmptyInt(known, "startYear", w.StartYear),
			} {
				if filled {
					added.Details++
				}
			}
			if known["isCurrent"] != true && !w.IsCurrent {
				if fillEmptyInt(known, "endMonth", w.EndMonth) {
					added.Details++
				}
				if fillEmptyInt(known, "endYear", w.EndYear) {
					added.Details++
				}
			}
			haveSkills := strs(known["skills"])
			for _, sk := range nonEmpty(w.Skills) {
				if !hasFold(haveSkills, sk) {
					haveSkills = append(haveSkills, sk)
					added.Details++
				}
			}
			known["skills"] = haveSkills
			continue
		}
		entry := map[string]any{
			"id": newID(), "company": company, "title": title, "isCurrent": w.IsCurrent,
			"skills": nonEmpty(w.Skills), "highlights": bullets,
		}
		setText(entry, "location", w.Location)
		setInt(entry, "startMonth", w.StartMonth)
		setInt(entry, "startYear", w.StartYear)
		if !w.IsCurrent {
			setInt(entry, "endMonth", w.EndMonth)
			setInt(entry, "endYear", w.EndYear)
		}
		work = append(work, entry)
		added.Jobs = append(added.Jobs, jobName(title, company))
		added.Bullets += len(bullets)
	}
	doc["work"] = work

	// Education: a school and degree together say it's the same one.
	education := list(doc["education"])
	for _, e := range r.Education {
		school, degree := strings.TrimSpace(e.School), strings.TrimSpace(e.Degree)
		if school == "" && degree == "" {
			continue
		}
		known := false
		for _, item := range education {
			if m, ok := item.(map[string]any); ok && strings.EqualFold(str(m["school"]), school) && strings.EqualFold(str(m["degree"]), degree) {
				known = true
			}
		}
		if known {
			continue
		}
		entry := map[string]any{"id": newID(), "school": school, "degree": degree}
		setText(entry, "fieldOfStudy", e.FieldOfStudy)
		setInt(entry, "startYear", e.StartYear)
		setInt(entry, "endYear", e.EndYear)
		education = append(education, entry)
		added.Education = append(added.Education, jobName(degree, school))
	}
	doc["education"] = education

	languages := list(doc["languages"])
	haveLangs := names(languages, "name")
	for _, l := range r.Languages {
		if name := strings.TrimSpace(l.Name); name != "" && !hasFold(haveLangs, name) {
			languages = append(languages, map[string]any{"langCode": strings.ToLower(strings.TrimSpace(l.LangCode)), "name": name, "proficiency": l.Proficiency})
			haveLangs = append(haveLangs, name)
			added.Languages = append(added.Languages, name)
		}
	}
	doc["languages"] = languages

	certs := list(doc["certifications"])
	haveCerts := names(certs, "name")
	for _, c := range r.Certifications {
		if name := strings.TrimSpace(c.Name); name != "" && !hasFold(haveCerts, name) {
			entry := map[string]any{"name": name}
			setText(entry, "issuingOrganization", c.IssuingOrganization)
			setInt(entry, "year", c.Year)
			certs = append(certs, entry)
			haveCerts = append(haveCerts, name)
			added.Certifications = append(added.Certifications, name)
		}
	}
	doc["certifications"] = certs

	links, _ := doc["links"].(map[string]any)
	if links == nil {
		links = map[string]any{}
	}
	for _, l := range []struct{ key, name, value string }{
		{"website", "Website", r.Links.Website}, {"github", "GitHub", r.Links.GitHub}, {"linkedin", "LinkedIn", r.Links.LinkedIn},
		{"portfolio", "Portfolio", r.Links.Portfolio}, {"other", "Link", r.Links.Other},
	} {
		if fillEmpty(links, l.key, l.value) {
			added.Links = append(added.Links, l.name)
		}
	}
	doc["links"] = links
	return added
}

// Added is what one reading put into the profile, to show the person how the CV helped: names, not
// values, so it holds nothing the profile doesn't. Details counts the blanks of a job already there it
// filled (title, place, dates, skills).
type Added struct {
	Headline       bool     `json:"headline"`
	Summary        bool     `json:"summary"`
	Industries     []string `json:"industries"`
	Skills         []string `json:"skills"`
	Jobs           []string `json:"jobs"`
	Bullets        int      `json:"bullets"`
	Details        int      `json:"details"`
	Education      []string `json:"education"`
	Languages      []string `json:"languages"`
	Certifications []string `json:"certifications"`
	Links          []string `json:"links"`
}

// jobName is "Title at Company", or whichever of the two there is.
func jobName(what, where string) string {
	what, where = strings.TrimSpace(what), strings.TrimSpace(where)
	if what != "" && where != "" {
		return what + " at " + where
	}
	return what + where
}

// tagsOf are a CV's labels: its headline and industries, short, lower case,
// at most 4.
func tagsOf(r tasks.ResumeReading) []string {
	var tags []string
	for _, raw := range append([]string{r.Headline}, r.Industries...) {
		t := strings.ToLower(strings.TrimSpace(raw))
		if t == "" || len(t) > 30 || hasFold(tags, t) {
			continue
		}
		if tags = append(tags, t); len(tags) == 4 {
			break
		}
	}
	return tags
}

func fillEmpty(m map[string]any, key, value string) bool {
	if value = strings.TrimSpace(value); value != "" && str(m[key]) == "" {
		m[key] = value
		return true
	}
	return false
}

func setText(m map[string]any, key, value string) {
	if value = strings.TrimSpace(value); value != "" {
		m[key] = value
	}
}

func fillEmptyInt(m map[string]any, key string, value *int) bool {
	if _, has := m[key]; has || value == nil || *value <= 0 {
		return false
	}
	m[key] = *value
	return true
}

func setInt(m map[string]any, key string, value *int) {
	if value != nil && *value > 0 {
		m[key] = *value
	}
}

func list(v any) []any {
	l, _ := v.([]any)
	if l == nil {
		return []any{}
	}
	return l
}

func strs(v any) []string {
	var out []string
	for _, item := range list(v) {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func names(items []any, key string) []string {
	var out []string
	for _, item := range items {
		switch v := item.(type) {
		case map[string]any:
			out = append(out, str(v[key]))
		case string:
			out = append(out, v)
		}
	}
	return out
}

func byField(items []any, key, value string) map[string]any {
	for _, item := range items {
		if m, ok := item.(map[string]any); ok && strings.EqualFold(str(m[key]), value) {
			return m
		}
	}
	return nil
}

func hasFold(list []string, v string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(v)) {
			return true
		}
	}
	return false
}

func nonEmpty(values []string) []string {
	out := []string{}
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && !hasFold(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// newID is a profile entry id like the extension's uid(): short and random.
func newID() string {
	return strings.ToLower(rand.Text()[:10])
}

func pgStrings(s []string) pg.Strings {
	if s == nil {
		return pg.Strings{}
	}
	return pg.Strings(s)
}

// markFailed writes a job's failure even when its time ran out: the job's
// context is cancelled by then, and a CV left `learning` or `writing` would
// wait 30 minutes for the scheduler.
func markFailed(ctx context.Context, query string, args ...any) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_, err := db.Exec(ctx, query, args...)
	return err
}
