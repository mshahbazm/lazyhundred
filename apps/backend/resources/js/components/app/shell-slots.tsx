/** Pages fill the frame's top bar with search, actions and extra breadcrumb levels. */
import { createContext, useContext, useLayoutEffect, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

/** One level of the breadcrumbs: a dashboard path (pageHref) makes it a link. */
export type Crumb = { label: string; to?: string }

type Spots = {
  sidebar: HTMLElement | null
  search: HTMLElement | null
  bar: HTMLElement | null
  setCrumbs: (crumbs: Crumb[]) => void
}

const ShellSpots = createContext<Spots>({ sidebar: null, search: null, bar: null, setCrumbs: () => undefined })

export const ShellSpotsProvider = ShellSpots.Provider

/** Extra guidance for the current page, just above the account menu. */
export function ShellSidebar({ children }: { children: ReactNode }) {
  const { sidebar } = useContext(ShellSpots)
  return sidebar ? createPortal(children, sidebar) : null
}

/** A centered field on wide screens, a full row under the breadcrumbs on smaller ones. */
export function ShellBarSearch({ children }: { children: ReactNode }) {
  const { search } = useContext(ShellSpots)
  return search ? createPortal(children, search) : null
}

/** Draws its children at the right end of the top bar. */
export function ShellBarActions({ children }: { children: ReactNode }) {
  const { bar } = useContext(ShellSpots)
  return bar ? createPortal(children, bar) : null
}

/**
 * The page's own levels in the breadcrumbs, after its section (which then links back to the section):
 * Jobs › a job's title. Set before the frame paints, so the bar never shows the section alone first.
 */
export function ShellCrumbs({ crumbs }: { crumbs: Crumb[] }) {
  const { setCrumbs } = useContext(ShellSpots)
  const key = JSON.stringify(crumbs)
  useLayoutEffect(() => {
    setCrumbs(crumbs)
    return () => setCrumbs([])
    // The levels as text: a new array with the same levels changes nothing.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, setCrumbs])
  return null
}
