package models

import (
	"time"
	"uuid"

	"app/pg"
)

// Answer is a row of app.answers.
type Answer struct {
	ID           uuid.UUID  `json:"id" db:"id,default"`
	UserID       uuid.UUID  `json:"userId" db:"user_id"`
	Question     string     `json:"question" db:"question"`
	QuestionNorm string     `json:"questionNorm" db:"question_norm"`
	Phrasings    pg.Strings `json:"phrasings" db:"phrasings,default"`
	Answer       string     `json:"answer" db:"answer"`
	Polished     *string    `json:"polished" db:"polished"`
	AnswerType   string     `json:"answerType" db:"answer_type,default"`
	TimesUsed    int32      `json:"timesUsed" db:"times_used,default"`
	LastUsedAt   *time.Time `json:"lastUsedAt" db:"last_used_at"`
	JobUrls      pg.Strings `json:"jobUrls" db:"job_urls,default"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt    time.Time  `json:"updatedAt" db:"updated_at"`
	ForJobURL    string     `json:"forJobUrl" db:"for_job_url,default"`
	// PolishAskedFor is the answer our AI was last asked to polish (answers.Polishing).
	PolishAskedFor *string `json:"-" db:"polish_asked_for"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (Answer) TableName() string { return "app.answers" }
