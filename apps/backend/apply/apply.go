// Package apply is the vocabulary of the apply queue (app.prepared_applications):
// application forms read ahead of time, and the answers prepared for them.
package apply

// Status is a prepared application's place in the queue:
// preparing → ready → applying → submitted | skipped | needs_you | failed.
type Status string

const (
	Preparing Status = "preparing"
	Ready     Status = "ready"
	Applying  Status = "applying"
	Submitted Status = "submitted"
	NeedsYou  Status = "needs_you"
	Skipped   Status = "skipped"
	Failed    Status = "failed"
)

// FormSource is where a form's questions came from: read from the ATS ahead
// of time, captured on the page, or not known yet.
type FormSource string

const (
	FromATS  FormSource = "ats"
	FromPage FormSource = "page"
	NoForm   FormSource = "none"
)

// AnswerSource is who gave an answer.
type AnswerSource string

const (
	ByProfile AnswerSource = "profile"
	ByBank    AnswerSource = "bank"
	ByAgent   AnswerSource = "agent"
	ByAI      AnswerSource = "ai"
	ByPerson  AnswerSource = "person"
)

// QuestionTypes are the kinds of field a question can be on
// (FORM_QUESTION_TYPES in packages/shared/src/contracts/apply.ts).
var QuestionTypes = []string{"text", "textarea", "email", "phone", "url", "number", "date", "select", "multiselect", "boolean", "file", "location"}

// Question is one question on an application form, the same shape whichever
// ATS it came from.
type Question struct {
	// ID is the ATS's field name or path, or "label:<normalized>" when
	// captured from a page without one.
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Description *string `json:"description"`
	Type        string  `json:"type"`
	Required    bool    `json:"required"`
	Options     Options `json:"options"`
	MaxLength   *int    `json:"maxLength"`
	Role        *string `json:"role"`
	// Demographic (EEO) questions are never pre-filled, never answered by an
	// agent or AI.
	Demographic bool `json:"demographic"`
}

// Option is one visible choice of a select, multiselect or boolean question.
type Option struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Answer is an answer to one question. Option questions hold the exact option
// label(s): Value is a string or a list of strings.
type Answer struct {
	QuestionID   string       `json:"questionId"`
	Value        Value        `json:"value"`
	Source       AnswerSource `json:"source"`
	BankAnswerID *string      `json:"bankAnswerId"`
}
