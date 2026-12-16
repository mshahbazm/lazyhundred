// Package plans defines account access independently of how Pro is billed.
package plans

import "time"

type Plan string

const (
	Free            Plan = "free"
	Pro             Plan = "pro"
	EarlyAccessDays      = 7
	FreeJobDelay         = EarlyAccessDays * 24 * time.Hour
	GuestJobDelay        = FreeJobDelay
	QueuePerDay          = 40
	MCPPageSize          = 20
)

var IDs = []Plan{Free, Pro}

func IsPlan(s string) bool { return Plan(s) == Free || Plan(s) == Pro }

// Interval distinguishes recurring prices. Both buy exactly the same access.
type Interval string

const (
	Weekly  Interval = "weekly"
	Monthly Interval = "monthly"
)

var Prices = map[Interval]int{Weekly: 900, Monthly: 1900}

// Stored identifiers predate Pro. Keep them for Stripe renewals and distinguish
// them from manually granted access when a subscription ends.
var SubscriptionCodes = map[Interval]Plan{Weekly: "pass", Monthly: "starter"}

// Limits are daily allowances shared by the API, workers and both UIs.
// Queueing and preparing answers are separate operations.
type Limits struct {
	JobDelayHours     int      `json:"jobDelayHours"`
	DailyCVs          int      `json:"dailyCvs"`
	DailyLetters      int      `json:"dailyLetters"`
	DailyFits         int      `json:"dailyFits"`
	DailyPageAnswers  int      `json:"dailyPageAnswers"`
	DailyPreparations int      `json:"dailyPreparations"`
	DailyPolishes     int      `json:"dailyPolishes"`
	DailyQueue        int      `json:"dailyQueue"`
	MCP               bool     `json:"mcp"`
	MCPReads          MCPReads `json:"mcpReads"`
}

// MCPReads applies per account, across all connected apps.
type MCPReads struct {
	SearchesPerDay    int `json:"searchesPerDay"`
	SearchesPerMinute int `json:"searchesPerMinute"`
	JobViewsPerDay    int `json:"jobViewsPerDay"`
	JobViewsPerMinute int `json:"jobViewsPerMinute"`
}

var All = map[Plan]Limits{
	Free: {
		JobDelayHours: int(FreeJobDelay.Hours()), DailyPageAnswers: 20, DailyPreparations: 10, DailyPolishes: 100, DailyQueue: QueuePerDay,
		MCP: true, MCPReads: MCPReads{SearchesPerDay: 20, SearchesPerMinute: 5, JobViewsPerDay: 40, JobViewsPerMinute: 10},
	},
	Pro: {
		DailyCVs: 30, DailyLetters: 50, DailyFits: 100, DailyPageAnswers: 300, DailyPreparations: 150, DailyPolishes: 1000, DailyQueue: QueuePerDay,
		MCP: true, MCPReads: MCPReads{SearchesPerDay: 100, SearchesPerMinute: 10, JobViewsPerDay: 200, JobViewsPerMinute: 20},
	},
}

type Dates struct {
	Plan      Plan
	StartedAt time.Time
	ExpiresAt *time.Time
}

type InForce struct {
	Plan      Plan       `json:"plan"`
	Interval  Interval   `json:"interval,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

func (d Dates) At(now time.Time) InForce {
	if d.ExpiresAt != nil && !d.ExpiresAt.After(now) {
		return InForce{Plan: Free}
	}
	for interval, code := range SubscriptionCodes {
		if d.Plan == code {
			return InForce{Plan: Pro, Interval: interval, ExpiresAt: d.ExpiresAt}
		}
	}
	if d.Plan == Pro || d.Plan == "max" {
		return InForce{Plan: Pro, ExpiresAt: d.ExpiresAt}
	}
	return InForce{Plan: Free}
}

func (d Dates) Paid(now time.Time) bool { return d.At(now).Plan == Pro }
