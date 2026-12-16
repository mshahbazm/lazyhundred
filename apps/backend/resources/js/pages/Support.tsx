import { Link, usePage } from '@inertiajs/react'
import {
  ArrowRightIcon,
  ArrowUpIcon,
  CheckIcon,
  FilePenLineIcon,
  GraduationCapIcon,
  HeadsetIcon,
  LockKeyholeIcon,
  MessageSquareTextIcon,
  MinusIcon,
  PlusIcon,
  PlugIcon,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { CopyButton } from '@/components/app/copy-block'
import { ManageBilling } from '@/components/app/manage-billing'
import { LogoMark, Mascot } from '@/components/app/logo'
import { ClaudeLogo, CodexLogo, CursorLogo, OpenAiLogo } from '@/components/mcp/app-logos'
import { Button, buttonVariants } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useLocale, useT } from '@/i18n'
import { useAction } from '@/lib/actions'
import { cn } from '@/lib/cn'
import { jobAge } from '@/lib/format'
import { pageHref, signInHref, useMaybeMe } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import type { PlanLimits, PlanStatus } from '@/types/applying'

type Props = {
  weekly: number
  monthly: number
  guestHours: number
  freeHours: number
  freeLimits: PlanLimits
  proLimits: PlanLimits
  interval: PlanStatus['interval'] | ''
  linked: boolean
  subscribed: boolean
  ready: boolean
}

export default function Support(props: Props) {
  return (
    <>
      <section id="plans" className="relative isolate scroll-mt-14 pt-6 pb-9 sm:pt-9 md:scroll-mt-0 lg:pb-13">
        <div className="@container mx-auto max-w-5xl px-4 sm:px-8">
          <HeroBackdrop />
          <Plans {...props} />
        </div>
      </section>
      <div className="@container mx-auto max-w-5xl space-y-20 px-4 pt-11 pb-16 sm:px-8 sm:pb-19 lg:space-y-28 lg:pt-15">
        <Examples />
        <Comparison {...props} />
        <Questions {...props} />
      </div>
    </>
  )
}

Support.layout = { fullWidth: true }

function HeroBackdrop() {
  return (
    <div
      aria-hidden="true"
      className="pointer-events-none absolute inset-0 -z-10"
      style={{
        background: `
          radial-gradient(ellipse 55% 78% at 87% 79%, color-mix(in srgb, var(--brand) 14%, var(--background)), transparent),
          linear-gradient(155deg, var(--background) 18%, var(--brand-wash) 64%, var(--brand-soft))
        `,
      }}
    >
      {/* Fade the curves away from the copy when the pricing card moves below it. */}
      <div
        className="size-full text-brand/20 [--arcs:126%_55%_at_89%_103%] [--fade:176deg,transparent_46%] @2xl:[--arcs:59%_114%_at_97%_110%] @2xl:[--fade:102deg,transparent_44%]"
        style={{
          background: `repeating-radial-gradient(ellipse var(--arcs),
            transparent 0 calc(3.75% - 1px), currentColor 3.75%, transparent calc(3.75% + 0.5px) 4%)`,
          maskImage: 'linear-gradient(var(--fade), rgb(0 0 0 / 70%) 63%, rgb(0 0 0 / 80%))',
        }}
      />
    </div>
  )
}

function Plans(props: Props) {
  const { support: t, common, settings } = useT()
  const benefits = [
    t.early(props.freeHours),
    t.fit,
    t.cv(props.proLimits.dailyCvs),
    t.letters(props.proLimits.dailyLetters),
  ]
  return (
    <div className="grid grid-cols-1 items-center gap-7 pt-2 @sm:pt-5 @2xl:grid-cols-[1fr_45%] @2xl:gap-8 @2xl:pt-10 @3xl:gap-x-12 @4xl:gap-x-16">
      <div className="text-center @2xl:self-end @2xl:text-left">
        <div className="mb-5 flex items-center justify-center gap-3 text-lg font-semibold tracking-tight @2xl:mb-7 @2xl:justify-start">
          <Mascot mood="excited" className="size-8 @3xl:size-10" />
          <span>
            {common.appName} {settings.plans.pro}
          </span>
        </div>
        <h1 className="text-[clamp(1.625rem,9cqw,2.25rem)] leading-[1.08] font-bold tracking-[-0.045em] text-balance text-black @sm:text-[2.5rem] @2xl:text-[4.9cqw]">
          {t.headline}
        </h1>
        <p className="mt-4 leading-relaxed text-pretty text-muted-foreground">{t.intro}</p>
      </div>
      <ul className="mx-auto grid gap-3.5 text-[0.9375rem] @2xl:mx-0 @2xl:self-start @4xl:text-base">
        {benefits.map((benefit) => (
          <li key={benefit} className="flex items-start gap-2.5">
            <CheckIcon className="mt-0.5 size-5 shrink-0 text-black" strokeWidth={2.5} aria-hidden="true" />
            {benefit}
          </li>
        ))}
      </ul>
      <div className="mx-auto w-full min-w-0 max-w-md rounded-2xl border bg-card p-4 shadow-card @xs:p-5 @sm:p-7 @2xl:col-start-2 @2xl:row-span-2 @2xl:row-start-1 @2xl:p-5 @3xl:p-7 @4xl:p-8">
        <Pricing {...props} />
      </div>
    </div>
  )
}

