package resumes

// Building CVs: the backend owns a generated CV's content and stores it; the
// client that opens it draws the PDF from that content with the shared
// templates (@lazyhundred/cv) and uploads it (Replace). Until then the CV is
// content without a file: hasFile false, status null. Every client renders
// such a CV the first time it opens or applies with it, whoever made it (the
// dashboard, the extension, or the person's AI app through the MCP).

import (
	"context"
	"encoding/json"
	"strings"
	"uuid"

	"go.laravel.com/db"

	"app/ai"
	"app/api"
	"app/models"
	"app/profile"
)

// Content is a generated CV's content as stored (`content`): what the CV
// shows, every entry pointing back to the profile by id, plus the gaps a
// tailoring found (the job asks, the profile doesn't show), which are for the
// person's eyes and never printed.
type Content struct {
	ai.TailoredResume
	Gaps []string `json:"gaps,omitempty"`
}

// MasterContent is the master CV: the whole profile, nothing chosen or
// rewritten (masterContent in @lazyhundred/cv draws previews the same way).
func MasterContent(p ai.Profile) Content {
	c := ai.TailoredResume{
		Label:        "Master CV",
		Headline:     p.Headline,
		Summary:      p.Summary,
		Highlights:   p.Highlights,
		Skills:       make([]string, 0, len(p.Skills)),
		Work:         make([]ai.TailoredWork, 0, len(p.Work)),
		EducationIDs: make([]string, 0, len(p.Education)),
	}
	for _, s := range p.Skills {
		c.Skills = append(c.Skills, s.Name)
	}
	for _, w := range p.Work {
		c.Work = append(c.Work, ai.TailoredWork{SourceID: w.ID, Bullets: w.Highlights})
	}
	for _, e := range p.Education {
		c.EducationIDs = append(c.EducationIDs, e.ID)
	}
	return Content{TailoredResume: c}
}

// savedProfile is the person's saved profile; NOT_FOUND before the first save.
func savedProfile(ctx context.Context, userID uuid.UUID) (ai.Profile, error) {
	saved, err := profile.Get(ctx, userID)
	if err != nil {
		return ai.Profile{}, err
	}
	return ai.DecodeProfile(saved.Data)
}

// BuildMaster stores a new CV with the saved profile's master content in the
// given template, without a file yet (the client draws and uploads it).
// from, when set, is the person's uploaded CV it rebuilds ("Edit in a
// design"); NOT_FOUND if they have no such upload.
func BuildMaster(ctx context.Context, userID uuid.UUID, templateID, label string, from *uuid.UUID) (Detail, error) {
	if from != nil {
		upload, err := find(ctx, userID, *from, false)
		if err != nil {
			return Detail{}, err
		}
		if upload.Source != "uploaded" {
			return Detail{}, api.Fail(api.NotFound, "No such CV")
		}
	}
	p, err := savedProfile(ctx, userID)
	if err != nil {
		return Detail{}, err
	}
	return insertGenerated(ctx, generated{
		UserID: userID, Label: label, TemplateID: templateID, Content: ptr(MasterContent(p)),
		Tags: nonBlankTags("master", p.Headline), RebuiltFrom: from,
	})
}

// generated is a generated CV's row before it has a file.
type generated struct {
	UserID      uuid.UUID
	Label       string
	TemplateID  string
	Content     *Content
	JobID       *uuid.UUID
	Tags        []string
	Status      *string
	RebuiltFrom *uuid.UUID
}

// insertGenerated adds the row, without a file and so not the default: its
// first PDF makes it the default when the person has none (Replace).
func insertGenerated(ctx context.Context, g generated) (Detail, error) {
	var content *string
	if g.Content != nil {
		b, err := json.Marshal(g.Content)
		if err != nil {
			return Detail{}, err
		}
		content = ptr(string(b))
	}
	if g.Tags == nil {
		g.Tags = []string{}
	}
	rows, err := db.Select[models.Resume](ctx, `
		insert into app.resumes (user_id, label, source, content, job_id, template_id, tags, status, rebuilt_from)
		values (?, ?, 'generated', ?::jsonb, ?, ?, ?, ?, ?)
		returning *`,
		g.UserID, g.Label, content, g.JobID, g.TemplateID, pgStrings(g.Tags), g.Status, g.RebuiltFrom)
	if err != nil {
		return Detail{}, err
	}
	return detail(rows[0]), nil
}

// nonBlankTags are the tags given, trimmed and clipped to a tag's 40
// characters, the empty ones and repeats left out.
func nonBlankTags(tags ...string) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if r := []rune(t); len(r) > 40 {
			t = strings.TrimSpace(string(r[:40]))
		}
		if t != "" && !hasFold(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// Contents are the person's generated CVs' content by CV id: the dashboard
// draws, re-designs and edits them.
func Contents(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]json.RawMessage, error) {
	type row struct {
		ID      uuid.UUID `db:"id"`
		Content string    `db:"content"`
	}
	rows, err := db.Select[row](ctx, `select id, content::text as content from app.resumes
		where user_id = ? and source = 'generated' and content is not null`, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]json.RawMessage, len(rows))
	for _, r := range rows {
		out[r.ID] = json.RawMessage(r.Content)
	}
	return out, nil
}
