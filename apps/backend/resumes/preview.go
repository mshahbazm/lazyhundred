package resumes

import (
	"context"
	"encoding/json"
	"uuid"

	"app/ai"
)

type PreviewContent struct {
	Headline   string         `json:"headline"`
	Summary    string         `json:"summary"`
	Highlights []string       `json:"highlights"`
	Skills     []string       `json:"skills"`
	Work       []PreviewWork  `json:"work"`
	Education  []ai.Education `json:"education"`
}

type PreviewWork struct {
	Title     string   `json:"title"`
	Company   string   `json:"company"`
	StartYear int      `json:"startYear,omitzero"`
	EndYear   int      `json:"endYear,omitzero"`
	Current   bool     `json:"current"`
	Bullets   []string `json:"bullets"`
}

type CVPreview struct {
	HasFile   bool            `json:"hasFile"`
	ID        uuid.UUID       `json:"id"`
	Label     string          `json:"label"`
	Status    *string         `json:"status"`
	Text      string          `json:"text,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
	Content   *PreviewContent `json:"content,omitempty"`
}

// Preview works before a generated CV has a file. Resolve only its selected
// rows, in CV order. Never trigger extraction for a stored-only upload.
func Preview(ctx context.Context, userID, id uuid.UUID) (CVPreview, error) {
	cv, err := Get(ctx, userID, id)
	if err != nil {
		return CVPreview{}, err
	}
	out := CVPreview{ID: id, Label: cv.Label, Status: cv.Status, HasFile: cv.HasFile}
	if cv.Source != "generated" || cv.Content == nil {
		if cv.TextRedacted != nil {
			out.Text = *cv.TextRedacted
			if text := []rune(out.Text); len(text) > 24000 {
				out.Text, out.Truncated = string(text[:24000]), true
			}
		}
		return out, nil
	}
	raw, err := json.Marshal(cv.Content)
	if err != nil {
		return out, err
	}
	var c ai.TailoredResume
	if err := json.Unmarshal(raw, &c); err != nil {
		return out, err
	}
	p, err := savedProfile(ctx, userID)
	if err != nil {
		return out, err
	}
	view := &PreviewContent{Headline: c.Headline, Summary: c.Summary, Highlights: c.Highlights, Skills: c.Skills, Work: []PreviewWork{}, Education: []ai.Education{}}
	work := map[string]ai.Work{}
	for _, w := range p.Work {
		work[w.ID] = w
	}
	for _, row := range c.Work {
		if w, ok := work[row.SourceID]; ok {
			view.Work = append(view.Work, PreviewWork{Title: w.Title, Company: w.Company, StartYear: w.StartYear, EndYear: w.EndYear, Current: w.IsCurrent, Bullets: row.Bullets})
		}
	}
	education := map[string]ai.Education{}
	for _, e := range p.Education {
		education[e.ID] = e
	}
	for _, id := range c.EducationIDs {
		if e, ok := education[id]; ok {
			view.Education = append(view.Education, e)
		}
	}
	out.Content = view
	return out, nil
}
