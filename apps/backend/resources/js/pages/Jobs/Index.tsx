/**
 * /jobs: search the job directory (handlers/jobpages), signed in or not. Words, filters and order live in the
 * address, so a search can be shared and survives a reload; each change is a visit that keeps the
 * page and starts the list over. The list grows a page at a time as you scroll (<InfiniteScroll>
 * over the server's cursor).
 * The page fills the panel: search, job location and order in the top bar, then the filters
 * and the list side by side, each scrolling on its own (on wide screens; the filters are a sheet on
 * small ones). Find jobs / Saved sit at the right of the top bar. A guest's search stops after its first
 * jobs, with a card asking them to sign in for the rest.
 */
import { InfiniteScroll, Link, router, usePage } from '@inertiajs/react'
import { ArrowUpRightIcon, SearchIcon, SlidersHorizontalIcon, SparklesIcon } from 'lucide-react'
import { Fragment, useEffect, useEffectEvent, useMemo, useRef, useState } from 'react'
import { EmptyState, LoadingRows, Spinner } from '@/components/app/page'
import type { SignInProvider } from '@/components/app/sign-in-form'
import { ShellBarActions, ShellBarSearch } from '@/components/app/shell-slots'
import { BrowseHeading, BrowseLinks, browsePages } from '@/components/jobs/browse'
import { ActiveFilters, activeChips, FilterPanel, LocationFilter, Toggle, type SetSearch } from '@/components/jobs/filters'
import { useJobFormat } from '@/components/jobs/format'
import { JobBanner } from '@/components/jobs/job-banner'
import { JobRow } from '@/components/jobs/job-parts'
import { MatchPrompt, type MatchSetup } from '@/components/jobs/match-prompt'
import { JobTabs } from '@/components/jobs/job-tabs'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Sheet, SheetContent, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useT } from '@/i18n'
import {
  homeCountryOf,
  initialJobsSearch,
  jobsQuery,
  readJobsSearch,
  rememberJobsSearch,
  type JobsSearch,
} from '@/lib/jobs'
import { editSearch } from '@/lib/job-intent'
import { pageHref, useMaybeMe } from '@/lib/me'
import { keepGuessedCountry } from '@/lib/places'
import type { JobListPage, SavedSearch } from '@/types/jobs'

// employer: the one employer the search is narrowed to, by name (null when none, or unknown).
type Props = {
  delayHours: number
  jobs: JobListPage
  providers?: SignInProvider[]
  matchSetup: MatchSetup
  savedSearch: SavedSearch
  employer: { id: string; name: string } | null
}

/** The address's filters (what the server read too; anything it couldn't read is dropped here as well). */
function searchOf(url: string, page?: (typeof browsePages)[number]): JobsSearch {
  if (page?.filter) return readJobsSearch({ [page.filter]: page.value, sort: 'newest' })
  const query = new URLSearchParams(url.split('?')[1] ?? '')
  query.delete('cursor')
  return readJobsSearch(Object.fromEntries(query))
}

const FILTER_PAUSE_MS = 350

type SearchRequest = { search: JobsSearch; delay: number }

/** A filter is visible immediately. Coalesce a burst of clicks before sending
 * it, and abort only this list's request if the user changes their mind. */
