/** Layout pieces every dashboard page shares, so pages read the same way everywhere. */
import { ArrowRightIcon, Loader2Icon } from 'lucide-react'
import type { ReactNode } from 'react'
import { cn } from '@/lib/cn'
import { useT } from '@/i18n'
import { errorMessage } from '@/lib/actions'
import { useSignInHref } from '@/lib/me'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Mascot, type Mood } from './logo'

export function PageHeader({
  title,
  description,
  actions,
  className,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  return (
    <header className={cn('mb-8 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between', className)}>
      <div className="min-w-0 space-y-1.5">
        <h1 className="text-2xl font-semibold tracking-tight text-balance">{title}</h1>
        {description && <p className="max-w-prose text-sm text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
    </header>
  )
}

/**
 * A titled block of a page: a heading, a sentence saying what it's for, then its content. `card` puts it
 * on a bordered card, its heading above a rule (settings pages).
 */
export function Section({
  title,
  description,
  actions,
  children,
  className,
  card,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  children: ReactNode
  className?: string
  card?: boolean
}) {
  const heading = (
    <div className={cn('flex flex-wrap items-end justify-between gap-3', card && 'border-b px-5 py-4 sm:px-6')}>
      <div className="space-y-1">
        <h2 className="text-base font-semibold">{title}</h2>
        {description && <p className="max-w-prose text-sm text-muted-foreground">{description}</p>}
      </div>
      {actions}
    </div>
  )
  if (card)
    return (
      <section className={cn('overflow-hidden rounded-2xl border bg-card', className)}>
        {heading}
        <div className="p-5 sm:p-6">{children}</div>
      </section>
    )
  return (
    <section className={cn('space-y-4', className)}>
      {heading}
      {children}
    </section>
  )
}

export function EmptyState({
  mood,
  title,
  description,
  action,
  className,
}: {
  mood?: Mood
  title: ReactNode
  description?: ReactNode
  action?: ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        'flex flex-col items-center gap-3 rounded-xl border border-dashed px-6 py-12 text-center',
        className,
      )}
    >
      {mood && <Mascot mood={mood} className="mb-2 size-14" />}
      <div className="space-y-1">
        <p className="font-medium">{title}</p>
        {description && <p className="mx-auto max-w-sm text-sm text-muted-foreground">{description}</p>}
      </div>
      {action}
    </div>
  )
}

/** Sign in and come back to the current page, including any filters. */
export function SignInAction({ children }: { children: ReactNode }) {
  const signIn = useSignInHref()
  return (
    <a
      href={signIn}
      className={buttonVariants({
        variant: 'brand',
        size: 'lg',
        className: 'w-fit gap-2 px-4 shadow-sm',
      })}
    >
      {children}
      <ArrowRightIcon aria-hidden="true" />
    </a>
  )
}

/** One sign-in action for a guest, with optional guidance underneath. */
export function SignInEmpty({
  heading: Heading = 'h2',
  icon,
  title,
  description,
  className,
  children,
}: {
  heading?: 'h1' | 'h2'
  icon: ReactNode
  title: string
  description: string
  className?: string
  children?: ReactNode
}) {
  const t = useT()
  return (
    <section className={cn('@container overflow-hidden rounded-2xl border border-brand/15', className)}>
      <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 bg-brand-wash p-5 @xl:px-6">
        <Heading className="text-lg font-semibold tracking-tight">{title}</Heading>
        <span
          aria-hidden="true"
          className="col-start-2 row-start-1 text-brand @xl:row-span-2 @xl:mr-6 [&_svg]:size-8 [&_svg]:stroke-[1.4] @xl:[&_svg]:size-12"
        >
          {icon}
        </span>
        <div className="col-span-2 space-y-3 @xl:col-span-1">
          <p className="max-w-xl text-sm leading-relaxed text-foreground/75">{description}</p>
          <SignInAction>{t.nav.signIn}</SignInAction>
        </div>
      </div>
      {children && <div className="border-t px-5 py-4 @xl:px-6">{children}</div>}
    </section>
  )
}

/** An error under a form or next to an action. */
export function InlineError({ error }: { error: unknown }) {
  const t = useT()
  if (!error) return null
  return (
    <p role="alert" className="text-sm text-destructive">
      {errorMessage(t, error)}
    </p>
  )
}

export function LoadingRows({ rows = 3 }: { rows?: number }) {
  return (
    <div className="space-y-2" aria-busy="true">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-14 w-full rounded-lg" />
      ))}
    </div>
  )
}

export function Spinner({ className }: { className?: string }) {
  return <Loader2Icon className={cn('size-4 animate-spin', className)} aria-hidden="true" />
}
