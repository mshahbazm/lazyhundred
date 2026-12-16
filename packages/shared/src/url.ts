/**
 * Query parameters that name the job on its page, so they are part of its
 * identity: a Greenhouse or Ashby board embedded in a company's site puts the
 * job id there (`/careers?gh_jid=123`), and without it every job of that
 * company is one page. Everything else in a query (utm_*, source, ref…) is
 * tracking and left out. Names match in any case. The ATSs' own names win
 * over the generic ones, which a page may also use for something else
 * (`?id=campaign&gh_jid=123`).
 */
const URL_KEY_PARAMS = [
  ['gh_jid', 'ashby_jid'],
  ['jobid', 'job_id', 'jid', 'id', 'reqid', 'req_id', 'requisitionid', 'postingid', 'positionid'],
] as const

/** One tier of URL_KEY_PARAMS as a pattern over `&` + the query: its first parameter there, name and value. */
const urlKeyParamPattern = (names: readonly string[]) => `&(${names.join('|')})=([^&]*)`

/**
 * Greenhouse's embedded form names the job `token` (`/embed/job_app?for=acme&token=123`),
 * and only there is a token the job: elsewhere it is a session or an invite. It ranks
 * after the ATS tier, before the generic one. Greenhouse job ids are unique across
 * companies, so `for` adds nothing. Patterns over the lower-cased host and the path.
 */
const GREENHOUSE_EMBED = { host: String.raw`(^|\.)greenhouse\.io$`, path: '^/embed/', params: ['token'] } as const

const TIERS = URL_KEY_PARAMS.map((names) => new RegExp(urlKeyParamPattern(names), 'i'))
const EMBED_TIERS = [TIERS[0]!, new RegExp(urlKeyParamPattern(GREENHOUSE_EMBED.params), 'i'), ...TIERS.slice(1)]
const isGreenhouseEmbed = (host: string, path: string) => new RegExp(GREENHOUSE_EMBED.host).test(host) && new RegExp(GREENHOUSE_EMBED.path).test(path)

/**
 * The identity of a job page: lower-cased host + path, no trailing slash, no
 * hash, and its job-naming query parameter (URL_KEY_PARAMS, GREENHOUSE_EMBED) as `?name=value`,
 * the name lower-cased. A job saved or applied to from any side lands on the
 * same row. The API computes the same key (apps/backend/joburl, in Go and in
 * Postgres): change them together.
 */
export function urlKey(url: string): string {
  try {
    const u = new URL(url)
    // From the raw text, as Postgres reads it (URL would re-encode the value).
    const query = /^[^#?]*\?([^#]*)/.exec(url)?.[1]
    const host = u.hostname.toLowerCase()
    const tiers = isGreenhouseEmbed(host, u.pathname) ? EMBED_TIERS : TIERS
    const kept = query === undefined ? undefined : tiers.map((re) => re.exec(`&${query}`)).find(Boolean)
    return host + u.pathname.replace(/\/+$/, '') + (kept ? `?${kept[1]!.toLowerCase()}=${kept[2]}` : '')
  } catch {
    return url.trim()
  }
}
