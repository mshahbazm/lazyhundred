// Pure fill helpers the extension uses when filling a page, imported at
// runtime through `@lazyhundred/shared/fill`.

import { type Profile, skillNames, totalExperienceYears } from './profile'
import { profileFieldValue } from './profile-fields'
export { isDirectQuestion } from './profile-fields'

// ---------- Label → profile value (no AI) ----------
// Deterministic label → profile value mapping: covers most of any ATS form
// with zero AI. Order matters: first match wins.

interface Rule {
  test: RegExp
  value: (p: Profile) => string | undefined
}

const RULES: Rule[] = [
  { test: /first\s*name|given\s*name/i, value: (p) => p.identity.firstName },
  { test: /last\s*name|family\s*name|surname/i, value: (p) => p.identity.lastName },
  {
    test: /full\s*name|^name\b|your\s*name|legal\s*name/i,
    value: (p) => [p.identity.firstName, p.identity.lastName].filter(Boolean).join(' ') || undefined,
  },
  { test: /e-?mail/i, value: (p) => p.identity.email },
  { test: /phone|mobile|contact\s*number/i, value: (p) => p.identity.phone },
  { test: /git\s*hub/i, value: (p) => p.links.github },
  { test: /portfolio|work\s*samples/i, value: (p) => p.links.portfolio ?? p.links.website },
  { test: /website|personal\s*site|blog|url/i, value: (p) => p.links.website ?? p.links.portfolio },
  { test: /current\s*(city|location)|city\b/i, value: (p) => p.identity.city ?? p.identity.location },
  { test: /country/i, value: (p) => p.identity.country },
  { test: /location|where.*(based|located|live)/i, value: (p) => p.identity.location },
  { test: /pronoun/i, value: (p) => p.identity.pronouns },
  { test: /current\s*(title|role|position)|job\s*title/i, value: (p) => p.headline },
  { test: /current\s*(company|employer)/i, value: (p) => p.work[0]?.company },
  {
    test: /notice\s*period|how\s*soon|earliest.*start|start\s*date|available|availability/i,
    value: (p) => (p.facts.noticeDays == null ? undefined : p.facts.noticeDays === 0 ? 'Immediately' : `${p.facts.noticeDays} days`),
  },
  { test: /time\s*zone/i, value: (p) => p.facts.timezone },
  {
    test: /years?\s*(of)?\s*experience|how\s*long.*(working|experience)/i,
    value: (p) => {
      if (p.facts.yearsOfExperience) return p.facts.yearsOfExperience
      // Deterministic fallback: computed from work-history durations.
      const years = totalExperienceYears(p)
      return years ? String(Math.floor(years)) : undefined
    },
  },
  { test: /sponsor(ship)?|visa/i, value: (p) => p.facts.needsSponsorship },
  { test: /authori[sz]ed?\s*to\s*work|work\s*authori[sz]ation|legally\s*(able|entitled)/i, value: (p) => p.facts.authorizedCountries },
  { test: /relocat/i, value: (p) => p.facts.relocation },
  { test: /overlap|working\s*hours/i, value: (p) => p.facts.hoursOverlap },
  { test: /english/i, value: (p) => p.facts.englishLevel },
  { test: /skills|technologies|tech\s*stack/i, value: (p) => (p.skills.length ? skillNames(p).join(', ') : undefined) },
  { test: /how\s*did\s*you\s*(hear|find)|referral\s*source|source\b/i, value: () => undefined }, // the answer bank handles it
]

// Job boards put asterisks and translated requirement badges in the label.
// Strip only those suffixes: other parentheses can specify a city, currency,
// or the person whose details the form asks for.
const LABEL_DECORATION = /[\s:*✱✲✳∗﹡＊]+$/u
const REQUIREMENT = /(?:\s+|[✱*([＊]\s*)(?:required|optional|highly recommended|pflichtfeld|erforderlich|freiwillig|obligatori[oa]|requerid[oa]|opcional|obligatoire|facultati(?:f|ve)|optionnel(?:le)?|requise?|obbligatori[oa]|facoltativ[oa]|opzionale|(?:niet )?verplicht|optioneel|wymagan[eya]|obowiązkow[eya]|opcjonaln[eya]|obrigatóri[oa])\s*[)\]]?$/u

