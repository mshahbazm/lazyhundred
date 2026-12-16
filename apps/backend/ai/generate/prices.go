package generate

import "math"

// price is what a provider charges for a model, in US dollars per 1,000,000
// tokens.
type price struct{ input, cachedInput, output float64 }

// prices is keyed by provider and model. Update when prices change or a new
// model is used: a model missing here is still called, but its cost is
// recorded as unknown (null).
var prices = map[Route]price{
	// OpenAI, Standard tier: https://developers.openai.com/api/docs/pricing, checked 2026-12-06.
	{OpenAI, "gpt-5-nano"}:    {0.05, 0.005, 0.4},
	{OpenAI, "gpt-6-luna"}:    {0.1, 0.01, 0.5},
	{OpenAI, "gpt-5.6-luna"}:  {0.2, 0.02, 1.2},
	{OpenAI, "gpt-5.4-nano"}:  {0.2, 0.02, 1.25},
	{OpenAI, "gpt-5-mini"}:    {0.25, 0.025, 2},
	{OpenAI, "gpt-5.4-mini"}:  {0.75, 0.075, 4.5},
	{OpenAI, "gpt-6.1-terra"}: {1, 0.05, 5},
	{OpenAI, "gpt-6.1-sol"}:   {2, 0.1, 10},
	{OpenAI, "gpt-6.2-sol"}:   {2, 0.1, 10},
	{OpenAI, "gpt-5.6-terra"}: {2, 0.2, 12},
	{OpenAI, "gpt-5.4"}:       {2.5, 0.25, 15},
}

// Usage is what one call used. Cached input is part of input; reasoning is part of output.
type Usage struct {
	InputTokens       int64
	CachedInputTokens int64
	OutputTokens      int64
	ReasoningTokens   int64
}

// CostMicroUSD is a call's cost in micro-dollars (US$ × 1,000,000), or nil
// when the price or usage is unknown. Cached input is billed at its own rate.
func CostMicroUSD(r Route, u Usage) *int64 {
	p, ok := prices[r]
	if !ok || (u.InputTokens == 0 && u.OutputTokens == 0) {
		return nil
	}
	fresh := max(0, u.InputTokens-u.CachedInputTokens)
	// tokens × (US$ per 1M tokens) = micro-dollars.
	cost := int64(math.Round(float64(fresh)*p.input + float64(u.CachedInputTokens)*p.cachedInput + float64(u.OutputTokens)*p.output))
	return &cost
}
