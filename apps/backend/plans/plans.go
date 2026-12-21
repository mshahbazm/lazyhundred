// Package plans defines account access independently of how subscriptions are billed.
package plans

import "time"

type Plan string

const (
	Free            Plan = "free"
	Pro             Plan = "pro"
	Ultra           Plan = "ultra"
	EarlyAccessDays      = 7
	FreeJobDelay         = EarlyAccessDays * 24 * time.Hour
	GuestJobDelay        = FreeJobDelay
	QueuePerDay          = 40
	MCPPageSize          = 20
)

var IDs = []Plan{Free, Pro, Ultra}

func IsPlan(s string) bool { return Plan(s) == Free || Plan(s) == Pro || Plan(s) == Ultra }

type Interval string

const (
	Weekly  Interval = "weekly"
	Monthly Interval = "monthly"
)

// The stored code distinguishes a billed subscription from a manual grant.
// Checkout accepts only the current offers. Old codes retain their actual price.
type Offer struct {
	Plan     Plan
	Interval Interval
	Code     Plan
	Cents    int
}

var Offers = map[string]Offer{
	"weekly":  {Pro, Weekly, "pro_weekly", 499},
	"monthly": {Pro, Monthly, "pro_monthly", 1499},
	"ultra":   {Ultra, Monthly, "ultra_monthly", 3990},
}

var Subscriptions = map[Plan]Offer{
	"pass":    {Pro, Weekly, "pass", 900},
	"starter": {Pro, Monthly, "starter", 1900},
}

func init() {
	for _, offer := range Offers {
		Subscriptions[offer.Code] = offer
	}
	ultra := All[Pro]
	ultra.MonthlyAutoApplies = 250
	All[Ultra] = ultra
}

// Limits are daily allowances shared by the API, workers and both UIs.
// Queueing and preparing answers are separate operations.
type Limits struct {
	MonthlyAutoApplies int      `json:"monthlyAutoApplies"`
	JobDelayHours      int      `json:"jobDelayHours"`
	DailyCVs           int      `json:"dailyCvs"`
	DailyLetters       int      `json:"dailyLetters"`
	DailyFits          int      `json:"dailyFits"`
	DailyPageAnswers   int      `json:"dailyPageAnswers"`
	DailyPreparations  int      `json:"dailyPreparations"`
	DailyPolishes      int      `json:"dailyPolishes"`
	DailyQueue         int      `json:"dailyQueue"`
	MCP                bool     `json:"mcp"`
	MCPReads           MCPReads `json:"mcpReads"`
	// ProfileMatches is how many of a person's closest profile matches
	// "for you" shows ranked; past them a Free list says more are on Pro.
	ProfileMatches int `json:"profileMatches"`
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
		ProfileMatches: 20,
		MCP:            true, MCPReads: MCPReads{SearchesPerDay: 20, SearchesPerMinute: 5, JobViewsPerDay: 40, JobViewsPerMinute: 10},
	},
	Pro: {
		DailyCVs: 30, DailyLetters: 50, DailyFits: 100, DailyPageAnswers: 300, DailyPreparations: 150, DailyPolishes: 1000, DailyQueue: QueuePerDay,
		ProfileMatches: 300,
		MCP:            true, MCPReads: MCPReads{SearchesPerDay: 100, SearchesPerMinute: 10, JobViewsPerDay: 200, JobViewsPerMinute: 20},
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
	if offer, ok := Subscriptions[d.Plan]; ok {
		return InForce{Plan: offer.Plan, Interval: offer.Interval, ExpiresAt: d.ExpiresAt}
	}
	if d.Plan == "max" {
		d.Plan = Pro
	}
	if d.Plan == Pro || d.Plan == Ultra {
		return InForce{Plan: d.Plan, ExpiresAt: d.ExpiresAt}
	}
	return InForce{Plan: Free}
}

func (d Dates) Paid(now time.Time) bool { return d.At(now).Plan != Free }
