// GET /v1/me/plan. The backend enforces the same daily limits for Pro and Ultra.
export type Plan = 'free' | 'pro' | 'ultra'

export type PlanLimits = {
  monthlyAutoApplies: number
  jobDelayHours: number
  dailyCvs: number
  dailyLetters: number
  dailyFits: number
  dailyPageAnswers: number
  dailyPreparations: number
  dailyPolishes: number
  dailyQueue: number
  mcp: boolean
  mcpReads: {
    searchesPerDay: number
    searchesPerMinute: number
    jobViewsPerDay: number
    jobViewsPerMinute: number
  }
}

export type PlanStatus = {
  plan: Plan
  interval?: 'weekly' | 'monthly'
  priceCents?: number
  limits: PlanLimits
  expiresAt: string | null
}
