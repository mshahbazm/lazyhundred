/**
 * Sent applications (the tracker): every job the person applied to, however it was sent, newest first.
 * Each one's status can be moved on (interviewing, offer…) as the person hears back.
 */
import { ExternalLinkIcon } from 'lucide-react'
import { Notice, useNotice } from '@/components/app/notice'
import { EmptyState, InlineError, Spinner } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useLocale, useT } from '@/i18n'
import { useAction } from '@/lib/actions'
import { cn } from '@/lib/cn'
import { shortDate } from '@/lib/format'
import { APPLICATION_STATUSES, type Application, type ApplicationStatus } from '@/types/applying'
import { APPLICATION_TONE, Initial } from './status'

const ALL = 'all'

export function History({
  items,
  status,
  more,
  setStatus,
  showMore,
}: {
  items: Application[]
  status?: ApplicationStatus
  more: boolean
  setStatus: (status?: ApplicationStatus) => void
  showMore: () => void
}) {
  const t = useT()
  const filterItems = [
    { value: ALL, label: t.applications.historyAll },
    ...APPLICATION_STATUSES.map((s) => ({ value: s, label: t.applications.status[s] })),
  ]
  return (
    <div className="space-y-4">
      <Select
        items={filterItems}
        value={status ?? ALL}
        onValueChange={(v) => setStatus(v === ALL || v === null ? undefined : (v as ApplicationStatus))}
      >
        <SelectTrigger aria-label={t.applications.statusLabel} className="min-w-40">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {filterItems.map((f) => (
            <SelectItem key={f.value} value={f.value}>
              {f.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {items.length === 0 ? (
        status ? (
          <EmptyState title={t.applications.filterEmpty} />
        ) : (
          <EmptyState
            mood="wink"
            title={t.applications.historyEmpty}
            description={t.applications.historyEmptyBody}
          />
        )
      ) : (
        <>
          <ul className="divide-y overflow-hidden rounded-2xl border bg-card">
            {items.map((a) => (
              <Row key={a.id} application={a} />
            ))}
          </ul>
          {more && (
            <Button variant="outline" className="w-full" onClick={showMore}>
              {t.applications.loadMore}
            </Button>
          )}
        </>
      )}
    </div>
  )
}

function Row({ application: a }: { application: Application }) {
  const t = useT()
  const { locale } = useLocale()
  const notice = useNotice()
  const update = useAction((status: ApplicationStatus) => ({
    method: 'patch',
    url: `/applications/${a.id}`,
    data: { status },
  }))
  const title = a.title ?? t.applications.untitled
  const statusItems = APPLICATION_STATUSES.map((s) => ({ value: s, label: t.applications.status[s] }))
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3.5">
      <Initial text={a.company ?? title} />
      <div className="min-w-0 flex-1 basis-48">
        <a
          href={a.url}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={`${title}: ${t.applications.openJob}`}
          className="group inline-flex max-w-full items-center gap-1.5 font-medium underline-offset-4 hover:underline"
        >
          <span className="truncate">{title}</span>
          <ExternalLinkIcon
            className="size-3.5 shrink-0 text-muted-foreground/60 group-hover:text-foreground"
            aria-hidden="true"
          />
        </a>
        <p className="truncate text-sm text-muted-foreground">
          {a.company && `${a.company}, `}
          {t.applications.via[a.source]}
        </p>
        <Notice text={notice.text} />
        <InlineError error={update.error} />
      </div>
      <span className="w-16 text-sm text-muted-foreground tabular-nums sm:text-right">
        {shortDate(locale, a.appliedAt ?? a.createdAt)}
      </span>
      <Select
        items={statusItems}
        value={a.status}
        disabled={update.isPending}
        onValueChange={(v) =>
          v &&
          v !== a.status &&
          update.mutate(v as ApplicationStatus, { onSuccess: () => notice.show(t.applications.statusChanged) })
        }
      >
        <SelectTrigger
          size="sm"
          aria-label={`${t.applications.statusLabel}: ${title}`}
          className={cn('min-w-32 border-transparent font-medium', APPLICATION_TONE[a.status])}
        >
          {update.isPending && <Spinner />}
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {statusItems.map((s) => (
            <SelectItem key={s.value} value={s.value}>
              {s.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </li>
  )
}