function useListRequest(request: SearchRequest | null, typing: boolean, finish: (completed: SearchRequest) => void) {
  const done = useEffectEvent(finish)
  useEffect(() => {
    if (!request || typing) return
    let active = true
    let cancel: (() => void) | undefined
    const timer = setTimeout(() => {
      // Both only and reset trigger partial responses. Leaving a permanent
      // page needs a full response to replace its title and canonical link.
      const partial = location.pathname === '/'
      router.get(pageHref('/jobs'), request.search, {
        only: partial ? ['jobs', 'delayHours'] : [],
        preserveState: true,
        preserveScroll: true,
        // Keep the landing page in history. Inertia updates server head tags on navigation.
        replace: partial,
        reset: partial ? ['jobs'] : [],
        onBeforeUpdate: scrollToResults,
        onCancelToken: (token) => {
          cancel = token.cancel
        },
        onFinish: () => {
          if (active) done(request)
        },
      })
    }, request.delay)
    // A slow navigation must not be interrupted by a queued filter.
    const stop = router.on('before', ({ detail: { visit } }) => {
      if (!visit.async && !visit.preserveState && visit.url.pathname !== location.pathname) {
        clearTimeout(timer)
        if (!cancel) done(request)
      }
    })
    return () => {
      active = false
      stop()
      clearTimeout(timer)
      cancel?.()
    }
  }, [request, typing])
}

function scrollToResults() {
  document.getElementById('main')?.scrollTo(0, 0)
  document.getElementById('job-results')?.scrollTo(0, 0)
}

/** How long the words wait after the last key before the list follows them. */
const TYPING_PAUSE_MS = 500

/**
 * The search box's words. While the person types, the box is the truth and the address follows a
 * pause later; the answer to that visit never writes back into the box, which would drop the words
 * (or the space) typed since it left. Words that change anywhere else (back button, a shared link,
 * the filters remembered on arrival) replace what the box shows.
 */
function useTypedWords(inAddress: string | undefined) {
  const [text, setText] = useState(inAddress ?? '')
  // What the address last held, and the words it holds or is about to hold (what we last sent).
  const [seen, setSeen] = useState(inAddress)
  const [sent, setSent] = useState(inAddress)
  if (inAddress !== seen) {
    setSeen(inAddress)
    // The address moved to words we didn't send: those replace the box.
    if (inAddress !== sent) {
      setSent(inAddress)
      setText(inAddress ?? '')
    }
  }
  // Read by the address's own rule (trimmed, capped), so what is sent equals what comes back.
  const words = readJobsSearch({ q: text }).q
  return { text, setText, words, typing: words !== sent, sending: setSent }
}

