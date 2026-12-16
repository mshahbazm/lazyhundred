// The dashboard's languages: the extension's eight, English canonical. English is the source of
// truth for content AND shape, so a missing or mistyped key in another locale fails typecheck.

export const LOCALES = ['en', 'nl', 'de', 'fr', 'es', 'it', 'pt', 'pl'] as const
export type LocaleCode = (typeof LOCALES)[number]

export const DEFAULT_LOCALE: LocaleCode = 'en'

/** Labels for the language switcher, each in its own language. */
export const LOCALE_LABELS: Record<LocaleCode, string> = {
  en: 'English',
  nl: 'Nederlands',
  de: 'Deutsch',
  fr: 'Français',
  es: 'Español',
  it: 'Italiano',
  pt: 'Português',
  pl: 'Polski',
}

export function isLocale(value: unknown): value is LocaleCode {
  return typeof value === 'string' && (LOCALES as readonly string[]).includes(value)
}

/** The first of the browser's languages we have, else English. */
export function browserLocale(): LocaleCode {
  for (const tag of navigator.languages ?? [navigator.language]) {
    const short = tag.slice(0, 2).toLowerCase()
    if (isLocale(short)) return short
  }
  return DEFAULT_LOCALE
}

/**
 * The shape every locale implements: English with string literals widened to `string` and
 * function signatures kept.
 */
export type Localized<T> = T extends string
  ? string
  : T extends (...args: infer A) => infer R
    ? (...args: A) => R
    : T extends object
      ? { -readonly [K in keyof T]: Localized<T[K]> }
      : T
