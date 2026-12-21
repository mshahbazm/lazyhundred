// Jobs: the job directory from our crawler, filtered to the person (their kinds
// of work, the country they can apply from, the filters they pick), plus the
// jobs they saved. A job opens in our own layout; Apply opens the company's
// page, where the on-page panel fills the form and the person presses submit.
//
// Every active filter is on screen: the quick pills, and a removable chip for
// each choice made in the Filters sheet. The filters are a device preference
// (lib/store.ts `jobFilters`); the saved search (profile.jobSearch) seeds them.
// The list's first page is cached for the browser
// session (lib/jobQuery.ts), so the tab opens on the last list at once.
//
// Screens (useStack): root (list) → job (one job) · search (change picks).

import { Fragment, useEffect, useState } from 'react'
import { Bookmark, LockKeyhole, Search, SlidersHorizontal } from 'lucide-react'
import { cn } from '../../lib/cn'
import { activeRole } from '../../lib/jobQuery'
import * as api from '../../lib/api'
import { showToast } from '../toast'
import { useStore, useAccount } from '../hooks'
import { useContent } from '../../i18n'
import { type JobFilterPrefs, type JobListItem, type JobSearch, defaultJobFilters, normalizeJobFilters } from '../../lib/types'
import { Body, Button, RemovableChip, Segments, ScreenHead, TopBar, useStack } from '../ui'
import { Spinner } from '../wizard/shell'
import { WorkStep } from '../wizards/start'
import { JobsBanner } from './jobs/Banner'
import { ApplyTab } from './ApplyTab'
import { refreshQueue } from '../live'
import { useJobFeed, useSavedJobs } from './jobs/feed'
import { FiltersSheet, activeChips } from './jobs/FiltersSheet'
import { useFormat } from './jobs/format'
import { JobScreen } from './jobs/JobScreen'
import type { SetPrefs } from './jobs/PayFilter'

type View = 'forYou' | 'saved'

export function JobsTab({ guest, onGoProfile }: { guest: boolean; onGoProfile?: () => void }) {
  const t = useContent('jobs')
  const stack = useStack()
  const [profile, , profileLoaded] = useAccount('profile')
  const [prefs, setPrefs, prefsLoaded] = useStore('jobFilters')
  const search = profile.jobSearch
  const [openId, setOpenId] = useState<string | null>(null)
  // Held here, not in the list, so coming back from a job finds the same tab and pages.
  const [view, setView] = useState<View>('forYou')
  const jobs = useJobFeed(search, prefs, profileLoaded && prefsLoaded && view === 'forYou', t.error)
  const saved = useSavedJobs(view === 'saved' && !guest)
  const start = useContent('start')

  // First run, signed out: what work and where you live, then the jobs.
  const hasSearch = Boolean(search && (search.categories.length || search.role) && search.country)
  if (guest && profileLoaded && !hasSearch) {
    return (
      <>
        <TopBar title={t.title} />
        <Body screen="first-run">
          <WorkStep initial={search} onNext={() => undefined} />
        </Body>
      </>
    )
  }
  if (stack.screen === 'search') {
    return (
      <>
        <ScreenHead title={t.editSearch} onBack={stack.back} backLabel={t.back} />
        <Body screen="search">
          <WorkStep
            initial={search}
            onNext={() => {
              // A new saved search replaces kinds of work picked here.
              setPrefs({ ...prefs, categories: undefined, ignoreRole: undefined, keywords: undefined })
              stack.back()
            }}
          />
        </Body>
      </>
    )
  }
  if (stack.screen === 'job' && openId) {
    return (
      <JobScreen
        id={openId}
        country={search?.country}
        guest={guest}
        onBack={stack.back}
        onGoProfile={onGoProfile}
        onChanged={(edit) => {
          jobs.editItems(edit)
          if (view === 'saved') void saved.load()
        }}
      />
    )
  }
  return (
    <JobList
      guest={guest}
      onGoProfile={onGoProfile}
      search={search}
      prefs={prefs}
      setPrefs={setPrefs}
      view={view}
      setView={setView}
      jobs={jobs}
      saved={saved}
      onOpen={(id) => {
        setOpenId(id)
        stack.push('job')
      }}
      onEditSearch={() => stack.push('search')}
    />
  )
}

// ---------------------------------------------------------------------------
// The list

