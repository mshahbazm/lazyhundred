import { Link, router, usePage } from '@inertiajs/react'
import {
  ArrowRightIcon,
  ClockIcon,
  FileTextIcon,
  LanguagesIcon,
  LogOutIcon,
  MailIcon,
  ListChecksIcon,
  ScanSearchIcon,
  ClipboardListIcon,
  PencilIcon,
  PlugIcon,
  Trash2Icon,
} from 'lucide-react'
import { useState } from 'react'
import { Confirm } from '@/components/app/confirm'
import { AutoApplySetup, ManageBilling } from '@/components/app/manage-billing'
import { Notice, useNotice } from '@/components/app/notice'
import { InlineError, PageHeader, Spinner } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { isLocale, LOCALE_LABELS, LOCALES, useLocale, useT } from '@/i18n'
import { useChooseLocale } from '@/lib/account'
import { useAction } from '@/lib/actions'
import { jobAge, shortDate } from '@/lib/format'
import { pageHref, useMe } from '@/lib/me'
import { useReloadWhile } from '@/lib/reload'
import type { PlanStatus } from '@/types/applying'

type Props = { linked: boolean; customer: boolean; ready: boolean; plan: PlanStatus }

export default function Settings(props: Props) {
  const { settings: t } = useT()
  return (
    <div className="mx-auto max-w-3xl">
      <PageHeader title={t.title} description={t.description} />
      <div className="space-y-9">
        <section>
          <h2 className="mb-3 text-lg font-semibold tracking-tight">{t.accountTitle}</h2>
          <div className="divide-y rounded-2xl border bg-card px-5 sm:px-6">
            <Identity />
            <Language />
          </div>
        </section>
        <PlanDetails {...props} />
        <AccountAccess />
      </div>
    </div>
  )
}

function Identity() {
  const { settings: t, common, nav } = useT()
  const me = useMe()
  const notice = useNotice()
  const update = useAction((name: string) => ({ method: 'patch', url: '/settings', data: { name } }))
  const [editing, setEditing] = useState(false)
  const [name, setName] = useState(me.name)
  const trimmed = name.trim()
  const canSave = !update.isPending && trimmed.length > 0 && trimmed !== me.name

  if (editing) {
    return (
      <form
        className="grid gap-3 py-5"
        onSubmit={(event) => {
          event.preventDefault()
          if (!canSave) return
          update.mutate(trimmed, {
            onSuccess: () => {
              setEditing(false)
              notice.show(t.saved)
            },
          })
        }}
      >
        <Label htmlFor="settings-name">{t.name}</Label>
        <div className="flex flex-wrap gap-2">
          <Input
            id="settings-name"
            className="h-9 flex-1 basis-56"
            value={name}
            required
            autoFocus
            disabled={update.isPending}
            maxLength={120}
            autoComplete="name"
            onChange={(e) => setName(e.target.value)}
          />
          <Button type="submit" size="lg" disabled={!canSave}>
            {update.isPending && <Spinner />}
            {t.save}
          </Button>
          <Button
            type="button"
            size="lg"
            variant="outline"
            disabled={update.isPending}
            onClick={() => setEditing(false)}
          >
            {common.cancel}
          </Button>
        </div>
        <InlineError error={update.error} />
        <p className="text-sm text-muted-foreground">{t.emailHint}</p>
        <span className="text-sm wrap-anywhere">{me.email}</span>
      </form>
    )
  }

  return (
    <div className="flex flex-wrap items-center gap-4 py-5">
      <div className="flex min-w-0 flex-1 basis-56 items-center gap-3">
        <span
          aria-hidden="true"
          className="grid size-11 shrink-0 place-items-center rounded-xl bg-ink-panel text-lg font-semibold text-primary-foreground uppercase"
        >
          {(me.name || me.email).slice(0, 1)}
        </span>
        <div className="min-w-0 space-y-0.5 wrap-anywhere">
          <p className="font-semibold">{me.name || nav.you}</p>
          <p className="text-sm text-muted-foreground">
            <span className="sr-only">{t.email} </span>
            {me.email}
          </p>
          <Notice text={notice.text} />
        </div>
      </div>
      <Button
        variant="outline"
        size="lg"
        onClick={() => {
          setName(me.name)
          update.reset()
          notice.clear()
          setEditing(true)
        }}
      >
        <PencilIcon />
        {t.editName}
      </Button>
    </div>
  )
}