function price(locale: string, cents: number) {
  return new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'USD',
    maximumFractionDigits: cents % 100 ? 2 : 0,
  }).format(cents / 100)
}

function Pricing({ weekly, monthly, linked: customer, subscribed, ready, interval }: Props) {
  const { support: t, nav, settings } = useT()
  const { locale } = useLocale()
  const me = useMaybeMe()
  const params = new URLSearchParams(usePage().url.split('?')[1])
  const [choice, setChoice] = useState(params.get('plan') === 'weekly' ? 'weekly' : 'monthly')
  const action = useAction<string>((url) => ({ method: 'post', url }))
  const options = [
    { plan: 'weekly', cost: weekly },
    { plan: 'monthly', cost: monthly },
  ] as const

  // The Stripe redirect can beat its webhook. Only the server grants access.
  const returning = ready && customer && me?.plan === 'free' && params.get('return') === '1'
  const { slow } = useReloadWhile(returning, ['auth', 'linked', 'subscribed', 'interval'], 30_000)
  const ctaClass = 'mt-6 h-auto min-h-12 w-full py-2 text-center text-base font-semibold whitespace-normal'
  if (me && me.plan !== 'free') {
    return (
      <div className="text-center">
        <h2 className="mb-4 text-xl font-semibold tracking-tight">{t.thanks}</h2>
        {subscribed && interval ? (
          <>
            <p className="mb-4 text-sm text-muted-foreground">
              {settings.plans.pro} · {settings.intervals[interval]}
            </p>
            <ManageBilling ready={ready} />
          </>
        ) : (
          <Link href={pageHref('/settings')} className={buttonVariants({ variant: 'outline', size: 'lg' })}>
            {nav.settings}
            <ArrowRightIcon aria-hidden="true" />
          </Link>
        )}
      </div>
    )
  }
  if (returning) {
    return (
      <div className="space-y-4 text-center">
        <p role="status" className="text-sm">
          {slow ? t.pending : t.confirming}
        </p>
        {slow && <ManageBilling ready={ready} />}
      </div>
    )
  }

  if (subscribed) {
    return (
      <div className="space-y-4 text-center">
        <p className="text-sm">{t.paymentCheck}</p>
        <ManageBilling ready={ready} />
      </div>
    )
  }

  return (
    <>
      <fieldset className="grid min-w-0 gap-3" disabled={action.isPending}>
        <legend className="mb-5 text-xl font-semibold tracking-tight @sm:text-2xl">{t.choose}</legend>
        {options.map(({ plan, cost }) => (
          <label
            key={plan}
            className="flex cursor-pointer items-center gap-2 rounded-xl border border-input px-2 py-3.5 transition-colors hover:border-foreground/50 has-checked:border-foreground has-checked:bg-muted/50 has-checked:ring-1 has-checked:ring-foreground has-focus-visible:outline-2 has-focus-visible:outline-offset-4 has-focus-visible:outline-foreground @xs:px-3 @sm:gap-3 @sm:px-4"
          >
            <input
              className="size-4 shrink-0 cursor-pointer accent-foreground"
              type="radio"
              name="plan"
              value={plan}
              checked={choice === plan}
              onChange={() => {
                setChoice(plan)
                action.reset()
              }}
            />
            <span className="flex flex-1 flex-wrap items-center gap-x-2 gap-y-1 text-[0.9375rem] font-medium">
              {settings.intervals[plan]}
              {plan === 'monthly' && monthly < 4 * weekly && (
                <span className="hidden rounded-md bg-success-soft px-2 py-0.5 text-xs font-semibold text-success @xs:inline">
                  {t.value}
                </span>
              )}
            </span>
            <span className="shrink-0 text-xl font-semibold tracking-tight @xs:text-2xl">{price(locale, cost)}</span>
          </label>
        ))}
      </fieldset>
      {!ready ? (
        <p role="status" className="mt-5 text-center text-sm text-muted-foreground">
          {settings.noPayments}
        </p>
      ) : me ? (
        <Button
          type="button"
          variant="brand"
          className={ctaClass}
          disabled={action.isPending}
          onClick={() => action.mutate('/support/checkout/' + choice)}
        >
          {t.subscribe}
        </Button>
      ) : (
        <Button
          variant="brand"
          className={ctaClass}
          nativeButton={false}
          render={<a href={signInHref(pageHref('/pro') + '?plan=' + choice)} />}
        >
          {t.signin}
        </Button>
      )}
      <p
        aria-live="polite"
        className="mt-3 flex items-center justify-center gap-1.5 text-center text-[0.8125rem] text-muted-foreground"
      >
        <LockKeyholeIcon aria-hidden="true" className="size-3.5 shrink-0" />
        {choice === 'weekly' ? t.week : t.month}
      </p>
      {action.error && (
        <p role="alert" className="mt-3 text-center text-sm text-destructive">
          {t.failed}
        </p>
      )}
    </>
  )
}

