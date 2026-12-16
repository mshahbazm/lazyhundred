package apply

import (
	"regexp"
	"strings"

	"app/profile"
)

// Filling a form from what we already know, with no AI: the profile (by the
// field's role, then by its label) and the answer bank. Pure, so the same
// rules run on a form read from the ATS and on one captured from the page.
// Answers someone gave (the person's AI, our AI, the person) are never
// overwritten; profile and bank answers are worked out again each time.

// BankEntry is a saved answer, as prefill needs it. ForJobURL "" = for any job.
type BankEntry struct {
	ID           string `db:"id"`
	QuestionNorm string `db:"question_norm"`
	Answer       string `db:"answer"`
	ForJobURL    string `db:"for_job_url"`
}

// Facts are what prefill reads.
type Facts struct {
	Profile *profile.Profile
	Bank    []BankEntry
	// JobURLs are this job's page addresses, for answers saved for this job only.
	JobURLs   map[string]bool
	HasResume bool
}

// IsLeftToPage says whether nobody fills a question ahead of time:
// demographic ones stay with the person, files are attached by the extension.
func IsLeftToPage(q Question) bool { return q.Demographic || q.Type == "file" }

// isGiven says whether someone gave the answer (it is never overwritten).
func isGiven(s AnswerSource) bool { return s == ByAgent || s == ByAI || s == ByPerson }

func hasOptions(q Question) bool {
	return q.Type == "select" || q.Type == "multiselect" || q.Type == "boolean"
}

// stillFits says whether an answer still matches the question's options (a
// form read again may have changed them).
func stillFits(q Question, v Value) bool {
	if !hasOptions(q) {
		return true
	}
	for _, item := range v.Items() {
		if FitOption(item, q.Options) != item {
			return false
		}
	}
	return true
}

// IsCoverLetter identifies a dedicated letter field. An existing letter
// belongs to the application, never to the reusable answer bank.
func IsCoverLetter(q Question) bool {
	return !q.Demographic && !IsDemographic(q.Label) && (q.Type == "text" || q.Type == "textarea" || q.Type == "file") &&
		((q.Role != nil && *q.Role == "cover_letter") || CoverLetterFile.MatchString(q.Label) || CoverLetterFile.MatchString(q.ID))
}

var letterLink = regexp.MustCompile(`(?i)\b(url|link|filename)\b`)

// TakesLetter excludes fields asking for a link or filename, not the letter's text.
func TakesLetter(q Question) bool {
	return IsCoverLetter(q) && q.Type != "file" && !letterLink.MatchString(q.Label)
}

// FitsLetter keeps the letter intact, including newlines. Single-line
// inputs cannot represent a multi-paragraph letter.
func FitsLetter(q Question, letter *string) bool {
	return letter != nil && strings.TrimSpace(*letter) != "" && TakesLetter(q) &&
		(q.Type != "text" || !strings.ContainsAny(*letter, "\r\n")) &&
		(q.MaxLength == nil || len([]rune(*letter)) <= *q.MaxLength)
}

// Prefill answers what it can and counts the required questions left.
func Prefill(questions []Question, answers []Answer, facts Facts, letter *string) ([]Answer, int) {
	previous := map[string]Answer{}
	for _, a := range answers {
		previous[a.QuestionID] = a
	}
	out := []Answer{}
	for _, q := range questions {
		if IsLeftToPage(q) {
			continue
		}
		if before, ok := previous[q.ID]; ok && isGiven(before.Source) && stillFits(q, before.Value) {
			// Never reuse a model's old guess for a newly recognized fact.
			if before.Source != ByAI || !IsDirect(q) {
				out = append(out, before)
				continue
			}
		}
		if IsCoverLetter(q) {
			continue
		}
		if facts.Profile != nil {
			raw, direct := DirectValue(q, facts.Profile)
			if !direct {
				raw = byRole(q, facts.Profile)
				if raw == "" {
					raw = knownValue(q.Label, facts.Profile)
				}
			}
			if value, ok := FitValue(q, raw); ok {
				out = append(out, Answer{QuestionID: q.ID, Value: value, Source: ByProfile})
				continue
			}
			// A saved answer indexed by label alone cannot establish a
			// currency, period or other restriction in a new description.
			if direct && q.Description != nil && strings.TrimSpace(*q.Description) != "" {
				continue
			}
		}
		if saved := fromBank(q, facts.Bank, facts.JobURLs); saved != nil {
			if value, ok := FitValue(q, saved.Answer); ok {
				id := saved.ID
				out = append(out, Answer{QuestionID: q.ID, Value: value, Source: ByBank, BankAnswerID: &id})
			}
		}
	}
	return out, CountGaps(questions, out, facts.HasResume, letter)
}

