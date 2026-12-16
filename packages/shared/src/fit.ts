/** The rating scale is the same for saved fits, job pages and the browser panel. */
export const fitSteps = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] as const

export function fitBand(score: number) {
  if (score <= 4) return 'longShot'
  if (score === 5) return 'borderline'
  if (score === 6) return 'worthAShot'
  if (score <= 8) return 'goodFit'
  return 'strongFit'
}
