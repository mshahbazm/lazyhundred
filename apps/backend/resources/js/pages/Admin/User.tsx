/**
 * Admin: one person: their account and plan (which staff may change, logged), admin role, profile in
 * brief, CVs, applications, saved jobs, AI apps, and what our AI spent on them.
 */
import { Link } from '@inertiajs/react'
import { ShieldCheckIcon, ShieldIcon } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Block, Field, Fields, humanize, Panel, PlanLabel, Spinner, useFormat, wordFor } from '@/components/admin/kit'
import { LogTable } from '@/components/admin/log-table'
import { Confirm, InlineError, send } from '@/components/admin/confirm'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { Plan } from '@/types'
import type { LogEntry, User } from '@/types/admin'

type Props = { user: User; log: LogEntry[]; plans: Plan[]; isSelf: boolean }

export default function AdminUser({ user: u, log: entries, plans, isSelf }: Props) {
  const t = useT()
  const c = t.admin.user
  const f = useFormat()

  return (
    <div className="space-y-10">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 space-y-1">
          <h1 className="flex flex-wrap items-center gap-2 text-2xl font-semibold tracking-tight">
            {u.name || u.email}
            {u.role === 'admin' && <Badge>{t.admin.users.admin}</Badge>}
          </h1>
          <p className="text-sm text-muted-foreground">
            {u.email} <PlanLabel user={u} />
          </p>
        </div>
      </header>

      <div className="grid gap-10 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <Block title={c.account}>
          <Fields className="sm:grid-cols-1">
            <Field label={c.email}>{u.email}</Field>
            <Field label={c.signIn}>{u.signIn?.map(humanize).join(', ')}</Field>
            <Field label={c.language}>{u.locale}</Field>
            <Field label={c.joined}>{f.dateTime(u.createdAt)}</Field>
            <Field label={c.lastSeen}>{u.lastSeenAt ? f.ago(u.lastSeenAt) : t.admin.common.never}</Field>
          </Fields>
        </Block>
        <div className="space-y-8">
          <PlanEditor user={u} plans={plans} />
          <RoleEditor user={u} isSelf={isSelf} />
        </div>
      </div>

      <Block title={c.profileTitle}>
        {u.profile ? (
          <Fields>
            <Field label={c.headline} wide>
              {u.profile.headline}
            </Field>
            <Field label={c.place}>{[u.profile.city, u.profile.country].filter(Boolean).join(', ')}</Field>
            <Field label={c.experience}>{u.profile.yearsExperience}</Field>
            <Field label={c.skills}>{f.n(u.profile.skills)}</Field>
            <Field label={c.roles}>{u.profile.categories?.map((v) => wordFor(t.jobs.categories, v)).join(', ')}</Field>
            <Field label={c.openToWork}>{u.profile.openToWork ? t.admin.common.yes : t.admin.common.no}</Field>
            <Field label={c.profileUpdated}>{f.dateTime(u.profile.updatedAt)}</Field>
          </Fields>
        ) : (
          <p className="text-sm text-muted-foreground">{c.noProfile}</p>
        )}
      </Block>

      <ListBlock title={c.applicationsTitle} empty={c.noApplications} rows={u.applicationList ?? []}>
        {(a) => (
          <TableRow key={a.id}>
            <TableCell className="max-w-80 truncate">
              <JobTitle jobId={a.jobId} title={a.title} />
              {a.company && <span className="block truncate text-xs text-muted-foreground">{a.company}</span>}
            </TableCell>
            <TableCell className="text-xs">{wordFor(t.applications.status, a.status)}</TableCell>
            <TableCell className="text-xs text-muted-foreground">{humanize(a.source)}</TableCell>
            <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
              {f.date(a.appliedAt ?? a.updatedAt)}
            </TableCell>
          </TableRow>
        )}
      </ListBlock>

      <div className="grid gap-10 xl:grid-cols-2">
        <ListBlock title={c.savedTitle} empty={c.noSaved} rows={u.savedJobList ?? []}>
          {(s) => (
            <TableRow key={s.id}>
              <TableCell className="max-w-72 truncate">
                <JobTitle jobId={s.jobId} title={s.title} />
                {s.company && <span className="block truncate text-xs text-muted-foreground">{s.company}</span>}
              </TableCell>
              <TableCell className="text-xs">{humanize(s.status)}</TableCell>
              <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
                {f.date(s.createdAt)}
              </TableCell>
            </TableRow>
          )}
        </ListBlock>
        <ListBlock title={c.cvsTitle} empty={c.noCvs} rows={u.cvList ?? []}>
          {(cv) => (
            <TableRow key={cv.id}>
              <TableCell className="max-w-64 truncate">
                {cv.label} {cv.isDefault && <Badge variant="secondary">{c.defaultCv}</Badge>}
              </TableCell>
              <TableCell className="text-xs text-muted-foreground">
                {humanize(cv.source)}
                {cv.status && cv.status !== 'done' ? ` (${cv.status})` : ''}
              </TableCell>
              <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
                {f.date(cv.createdAt)}
              </TableCell>
            </TableRow>
          )}
        </ListBlock>
      </div>

      <div className="grid gap-10 xl:grid-cols-2">
        <Block title={c.queueTitle}>
          {Object.keys(u.prepared).length ? (
            <Fields className="sm:grid-cols-1">
              {Object.entries(u.prepared).map(([status, n]) => (
                <Field key={status} label={wordFor(t.applications.prepared, status)}>
                  {f.n(n)}
                </Field>
              ))}
            </Fields>
          ) : (
            <p className="text-sm text-muted-foreground">{c.noQueue}</p>
          )}
        </Block>
        <ListBlock title={c.appsTitle} empty={c.noApps} rows={u.connectedAppList ?? []}>
          {(app) => (
            <TableRow key={app.clientId}>
              <TableCell className="max-w-64 truncate">{app.name ?? app.clientId}</TableCell>
              <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                {c.connected} {f.date(app.connectedAt)}
              </TableCell>
              <TableCell className="text-right text-xs whitespace-nowrap text-muted-foreground">
                {c.lastUsed} {app.lastUsedAt ? f.ago(app.lastUsedAt) : t.admin.common.never}
              </TableCell>
            </TableRow>
          )}
        </ListBlock>
      </div>

      <Block
        title={c.aiTitle}
        description={c.aiSummary(f.n(u.ai.calls30d), f.usd(u.ai.costMicroUsd30d), f.usd(u.ai.costMicroUsdAll))}
      >
        {u.ai.recent?.length ? (
          <Panel>
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>{c.purpose}</TableHead>
                  <TableHead>{c.model}</TableHead>
                  <TableHead>{c.outcome}</TableHead>
                  <TableHead numeric>{c.tokens}</TableHead>
                  <TableHead numeric>{c.cost}</TableHead>
                  <TableHead>{c.when}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {u.ai.recent.map((a) => (
                  <TableRow key={a.id}>
                    <TableCell className="text-xs">{humanize(a.purpose)}</TableCell>
                    <TableCell className="font-mono text-xs">{a.model}</TableCell>
                    <TableCell className="text-xs">{humanize(a.outcome)}</TableCell>
                    <TableCell numeric>
                      {f.n(a.inputTokens)} / {f.n(a.outputTokens)}
                    </TableCell>
                    <TableCell numeric>{f.usd(a.costMicroUsd)}</TableCell>
                    <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                      {f.dateTime(a.createdAt)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>
        ) : (
          <p className="text-sm text-muted-foreground">{c.noAi}</p>
        )}
      </Block>

      {entries.length > 0 && (
        <Block title={c.logTitle}>
          <Panel>
            <LogTable rows={entries} hideTarget />
          </Panel>
        </Block>
      )}
    </div>
  )
}

function JobTitle({ jobId, title }: { jobId: string | null; title: string | null }) {
  const t = useT()
  const text = title || t.admin.common.unknown
  return jobId ? (
    <Link href={pageHref(`/admin/jobs/${jobId}`)} className="font-medium underline-offset-4 hover:underline">
      {text}
    </Link>
  ) : (
    <span className="font-medium">{text}</span>
  )
}

/** A titled table of one of the person's lists, or a line saying there's nothing. */
function ListBlock<T>({
  title,
  empty,
  rows,
  children,
}: {
  title: string
  empty: string
  rows: T[]
  children: (row: T) => ReactNode
}) {
  return (
    <Block title={title}>
      {rows.length ? (
        <Panel>
          <Table>
            <TableBody>{rows.map(children)}</TableBody>
          </Table>
        </Panel>
      ) : (
        <p className="text-sm text-muted-foreground">{empty}</p>
      )}
    </Block>
  )
}

function PlanEditor({ user, plans }: { user: User; plans: Plan[] }) {
  const t = useT()
  const c = t.admin.user
  const f = useFormat()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [plan, setPlanChoice] = useState<Plan>(user.planStatus.plan)
  const [days, setDays] = useState('')
  const s = user.planStatus
  const dayCount = plan !== 'free' && days.trim() ? Number(days) : null
  const valid = dayCount === null || (Number.isInteger(dayCount) && dayCount >= 1 && dayCount <= 3650)

  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="space-y-1">
        <h2 className="text-sm font-semibold">{c.planTitle}</h2>
        <p className="text-sm">
          {c.inForce(t.settings.plans[s.plan])}
          {s.interval && <> · {t.settings.intervals[s.interval]}</>}
          {s.plan !== 'free' && !user.subscribed && (
            <span className="text-muted-foreground"> · {s.expiresAt ? c.until(f.date(s.expiresAt)) : c.openEnded}</span>
          )}
        </p>
      </div>
      {user.subscribed ? (
        <p className="text-sm text-muted-foreground">{t.errors.SUBSCRIPTION_MANAGED}</p>
      ) : (
        <form
          className="space-y-2.5"
          onSubmit={(e) => {
            e.preventDefault()
            if (!valid) return
            setBusy(true)
            setError(null)
            setSaved(false)
            send('put', pageHref(`/admin/users/${user.id}/plan`), { plan, days: dayCount })
              .then(() => {
                setSaved(true)
                setDays('')
              })
              .catch((code: string) => setError(code))
              .finally(() => setBusy(false))
          }}
        >
          <p className="text-xs text-muted-foreground">{c.planDescription}</p>
          <div className="flex flex-wrap items-end gap-2">
            <label className="grid gap-1 text-xs text-muted-foreground">
              {c.newPlan}
              <NativeSelect
                value={plan}
                onChange={(e) => setPlanChoice(e.target.value as Plan)}
                className="text-foreground"
              >
                {plans.map((p) => (
                  <NativeSelectOption key={p} value={p}>
                    {wordFor(t.settings.plans, p)}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </label>
            {plan !== 'free' && (
              <label className="grid gap-1 text-xs text-muted-foreground">
                {c.days}
                <Input
                  type="number"
                  min={1}
                  max={3650}
                  inputMode="numeric"
                  value={days}
                  onChange={(e) => setDays(e.target.value)}
                  className="w-20"
                  aria-invalid={!valid}
                />
              </label>
            )}
            <Button
              type="submit"
              size="sm"
              disabled={!valid || busy || (s.plan === plan && !s.expiresAt && !dayCount)}
              className="mb-0.5"
            >
              {busy && <Spinner className="size-3.5" />}
              {c.savePlan}
            </Button>
          </div>
          {plan !== 'free' && <p className="text-xs text-muted-foreground">{c.daysHint}</p>}
          <InlineError code={error} />
          {saved && (
            <p role="status" className="text-xs text-success">
              {c.planSaved}
            </p>
          )}
        </form>
      )}
    </section>
  )
}

function RoleEditor({ user, isSelf }: { user: User; isSelf: boolean }) {
  const t = useT()
  const c = t.admin.user
  const admin = user.role === 'admin'
  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="flex items-start gap-2.5">
        {admin ? (
          <ShieldCheckIcon className="mt-0.5 size-4 text-brand" />
        ) : (
          <ShieldIcon className="mt-0.5 size-4 text-muted-foreground" />
        )}
        <div className="space-y-0.5">
          <h2 className="text-sm font-semibold">{c.roleTitle}</h2>
          <p className="text-sm text-muted-foreground">{admin ? c.isAdmin : c.notAdmin}</p>
        </div>
      </div>
      {/* Nobody removes their own admin role here (the API refuses it too): another admin, or the command line, does. */}
      {!(admin && isSelf) && (
        <Confirm
          trigger={
            <Button variant={admin ? 'destructive' : 'outline'} size="sm">
              {admin ? c.removeAdmin : c.makeAdmin}
            </Button>
          }
          title={admin ? c.removeAdminTitle(user.email) : c.makeAdminTitle(user.email)}
          description={admin ? c.removeAdminBody : c.makeAdminBody}
          confirm={admin ? c.removeAdmin : c.makeAdmin}
          destructive={admin}
          onConfirm={() => send('put', pageHref(`/admin/users/${user.id}/role`), { role: admin ? 'user' : 'admin' })}
        />
      )}
    </section>
  )
}
