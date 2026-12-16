// Turns a failure into a sentence in the person's language. Pure (no React), so
// the side panel (with useContent) and the content script (with the i18n
// bridge) word failures the same way.

import { Failure, type FailureInfo } from '../lib/types'
import type { tLocale } from './locales'

type Strings = Pick<tLocale['common'], 'failures' | 'apiFailures'>

/** The person-facing text for anything thrown or sent back as a failure:
 *  - a failure from our API (lib/api.ts `ApiFailure`, or a `FailureInfo`
 *    carrying its `api` code) is worded from that code;
 *  - a `Failure`, or its plain `FailureInfo` form from another context,
 *    is worded from its code, with any technical detail appended;
 *  - anything else keeps its own message (a screen already worded it), or
 *    becomes the generic "something went wrong". */
export function failureText(t: Strings, e: unknown): string {
  const api = apiCode(e, t)
  if (api) return t.apiFailures[api]
  const info = e instanceof Failure ? e.info() : isFailureInfo(e, t) ? e : null
  if (info?.api && info.api in t.apiFailures) return t.apiFailures[info.api as keyof Strings['apiFailures']]
  if (!info) return e instanceof Error ? e.message : typeof e === 'string' && e ? e : t.failures.unknown
  if (info.code === 'unknown') return info.detail || t.failures.unknown
  const text = t.failures[info.code]
  return info.detail ? `${text} (${info.detail})` : text
}

function isFailureInfo(e: unknown, t: Strings): e is FailureInfo {
  if (!e || typeof e !== 'object' || e instanceof Error) return false
  const code = (e as { code?: unknown }).code
  return typeof code === 'string' && code in t.failures
}

/** The code of an `ApiFailure`, matched by name so the content bundle needn't import lib/api. */
function apiCode(e: unknown, t: Strings): keyof Strings['apiFailures'] | null {
  if (!(e instanceof Error) || e.name !== 'ApiFailure') return null
  const code = (e as { code?: unknown }).code
  return typeof code === 'string' && code in t.apiFailures ? (code as keyof Strings['apiFailures']) : null
}
