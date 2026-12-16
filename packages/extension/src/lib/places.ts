// Countries and languages named by the browser in the reader's language, so
// there is no table of names to translate. Countries are ISO 3166-1 alpha-2
// ("You live in", the jobs' places), languages ISO 639-1 (the jobs' language).

// Groupings and retired codes the runtime also names (EU, UN, "Unknown Region"…).
const NOT_COUNTRIES = new Set('AN BU CS DD DY EU EZ FX HV NH QO QU RH SU TP UK UN VD XA XB YD YU ZR ZZ'.split(' '))

/** A country or a language: its code and its name. */
export type Named = { code: string; name: string }

function displayNames(locale: string, type: 'region' | 'language'): Intl.DisplayNames {
  try {
    return new Intl.DisplayNames([locale, 'en'], { type })
  } catch {
    return new Intl.DisplayNames(['en'], { type })
  }
}

/** Every country, sorted by its name in `locale`. */
export function countryList(locale: string): Named[] {
  const names = displayNames(locale, 'region')
  const list: Named[] = []
  for (let a = 65; a < 91; a++)
    for (let b = 65; b < 91; b++) {
      const code = String.fromCharCode(a, b)
      if (NOT_COUNTRIES.has(code)) continue
      let name: string | undefined
      try {
        name = names.of(code)
      } catch {}
      if (name && name !== code) list.push({ code, name })
    }
  return list.sort((x, y) => x.name.localeCompare(y.name, locale))
}

/** The ISO 639-1 languages people list on a CV (the dashboard's list, lib/places.ts there). */
const LANGUAGE_CODES =
  'af am ar az be bg bn bs ca cs cy da de el en eo es et eu fa fi fr ga gl gu ha he hi hr hu hy id ig is it ja jv ka kk km kn ko ku ky lo lt lv mk ml mn mr ms mt my ne nl no pa pl ps pt ro ru rw si sk sl so sq sr sv sw ta te tg th tk tl tr uk ur uz vi xh yo zh zu'.split(' ')

/** Languages, sorted by their name in `locale`. */
export function languageList(locale: string): Named[] {
  const names = displayNames(locale, 'language')
  return LANGUAGE_CODES.map((code) => ({ code, name: names.of(code) ?? code })).sort((x, y) => x.name.localeCompare(y.name, locale))
}

// Time zones that pin a country, for the places most of our users live. The
// browser's language region (en-US → US) is the fallback, and the person
// confirms either way.
const ZONES: Record<string, string> = {
  'Asia/Karachi': 'PK', 'Asia/Manila': 'PH', 'Asia/Kolkata': 'IN', 'Asia/Calcutta': 'IN', 'Asia/Dhaka': 'BD',
  'Asia/Colombo': 'LK', 'Asia/Kathmandu': 'NP', 'Asia/Jakarta': 'ID', 'Asia/Ho_Chi_Minh': 'VN', 'Asia/Saigon': 'VN',
  'Asia/Kuala_Lumpur': 'MY', 'Asia/Bangkok': 'TH', 'Asia/Dubai': 'AE', 'Asia/Riyadh': 'SA', 'Asia/Singapore': 'SG',
  'Africa/Lagos': 'NG', 'Africa/Nairobi': 'KE', 'Africa/Cairo': 'EG', 'Africa/Johannesburg': 'ZA', 'Africa/Accra': 'GH',
  'Africa/Casablanca': 'MA', 'America/Bogota': 'CO', 'America/Mexico_City': 'MX', 'America/Sao_Paulo': 'BR',
  'America/Argentina/Buenos_Aires': 'AR', 'America/Buenos_Aires': 'AR', 'America/Lima': 'PE', 'America/Santiago': 'CL',
  'America/Caracas': 'VE', 'America/Guatemala': 'GT', 'America/Costa_Rica': 'CR', 'America/El_Salvador': 'SV',
  'America/Santo_Domingo': 'DO', 'Europe/London': 'GB', 'Europe/Dublin': 'IE', 'Europe/Berlin': 'DE', 'Europe/Paris': 'FR',
  'Europe/Madrid': 'ES', 'Europe/Rome': 'IT', 'Europe/Amsterdam': 'NL', 'Europe/Warsaw': 'PL', 'Europe/Lisbon': 'PT',
  'Europe/Bucharest': 'RO', 'Europe/Kyiv': 'UA', 'Europe/Kiev': 'UA', 'Europe/Istanbul': 'TR',
}

/** Our best guess at where the person lives, or undefined. */
export function guessCountry(): string | undefined {
  try {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
    if (ZONES[zone]) return ZONES[zone]
  } catch {}
  const region = /[-_]([A-Z]{2})$/.exec(navigator.language ?? '')?.[1]
  return region && !NOT_COUNTRIES.has(region) ? region : undefined
}