function Language() {
  const { settings: t } = useT()
  const { locale } = useLocale()
  const choose = useChooseLocale()
  const languages = LOCALES.map((code) => ({ value: code, label: LOCALE_LABELS[code] }))
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 py-5">
      <div className="space-y-1">
        <p id="settings-language" className="text-sm font-medium">
          {t.language}
        </p>
        <p id="settings-language-hint" className="text-sm text-muted-foreground">
          {t.languageHint}
        </p>
      </div>
      <Select items={languages} value={locale} onValueChange={(v) => isLocale(v) && void choose(v)}>
        <SelectTrigger
          aria-labelledby="settings-language"
          aria-describedby="settings-language-hint"
          className="w-full sm:w-48"
        >
          <LanguagesIcon className="size-4 text-muted-foreground" />
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {languages.map((l) => (
            <SelectItem key={l.value} value={l.value} lang={l.value}>
              {l.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  )
}

function PlanDetails({ plan: status, linked: subscribed, customer, ready }: Props) {
  const { settings: t, support, nav, mcp } = useT()
  const { locale } = useLocale()
  // The portal can return before Stripe delivers the subscription update.
  const returned = new URLSearchParams(usePage().url.split('?')[1]).get('billing') === 'return'
  useReloadWhile(ready && customer && returned, ['auth', 'plan', 'linked', 'customer'], 8_000)
  const { plan, limits, interval } = status
  const free = plan === 'free'
  const features = [
    {
      Icon: ClockIcon,
      label: support.newJobs,
      value: !limits.jobDelayHours ? support.earlyAccess : support.after(jobAge(locale, limits.jobDelayHours)),
    },
    { Icon: FileTextIcon, label: support.dailyCvs, value: limits.dailyCvs },
    {
      Icon: MailIcon,
      label: t.features.coverLetters,
      value: limits.dailyLetters,
    },
    {
      Icon: ScanSearchIcon,
      label: t.features.fits,
      value: limits.dailyFits,
    },
    { Icon: ClipboardListIcon, label: t.features.forms, value: limits.dailyPageAnswers },
    { Icon: ListChecksIcon, label: t.features.queue, value: limits.dailyQueue },
    { Icon: ArrowRightIcon, label: support.autoApply, value: limits.monthlyAutoApplies },
    {
      Icon: PlugIcon,
      label: t.features.mcp,
      value: !limits.mcp ? (
        t.notIncluded
      ) : (
        <Link
          href={pageHref('/mcp')}
          className="inline-flex items-center gap-1 rounded underline-offset-4 hover:underline focus-ring"
        >
          {mcp.setup} <ArrowRightIcon className="size-4" />
        </Link>
      ),
    },
  ]
  return (
    <section>
      <h2 className="mb-3 text-lg font-semibold tracking-tight">{t.planTitle}</h2>
      <div className="overflow-hidden rounded-2xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b bg-muted/40 px-5 py-4 sm:px-6">
          <div className="space-y-1">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <p className="text-xl font-semibold tracking-tight">
                {t.plans[plan]}
                {interval && <> · {t.intervals[interval]}</>}
              </p>
            </div>
            {plan === 'ultra' && <AutoApplySetup />}
            {subscribed && (
              <p className="max-w-md text-sm text-muted-foreground">
                {free ? support.paymentCheck : support.portalHint}
              </p>
            )}
            {status.expiresAt && !subscribed && (
              <p className="text-sm text-muted-foreground">{t.endsOn(shortDate(locale, status.expiresAt))}</p>
            )}
          </div>
          {free && !subscribed && (
            <Button variant="brand" size="lg" nativeButton={false} render={<Link href={pageHref('/pro')} />}>
              {nav.support} <ArrowRightIcon />
            </Button>
          )}
          {customer && <ManageBilling ready={ready} history={!subscribed} />}
        </div>
        <dl className="divide-y px-5 text-sm sm:px-6">
          {features.map(({ Icon, label, value }) => (
            <div key={label} className="flex items-center justify-between gap-4 py-3.5">
              <dt className="flex items-center gap-2.5 text-muted-foreground">
                <Icon className="size-4 shrink-0" />
                {label}
              </dt>
              <dd className="text-right font-medium">{value === 0 ? t.notIncluded : value}</dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  )
}

function AccountAccess() {
  const { settings: t } = useT()
  const me = useMe()
  const remove = useAction<void>(() => ({ method: 'delete', url: '/settings/account' }))
  return (
    <section>
      <h2 className="mb-3 text-lg font-semibold tracking-tight">{t.accessTitle}</h2>
      <div className="divide-y border-y text-sm text-muted-foreground">
        <div className="flex flex-wrap items-center justify-between gap-4 py-5">
          <p className="max-w-lg flex-1 basis-72">{t.signOutDescription}</p>
          <Button
            size="lg"
            variant="outline"
            className="text-foreground"
            onClick={() => router.post(pageHref('/sign-out'))}
          >
            <LogOutIcon />
            {t.signOut}
          </Button>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-4 py-5">
          <p className="max-w-lg flex-1 basis-72">{t.deleteDescription}</p>
          <Confirm
            trigger={
              <Button size="lg" variant="destructive">
                <Trash2Icon />
                {t.delete}
              </Button>
            }
            title={t.deleteConfirmTitle}
            description={t.deleteConfirmBody(me.email)}
            confirm={t.deleteConfirm}
            onConfirm={() => remove.mutateAsync()}
          />
        </div>
      </div>
    </section>
  )
}
