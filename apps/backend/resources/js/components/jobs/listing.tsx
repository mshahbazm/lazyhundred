// The board and the embedded MCP app share the same row. Navigation,
// selection and saving belong to the surface displaying it.
import { LockKeyholeIcon, MapPinIcon } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { cn } from '@/lib/cn'

/** The company's logo, or its first letter on a quiet tile when it has none (or it fails to load). */
export function CompanyLogo({ name, url, className }: { name: string; url: string | null; className?: string }) {
  const [failed, setFailed] = useState(false)
  const box = cn('grid size-10 shrink-0 place-items-center overflow-hidden rounded-lg border bg-background', className)
  if (url && !failed)
    return (
      <span className={box}>
        <img
          src={url}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          className="size-full object-contain p-1"
          onError={() => setFailed(true)}
        />
      </span>
    )
  return (
    <span
      aria-hidden="true"
      className={cn(box, 'border-transparent bg-tint text-sm font-semibold text-muted-foreground uppercase')}
    >
      {name.trim().slice(0, 1) || '?'}
    </span>
  )
}

export function Listing({
  employer,
  action,
  children,
  className,
}: {
  employer: { name: string; logoUrl: string | null } | null
  action?: ReactNode
  children: ReactNode
  className?: string
}) {
  const locked = employer === null
  return (
    <li
      className={cn(
        'group relative flex items-start gap-3.5 px-4 py-4 transition-colors sm:px-5',
        locked ? 'bg-brand-wash hover:bg-brand-soft' : 'hover:bg-band/60',
        className,
      )}
    >
      {locked ? (
        <span className="mt-0.5 grid size-10 shrink-0 place-items-center rounded-lg bg-brand-soft text-brand-strong">
          <LockKeyholeIcon aria-hidden className="size-4.5" />
        </span>
      ) : (
        <CompanyLogo name={employer.name} url={employer.logoUrl} className="mt-0.5" />
      )}
      <div className="min-w-0 flex-1">{children}</div>
      {action && <div className="flex shrink-0 items-center gap-2">{action}</div>}
    </li>
  )
}

export function JobFacts({
  pay,
  remote,
  where,
  who,
  openToReader,
  children,
}: {
  pay?: string | null
  remote?: string | null
  where?: string | null
  who?: string | null
  openToReader?: boolean
  children?: ReactNode
}) {
  return (
    <div className="mt-2 flex flex-wrap items-center gap-x-3.5 gap-y-1.5 text-xs text-muted-foreground">
      {pay && <span className="text-sm font-medium text-success tabular-nums">{pay}</span>}
      {remote && <span className="rounded-md bg-brand-soft px-1.5 py-0.5 font-medium text-brand-strong">{remote}</span>}
      {where && (
        <span className="inline-flex min-w-0 items-center gap-1">
          <MapPinIcon className="size-3.5 shrink-0" aria-hidden="true" />
          <span className="truncate">{where}</span>
        </span>
      )}
      {who && <span className={cn(openToReader && 'font-medium text-success')}>{who}</span>}
      {children}
    </div>
  )
}
