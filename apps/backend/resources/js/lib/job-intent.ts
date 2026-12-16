import { INFERRED_FILTERS, join, readJobsSearch, split, type JobsSearch } from './jobs'
import { countryList } from './places'

// Restrict hard filters to explicit English phrases. Leave occupations, skills and
// ambiguous terms (e.g. "lead generation", "hybrid cloud") to semantic search.
type Field = (typeof INFERRED_FILTERS)[number]
const choices: [RegExp, 'workplaceType' | 'seniority' | 'employmentType', string][] = [
  [
    /\b(?:(?:fully |100% )?remote(?:ly|[ -]first)?(?! (?:sensing|control|access|desktop|monitoring|procedure)\b)|work(?:ing)? from home|wfh)\b/gi,
    'workplaceType',
    'REMOTE',
  ],
  [/\bhybrid(?! (?:cloud|vehicles?|engines?|mobile|apps?)\b)\b/gi, 'workplaceType', 'HYBRID'],
  [/\bon[ -]?site\b/gi, 'workplaceType', 'ONSITE'],
  [/\b(?:senior(?! (?:care|living|citizens?|services)\b)|sr)\b\.?/gi, 'seniority', 'senior'],
  [/\b(?:junior|jr|entry[ -]level)\b\.?/gi, 'seniority', 'entry'],
  [/\bmid[ -]level\b/gi, 'seniority', 'mid'],
  [/\bfull[ -]?time\b/gi, 'employmentType', 'FULL_TIME'],
  [/\bpart[ -]?time\b/gi, 'employmentType', 'PART_TIME'],
  [
    /\b(?:freelance|contractor|(?<!smart )contract(?! (?:manager|management|law|specialist|administrator|negotiator)\b))\b/gi,
    'employmentType',
    'CONTRACTOR',
  ],
  [/\binternships?\b/gi, 'employmentType', 'INTERN'],
]

const places = new Map<string, string>([
  ['uk', 'GB'],
  ['usa', 'US'],
  ['us', 'US'],
  ['united states of america', 'US'],
  ['europe', 'EUROPE'],
  ['north america', 'NORTH_AMERICA'],
  ['africa', 'AFRICA'],
  ['latin america', 'LATAM'],
  ['latam', 'LATAM'],
  ['asia pacific', 'APAC'],
  ['apac', 'APAC'],
  ['mena', 'MENA'],
  ['emea', 'EMEA'],
])
// Match whole names before splitting lists, so "Trinidad and Tobago" stays one country.
let placePatterns: { phrase: RegExp; name: RegExp } | undefined
function placeNames() {
  if (placePatterns) return placePatterns
  for (const { name, code } of countryList('en')) {
    places.set(name.toLowerCase(), code)
    if (name.includes('&')) places.set(name.toLowerCase().replaceAll('&', 'and'), code)
  }
  const names = [...places.keys()]
    .sort((a, b) => b.length - a.length)
    .map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
  const name = String.raw`\b(?:${names.join('|')})(?![\p{L}\d])`
  const list = String.raw`(?:the )?${name}(?:(?:, | and | or )(?:the )?${name})*`
  const prep = 'i live in|(?:(?:i can |can )?(?:apply(?: to)?|work(?:ing)?) )?from|(?:based )?in'
  placePatterns = { phrase: new RegExp(String.raw`\b(${prep}) (${list})`, 'giu'), name: new RegExp(name, 'giu') }
  return placePatterns
}

// Only a named currency and period (or an annual shorthand like $90k).
// The board accepts a minimum, so take the low end of an explicit range.
const pay =
  /(?:(?:paying|that pays?|earning|salary of|at) )?(?:(?:at least|over|above|minimum(?: of)?) )?(usd|eur|gbp|[$€£])\s*(\d{1,3}(?:,\d{3})+|\d+)(k)?\+?(?:\s*(?:[-–]|to)\s*(?:[$€£]|usd|eur|gbp)?[\d,]+k?)?(?:\s*(?:\/\s*|per |an? )?(hour(?:ly)?|hr|month(?:ly)?|mo|year(?:ly)?|yr|annually))?(?![.,]\d|\w|\s*(?:\/|per |a )(?:day|week))/gi
const posted =
  /\b(?:posted |added )?(?:(?:in |within )?(?:the )?(?:last|past) (24 hours?|1 day|3 days|7 days|30 days|week|month)|today|this week)\b/gi

