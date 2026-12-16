package tasks

// A CV version for one job, built only from the person's real profile. Three
// calls: read the job, match the profile against it, write the tailored
// version. The last step rebuilds the structure from the profile by sourceId,
// so companies, titles, dates and education can never be invented, and skills
// must be the person's own. The model writes the label, headline, summary,
// highlights and bullets, and picks the order; the prompt holds those to the
// profile's facts.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// matchMaxOutputTokens: which entries and skills to lead with, short lists, plus room for reasoning.
	matchMaxOutputTokens = 4_000
	// writingMaxOutputTokens: a whole tailored CV, plus room for reasoning.
	writingMaxOutputTokens = 12_000
	// labelMaxChars is the longest CV version name.
	labelMaxChars = 60
)

// ProfileMatch is which real work and skills to lead with for a job.
type ProfileMatch struct {
	RelevantWorkIDs []string `json:"relevantWorkIds"`
	EmphasisSkills  []string `json:"emphasisSkills"`
	Angle           string   `json:"angle"`
	Gaps            []string `json:"gaps"`
}

var profileMatchSchema = schema.Object(
	schema.Field("relevantWorkIds", schema.Array(schema.String())),
	schema.Field("emphasisSkills", schema.Array(schema.String())),
	schema.Field("angle", schema.String().Describe("One sentence: how to position this person for this job")),
	schema.Field("gaps", schema.Array(schema.String()).Describe("Requirements the profile doesn't cover. Never go on the CV")),
)

type tailoredCV struct {
	Label      string   `json:"label"`
	Headline   string   `json:"headline"`
	Summary    string   `json:"summary"`
	Highlights []string `json:"highlights"`
	Skills     []string `json:"skills"`
	Work       []struct {
		SourceID string   `json:"sourceId"`
		Bullets  []string `json:"bullets"`
	} `json:"work"`
}

var tailoredCVSchema = schema.Object(
	schema.Field("label", schema.String().Describe(`short variant name, e.g. "AI Engineer — Acme"`)),
	schema.Field("headline", schema.String()),
	schema.Field("summary", schema.String().Describe("2-3 sentences, truthful, role-angled")),
	schema.Field("highlights", schema.Array(schema.String()).MaxItems(5)),
	schema.Field("skills", schema.Array(schema.String())),
	schema.Field("work", schema.Array(schema.Object(
		schema.Field("sourceId", schema.String().Describe("MUST be an id from the master profile work list")),
		schema.Field("bullets", schema.Array(schema.String()).MaxItems(5)),
	))),
)

type TailorCVResult struct {
	Resume ai.TailoredResume `json:"resume"`
	Job    JobRequirements   `json:"job"`
	// Gaps are for the person's eyes: what the job asks that the profile doesn't show.
	Gaps []string `json:"gaps"`
}