function JobList({
  guest,
  onGoProfile,
  search,
  prefs,
  setPrefs,
  view,
  setView,
  jobs,
  saved,
  onOpen,
  onEditSearch,
}: {
  guest: boolean
  onGoProfile?: () => void
  search?: JobSearch
  prefs: JobFilterPrefs
  setPrefs: SetPrefs
  view: View
  setView: (v: View) => void
  jobs: ReturnType<typeof useJobFeed>
  saved: ReturnType<typeof useSavedJobs>
  onOpen: (id: string) => void
  onEditSearch: () => void
}) {
  const t = useContent('jobs')
  const guestText = useContent('start').guest
  const fmt = useFormat()
  const [sheetOpen, setSheetOpen] = useState(false)
  const role = activeRole(search, prefs) ?? ''
  const [draft, setDraft] = useState(role)
  useEffect(() => setDraft(role), [role])
  const chips = activeChips(search, prefs, t, fmt)
  const rows = jobs.feed?.items ?? []
  const isDefault = JSON.stringify(normalizeJobFilters(prefs)) === JSON.stringify(defaultJobFilters())

  const [queueing, setQueueing] = useState(false)
  const queueSaved = async () => {
    const ids = saved.items.flatMap((x) => (x.jobId ? [x.jobId] : []))
    setQueueing(true)
    try {
      const results = await api.queueJobs(ids)
      refreshQueue()
      showToast(results.some((r) => r.ok) ? t.queued : t.failed)
    } catch {
      showToast(t.failed)
    } finally {
      setQueueing(false)
    }
  }

  const segments = guest ? undefined : (
          <Segments<View>
    value={view}
    onChange={setView}
    options={[
      { value: 'forYou', label: t.find },
      { value: 'saved', label: t.saved },
    ]}
  />
  )

  const savedContent = (
          <>
            {saved.state === 'loading' && (
              <p className="m-0 text-[13px] text-muted"><Spinner />{t.loading}</p>
            )}
            {saved.state === 'error' && (
              <div className="flex flex-col items-start gap-2">
                <p className="m-0 text-[13px] text-muted">{t.error}</p>
                <Button variant="ghost" size="sm" onClick={() => void saved.load()}>{t.retry}</Button>
              </div>
            )}
            {saved.state === 'ready' &&
              (saved.items.length ? (
                <div className="divide-y divide-line overflow-hidden rounded-card border border-line bg-bg">
                  {saved.items.map((s) => (
                    <button
                      key={s.id}
                      className="flex w-full cursor-pointer items-start gap-2.5 p-3 text-left hover:bg-wash"
                      onClick={() => (s.jobId ? onOpen(s.jobId) : void chrome.tabs.create({ url: s.url }))}
                    >
                      <CompanyTile name={s.company || s.title || s.url} />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-semibold">{s.title ?? s.url}</span>
                        {s.company && <span className="block truncate text-[13px] text-muted">{s.company}</span>}
                      </span>
                      <Bookmark size={16} className="shrink-0 fill-accent text-accent" aria-hidden />
                    </button>
                  ))}
                </div>
              ) : (
                <p className="m-0 text-[13px] text-muted">{t.emptySaved}</p>
              ))}
            {saved.state === 'ready' && saved.items.some((x) => x.jobId) && (
              <Button variant="ghost" size="sm" className="self-center" disabled={queueing} onClick={() => void queueSaved()}>
                {queueing ? <Spinner /> : null}
                {t.queueSaved(saved.items.filter((x) => x.jobId).length)}
              </Button>
            )}
            {saved.state === 'ready' && saved.cursor && (
              <Button variant="ghost" size="sm" className="self-center" onClick={() => void saved.load(saved.cursor!)}>{t.loadMore}</Button>
            )}
          </>
  )

  if (view === 'saved' && !guest) {
    return <ApplyTab segments={segments} onGoProfile={() => onGoProfile?.()}>{savedContent}</ApplyTab>
  }

  return (
    <>
      <TopBar
        title={t.title}
        right={segments}
      />
      <Body screen={view} className="gap-3 bg-results px-3 pt-3">
        {view === 'forYou' && (
          <>
            <JobsBanner guest={guest} />
            <div className="flex items-center gap-2">
              <form
                role="search"
                className="flex min-w-0 flex-1 items-center gap-1 rounded-full border border-line-strong bg-bg py-1 pr-1 pl-4 shadow-xs focus-within:border-accent/60 focus-within:ring-2 focus-within:ring-accent-soft"
                onSubmit={(event) => {
                  event.preventDefault()
                  const keywords = draft.trim()
                  if (keywords !== role) setPrefs({
                    ...prefs, keywords: keywords || undefined, ignoreRole: !keywords,
                    sort: keywords ? 'relevance' : 'forYou',
                  })
                }}
              >
                <input
                  type="search"
                  name="q"
                  aria-label={t.search}
                  value={draft}
                  maxLength={200}
                  placeholder={t.search}
                  className="min-w-0 flex-1 text-sm outline-none placeholder:text-muted"
                  onChange={(event) => {
                    setDraft(event.target.value)
                    if (!event.target.value && role) setPrefs({ ...prefs, keywords: undefined, ignoreRole: true, sort: 'forYou' })
                  }}
                />
                <button aria-label={t.search} className="grid size-8 shrink-0 cursor-pointer place-items-center rounded-full bg-accent text-white hover:bg-accent-dark">
                  <Search size={17} aria-hidden />
                </button>
              </form>
              <button
                aria-label={t.filters} title={t.filters}
                className="grid size-[42px] cursor-pointer place-items-center rounded-full border border-line bg-bg hover:bg-hover"
                onClick={() => setSheetOpen(true)}
              >
                <SlidersHorizontal size={17} aria-hidden />
              </button>
            </div>
            {(chips.length > 0 || !isDefault) && (
              <div className="flex flex-wrap items-center gap-1.5">
                {chips.map((c) => (
                  <RemovableChip key={c.key} removeLabel={t.removeFilter(c.label)} onRemove={() => setPrefs(c.remove(prefs))}>
                    {c.label}
                  </RemovableChip>
                ))}
                {!isDefault && (
                  <Button variant="link" className="ml-1 text-muted" onClick={() => setPrefs(defaultJobFilters())}>
                    {t.clearAll}
                  </Button>
                )}
              </div>
            )}
          </>
        )}

        {view === 'forYou' && (
          <>
            {jobs.state === 'loading' && (
              <p className="m-0 text-[13px] text-muted"><Spinner />{t.loading}</p>
            )}
            {jobs.state === 'error' && (
              <div className="flex flex-col items-start gap-2">
                <p className="m-0 text-[13px] text-muted">{t.error}</p>
                <Button variant="ghost" size="sm" onClick={jobs.retry}>{t.retry}</Button>
              </div>
            )}
            {jobs.state === 'ready' && jobs.feed && (
              <>
                {!search?.country && <p className="m-0 text-[13px] text-muted">{t.noCountry}</p>}
                {rows.length ? (
                  <div className="shrink-0 divide-y divide-line overflow-hidden rounded-card border border-line bg-bg">
                    {rows.map((job, index) => (
                      <Fragment key={'id' in job ? job.id : 'locked-' + index}>
                        {'id' in job && job.id === jobs.feed?.moreMatchesAt && <MoreMatches />}
                        <JobRow
                          editItems={jobs.editItems}
                          job={job}
                          guest={guest}
                          country={search?.country}
                          onClick={'id' in job ? () => onOpen(job.id) : openPro}
                        />
                      </Fragment>
                    ))}
                    {jobs.feed.moreMatchesAt === 'end' && <MoreMatches />}
                  </div>
                ) : (
                  <p className="m-0 text-[13px] leading-relaxed text-muted">{t.empty}</p>
                )}
                {jobs.feed.nextCursor && (
                  <Button variant="ghost" size="sm" className="self-center" disabled={jobs.loadingMore} onClick={() => void jobs.loadMore()}>
                    {jobs.loadingMore ? <Spinner /> : null}
                    {t.loadMore}
                  </Button>
                )}
                {guest && !jobs.feed.nextCursor && rows.length > 0 && (
                  <p className="m-0 text-center text-[13px] text-muted">{guestText.moreJobs}</p>
                )}
              </>
            )}
          </>
        )}

      </Body>
      {sheetOpen && (
        <FiltersSheet
          search={search}
          prefs={prefs}
          setPrefs={setPrefs}
          onClose={() => setSheetOpen(false)}
          onEditSearch={onEditSearch}
        />
      )}
    </>
  )
}