const negative =
  /\b(?:not|no|non|without|except|exclude|excluding|avoid|don['’]t|up to|under|less than|at most|max(?:imum)?)(?: (?:looking for|interested in|need|want|require))?(?: an?| any)?[ -](?:(?:remote|on[ -]?site|hybrid|full[ -]time|part[ -]time) (?:or|and) )?$/i

function parse(phrase: string): JobsSearch {
  const found: JobsSearch = {}
  let rest = phrase.replace(/\s+/g, ' ')
  // Mark matches so adjoining words like "and" can be dropped without
  // changing "research and development" or punctuation in C++, .NET, etc.
  function take(pattern: RegExp, apply: (m: RegExpMatchArray) => boolean) {
    const source = rest
    let end = 0
    let result = ''
    for (const m of source.matchAll(pattern)) {
      const start = m.index!
      if (negative.test(source.slice(0, start)) || !apply(m)) continue
      result += source.slice(end, start) + ' ~ '
      end = start + m[0].length
    }
    rest = result + source.slice(end)
  }

  if (/\b(?:in|from) /i.test(rest)) {
    const { phrase: location, name } = placeNames()
    take(location, ([, prep, list]) => {
      const codes = Array.from(list.matchAll(name), ([place]) => places.get(place.toLowerCase())!)
      if (/from$|live in$/i.test(prep)) {
        if (codes.length !== 1 || codes[0].length !== 2 || found.from) return false
        found.from = codes[0]
      } else {
        found.location = join([...split(found.location), ...codes])
      }
      return true
    })
  }
  take(pay, ([, currency, amount, k, unit]) => {
    if (found.minPay || (!unit && !k)) return false
    const value = Number(amount.replaceAll(',', '')) * (k ? 1000 : 1)
    if (value < 1 || value > 100_000_000) return false
    found.minPay = value
    found.payCurrency =
      currency === '$' ? 'USD' : currency === '€' ? 'EUR' : currency === '£' ? 'GBP' : currency.toUpperCase()
    found.payUnit = /^h/i.test(unit) ? 'HOUR' : /^m/i.test(unit) ? 'MONTH' : 'YEAR'
    return true
  })
  take(posted, ([when]) => {
    found.postedWithinDays = /month|30/i.test(when) ? 30 : /week|7/i.test(when) ? 7 : /3 days/i.test(when) ? 3 : 1
    return true
  })
  take(/\b(?:with |offers? |offering )?visa sponsorship\b(?! (?:not|is not|unavailable))/gi, () => (found.visa = true))
  take(
    /\b(?:no|without|exclude|excluding|hide) (?:staffing |recruitment )?agencies\b/gi,
    () => (found.hideAgencies = true),
  )
  for (const [pattern, key, value] of choices) {
    take(pattern, () => {
      found[key] = join([...split(found[key]), value])
      return true
    })
  }

  if (!Object.keys(found).length) return { q: phrase }
  const q = rest
    .replace(/^(?:i(?:'m| am) )?(?:looking for|find me|show me|find|show|i want) (?:an? )?/i, '')
    .replace(/\b(?:jobs?|roles?|positions?)\b/gi, ' ')
    .replace(/\b(?:and|or|with|that are|only|for|as a|as an)\s*(?=~)|~\s*(?:and|or|only|for(?: an?)?|as an?)\b/gi, ' ')
    .replace(/~|[,;]+/g, ' ')
    .replace(/[.?!]+\s*$/, '')
    .replace(/\s+/g, ' ')
    .trim()
  return readJobsSearch({ ...found, q, phrase })
}

// A change to any part of pay makes the entire pay filter a manual choice.
function touched(key: Field, patch: JobsSearch) {
  return key in patch || (key === 'minPay' && ('payUnit' in patch || 'payCurrency' in patch || 'hasPay' in patch))
}

function sameFilter(key: Field, before: JobsSearch, after: JobsSearch) {
  return (
    before[key] === after[key] &&
    (key !== 'minPay' || (before.payUnit === after.payUnit && before.payCurrency === after.payCurrency))
  )
}

/** The address remembers which filters belong to the text. A manual choice
 * always wins, including an explicit dismissal of a still-present phrase. */
export function editSearch(current: JobsSearch, words: string | undefined, patch: JobsSearch): JobsSearch {
  const next = { ...current }
  const auto = new Set(split<Field>(current.auto))
  if (words !== (current.phrase ?? current.q)) {
    const previous = current.phrase ? parse(current.phrase) : {}
    const detected = words ? parse(words) : {}
    next.q = detected.q
    next.phrase = detected.phrase
    for (const key of INFERRED_FILTERS) {
      if (auto.delete(key)) {
        delete next[key]
        if (key === 'minPay') {
          delete next.payUnit
          delete next.payCurrency
        }
      } else if (touched(key, current) || sameFilter(key, previous, detected)) {
        continue
      }
      if (detected[key] !== undefined) {
        Object.assign(next, { [key]: detected[key] })
        if (key === 'minPay') {
          next.payUnit = detected.payUnit
          next.payCurrency = detected.payCurrency
        }
        auto.add(key)
      }
    }
  }
  for (const key of auto) if (touched(key, patch)) auto.delete(key)
  return readJobsSearch({ ...next, auto: join([...auto]), ...patch })
}
