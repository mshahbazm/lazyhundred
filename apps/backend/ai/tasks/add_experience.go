package tasks

// What a person said about something their profile doesn't show, as one CV
// bullet for one of their jobs. The person's words are the only source: code
// refuses a bullet that adds a number the words don't have, or balloons.

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// AddExperienceMaxChars is the longest account we take: a few sentences.
	AddExperienceMaxChars    = 1_200
	addExperienceGapMaxChars = 300
	addExperienceBulletMax   = 320
	addExperienceMaxSkills   = 4
	addExperienceMaxOutput   = 1_500
	// WhereAuto lets the model pick the job; WhereGeneral keeps the bullet off any job.
	WhereAuto    = "auto"
	WhereGeneral = "general"
)

// Experience is the bullet, the job it belongs to ("" for none) and the tools it names.
type Experience struct {
	WorkID string   `json:"workId"`
	Bullet string   `json:"bullet"`
	Skills []string `json:"skills"`
}

type experienceAnswer struct {
	WorkID *string  `json:"workId"`
	Bullet string   `json:"bullet"`
	Skills []string `json:"skills"`
}

var experienceSchema = schema.Object(
	schema.Field("workId", schema.String().Nullable().Describe("Id of the job the experience belongs to, or null")),
	schema.Field("bullet", schema.String().Describe("One CV bullet on one line, using only facts the applicant gave")),
	schema.Field("skills", schema.Array(schema.String()).MaxItems(addExperienceMaxSkills)),
)

var digitRuns = regexp.MustCompile(`\d+`)

// AddExperience writes the bullet. where is WhereAuto, WhereGeneral or the
// id of one of profile's jobs (anything else is ErrInvalid).
func AddExperience(ctx context.Context, g generate.Generator, caller *generate.Caller, profile ai.Profile, gap, said, where string) (Experience, error) {
	said = strings.TrimSpace(said)
	if said == "" || textLength(said) > AddExperienceMaxChars {
		return Experience{}, fmt.Errorf("%w: say what you did in a few sentences", ErrInvalid)
	}
	type job struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Company string `json:"company"`
	}
	jobs := make([]job, 0, len(profile.Work))
	ids := map[string]bool{}
	for _, w := range profile.Work {
		jobs = append(jobs, job{w.ID, w.Title, w.Company})
		ids[w.ID] = true
	}
	if where != WhereAuto && where != WhereGeneral && !ids[where] {
		return Experience{}, fmt.Errorf("%w: no such experience", ErrInvalid)
	}
	input, err := inputJSON(struct {
		Gap         string `json:"gap"`
		Said        string `json:"said"`
		Experiences []job  `json:"experiences"`
		Where       string `json:"where"`
	}{clip(strings.TrimSpace(gap), addExperienceGapMaxChars), said, jobs, where})
	if err != nil {
		return Experience{}, err
	}
	longest := max(160, 3*textLength(said))
	v, err := generate.Generate(ctx, g, caller, generate.Call[experienceAnswer]{
		Prompt: prompts.AddExperience,
		Input:  input,
		Output: experienceSchema,
		Check: func(v experienceAnswer) string {
			b := strings.TrimSpace(v.Bullet)
			switch {
			case b == "" || strings.Contains(b, "\n"):
				return "bullet must be one non-empty line"
			case textLength(b) > addExperienceBulletMax || textLength(b) > longest:
				return "bullet is too long: keep only what the applicant said"
			case v.WorkID != nil && !ids[*v.WorkID]:
				return "workId must be one of the experience ids, or null"
			}
			for _, n := range digitRuns.FindAllString(b, -1) {
				if !strings.Contains(said, n) {
					return "bullet has the number " + n + " that the applicant did not give: remove it"
				}
			}
			return ""
		},
		MaxOutputTokens: addExperienceMaxOutput,
		Effort:          "low",
	})
	if err != nil {
		return Experience{}, err
	}
	out := Experience{Bullet: strings.TrimSpace(v.Bullet)}
	switch {
	case where == WhereAuto && v.WorkID != nil:
		out.WorkID = *v.WorkID
	case where != WhereAuto && where != WhereGeneral:
		out.WorkID = where
	}
	for _, s := range nonBlank(v.Skills) {
		if strings.Contains(looseKey(said), looseKey(s)) {
			out.Skills = append(out.Skills, s)
		}
	}
	return out, nil
}