export default function JobsPage({
  delayHours,
  jobs,
  savedSearch,
  employer,
  matchSetup,
  providers,
}: Props) {
  const { jobs: t } = useT()
  const me = useMaybeMe()
  const f = useJobFormat()
  const url = usePage().url
  const path = url.split('?')[0]
  const page = browsePages.find((page) => page.path === path)
  const address = useMemo(() => searchOf(url, page), [url, page])
  const homeCountry = homeCountryOf(savedSearch)
  const [sheet, setSheet] = useState(false)

  // Links and reloads already carry the search. Only a first arrival without a search cookie
  // needs the profile (or the old local preference). Back must keep even a bare address as it was.
  const [start] = useState(() => {
    if (!me || Object.keys(address).length) return null
    const next = initialJobsSearch(savedSearch)
    return Object.keys(next).length ? next : null
  })
  // A second click while the last request is in flight must include the first choice too.
  const [pending, setPending] = useState<SearchRequest | null>(start ? { search: start, delay: 0 } : null)
  const [waiting, setWaiting] = useState(start !== null)
  const current = waiting && start ? start : address
  const search = pending?.search ?? current
  useEffect(() => {
    const firstVisit = keepGuessedCountry()
    if (!start && firstVisit && !search.sort && !search.forMe && !search.q && !/^[A-Z]{2}$/.test(savedSearch.country)) {
      // Keep this visit interruptible so it can't overwrite a filter picked while it loads.
      setPending({ search: address, delay: 0 })
    }
    // Once, on arrival.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  // Members keep their usual filters when they return to the board.
  useEffect(() => {
    // Exploring a category, country or employer shouldn't replace the person's usual search.
    if (me && !waiting && !page && !address.employer) rememberJobsSearch(address, delayHours)
  }, [address, waiting, page, me, delayHours])

  // Every visit carries the words as typed, so a filter picked mid-sentence doesn't drop them.
  const box = useTypedWords(current.phrase ?? current.q)
  const { words, sending } = box
  const [composing, setComposing] = useState(false)
  useListRequest(pending, box.typing || composing, (completed) => {
    if (pending !== completed) return
    setWaiting(false)
    setPending(null)
  })
  function go(next: JobsSearch, delay = FILTER_PAUSE_MS) {
    sending(next.phrase ?? next.q)
    // Toggling a filter straight back off can reuse all the loaded pages.
    setPending(delay && !waiting && jobsQuery(next) === jobsQuery(address) ? null : { search: next, delay })
  }
  const set: SetSearch = (patch) => go(editSearch(search, words, patch))
  const reset = () => {
    const { q, phrase, sort, forMe } = editSearch(search, words, {})
    go(readJobsSearch({ q, phrase, sort, forMe }))
  }
  // An earlier response can change the filters while typing. Use the latest ones without
  // restarting the pause, which is measured from the last keystroke.
  const runSearch = useEffectEvent(() => go(editSearch(search, words, {}), 0))
  useEffect(() => {
    if (!box.typing || composing) return
    const timer = setTimeout(runSearch, TYPING_PAUSE_MS)
    // A slow navigation can leave this page mounted past the pause. Don't interrupt it.
    const stop = router.on('before', ({ detail: { visit } }) => {
      if (!visit.async && visit.url.pathname !== location.pathname) clearTimeout(timer)
    })
    return () => {
      clearTimeout(timer)
      stop()
    }
  }, [box.text, box.typing, composing])
  // Explicit search skips the typing delay. If live results are already there, just return to the top.
  function submitSearch() {
    if (box.typing || jobs.tooSlow || pending?.delay) go(editSearch(search, words, {}), 0)
    scrollToResults()
  }
  const chips = activeChips(search, t, f, employer?.name)

  return (
    <>
      {me && (
        <ShellBarActions>
          <JobTabs current="find" />
        </ShellBarActions>
      )}
      <ShellBarSearch>
        <div className="flex items-center gap-2">
          <div
            role="search"
            className="flex min-w-0 flex-1 items-center rounded-full border border-input bg-background pr-1 shadow-xs transition-shadow focus-within:border-brand/50 focus-within:ring-3 focus-within:ring-brand/10 lg:pr-2"
          >
            <form
              id="job-search"
              className="min-w-0 flex-1"
              onSubmit={(event) => {
                event.preventDefault()
                submitSearch()
                if (window.matchMedia('(pointer: coarse)').matches) event.currentTarget.querySelector('input')?.blur()
              }}
            >
              <label className="flex h-11 cursor-text flex-col justify-center rounded-full px-4 transition-colors hover:bg-muted/60 focus-within:bg-brand-wash lg:h-15 lg:px-6">
                <span className="hidden text-xs font-semibold lg:block">{t.what}</span>
                <Input
                  type="search"
                  enterKeyHint="search"
                  maxLength={200}
                  value={box.text}
                  onChange={(e) => box.setText(e.target.value)}
                  onCompositionStart={() => setComposing(true)}
                  onCompositionEnd={() => setComposing(false)}
                  placeholder={t.describeSearch}
                  aria-label={t.searchLabel}
                  className="h-5 truncate rounded-none border-0 p-0 focus-visible:ring-0"
                />
              </label>
            </form>
            <div className="hidden h-8 w-px bg-input lg:block" />
            <div className="relative hidden w-[27%] min-w-36 max-w-56 lg:block">
              <label htmlFor="job-location" className="absolute top-3 left-5 cursor-text text-xs font-semibold">
                {t.where}
              </label>
              <LocationFilter
                id="job-location"
                compact
                search={search}
                set={set}
                className="h-15 flex-nowrap rounded-full border-0 px-5 pt-6 pb-2 hover:bg-muted/60 focus-within:bg-brand-wash focus-within:ring-0"
              />
            </div>
            <div className="hidden h-8 w-px bg-input lg:block" />
            <SortSelect search={search} set={set} inBar />
            <Button
              type="submit"
              form="job-search"
              variant="brand"
              size="icon-lg"
              aria-label={t.searchLabel}
              className="rounded-full lg:size-11"
            >
              {pending ? <Spinner className="size-5" /> : <SearchIcon className="size-5" strokeWidth={2.4} />}
            </Button>
          </div>
          <Button variant="outline" size="lg" className="h-11 rounded-full lg:hidden" onClick={() => setSheet(true)}>
            <SlidersHorizontalIcon />
            <span className="sr-only sm:not-sr-only">{t.filters}</span>
            {chips.length > 0 && (
              <span className="rounded-full bg-brand px-1.5 text-xs text-brand-foreground tabular-nums">
                {chips.length}
              </span>
            )}
          </Button>
        </div>
      </ShellBarSearch>

      <div className="flex-1 bg-job-results md:flex md:min-h-0">
        {/* The gutter keeps room for the scrollbar, so it never sits over the filters. */}
        <aside
          scroll-region=""
          aria-label={t.filters}
          className="hidden w-72 shrink-0 overflow-y-auto overscroll-contain border-r bg-background px-5 pt-2 pb-6 [scrollbar-gutter:stable] [scrollbar-width:thin] lg:block"
        >
          <div className="pt-3 pb-1">
            <ForMeToggle search={search} set={set} />
          </div>
          <FilterPanel search={search} set={set} homeCountry={homeCountry} hideLocation />
          <BrowseLinks />
        </aside>

        <div
          id="job-results"
          scroll-region=""
          aria-busy={waiting || !!pending}
          className="min-w-0 flex-1 px-4 py-5 [scrollbar-gutter:stable] sm:px-6 md:overflow-y-auto"
        >
          <div className="space-y-4">
            {page && <BrowseHeading page={page} />}
            <MatchPrompt
              state={matchSetup}
              earlyDays={delayHours / 24}
              providers={providers ?? []}
              onReady={() => go(current, 0)}
              forYou={!waiting && !pending && !box.typing && search.forMe !== 'off' && (!search.q || search.sort === 'newest')}
            />
            <ActiveFilters chips={chips} set={set} onReset={reset} />

            {waiting ? (
              <LoadingRows rows={8} />
            ) : (
              <JobList
                jobs={jobs}
                browsePath={!me ? page?.path : undefined}
                onRetry={() => go(address, 0)}
                paused={!!pending || box.typing || composing}
                homeCountry={search.from ?? homeCountry}
                onReset={chips.length ? reset : undefined}
              />
            )}
          </div>
        </div>
      </div>

      <Sheet open={sheet} onOpenChange={setSheet}>
        <SheetContent side="right" className="gap-0 data-[side=right]:w-full">
          <SheetHeader className="border-b">
            <SheetTitle>{t.filters}</SheetTitle>
          </SheetHeader>
          <div className="min-h-0 flex-1 overflow-y-auto p-4">
            <div className="space-y-3 pb-1">
              <SortSelect search={search} set={set} />
              <ForMeToggle search={search} set={set} />
            </div>
            <FilterPanel search={search} set={set} homeCountry={homeCountry} />
            <BrowseLinks />
          </div>
          <SheetFooter className="flex-row border-t">
            {chips.length > 0 && (
              <Button variant="ghost" onClick={reset}>
                {t.reset}
              </Button>
            )}
            <Button className="flex-1" onClick={() => setSheet(false)}>
              {t.showJobs}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </>
  )
}

// The list lays out and scrolls its own parts inside the frame.
JobsPage.layout = { fill: true }

/** Profile matches first, on by default; the filters and the order still apply on top. */
function ForMeToggle({ search, set }: { search: JobsSearch; set: SetSearch }) {
  const t = useT().jobs
  const on = search.forMe !== 'off'
  return (
    <Toggle
      active={on}
      onClick={() => set({ forMe: on ? 'off' : undefined })}
      className="h-10 w-full justify-start gap-2 px-3 text-sm"
    >
      <SparklesIcon aria-hidden="true" className="size-4" />
      <span className="flex-1 text-left">{t.sorts.forMe}</span>
      <span className="text-xs font-normal">{on ? t.sorts.on : t.sorts.off}</span>
    </Toggle>
  )
}

/** The order: newest first, or the best match: for the search words, else (with "for me" on) for the person.
 * Without words, newest is the default and best match needs "for me". */
function SortSelect({ search, set, inBar }: { search: JobsSearch; set: SetSearch; inBar?: boolean }) {
  const t = useT().jobs
  const words = !!search.q
  const forMe = search.forMe !== 'off'
  const items = [
    { value: 'relevance', label: t.sorts.relevance },
    { value: 'newest', label: t.sorts.newest },
  ]
  const best = words ? search.sort !== 'newest' : forMe && search.sort === 'best'
  return (
    <Select
      items={items}
      value={best ? 'relevance' : 'newest'}
      onValueChange={(v) => set({ sort: v === 'newest' ? 'newest' : words ? undefined : 'best' })}
    >
      <SelectTrigger
        aria-label={t.sortLabel}
        className={
          inBar
            ? 'hidden w-[23%] min-w-36 max-w-44 gap-2 rounded-full border-0 px-5 hover:bg-muted/60 focus-visible:bg-brand-wash data-[size=default]:h-15 data-popup-open:bg-brand-wash lg:flex'
            : 'w-full'
        }
      >
        <span className="min-w-0 text-left">
          {inBar && <span className="block truncate text-xs font-semibold">{t.sortLabel}</span>}
          <SelectValue className="block truncate" />
        </span>
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={!inBar} className="min-w-44">
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value} disabled={item.value === 'relevance' && !words && !forMe}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function JobList({
  jobs,
  browsePath,
  paused,
  onRetry,
  homeCountry,
  onReset,
}: {
  jobs: JobListPage
  browsePath?: string
  paused: boolean
  onRetry: () => void
  homeCountry?: string
  onReset?: () => void
}) {
  // InfiniteScroll reloads asynchronously, outside the normal filter visit.
  // Stop its observer and its current page as soon as a new search starts.
  const cancelPage = useRef<(() => void) | null>(null)
  useEffect(() => {
    if (paused) cancelPage.current?.()
  }, [paused])
  const { jobs: t, common, browse } = useT()
  const recommended = !!useMaybeMe() && !!jobs.data[0] && 'id' in jobs.data[0] && !!jobs.data[0].recommended
  if (!jobs.data.length)
    return (
      <EmptyState
        className="border-solid bg-card"
        mood="concerned"
        title={jobs.tooSlow ? t.timeout : t.empty}
        description={jobs.tooSlow ? undefined : t.emptyBody}
        action={
          jobs.tooSlow ? (
            <Button variant="brand" disabled={paused} onClick={onRetry}>
              {paused && <Spinner />}
              {common.retry}
            </Button>
          ) : (
            onReset && (
              <Button variant="outline" onClick={onReset}>
                {t.reset}
              </Button>
            )
          )
        }
      />
    )
  const start = recommended ? jobs.data.findIndex((job) => 'id' in job && !job.recommended) : -1
  return (
    // The cursor stays out of the address: a reload starts the search from the top.
    <InfiniteScroll
      data="jobs"
      preserveUrl
      onlyNext
      buffer={180}
      manual={paused || jobs.tooSlow}
      next={
        jobs.tooSlow
          ? ({ fetch, loading }) => (
              <div
                role="status"
                className="flex flex-wrap items-center justify-center gap-3 py-4 text-sm text-muted-foreground"
              >
                {t.timeout}
                <Button variant="outline" disabled={paused || loading} onClick={() => fetch()}>
                  {loading && <Spinner />}
                  {common.retry}
                </Button>
              </div>
            )
          : undefined
      }
      params={{
        onCancelToken: ({ cancel }) => {
          cancelPage.current = cancel
        },
        onFinish: () => {
          cancelPage.current = null
        },
      }}
      itemsElement="#job-rows"
      loading={() => (
        <div className="flex justify-center py-4">
          <Spinner />
        </div>
      )}
    >
      {({ loading }) => (
        <>
          <ul
            id="job-rows"
            className="divide-y divide-border/70 overflow-hidden rounded-2xl border border-border/70 bg-card"
          >
            {jobs.data.map((job, i) => (
              <Fragment key={'id' in job ? job.id : 'locked-' + i}>
                {recommended && i === start && (
                  <li className="bg-job-results px-5 py-3">
                    <h2 className="text-sm font-semibold">{t.moreJobs}</h2>
                  </li>
                )}
                <JobRow job={job} country={homeCountry} />
              </Fragment>
            ))}
          </ul>
          {browsePath && jobs.nextCursor && !loading && !paused && !jobs.tooSlow && (
            <Link
              href={browsePath + '?cursor=' + encodeURIComponent(jobs.nextCursor)}
              className="mx-auto block w-fit rounded py-4 text-sm font-medium text-brand-strong hover:underline focus-ring"
            >
              {browse.next}
            </Link>
          )}
          {jobs.data.length > 0 &&
            !loading &&
            !jobs.nextCursor &&
            (jobs.signInForMore ? (
              <SignInForMore />
            ) : jobs.moreMatches ? (
              <MoreMatches shown={jobs.data.filter((job) => 'recommended' in job && job.recommended).length} />
            ) : (
              <p className="py-4 text-center text-sm text-muted-foreground">{t.end}</p>
            ))}
        </>
      )}
    </InfiniteScroll>
  )
}

/** The end of a Free list of matches when more are close to the profile: faded rows, and Pro shows them. */
function MoreMatches({ shown }: { shown: number }) {
  const all = useT()
  const t = all.jobs
  return (
    <div className="relative mt-4" role="region" aria-label={t.moreMatchesTitle}>
      <ul aria-hidden="true" className="divide-y divide-border/70 overflow-hidden rounded-2xl border border-border/70 bg-card opacity-60 blur-[2px] select-none">
        {[0.7, 0.55, 0.8].map((width, i) => (
          <li key={i} className="flex gap-4 px-5 py-5">
            <span className="size-11 shrink-0 rounded-lg bg-muted" />
            <span className="flex-1 space-y-2.5 pt-1">
              <span className="block h-3.5 rounded-full bg-muted" style={{ width: `${width * 100}%` }} />
              <span className="block h-3 w-1/3 rounded-full bg-muted" />
              <span className="block h-3 w-1/2 rounded-full bg-muted" />
            </span>
          </li>
        ))}
      </ul>
      <div className="absolute inset-0 grid place-items-center bg-gradient-to-b from-background/10 to-background/80 p-4">
        <div className="w-full max-w-xl">
          <JobBanner
            title={t.moreMatchesTitle}
            icon={SparklesIcon}
            button={
              <Button variant="brand" size="lg" className="h-10 px-4" nativeButton={false} render={<Link href={pageHref('/pro')} />}>
                {all.support.unlock}
                <ArrowUpRightIcon aria-hidden="true" />
              </Button>
            }
          >
            {t.moreMatchesBody(shown)}
          </JobBanner>
        </div>
      </div>
    </div>
  )
}

/** The end of a guest's search when more jobs match: signing in shows them all. */
function SignInForMore() {
  const all = useT()
  const t = all.jobs
  return (
    <div className="mt-4">
      <JobBanner title={t.guestMoreTitle} action={all.nav.signIn}>
        {t.guestMoreBody}
      </JobBanner>
    </div>
  )
}