const LABEL_ALIASES = new Map([
  ['location (city)', 'city'],
  ['town', 'city'],
  ['confirm your email', 'email'],
  ['confirm email', 'email'],
  ['portfolio link', 'portfolio'],
  ['headline', 'job title'],
])

/** The profile's value for a field whose whole label names a known field ("Email", "LinkedIn URL"); undefined otherwise. */
export function profileValueFor(label: string, profile: Profile, kind?: string): string | undefined {
  // A keyword inside a question is not a field identity. Unknown phrasings
  // are left for the person (or their AI), including technology-specific years.
  const clean = label.normalize('NFC').toLowerCase().replace(/\s+/g, ' ').trim()
    .replace(LABEL_DECORATION, '').replace(REQUIREMENT, '').replace(LABEL_DECORATION, '')
  const direct = LABEL_ALIASES.get(clean) ?? clean
  if (!/^(first name|given name|last name|family name|surname|full name|name|your name|legal name|email|e-mail|email address|phone|phone number|mobile|mobile number|contact number|github|github url|portfolio|portfolio url|work samples|website|personal site|personal website|blog|url|current city|city|current location|location|country|country of residence|current title|current role|current position|job title|current company|current employer|notice period|time zone|timezone|total years of experience|years of experience|english level|skills|technologies|tech stack)$/.test(direct)) return profileFieldValue(clean, profile, kind)
  for (const rule of RULES) {
    if (rule.test.test(direct)) {
      const v = rule.value(profile)
      if (v && v.trim()) return v.trim()
      return undefined // matched a known field but the profile has no value: don't fall through
    }
  }
  return undefined
}

/** Labels that identify the CV upload field. */
export const RESUME_FILE_RE = /resume|\bcv\b|curriculum/i
export const COVER_LETTER_FILE_RE = /\b(?:(?:_systemfield_)?cover(?:ing)?[\s_-]*letter(?:[_-]?text)?|motivation[\s_-]*letter|letter\s+of\s+motivation|bewerbungsanschreiben|anschreiben|motivationsschreiben|lettre\s+de\s+motivation|carta\s+de\s+(?:presentaci[oó]n|apresenta[çc][ãa]o|motiva[çc][ãa]o|motivaci[oó]n)|lettera\s+di\s+(?:presentazione|motivazione)|motivatiebrief|sollicitatiebrief|list\s+motywacyjny)\b/i

/**
 * Fields never auto-answered (equal-opportunity and personal surveys, incl. UK/EU
 * monitoring: religion or belief, marital / civil partnership, pregnancy and
 * maternity, national origin, caste, indigenous identity, neurodiversity, health
 * conditions, caring duties, social background, schooling type): they stay with the person. Stems match at a word start ("Veteran status", "ethnicity");
 * short words match whole only, so "embrace", "trace", "manage" and "Latin
 * America" don't.
 */
export const DEMOGRAPHIC_RE =
  /\b(?:gender|transgender|veteran|disabilit|disabled|ethnic|hispanic|lgbt|pronoun|sexual\s+orientation|religio|marital|civil\s+partner|pregnan|maternity|national\s+origin|caste|underrepresented|under-represented|sexuality|year\s+of\s+birth|how\s+old|indigenous|aboriginal|torres\s+strait|first\s+nations|neurodiver|visible\s+minorit|(?:long[-\s]?term|health)\s+condition|caring\s+responsib|socio[-\s]?economic|type\s+of\s+school)|\b(?:races?|racial|sex|age|dob|date\s+of\s+birth|birth\s*date|latin[aox]|latine|belief\s+system|(?:religion|religious)\s+(?:or|and)\s+belief)\b/i

/** A question whose answer depends on the job ("why us?", "describe a project"): a saved answer is reused only for the same job. */
export function needsContext(question: string): boolean {
  return /\b(why|describe|explain|tell|discuss|example|experience|project|cover\s*letter|motivat|interest|fit|strength|achievement|challenge|supporting\s*statement|personal\s*statement|additional\s*information|anything\s*else|message|background|suitability|qualifications|this\s+(role|position|company)|our\s+(company|team)|what\s+makes|how\s+would)\w*/i.test(question)
}
