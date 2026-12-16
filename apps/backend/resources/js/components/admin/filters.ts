/**
 * An admin list's filters live in the page's address (the server reads them, handlers/admin*). Changing one
 * visits the same page with the new filters: a whole visit, so every prop comes back new and the list starts
 * again from its first page (only <InfiniteScroll>'s own partial reloads append). Not preserveState: the
 * scroller must start over too, or it carries the last filter's pages into the new list.
 */
import { router } from '@inertiajs/react'
import { usePendingSearch } from '@/lib/pending-search'

type Value = string | number | boolean | null | undefined

/**
 * Sets filters (undefined or empty clears one), keeping the others. `keepPage` keeps the page's own
 * state (an open filters sheet) and starts only the list over (its `rows` prop).
 */
export function useFilters<F extends Record<string, Value>>(current: F, keepPage = false) {
  const [pending, begin] = usePendingSearch<Partial<F>>()
  const filters = pending ?? current
  function set(patch: Partial<F>, reset = false) {
    const next = reset ? patch : { ...filters, ...patch }
    const query: Record<string, string> = {}
    for (const [key, value] of Object.entries(next)) {
      if (key === 'cursor' || value === undefined || value === null || value === '') continue
      query[key] = String(value)
    }
    router.get(window.location.pathname, query, {
      replace: true,
      onFinish: begin(next),
      ...(keepPage && { preserveState: true, reset: ['rows'] }),
    })
  }
  return [filters, set] as const
}

/** Clears every filter. */
export function clearFilters() {
  router.get(window.location.pathname, {}, { replace: true })
}

/** Whether any filter is set; `except` names those that always have a value (a list's order). */
export function isFiltered(filters: Record<string, Value>, except: string[] = []): boolean {
  return Object.entries(filters).some(
    ([key, value]) =>
      key !== 'cursor' && !except.includes(key) && value !== undefined && value !== null && value !== '',
  )
}