// CountGaps counts required questions still unanswered (demographic ones
// aside; a required CV counts only when the person has none).
func CountGaps(questions []Question, answers []Answer, hasResume bool, letter *string) int {
	answered := map[string]Answer{}
	for _, a := range answers {
		answered[a.QuestionID] = a
	}
	gaps := 0
	for _, q := range questions {
		if !q.Required || q.Demographic {
			continue
		}
		if q.Type == "file" {
			if q.Role != nil && *q.Role == "resume" && !hasResume {
				gaps++
			}
			continue
		}
		if FitsLetter(q, letter) {
			continue
		}
		if a, ok := answered[q.ID]; !ok || a.Value.IsBlank() {
			gaps++
		}
	}
	return gaps
}

var listSeparators = regexp.MustCompile(`[,;\n]`)

// FitValue is raw fitted to the question: option questions take the exact
// option label(s) or nothing; text must fit MaxLength. Never a guess.
func FitValue(q Question, raw string) (Value, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return Value{}, false
	}
	switch q.Type {
	case "select", "boolean":
		fit := FitOption(value, q.Options)
		return TextValue(fit), fit != ""
	case "multiselect":
		if whole := FitOption(value, q.Options); whole != "" {
			return ListValue([]string{whole}), true
		}
		var picked []string
		seen := map[string]bool{}
		for _, part := range listSeparators.Split(value, -1) {
			fit := FitOption(part, q.Options)
			if fit == "" {
				return Value{}, false
			}
			if !seen[fit] {
				seen[fit] = true
				picked = append(picked, fit)
			}
		}
		return ListValue(picked), len(picked) > 0
	}
	if q.MaxLength != nil && len([]rune(value)) > *q.MaxLength {
		return Value{}, false
	}
	return TextValue(value), true
}

func byRole(q Question, p *profile.Profile) string {
	if q.Role == nil {
		return ""
	}
	switch *q.Role {
	case "first_name":
		return p.Identity.FirstName
	case "last_name":
		return p.Identity.LastName
	case "full_name":
		return fullName(p)
	case "email":
		return p.Identity.Email
	case "phone":
		return p.Identity.Phone
	case "location":
		return p.Identity.Location
	case "linkedin":
		return linkedInURL(p.Links.LinkedIn)
	case "github":
		return p.Links.GitHub
	case "website":
		return first(p.Links.Website, p.Links.Portfolio)
	case "current_company":
		return currentCompany(p)
	}
	return ""
}

// fromBank is the saved answer for a question: one written for this job
// first; one for any job only when the question doesn't depend on the job.
func fromBank(q Question, bank []BankEntry, jobURLs map[string]bool) *BankEntry {
	key := NormalizeQuestion(q.Label)
	if key == "" {
		return nil
	}
	var anyJob *BankEntry
	for i := range bank {
		b := &bank[i]
		if b.QuestionNorm != key {
			continue
		}
		if b.ForJobURL != "" && jobURLs[b.ForJobURL] {
			return b
		}
		if b.ForJobURL == "" && anyJob == nil {
			anyJob = b
		}
	}
	if NeedsContext(q.Label) {
		return nil
	}
	return anyJob
}