function Examples() {
  const { support: t, mcp, nav } = useT()
  return (
    <div className="space-y-16 @2xl:space-y-24">
      <Example label={nav.howItWorks} title={t.lead} body={t.story} link={t.tryCv} to="/cvs">
        <ResumePreview />
      </Example>
      <Example label={t.integration} title={t.mcpTitle} body={t.mcpBody} link={mcp.setup} to="/mcp">
        <McpPreview />
      </Example>
    </div>
  )
}

function Example({
  label,
  title,
  body,
  link,
  to,
  children,
}: {
  label: string
  title: string
  body: string
  link: string
  to: '/cvs' | '/mcp'
  children: ReactNode
}) {
  const ai = to === '/mcp'
  const Icon = ai ? PlugIcon : FilePenLineIcon
  return (
    <section className="grid items-center gap-7 @2xl:grid-cols-[1fr_45%] @2xl:gap-8 @3xl:gap-12 @4xl:gap-16">
      <div className="min-w-0">
        <div className="mb-3 flex items-center gap-2 text-sm font-medium text-muted-foreground">
          <Icon className="size-4.5" aria-hidden="true" />
          {label}
        </div>
        <h2 className="text-[clamp(1.5rem,8.5cqw,1.875rem)] leading-[1.16] font-semibold tracking-[-0.035em] @4xl:text-[2.125rem]">
          {title}
        </h2>
        <p className="mt-4 leading-relaxed text-muted-foreground">{body}</p>
        <Link
          href={pageHref(to)}
          className={
            ai
              ? 'group/button mt-5 inline-flex items-center gap-2 rounded py-1 text-[0.9375rem] font-semibold text-black underline-offset-4 hover:underline focus-ring'
              : cn(
                  buttonVariants(),
                  'mt-6 h-auto gap-2 bg-black px-4 py-3 text-center font-semibold whitespace-normal hover:bg-black/80',
                )
          }
        >
          {link}
          <ArrowRightIcon
            className="size-4 shrink-0 motion-safe:transition-transform motion-safe:group-hover/button:translate-x-1"
            aria-hidden="true"
          />
        </Link>
      </div>
      <div className="mx-auto w-full min-w-0 max-w-[24rem]">{children}</div>
    </section>
  )
}

