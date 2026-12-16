/**
 * /jobs/saved: the jobs the person saved (here or in the extension), newest first
 * (handlers/savedjobpages). A job from our directory opens here; a page saved from elsewhere opens on
 * its own site. The list grows as you scroll.
 */
import { InfiniteScroll, Link, router } from '@inertiajs/react'
import { ExternalLinkIcon, XIcon } from 'lucide-react'
import { useState } from 'react'
import { EmptyState, Spinner } from '@/components/app/page'
import { ShellBarActions, ShellCrumbs } from '@/components/app/shell-slots'
import { useJobFormat } from '@/components/jobs/format'
import { CompanyLogo } from '@/components/jobs/job-parts'
import { JobTabs } from '@/components/jobs/job-tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useT } from '@/i18n'
import { jobLink } from '@/lib/job-navigation'
import { pageHref } from '@/lib/me'
import type { SavedJob, ScrollPage } from '@/types/jobs'

export default function SavedJobsPage({ saved }: { saved: ScrollPage<SavedJob> }) {
  const t = useT().jobs
  // Rows taken off here go at once; the server's list catches up on the next visit.
  const [removed, setRemoved] = useState<ReadonlySet<string>>(new Set())
  const items = saved.data.filter((s) => !removed.has(s.id))
  return (
    <>
      <ShellCrumbs crumbs={[{ label: t.tabs.saved }]} />
      <ShellBarActions>
        <JobTabs current="saved" />
      </ShellBarActions>
      {items.length === 0 ? (
        <EmptyState
          mood="love"
          title={t.savedEmpty}
          description={t.savedEmptyBody}
          action={
            <Link href={pageHref('/jobs')} className={buttonVariants({ variant: 'outline' })}>
              {t.tabs.find}
            </Link>
          }
        />
      ) : (
        <InfiniteScroll
          data="saved"
          preserveUrl
          onlyNext
          itemsElement="#saved-rows"
          loading={() => (
            <div className="flex justify-center py-4">
              <Spinner />
            </div>
          )}
        >
          <ul id="saved-rows" className="divide-y overflow-hidden rounded-2xl border bg-card">
            {items.map((s) => (
              <SavedRow
                key={s.id}
                saved={s}
                onRemoved={(gone) =>
                  setRemoved((prev) =>
                    gone ? new Set(prev).add(s.id) : new Set([...prev].filter((id) => id !== s.id)),
                  )
                }
              />
            ))}
          </ul>
        </InfiniteScroll>
      )}
    </>
  )
}

function SavedRow({ saved: s, onRemoved }: { saved: SavedJob; onRemoved: (gone: boolean) => void }) {
  const t = useT().jobs
  const f = useJobFormat()
  const [failed, setFailed] = useState(false)
  const title = s.title ?? t.untitled
  const name = s.company ?? s.title ?? new URL(s.url).hostname
  const link =
    'min-w-0 flex-1 font-medium leading-snug outline-none after:absolute after:inset-0 after:content-[""] focus-visible:underline'
  const remove = () => {
    onRemoved(true)
    const fail = () => {
      onRemoved(false)
      setFailed(true)
      return false
    }
    router.delete(pageHref(`/saved-jobs/${s.id}`), {
      preserveScroll: true,
      preserveState: true,
      only: ['auth'],
      onError: fail,
      onHttpException: fail,
      onNetworkError: fail,
    })
  }
  return (
    <li className="relative flex items-center gap-3.5 px-4 py-3.5 transition-colors hover:bg-band/60 sm:px-5">
      <CompanyLogo name={name} url={null} />
      <div className="min-w-0 flex-1">
        {s.jobId ? (
          <Link href={s.path ?? `/jobs/${s.jobId}`} {...jobLink('saved')} className={link}>
            {title}
          </Link>
        ) : (
          <a
            href={s.url}
            target="_blank"
            rel="noopener noreferrer"
            className={`${link} inline-flex items-center gap-1.5`}
          >
            {title}
            <ExternalLinkIcon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          </a>
        )}
        <p className="mt-0.5 truncate text-sm text-muted-foreground">
          {[s.company, t.savedOn(f.ago(s.createdAt))].filter(Boolean).join(' · ')}
        </p>
        {failed && (
          <p role="alert" className="mt-1 text-sm text-destructive">
            {t.unsaveFailed}
          </p>
        )}
      </div>
      <Tooltip>
        <TooltipTrigger
          render={
            <Button
              variant="ghost"
              size="icon"
              className="relative z-10 shrink-0"
              aria-label={t.unsaveJob(title)}
              onClick={remove}
            >
              <XIcon />
            </Button>
          }
        />
        <TooltipContent>{t.unsave}</TooltipContent>
      </Tooltip>
    </li>
  )
}
