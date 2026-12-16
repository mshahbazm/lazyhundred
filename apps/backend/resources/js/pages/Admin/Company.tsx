/** Admin: one company: what we know about it, its boards and their health, its newest jobs, its months. */
import { Link } from '@inertiajs/react'
import { ExternalLinkIcon } from 'lucide-react'
import {
  Block,
  Chips,
  CompanyMark,
  Field,
  Fields,
  humanize,
  Panel,
  StateDot,
  useFormat,
  wordFor,
} from '@/components/admin/kit'
import { JobsTable } from '@/components/admin/jobs-table'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { Board, Company } from '@/types/admin'

export default function AdminCompany({ company: co }: { company: Company }) {
  const t = useT()
  const c = t.admin.company
  const f = useFormat()
  const links = Object.entries(co.links)
  return (
    <div className="space-y-10">
      <header className="flex flex-wrap items-start gap-4">
        <CompanyMark name={co.name} logoUrl={co.logoUrl} size="lg" />
        <div className="min-w-0 flex-1 space-y-1">
          <h1 className="text-2xl font-semibold tracking-tight">{co.name}</h1>
          <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
            {co.website && (
              <a
                href={`https://${co.website}`}
                target="_blank"
                rel="noreferrer noopener"
                className="inline-flex items-center gap-1 underline-offset-4 hover:text-foreground hover:underline"
              >
                {co.website}
                <ExternalLinkIcon className="size-3" />
              </a>
            )}
            <span>{t.admin.companies.kinds[co.kind]}</span>
            <span className="tabular-nums">
              {t.admin.companies.openJobs}: {f.n(co.openJobs)}
            </span>
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          nativeButton={false}
          render={<Link href={pageHref(`/admin/jobs?company=${co.id}`)} />}
        >
          {c.allJobs}
        </Button>
      </header>

      <Block title={c.about}>
        {co.description && <p className="max-w-prose text-sm text-muted-foreground">{co.description}</p>}
        <Fields>
          <Field label={t.admin.companies.industry}>
            {co.industry && (
              <>
                {humanize(co.industry)}{' '}
                <span className="text-xs text-muted-foreground">
                  ({co.industryStated ? c.industryStated : c.industryModel})
                </span>
              </>
            )}
          </Field>
          <Field label={c.size}>
            {co.size && (
              <>
                {co.size}{' '}
                <span className="text-xs text-muted-foreground">
                  ({co.sizeSource === 'stated' ? c.sizeStated : c.sizeEstimated})
                </span>
              </>
            )}
          </Field>
          <Field label={c.employees}>{co.employeeCount != null ? f.n(co.employeeCount) : null}</Field>
          <Field label={c.founded}>{co.foundedYear}</Field>
          <Field label={c.based}>{[co.hq.city, co.country].filter(Boolean).join(', ')}</Field>
          <Field label={c.address}>{co.address && Object.values(co.address).filter(Boolean).join(', ')}</Field>
          <Field label={c.hiresFrom}>{co.hiresFrom?.length ? <Chips values={co.hiresFrom} max={12} /> : null}</Field>
          <Field label={c.focus}>
            {co.focusCategories?.length
              ? co.focusCategories.map((v) => wordFor(t.jobs.categories, v)).join(', ')
              : null}
          </Field>
          <Field label={c.remote}>{co.remotePercent != null ? `${co.remotePercent}%` : null}</Field>
          <Field label={c.duplicates}>{co.duplicatePercent != null ? `${co.duplicatePercent}%` : null}</Field>
          <Field label={c.pay}>
            {co.typicalPay &&
              `${f.money(co.typicalPay.min, co.typicalPay.currency ?? 'USD')} – ${f.money(co.typicalPay.max, co.typicalPay.currency ?? 'USD')}${co.typicalPay.unit ? ` ${wordFor(t.jobs.per, co.typicalPay.unit)}` : ''}`}
          </Field>
          <Field label={c.links}>
            {links.length
              ? links.map(([site, url]) => (
                  <a
                    key={site}
                    href={url}
                    target="_blank"
                    rel="noreferrer noopener"
                    className="mr-3 underline-offset-4 hover:underline"
                  >
                    {humanize(site)}
                  </a>
                ))
              : null}
          </Field>
          <Field label={c.firstSeen}>{f.date(co.createdAt)}</Field>
          <Field label={c.updated}>{f.dateTime(co.updatedAt)}</Field>
        </Fields>
      </Block>

      <Block title={c.boardsTitle} description={c.boardsDescription}>
        <Panel>
          <BoardsTable boards={co.boards} />
        </Panel>
      </Block>

      <Block
        title={c.jobsTitle}
        actions={
          co.openJobs > co.jobs.length ? (
            <Link
              href={pageHref(`/admin/jobs?company=${co.id}`)}
              className="text-sm text-brand underline-offset-4 hover:underline"
            >
              {c.allJobs}
            </Link>
          ) : undefined
        }
      >
        {co.jobs.length ? (
          <Panel>
            <JobsTable rows={co.jobs} hideCompany />
          </Panel>
        ) : (
          <p className="text-sm text-muted-foreground">{c.noJobs}</p>
        )}
      </Block>

      <Block title={c.monthsTitle} description={c.monthsDescription}>
        {co.months.length ? (
          <Panel>
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>{c.month}</TableHead>
                  <TableHead numeric>{c.opened}</TableHead>
                  <TableHead numeric>{c.backlog}</TableHead>
                  <TableHead numeric>{c.closedCount}</TableHead>
                  <TableHead numeric>{c.openAtEnd}</TableHead>
                  <TableHead numeric>{c.medianDays}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {co.months.map((m) => (
                  <TableRow key={m.month}>
                    <TableCell>{f.month(m.month)}</TableCell>
                    <TableCell numeric>{f.n(m.opened)}</TableCell>
                    <TableCell numeric>{f.n(m.backlog)}</TableCell>
                    <TableCell numeric>{f.n(m.closed)}</TableCell>
                    <TableCell numeric>{f.n(m.openAtEnd)}</TableCell>
                    <TableCell numeric>{f.n(m.medianDaysOpen)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>
        ) : (
          <p className="text-sm text-muted-foreground">{c.noMonths}</p>
        )}
      </Block>

      <Block title={c.enrichTitle}>
        <Fields>
          <Field label={c.factsAt}>{co.enrich.factsAt && f.dateTime(co.enrich.factsAt)}</Field>
          <Field label={c.homepageReadAt}>{co.enrich.homepageReadAt && f.dateTime(co.enrich.homepageReadAt)}</Field>
          <Field label={c.homepageError}>{co.enrich.homepageError}</Field>
          <Field label={c.industryAt}>{co.enrich.industryAt && f.dateTime(co.enrich.industryAt)}</Field>
          <Field label={c.industryError}>
            {co.enrich.industryError && `${co.enrich.industryError} (${co.enrich.industryFailures})`}
          </Field>
          <Field label={c.logoSource}>{co.logoSource}</Field>
        </Fields>
      </Block>
    </div>
  )
}

/** A board's state: watched and fine, watched but failing, moved or dead. */
function boardTone(b: Pick<Board, 'status' | 'failures'>) {
  return b.status === 'dead' ? 'bad' : b.status === 'moved' ? 'quiet' : b.failures > 0 ? 'warn' : 'good'
}

function BoardsTable({ boards }: { boards: Board[] }) {
  const t = useT()
  const c = t.admin.company
  const f = useFormat()
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{c.board}</TableHead>
          <TableHead>{c.status}</TableHead>
          <TableHead numeric>{t.admin.companies.openJobs}</TableHead>
          <TableHead>{c.lastChecked}</TableHead>
          <TableHead>{c.lastOk}</TableHead>
          <TableHead>{c.nextCheck}</TableHead>
          <TableHead>{c.foundVia}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {boards.map((b) => (
          <TableRow key={b.id}>
            <TableCell className="align-top">
              <span className="font-mono text-xs">
                {b.source}:{b.slug}
              </span>
              {b.name && <span className="block text-xs text-muted-foreground">{b.name}</span>}
            </TableCell>
            <TableCell className="align-top text-xs">
              <StateDot tone={boardTone(b)}>{humanize(b.status)}</StateDot>
              {b.failures > 0 && <span className="block text-muted-foreground">{c.failures(b.failures)}</span>}
              {b.lastError && (
                <span className="block max-w-64 truncate font-mono text-[0.7rem] text-destructive" title={b.lastError}>
                  {b.lastError}
                </span>
              )}
              {b.catchingUp && <span className="block text-muted-foreground">{c.catchingUp}</span>}
            </TableCell>
            <TableCell numeric className="align-top">
              {f.n(b.openJobs)}
            </TableCell>
            <TableCell className="align-top text-xs whitespace-nowrap">{f.ago(b.lastCheckedAt)}</TableCell>
            <TableCell className="align-top text-xs whitespace-nowrap">{f.ago(b.lastOkAt)}</TableCell>
            <TableCell className="align-top text-xs whitespace-nowrap">{f.ago(b.nextCheckAt)}</TableCell>
            <TableCell className="align-top text-xs text-muted-foreground">{humanize(b.foundVia)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