/** Where a Free list's profile matches end while more close ones are on Pro. */
function MoreMatches() {
  const t = useContent('jobs')
  return (
    <div className="flex flex-col items-start gap-2 bg-accent-soft p-3">
      <p className="m-0 text-[14px] leading-snug font-semibold">{t.moreMatchesTitle}</p>
      <p className="m-0 text-[13px] leading-snug text-muted">{t.moreMatchesBody}</p>
      <Button size="sm" onClick={openPro}>{t.unlock}</Button>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Locked jobs have no detail screen, employer assets, or save/apply actions.
function openPro() {
  void chrome.tabs.create({ url: api.APP_URL + '/app/pro' })
}

// One row of the list

function CompanyTile({ name }: { name: string }) {
  // Do not load images from employer domains when browsing in the extension.
  return <span aria-hidden className="grid size-8 shrink-0 place-items-center rounded-field bg-hover font-semibold text-muted min-[420px]:size-9">
    {name.trim().slice(0, 1).toUpperCase()}
  </span>
}

function JobRow({ job, guest, country, onClick, editItems }: {
  job: JobListItem
  guest: boolean
  country?: string
  onClick: () => void
  editItems: ReturnType<typeof useJobFeed>['editItems']
}) {
  const t = useContent('jobs')
  const f = useFormat()
  const [saving, setSaving] = useState(false)
  const locked = 'ageHours' in job
  const title = locked && !job.title
    ? job.category && job.category !== 'other' ? t.categories[job.category] : t.opportunity
    : job.title
  const who = f.whoCanApply(job.applicantLocations, country) || (locked && job.country && f.regionName(job.country))
  const pay = f.salary(job.salary)
  const workplace = f.workplace(job.workplaceType)
  const toggle = async () => {
    if (locked || saving) return
    setSaving(true)
    try {
      if (job.saved) await api.unsaveJob(job.id)
      else await api.markJob({ url: job.url, jobId: job.id, title: job.title, company: job.employer.name, status: 'saved' })
      editItems((items) => items.map((j) => 'id' in j && j.id === job.id ? { ...j, saved: !job.saved } : j))
    } catch {
      showToast(t.failed)
    } finally {
      setSaving(false)
    }
  }
  return (
    <div className={cn('relative', locked ? 'bg-wash hover:bg-accent-soft' : 'hover:bg-wash')}>
      <button onClick={onClick} className="flex w-full cursor-pointer items-start gap-2.5 p-3 text-left min-[420px]:p-4">
        {locked ? (
          <span className="grid size-8 shrink-0 place-items-center rounded-field bg-accent-soft text-accent-dark min-[420px]:size-9">
            <LockKeyhole size={16} aria-hidden />
          </span>
        ) : (
          <CompanyTile name={job.employer.name} />
        )}
        <span className="min-w-0 flex-1">
          <span className="block pr-7 leading-snug font-semibold wrap-anywhere">{title}</span>
          <span className="mt-1 flex items-baseline justify-between gap-2 text-muted">
            {locked ? (
              <span className="flex min-w-0 flex-1 items-center gap-2 text-[13px] font-medium text-accent-dark">
                <span aria-hidden="true" className="flex min-w-6 max-w-16 flex-1 gap-1.5 text-muted/45 blur-[3px]">
                  <span className="h-2 flex-[3] rounded-sm bg-current" />
                  <span className="h-2 flex-[2] rounded-sm bg-current" />
                </span>
                <span>{t.unlock}</span>
              </span>
            ) : (
              <span className="truncate text-[13px]">{job.employer.name}</span>
            )}
            <span className="shrink-0 text-[11px]">{locked ? f.age(job.ageHours) : f.posted(job.datePosted ?? job.firstSeenAt)}</span>
          </span>
          {(locked || job.earlyAccessDays || pay || workplace || who) && (
            <span className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
              {(locked || !!job.earlyAccessDays) && <span className="font-semibold text-accent-dark">{t.earlyAccess}</span>}
              {pay && <span className="font-medium text-good">{pay}</span>}
              {workplace && <span className="rounded-md bg-accent-soft px-1.5 py-0.5 text-accent-dark">{workplace}</span>}
              {who && <span className="text-good">{who}</span>}
              {locked && !job.title && job.seniority && <span>{t.seniorities[job.seniority]}</span>}
              {locked && job.skills.length > 0 && <span className="text-muted">{job.skills.join(' · ')}</span>}
            </span>
          )}
        </span>
      </button>
      {!locked && !guest && (
        <button
          aria-label={job.saved ? t.unsave : t.save}
          aria-pressed={!!job.saved}
          disabled={saving}
          onClick={() => void toggle()}
          className="absolute top-1.5 right-1.5 grid size-8 cursor-pointer place-items-center rounded-field text-muted hover:bg-accent-soft hover:text-accent disabled:opacity-50 min-[420px]:top-2 min-[420px]:right-2"
        >
          <Bookmark aria-hidden size={16} className={job.saved ? 'fill-accent text-accent' : ''} />
        </button>
      )}
    </div>
  )
}
