// Countries and languages named by the browser in the reader's language, so there is no table of
// names to translate. Countries are ISO 3166-1 alpha-2, languages ISO 639-1 (what the profile stores).

import { readCookie, writeCookie } from './cookies'
import { countryOfTimeZone } from './timezone'

// Groupings and retired codes the runtime also names (EU, UN, "Unknown Region"…).
const NOT_COUNTRIES = new Set('AN BU CS DD DY EU EZ FX HV NH QO QU RH SU TP UK UN VD XA XB YD YU ZR ZZ'.split(' '))

export type Named = { code: string; name: string }

function displayNames(locale: string, type: 'region' | 'language'): Intl.DisplayNames {
  try {
    return new Intl.DisplayNames([locale, 'en'], { type })
  } catch {
    return new Intl.DisplayNames(['en'], { type })
  }
}

const countryCache = new Map<string, Named[]>()

/** Every country, sorted by its name in `locale`. */
export function countryList(locale: string): Named[] {
  const cached = countryCache.get(locale)
  if (cached) return cached
  const names = displayNames(locale, 'region')
  const list: Named[] = []
  for (let a = 65; a < 91; a++)
    for (let b = 65; b < 91; b++) {
      const code = String.fromCharCode(a, b)
      if (NOT_COUNTRIES.has(code)) continue
      let name: string | undefined
      try {
        name = names.of(code)
      } catch {
        // Not a region code the runtime knows.
      }
      if (name && name !== code) list.push({ code, name })
    }
  list.sort((x, y) => x.name.localeCompare(y.name, locale))
  countryCache.set(locale, list)
  return list
}

/** The ISO 639-1 languages people list on a CV. */
const LANGUAGE_CODES =
  'af am ar az be bg bn bs ca cs cy da de el en eo es et eu fa fi fr ga gl gu ha he hi hr hu hy id ig is it ja jv ka kk km kn ko ku ky lo lt lv mk ml mn mr ms mt my ne nl no pa pl ps pt ro ru rw si sk sl so sq sr sv sw ta te tg th tk tl tr uk ur uz vi xh yo zh zu'.split(
    ' ',
  )

const languageCache = new Map<string, Named[]>()

/** Languages, sorted by their name in `locale`. */
export function languageList(locale: string): Named[] {
  const cached = languageCache.get(locale)
  if (cached) return cached
  const names = displayNames(locale, 'language')
  const list = LANGUAGE_CODES.map((code) => ({ code, name: names.of(code) ?? code })).sort((x, y) =>
    x.name.localeCompare(y.name, locale),
  )
  languageCache.set(locale, list)
  return list
}

/** A language's English name: what the profile stores, so the extension and CVs read the same word. */
export const englishLanguageName = (code: string) => displayNames('en', 'language').of(code) ?? code

/** Our guess at the country this person is in, from the browser's time zone; undefined when it doesn't tell. */
export function guessedCountry(): string | undefined {
  try {
    return countryOfTimeZone(Intl.DateTimeFormat().resolvedOptions().timeZone)
  } catch {
    return undefined
  }
}

/** The cookie the job board's server reads the guess from (jobpages.HomeCookie). */
const HOME_COOKIE = 'home_country'

/**
 * Keeps the guess in a cookie, so the job board's server uses it from a page's first load on.
 * True when it wasn't there yet (or was another country): the page on screen was drawn without it.
 */
export function keepGuessedCountry(): boolean {
  const guess = guessedCountry()
  if (!guess) return false
  if (readCookie(HOME_COOKIE) === guess) return false
  writeCookie(HOME_COOKIE, guess)
  return true
}
