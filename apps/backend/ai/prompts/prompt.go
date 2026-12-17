// Package prompts holds the words of every model call: one Prompt per
// purpose, one file each, versioned. Text several prompts share lives in
// shared_text.go. Words only: the data a prompt reads and the answer's shape
// belong to its task (ai/tasks).
package prompts

// Purpose is what a call is for. One per prompt; app.ai_calls groups cost by it.
type Purpose string

const (
	PurposeReadJob                   Purpose = "read_job"
	PurposeRateRelevance             Purpose = "rate_relevance"
	PurposeRateRequirements          Purpose = "rate_requirements"
	PurposeMatchProfile              Purpose = "match_profile"
	PurposeTailorCV                  Purpose = "tailor_cv"
	PurposeWriteCoverLetter          Purpose = "write_cover_letter"
	PurposeAdaptCoverLetter          Purpose = "adapt_cover_letter"
	PurposeAnswerQuestions           Purpose = "answer_questions"
	PurposeAnswerQuestionsWithLetter Purpose = "answer_questions_with_letter"
	PurposeClassifyCompany           Purpose = "classify_company"
	PurposeReadResume                Purpose = "read_resume"
	PurposePolishAnswer              Purpose = "polish_answer"
	PurposeAddExperience             Purpose = "add_experience"
)

// Prompt is one prompt. Bump Version on any change to the words, so cost and
// results can be compared across versions in app.ai_calls.
type Prompt struct {
	Purpose      Purpose
	Version      int
	Instructions string
}

// All is every prompt, for listing and for checking the words against what the ledger recorded.
var All = []Prompt{
	ReadJob, RateRelevance, RateRequirements, MatchProfile, TailorCV,
	WriteCoverLetter, AdaptCoverLetter, AnswerQuestions, AnswerQuestionsWithLetter, ClassifyCompany,
	ReadResume, PolishAnswer, AddExperience,
}
