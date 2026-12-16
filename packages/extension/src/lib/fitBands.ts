import { fitBand } from '@lazyhundred/shared/fit'
import type { tLocale } from '../i18n/locales'

/** The same translated label in the side panel and the on-page report. */
export function fitLabel(score: number, t: tLocale['common']): string {
  return {
    longShot: t.fitLongShot,
    borderline: t.fitBorderline,
    worthAShot: t.fitWorthAShot,
    goodFit: t.fitGoodFit,
    strongFit: t.fitStrongFit,
  }[fitBand(score)]
}
