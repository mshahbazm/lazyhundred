// Fit-score presentation: the model scores 1-10; users see a percentage and
// a colored verdict band. One red, two yellows, two greens — five words,
// three color families, so the traffic-light read stays instant.

export type FitBand = 'longShot' | 'borderline' | 'worthAShot' | 'goodFit' | 'strongFit'

export function fitBand(score10: number): FitBand {
  if (score10 <= 4) return 'longShot'
  if (score10 === 5) return 'borderline'
  if (score10 === 6) return 'worthAShot'
  if (score10 <= 8) return 'goodFit'
  return 'strongFit'
}

export const fitPercent = (score10: number): string => `${score10 * 10}%`

/** Light background / border / accent text per band. */
export const FIT_COLORS: Record<FitBand, { bg: string; border: string; fg: string }> = {
  longShot: { bg: '#fbeeeb', border: '#f1cdc6', fg: '#c0331f' },
  borderline: { bg: '#fcf3e3', border: '#f1e2c3', fg: '#8a5300' },
  worthAShot: { bg: '#fcf3e3', border: '#f1e2c3', fg: '#8a5300' },
  goodFit: { bg: '#eef9f4', border: '#c5e8d8', fg: '#137a52' },
  strongFit: { bg: '#e3f6ee', border: '#a9dcc5', fg: '#0f6644' },
}
