package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/plans"
)

// AICall is a row of app.ai_calls.
type AICall struct {
	ID                uuid.UUID               `json:"id" db:"id,default"`
	UserID            *uuid.UUID              `json:"userId" db:"user_id"`
	Plan              *plans.Plan             `json:"plan" db:"plan"`
	Purpose           string                  `json:"purpose" db:"purpose"`
	PromptVersion     int32                   `json:"promptVersion" db:"prompt_version"`
	Provider          *string                 `json:"provider" db:"provider"`
	Model             string                  `json:"model" db:"model"`
	Attempt           int32                   `json:"attempt" db:"attempt,default"`
	Outcome           string                  `json:"outcome" db:"outcome"`
	InputTokens       int32                   `json:"inputTokens" db:"input_tokens,default"`
	CachedInputTokens int32                   `json:"cachedInputTokens" db:"cached_input_tokens,default"`
	OutputTokens      int32                   `json:"outputTokens" db:"output_tokens,default"`
	ReasoningTokens   int32                   `json:"reasoningTokens" db:"reasoning_tokens,default"`
	CostMicroUsd      *int32                  `json:"costMicroUsd" db:"cost_micro_usd"`
	DurationMs        int32                   `json:"durationMs" db:"duration_ms"`
	Error             *string                 `json:"error" db:"error"`
	Meta              db.JSON[map[string]any] `json:"meta" db:"meta,default"`
	CreatedAt         time.Time               `json:"createdAt" db:"created_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (AICall) TableName() string { return "app.ai_calls" }