function ResumePreview() {
  const { support: t } = useT()
  const roles = [
    { name: t.service, icon: HeadsetIcon, first: t.serviceSummary, second: t.trainingSummary },
    { name: t.training, icon: GraduationCapIcon, first: t.trainingSummary, second: t.serviceSummary },
  ]
  return (
    <Tabs defaultValue={0} className="items-center gap-6">
      <TabsList activateOnFocus aria-label={t.example} className="h-auto! max-w-full rounded-full bg-band p-1">
        {roles.map(({ name, icon: Icon }, index) => (
          <TabsTrigger
            key={name}
            value={index}
            className="h-auto flex-initial rounded-full px-3 py-2 text-[0.8125rem] font-semibold whitespace-normal text-foreground/75 data-active:bg-card data-active:text-black @3xl:px-4"
          >
            <Icon className="hidden @xs:block" aria-hidden="true" />
            {name}
          </TabsTrigger>
        ))}
      </TabsList>
      <div className="grid w-full">
        {/* Let both versions size the same grid cell so switching never moves the page. */}
        {roles.map(({ name, first, second }, index) => (
          <TabsContent
            key={name}
            value={index}
            keepMounted
            hidden={false}
            className="col-start-1 row-start-1 rounded-2xl bg-card p-4 shadow-card ring-1 ring-border focus-visible:ring-2 focus-visible:ring-brand group/resume data-hidden:invisible @xs:p-5 @sm:p-6"
          >
            <div className="flex items-center gap-3">
              <ResumePortrait />
              <div>
                <h3 className="text-lg font-bold tracking-tight">{t.exampleName}</h3>
                <p className="text-[0.8125rem] font-medium text-muted-foreground">{name}</p>
              </div>
            </div>
            <p className="mt-5 mb-2 text-xs font-semibold text-muted-foreground">{t.example}</p>
            <p className="leading-6 text-pretty">
              <mark className="rounded bg-brand-soft box-decoration-clone px-1 py-0.5 font-semibold text-brand-strong motion-safe:transition-colors motion-safe:duration-300 group-data-hidden/resume:bg-transparent">
                {first}
              </mark>{' '}
              {second}
            </p>
          </TabsContent>
        ))}
      </div>
    </Tabs>
  )
}

function ResumePortrait() {
  return (
    <svg viewBox="0 0 56 56" aria-hidden="true" className="size-12 shrink-0 rounded-full bg-brand-soft">
      <path fill="var(--brand)" d="M4 58c1-12 10-18 24-18s23 6 24 18" />
      <g stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" strokeLinecap="round">
        <path fill="white" d="M22 33v9q6 8 12 0v-9" />
        <path fill="white" d="M15 23q-6-1-4 5 1 3 5 3 4 9 13 9c7 0 12-6 12-17q0-13-13-13T15 23Z" />
        <path fill="currentColor" d="M16 25c-6-8-2-16 5-16q6-7 14-2 7 0 7 7c1 4-5 5-8 2-3 4-9 4-12 1l-3 8z" />
        <path d="M24 25v1m12-1v1m-5 0 1 4h-2m-4 2q2 4 6 1" fill="none" />
      </g>
    </svg>
  )
}

function McpPreview() {
  const { support: t } = useT()
  return (
    <>
      <div
        aria-hidden="true"
        className="relative isolate mx-auto mb-5 grid h-28 w-[90%] grid-cols-[auto_auto] place-content-between"
      >
        <svg viewBox="0 0 320 112" preserveAspectRatio="none" className="absolute inset-0 -z-10 size-full text-brand">
          <path
            d="M24 24H75C113 24 97 56 135 56H185C223 56 207 24 245 24H296 M24 88H75C113 88 97 56 135 56H185C223 56 207 88 245 88H296"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeOpacity=".4"
          />
          {[75, 245].map((x) => (
            <g key={x} fill="currentColor">
              <circle cx={x} cy="24" r="3" />
              <circle cx={x} cy="88" r="3" />
            </g>
          ))}
        </svg>
        {[ClaudeLogo, CodexLogo, OpenAiLogo, CursorLogo].map((Logo, index) => (
          <div
            key={index}
            className="grid size-12 place-items-center rounded-xl bg-card shadow-card ring-1 ring-border"
          >
            <Logo className="size-7" />
          </div>
        ))}
        <div className="absolute top-1/2 left-1/2 -translate-1/2 rounded-[1.375rem] bg-card p-1.5 shadow-card ring-1 ring-border">
          <LogoMark className="size-14 @xs:size-16" />
        </div>
      </div>
      <div className="rounded-2xl bg-card p-5 shadow-card ring-1 ring-border">
        <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
          <h3 className="flex items-center gap-2 text-sm font-semibold">
            <MessageSquareTextIcon className="size-4.5" aria-hidden="true" />
            {t.prompt}
          </h3>
          <CopyButton value={t.samplePrompt} />
        </div>
        <p className="text-sm leading-relaxed select-all">{t.samplePrompt}</p>
      </div>
    </>
  )
}

