/**
 * The apply queue: filters with counts (one list from the server, filtered here), the prepared applications,
 * and the open one in a side panel.
 */
import { Link } from '@inertiajs/react'
import { ChevronRightIcon } from 'lucide-react'
import { useState } from 'react'
import { EmptyState } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent } from '@/components/ui/sheet'
import { useLocale, useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { shortDate } from '@/lib/format'
import { pageHref } from '@/lib/me'
import type { ApplicationsSearch } from '@/pages/Applications'
import type { PreparedDetail as Detail, PreparedSummary } from '@/types/applying'
import { PreparedDetail } from './prepared-detail'
import { inFilter, Initial, PreparedBadge, QUEUE_FILTERS, type QueueFilter } from './status'

export function Queue({
  items: all,
  detail,
  filter,
  open,
  setSearch,
}: {
  items: PreparedSummary[]
  detail: Detail | null
  filter: QueueFilter
  open?: string
  setSearch: (next: Partial<ApplicationsSearch>) => void
}) {
  const t = useT()
  const close = () => setSearch({ open: undefined })
  // The last one opened stays in the panel while it slides away.
  const [shown, setShown] = useState(detail)
  if (detail && detail !== shown) setShown(detail)

  if (all.length === 0)
    return (
      <EmptyState
        mood="sleepy"
        title={t.applications.queueEmpty}
        description={t.applications.queueEmptyBody}
        action={
          <Button variant="outline" nativeButton={false} render={<Link href={pageHref('/mcp')} />}>
            {t.mcp.setup}
          </Button>
        }
      />
    )

  const items = all.filter((i) => inFilter(filter, i.status))
  return (
    <div className="space-y-4">
      <div
        className="-mx-4 flex gap-1.5 overflow-x-auto px-4 pb-1 [scrollbar-width:none] sm:mx-0 sm:flex-wrap sm:px-0"
        role="group"
        aria-label={t.applications.statusLabel}
      >
        {(Object.keys(QUEUE_FILTERS) as QueueFilter[]).map((key) => {
          const count = all.filter((i) => inFilter(key, i.status)).length
          const active = key === filter
          return (
            <Button
              key={key}
              size="sm"
              variant={active ? 'secondary' : 'ghost'}
              aria-pressed={active}
              className={cn(
                !active && 'text-muted-foreground',
                key === 'needs_you' && count > 0 && !active && 'text-warning',
              )}
              onClick={() => setSearch({ show: key === 'all' ? undefined : key })}
            >
              {t.applications.filters[key]}
              <span className="text-xs text-muted-foreground tabular-nums">{count}</span>
            </Button>
          )
        })}
      </div>
      {items.length === 0 ? (
        <EmptyState mood={filter === 'needs_you' ? 'excited' : undefined} title={t.applications.filterEmpty} />
      ) : (
        <ul className="divide-y overflow-hidden rounded-2xl border bg-card">
          {items.map((item) => (
            <Row key={item.id} item={item} active={item.id === open} onOpen={() => setSearch({ open: item.id })} />
          ))}
        </ul>
      )}
      <Sheet open={!!open && !!detail} onOpenChange={(next) => !next && close()}>
        <SheetContent side="right" className="w-full gap-0 overflow-y-auto p-0 sm:max-w-2xl">
          {shown && <PreparedDetail key={shown.id} plan={shown} onGone={close} />}
        </SheetContent>
      </Sheet>
    </div>
  )
}

function Row({ item, active, onOpen }: { item: PreparedSummary; active: boolean; onOpen: () => void }) {
  const t = useT()
  const { locale } = useLocale()
  const title = item.title ?? t.applications.untitled
  // Why it stopped, else what is left for the person.
  const note = item.reason
    ? t.applications.reasons[item.reason]
    : item.gaps > 0 && item.status !== 'submitted'
      ? t.applications.gaps(item.gaps)
      : null
  return (
    <li>
      <button
        type="button"
        onClick={onOpen}
        aria-current={active || undefined}
        className="group flex w-full items-center gap-4 px-5 py-3.5 text-left transition-colors outline-none hover:bg-muted/60 focus-visible:bg-muted/60 aria-[current]:bg-muted/60"
      >
        <Initial text={item.company ?? title} />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">{title}</span>
          <span className="block truncate text-sm text-muted-foreground">
            {item.company}
            {item.company && note && ', '}
            {note && <span className={cn(item.status === 'needs_you' && 'text-warning')}>{note}</span>}
          </span>
        </span>
        <PreparedBadge status={item.status} />
        <span className="hidden w-16 text-right text-sm text-muted-foreground tabular-nums sm:block">
          {shortDate(locale, item.queuedAt ?? item.updatedAt)}
        </span>
        <ChevronRightIcon
          className="size-4 shrink-0 text-muted-foreground/50 transition-colors group-hover:text-foreground"
          aria-hidden="true"
        />
      </button>
    </li>
  )
}