// TailorCV writes a CV version of profile for the job. note is the person's
// own words: what to emphasize. It is used for this CV only and is never
// saved to the profile, and the truth checks below hold to the saved profile
// alone (a skill only the note names stays off the CV).
func TailorCV(ctx context.Context, g generate.Generator, caller *generate.Caller, profile ai.Profile, jobText, note string) (TailorCVResult, error) {
	if len(profile.Work) == 0 {
		return TailorCVResult{}, fmt.Errorf("%w: the profile has no work experience; a CV is built only from the real profile", ErrInvalid)
	}
	candidateNote := strings.TrimSpace(note)
	workIDs := make(map[string]bool, len(profile.Work))
	for _, w := range profile.Work {
		workIDs[w.ID] = true
	}

	job, err := ReadJob(ctx, g, caller, jobText)
	if err != nil {
		return TailorCVResult{}, err
	}
	match, err := matchProfile(ctx, g, caller, profile, job, workIDs, candidateNote)
	if err != nil {
		return TailorCVResult{}, err
	}

	// A skill counts as the person's whether listed on its own or proven
	// inside a role. Keyed loosely (case, spacing), mapped back to the
	// profile's own spelling.
	profileSkills := map[string]string{}
	addSkill := func(name string) {
		if k := looseKey(name); k != "" {
			if _, ok := profileSkills[k]; !ok {
				profileSkills[k] = strings.TrimSpace(name)
			}
		}
	}
	for _, s := range profile.Skills {
		addSkill(s.Name)
	}
	for _, w := range profile.Work {
		for _, s := range w.Skills {
			addSkill(s)
		}
	}

	input, err := inputJSON(struct {
		Job           JobRequirements   `json:"job"`
		Positioning   ProfileMatch      `json:"positioning"`
		MasterProfile ai.WritingProfile `json:"masterProfile"`
		CandidateNote string            `json:"candidateNote,omitempty"`
	}{job, match, ai.ForWriting(profile), candidateNote})
	if err != nil {
		return TailorCVResult{}, err
	}
	t, err := generate.Generate(ctx, g, caller, generate.Call[tailoredCV]{
		Prompt: prompts.TailorCV,
		Input:  input,
		Output: tailoredCVSchema,
		Check: func(t tailoredCV) string {
			if len(t.Work) == 0 {
				return "work must not be empty."
			}
			var bad []string
			seen := map[string]bool{}
			repeated := false
			for _, w := range t.Work {
				if !workIDs[w.SourceID] {
					bad = append(bad, w.SourceID)
				}
				repeated = repeated || seen[w.SourceID]
				seen[w.SourceID] = true
			}
			if len(bad) > 0 {
				return fmt.Sprintf("sourceId(s) not in master profile: %s. Use only real profile work ids.", strings.Join(bad, ", "))
			}
			if repeated {
				return "Each work entry may appear only once (repeated sourceId)."
			}
			var madeUp []string
			for _, s := range t.Skills {
				if _, ok := profileSkills[looseKey(s)]; !ok {
					madeUp = append(madeUp, s)
				}
			}
			if len(madeUp) > 0 {
				return fmt.Sprintf("These skills are not in the profile: %s. skills must be a subset of the profile's skills.", strings.Join(madeUp, ", "))
			}
			return ""
		},
		MaxOutputTokens: writingMaxOutputTokens,
	})
	if err != nil {
		return TailorCVResult{}, err
	}

	// The structural truth guarantee: entries, dates and education come from the profile.
	resume := ai.TailoredResume{
		Label:        clip(cvLabel(t.Label, job), labelMaxChars),
		Headline:     orDefault(t.Headline, profile.Headline),
		Summary:      orDefault(t.Summary, profile.Summary),
		Highlights:   nonBlank(t.Highlights),
		Skills:       asProfileSpelled(t.Skills, profileSkills),
		Work:         make([]ai.TailoredWork, len(t.Work)),
		EducationIDs: make([]string, len(profile.Education)),
	}
	if len(t.Skills) == 0 {
		resume.Skills = make([]string, len(profile.Skills))
		for i, s := range profile.Skills {
			resume.Skills[i] = s.Name
		}
	}
	for i, w := range t.Work {
		resume.Work[i] = ai.TailoredWork{SourceID: w.SourceID, Bullets: nonBlank(w.Bullets)}
	}
	for i, e := range profile.Education {
		resume.EducationIDs[i] = e.ID
	}
	return TailorCVResult{Resume: resume, Job: job, Gaps: orEmpty(match.Gaps)}, nil
}

// matchProfile picks which work and skills to lead with. When the model
// can't give a usable answer, it falls back to all work and the first ten
// skills with no gaps: the writing step still has everything it needs.
func matchProfile(ctx context.Context, g generate.Generator, caller *generate.Caller, profile ai.Profile, job JobRequirements, workIDs map[string]bool, candidateNote string) (ProfileMatch, error) {
	input, err := inputJSON(struct {
		Job           JobRequirements   `json:"job"`
		Profile       ai.WritingProfile `json:"profile"`
		CandidateNote string            `json:"candidateNote,omitempty"`
	}{job, ai.ForWriting(profile), candidateNote})
	if err != nil {
		return ProfileMatch{}, err
	}
	m, err := generate.Generate(ctx, g, caller, generate.Call[ProfileMatch]{
		Prompt: prompts.MatchProfile,
		Input:  input,
		Output: profileMatchSchema,
		Check: func(m ProfileMatch) string {
			var bad []string
			for _, id := range m.RelevantWorkIDs {
				if !workIDs[id] {
					bad = append(bad, id)
				}
			}
			if len(bad) > 0 {
				return "These work ids do not exist in the profile: " + strings.Join(bad, ", ")
			}
			return ""
		},
		MaxOutputTokens: matchMaxOutputTokens,
	})
	// A person who left gets no further calls; any other failure falls back.
	if err == nil || !errors.Is(err, generate.ErrFailed) || ctx.Err() != nil {
		return m, err
	}
	fallback := ProfileMatch{RelevantWorkIDs: make([]string, len(profile.Work)), EmphasisSkills: []string{}, Gaps: []string{}}
	for i, w := range profile.Work {
		fallback.RelevantWorkIDs[i] = w.ID
	}
	for _, s := range profile.Skills[:min(10, len(profile.Skills))] {
		fallback.EmphasisSkills = append(fallback.EmphasisSkills, s.Name)
	}
	return fallback, nil
}

// cvLabel is the model's label, else "Role — Company" from the job.
func cvLabel(label string, job JobRequirements) string {
	if l := strings.TrimSpace(label); l != "" {
		return l
	}
	return strings.Join(nonBlank([]string{job.Role, job.Company}), " — ")
}

func orDefault(s, fallback string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return fallback
}

// asProfileSpelled is the chosen skills as the profile spells them, without
// repeats. All are known to be in the profile (the check).
func asProfileSpelled(skills []string, profileSkills map[string]string) []string {
	out := make([]string, 0, len(skills))
	seen := map[string]bool{}
	for _, s := range skills {
		spelled, ok := profileSkills[looseKey(s)]
		if ok && !seen[spelled] {
			seen[spelled] = true
			out = append(out, spelled)
		}
	}
	return out
}