function Comparison({ freeHours, freeLimits, proLimits }: Props) {
  const { support: t, settings, mcp } = useT()
  const { locale } = useLocale()
  const me = useMaybeMe()
  const included = <CheckIcon className="mx-auto size-5" aria-label={settings.included} />
  const excluded = <MinusIcon className="mx-auto size-5 text-muted-foreground" aria-label={settings.notIncluded} />
  const rows = [
    [t.newJobs, t.after(jobAge(locale, freeHours)), t.rightAway],
    [t.dailyCvs, freeLimits.dailyCvs, proLimits.dailyCvs],
    [settings.features.coverLetters, freeLimits.dailyLetters, proLimits.dailyLetters],
    [settings.features.fits, freeLimits.dailyFits, proLimits.dailyFits],
    [settings.features.forms, freeLimits.dailyPageAnswers, proLimits.dailyPageAnswers],
    [settings.features.queue, freeLimits.dailyQueue, proLimits.dailyQueue],
    [mcp.searches, freeLimits.mcpReads.searchesPerDay, proLimits.mcpReads.searchesPerDay],
    [mcp.views, freeLimits.mcpReads.jobViewsPerDay, proLimits.mcpReads.jobViewsPerDay],
    [t.autofill, included, included],
  ] as const

  return (
    <section>
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 id="comparison" className="text-3xl font-semibold tracking-tight @4xl:text-4xl">
          {t.compare}
        </h2>
        {(!me || me.plan === 'free') && (
          <a
            href="#plans"
            className="inline-flex items-center gap-1.5 rounded text-[0.9375rem] font-semibold underline-offset-4 hover:underline focus-ring"
          >
            {t.seePlans}
            <ArrowUpIcon className="size-4" aria-hidden="true" />
          </a>
        )}
      </div>
      <table
        aria-labelledby="comparison"
        className="mt-6 w-full table-fixed text-center text-sm [overflow-wrap:anywhere] @sm:mt-8 @sm:text-base"
      >
        <thead>
          <tr>
            <td className="w-[42%] @sm:w-1/2" />
            <th scope="col" className="py-4 font-semibold text-muted-foreground">
              {settings.plans.free}
            </th>
            <th scope="col" className="rounded-t-xl bg-brand-soft py-4 font-semibold text-brand-strong">
              {settings.plans.pro}
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([feature, free, pro]) => (
            <tr key={feature} className="group odd:bg-muted/70">
              <th scope="row" className="rounded-l-xl py-4 pr-3 pl-2 text-left font-medium @sm:pl-4">
                {feature}
              </th>
              <td className="px-1 py-4 text-muted-foreground">{free === 0 ? excluded : free}</td>
              <td className="bg-brand-soft/60 px-1 py-4 font-semibold text-brand-strong group-odd:bg-brand-soft group-last:rounded-b-xl">
                {pro}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

function Questions({ guestHours, freeHours, weekly, monthly }: Props) {
  const { support: t } = useT()
  const { locale } = useLocale()
  const questions = [
    [t.access, t.accessBody(jobAge(locale, guestHours), jobAge(locale, freeHours))],
    [t.free, t.freeBody],
    [t.mcpQuestion, t.mcpAnswer],
    [t.billing, t.billingBody(price(locale, 4 * weekly), price(locale, monthly))],
    [t.change, t.changeBody],
    [t.cancel, t.cancelBody],
  ]
  return (
    <section>
      <h2 className="text-3xl font-semibold tracking-tight @4xl:text-4xl">{t.questions}</h2>
      <div className="mt-6 space-y-2.5 @sm:mt-8">
        {questions.map(([title, body]) => (
          <details
            key={title}
            className="group rounded-2xl bg-muted px-4 transition-colors open:bg-brand-wash @sm:px-6"
          >
            <summary className="flex list-none items-center justify-between gap-4 rounded py-4 font-medium focus-ring @sm:py-6 @sm:text-lg [&::-webkit-details-marker]:hidden">
              {title}
              <PlusIcon aria-hidden="true" className="size-5 shrink-0 group-open:hidden" />
              <MinusIcon aria-hidden="true" className="hidden size-5 shrink-0 group-open:block" />
            </summary>
            <p className="max-w-3xl pb-6 leading-relaxed text-muted-foreground">{body}</p>
          </details>
        ))}
      </div>
    </section>
  )
}
