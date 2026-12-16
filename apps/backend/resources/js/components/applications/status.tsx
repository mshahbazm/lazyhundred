/**
 * How a status looks, wherever it shows: the badge colours of an application (the tracker) and of a
 * prepared one (the apply queue), and the queue's filters.
 */
import type { ApplicationStatus, PreparedStatus } from '@/types/applying'
import { Badge } from '@/components/ui/badge'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'

export const APPLICATION_TONE: Record<ApplicationStatus, string> = {
  draft: 'bg-tint text-muted-foreground',
  applied: 'bg-brand-soft text-brand-strong',
  interviewing: 'bg-warning-soft text-warning',
  offer: 'bg-success-soft text-success',
  hired: 'bg-success-soft text-success',
  rejected: 'bg-tint text-muted-foreground',
  withdrawn: 'bg-tint text-muted-foreground',
}

const PREPARED_TONE: Record<PreparedStatus, string> = {
  preparing: 'bg-ai-soft text-ai',
  ready: 'bg-brand-soft text-brand-strong',
  applying: 'bg-brand-soft text-brand-strong',
  needs_you: 'bg-warning-soft text-warning',
  submitted: 'bg-success-soft text-success',
  skipped: 'bg-tint text-muted-foreground',
  failed: 'bg-destructive/10 text-destructive',
}

export function PreparedBadge({ status }: { status: PreparedStatus }) {
  const t = useT()
  return <Badge className={cn('border-transparent', PREPARED_TONE[status])}>{t.applications.prepared[status]}</Badge>
}

/** The queue's filters, each a group of states people think of as one. */
export const QUEUE_FILTERS = {
  all: null,
  ready: ['ready', 'applying'],
  needs_you: ['needs_you'],
  preparing: ['preparing'],
  submitted: ['submitted'],
  stopped: ['skipped', 'failed'],
} as const satisfies Record<string, readonly PreparedStatus[] | null>

export type QueueFilter = keyof typeof QUEUE_FILTERS

export const isQueueFilter = (v: unknown): v is QueueFilter => typeof v === 'string' && v in QUEUE_FILTERS

export function inFilter(filter: QueueFilter, status: PreparedStatus): boolean {
  const states: readonly PreparedStatus[] | null = QUEUE_FILTERS[filter]
  return states === null || states.includes(status)
}

/** A company's (or job's) first letter, in a tile: the list's stand-in for a logo. */
export function Initial({ text }: { text: string }) {
  return (
    <span
      className="grid size-9 shrink-0 place-items-center rounded-lg bg-tint text-sm font-semibold text-muted-foreground uppercase"
      aria-hidden="true"
    >
      {text.slice(0, 1)}
    </span>
  )
}
