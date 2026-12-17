import { LayersIcon, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { SignInAction } from '@/components/app/page'
import { cn } from '@/lib/cn'

/** A compact notice leaves room for the job itself, even when the text wraps. */
export function JobBanner({
  title,
  children,
  action,
  button,
  icon: Icon = LayersIcon,
}: {
  title?: string
  children: ReactNode
  action?: string
  /** Any other call to action, drawn like the sign-in one. */
  button?: ReactNode
  icon?: LucideIcon
}) {
  return (
    <div className="@container rounded-2xl border bg-card p-4 sm:px-5">
      <div className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-2 @2xl:grid-cols-[auto_minmax(0,1fr)_auto] @2xl:gap-x-4">
        <span className="grid size-7 place-items-center text-brand @2xl:size-10">
          <Icon aria-hidden="true" className="size-5 @2xl:size-6" strokeWidth={1.6} />
        </span>
        <div className={cn('space-y-1', title && 'contents @2xl:block')}>
          {title && <h2 className="font-semibold tracking-tight">{title}</h2>}
          <p className={cn('text-sm leading-relaxed text-muted-foreground', title && 'col-span-2 @2xl:col-auto')}>
            {children}
          </p>
        </div>
        {button && <div className="col-span-2 mt-1 @2xl:col-auto @2xl:mt-0">{button}</div>}
        {action && (
          <div className="col-span-2 mt-1 @2xl:col-auto @2xl:mt-0">
            <SignInAction>{action}</SignInAction>
          </div>
        )}
      </div>
    </div>
  )
}
