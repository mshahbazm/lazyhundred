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
import { LockKeyholeIcon, SearchIcon, SlidersHorizontalIcon } from 'lucide-react'
import { Fragment, useEffect, useEffectEvent, useMemo, useRef, useState } from 'react'
import { EmptyState, LoadingRows, Spinner } from '@/components/app/page'
import type { SignInProvider } from '@/components/app/sign-in-form'
import { ShellBarActions, ShellBarSearch } from '@/components/app/shell-slots'
import { BrowseHeading, BrowseLinks, browsePages } from '@/components/jobs/browse'
import { ActiveFilters, activeChips, FilterPanel, LocationFilter, type SetSearch } from '@/components/jobs/filters'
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
  if (page?.filter) return readJobsSearch({ [page.filter]: page.value, sort: 'posted' })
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
  const { jobs: t, support } = useT()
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
    if (Object.keys(address).length) return null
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
    if (!start && firstVisit && !search.sort && !search.q && !/^[A-Z]{2}$/.test(savedSearch.country)) {
      // Keep this visit interruptible so it can't overwrite a filter picked while it loads.
      setPending({ search: address, delay: 0 })
    }
    // Once, on arrival.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  // From then on, what is on screen is what a reload brings back.
  useEffect(() => {
    // Exploring a category, country or employer shouldn't replace the person's usual search.
    if (!waiting && !page && !address.employer) rememberJobsSearch(address)
  }, [address, waiting, page])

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
    const { q, phrase, sort } = editSearch(search, words, {})
    go(readJobsSearch({ q, phrase, sort }))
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
  // Saved jobs need an account: a guest gets the list alone.
  const me = useMaybeMe()
  const recentOnly = !!address.postedWithinDays && address.postedWithinDays * 24 <= delayHours
  const locked = jobs.earlyAccess

  const personalized = !!me && matchSetup === ''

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
            <SortSelect personalized={personalized} value={search.sort} words={!!search.q} set={set} inBar />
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
              forYou={!waiting && !pending && !box.typing && (search.sort ? search.sort === 'forYou' : !search.q)}
            />
            <ActiveFilters chips={chips} set={set} onReset={reset} />

            {waiting ? (
              <LoadingRows rows={8} />
            ) : (
              <>
                {locked && (
                  <p className="flex flex-col items-start gap-1 text-sm text-muted-foreground">
                    <Link
                      href={pageHref('/pro')}
                      title={support.earlyBody(locked.days)}
                      className="inline-flex items-center gap-1.5 font-medium text-brand-strong hover:underline"
                    >
                      <LockKeyholeIcon aria-hidden className="size-3.5" />
                      {support.earlyCount(f.number(locked.count) + (locked.more ? '+' : ''), locked.count === 1)}
                    </Link>
                    <span>{support.hiddenJobs}</span>
                  </p>
                )}
                {recentOnly && (
                  <Button variant="outline" onClick={() => set({ postedWithinDays: undefined })}>
                    {support.olderJobs}
                  </Button>
                )}
                <JobList
                  jobs={jobs}
                  browsePath={!me ? page?.path : undefined}
                  onRetry={() => go(address, 0)}
                  paused={!!pending || box.typing || composing}
                  homeCountry={search.from ?? homeCountry}
                  onReset={chips.length ? reset : undefined}
                />
              </>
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
            <div className="border-b pb-4">
              <SortSelect personalized={personalized} value={search.sort} words={!!search.q} set={set} />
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

/** The order. With search words, "best match" is offered and is the default (no sort in the address). */
function SortSelect({
  value,
  words,
  set,
  inBar,
  personalized,
}: {
  value: JobsSearch['sort']
  words: boolean
  set: SetSearch
  inBar?: boolean
  personalized: boolean
}) {
  const t = useT().jobs
  const items = [
    ...(words ? [{ value: 'relevance', label: t.sorts.relevance }] : []),
    { value: 'forYou', label: personalized ? t.sorts.forYou : t.sorts.default },
    { value: 'newest', label: t.sorts.newest },
    { value: 'posted', label: t.sorts.posted },
  ]
  const fallback = words ? 'relevance' : 'forYou'
  return (
    <Select
      items={items}
      value={value ?? fallback}
      onValueChange={(v) =>
        set({ sort: v === 'posted' || v === 'newest' || (v === 'forYou' && words) ? v : undefined })
      }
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
          <SelectItem key={item.value} value={item.value}>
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
  const { jobs: t, common, browse, profile } = useT()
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
          {recommended && (
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-lg tracking-tight">{t.recommended}</h2>
                <p className="text-sm text-muted-foreground">{t.basedOnProfile}</p>
              </div>
              <Link
                href={pageHref('/profile')}
                className="rounded text-sm font-medium text-brand-strong hover:underline focus-ring"
              >
                {profile.editProfile}
              </Link>
            </div>
          )}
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
            ) : (
              <p className="py-4 text-center text-sm text-muted-foreground">{t.end}</p>
            ))}
        </>
      )}
    </InfiniteScroll>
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
