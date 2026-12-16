/**
 * Admin overview: the key numbers on one strip, AI costs, then the crawl at a glance: each ATS's boards as a bar
 * (watched and fine, failing, moved, dead; its length is its share of the biggest ATS), what waits,
 * the last audit; then boards that emptied, discovery, and company details. The counts read every job,
 * so they come after the page (deferred) and are shared for a few minutes (admin.Snapshot).
 */
import { Deferred, Link, router } from '@inertiajs/react'
import { RefreshCwIcon } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Block, humanize, PageHeader, Panel, StateDot, useFormat } from '@/components/admin/kit'
import { Skeleton } from '@/components/ui/skeleton'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useT } from '@/i18n'
import { cn } from '@/lib/cn'
import { pageHref } from '@/lib/me'
import type { AIUsage, AtsHealth, Counts, CrawlErrorKind, CrawlHealth as Health, Overview } from '@/types/admin'

export default function AdminOverview({ counts }: { counts?: Counts }) {
  const t = useT()
  const f = useFormat()
  const [refreshing, setRefreshing] = useState(false)

  function countAgain() {
    setRefreshing(true)
    router.reload({ only: ['counts'], data: { fresh: '1' }, onFinish: () => setRefreshing(false) })
  }

  return (
    <>
      <PageHeader
        title={t.admin.overview.title}
        description={t.admin.overview.description}
        actions={
          <div className="flex items-center gap-3">
            {counts && (
              <span className="text-xs text-muted-foreground" title={t.admin.overview.countsNote}>
                {t.admin.overview.countedAt(f.time(counts.overview.computedAt))}
              </span>
            )}
            <Button variant="outline" size="sm" onClick={countAgain} disabled={refreshing || !counts}>
              <RefreshCwIcon className={cn(refreshing && 'animate-spin motion-reduce:animate-none')} />
              {t.admin.overview.countAgain}
            </Button>
          </div>
        }
      />
      <Deferred
        data="counts"
        fallback={
          <div className="space-y-10">
            <Skeleton className="h-36 w-full rounded-xl" />
            <Skeleton className="h-64 w-full rounded-xl" />
            <Skeleton className="h-96 w-full rounded-xl" />
          </div>
        }
      >
        {counts && (
          <>
            <Numbers data={counts.overview} />
            <div className="mt-10 space-y-10">
              <AISpend data={counts.overview.ai} />
              <CrawlHealth data={counts.health} />
            </div>
          </>
        )}
      </Deferred>
    </>
  )
}

// ── The numbers strip ──

function Numbers({ data }: { data: Overview }) {
  const t = useT()
  const f = useFormat()
  const o = t.admin.overview
  const a = data.accuracy
  return (
    <div className="@container">
      <Panel className="grid divide-y @xl:grid-cols-2 @xl:divide-y-0 @5xl:grid-cols-5 @5xl:divide-x [&>*]:border-border">
        <Figure label={o.openJobs} value={f.n(data.jobs.open)} to="/admin/jobs">
          <Sub label={o.new24h} value={f.n(data.jobs.new24h)} />
          <Sub label={o.new7d} value={f.n(data.jobs.new7d)} />
          <Sub label={o.closed24h} value={f.n(data.jobs.closed24h)} />
        </Figure>
        <Figure label={o.companies} value={f.n(data.companies.total)} to="/admin/companies">
          <Sub label={o.withOpenJobs} value={f.n(data.companies.withOpenJobs)} />
          <Sub label={o.new7d} value={f.n(data.companies.new7d)} />
        </Figure>
        <Figure label={o.boards} value={f.n(data.boards.watched)}>
          <Sub label={o.neverChecked} value={f.n(data.boards.neverChecked)} />
          <Sub label={o.failing} value={f.n(data.boards.failing)} warn={data.boards.failing > 0} />
          <Sub label={o.dueNow} value={f.n(data.boards.dueNow)} />
        </Figure>
        <Figure label={o.people} value={f.n(data.users.total)} to="/admin/users">
          <Sub label={o.new7d} value={f.n(data.users.new7d)} />
          <Sub label={o.activeToday} value={f.n(data.users.activeToday)} />
          <Sub label={o.paid} value={f.n(data.users.paid)} />
          <Sub label={o.admins} value={f.n(data.users.admins)} />
        </Figure>
        <Figure label={o.accuracy} value={a ? f.pct(a.liveCorrect) : '—'}>
          {a ? (
            <>
              <p className="text-xs text-muted-foreground">{o.accuracyRange(f.pct(a.low), f.pct(a.high))}</p>
              <p className="text-xs text-muted-foreground">{o.accuracyCovers(f.pct(a.coveredShare))}</p>
            </>
          ) : (
            <p className="text-xs text-muted-foreground">{o.noAudit}</p>
          )}
        </Figure>
      </Panel>
    </div>
  )
}

function Figure({ label, value, to, children }: { label: string; value: string; to?: string; children: ReactNode }) {
  return (
    <div className="space-y-2 p-4 sm:p-5">
      {to ? (
        <Link
          href={pageHref(to)}
          className="text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline focus-ring rounded-sm"
        >
          {label}
        </Link>
      ) : (
        <p className="text-sm text-muted-foreground">{label}</p>
      )}
      <p className="font-mono text-2xl font-medium tracking-tight tabular-nums @7xl:text-3xl">{value}</p>
      <div className="space-y-0.5">{children}</div>
    </div>
  )
}

function Sub({ label, value, warn }: { label: string; value: string; warn?: boolean }) {
  return (
    <p className="flex items-baseline justify-between gap-3 text-xs text-muted-foreground">
      <span>{label}</span>
      <span className={cn('font-mono tabular-nums text-foreground', warn && 'text-warning')}>{value}</span>
    </p>
  )
}

// ── AI usage ──

function AISpend({ data }: { data: Overview['ai'] }) {
  const t = useT()
  const a = t.admin.overview.ai
  const f = useFormat()
  const cost = (usage: AIUsage) =>
    f.usd(usage.calls > 0 && usage.unknownCost === usage.calls ? null : usage.costMicroUsd)

  return (
    <Block title={a.title} description={a.description} className="@container">
      <Panel>
        <div className="grid divide-y @3xl:grid-cols-3 @3xl:divide-x @3xl:divide-y-0">
          {(['day', 'month', 'all'] as const).map((period) => {
            const u = data[period]
            return (
              <Figure key={period} label={a[period]} value={cost(u)}>
                <Sub label={a.calls} value={f.n(u.calls)} />
                <Sub label={a.tokens} value={f.n(u.inputTokens + u.outputTokens)} />
                <Sub label={t.admin.user.tokens} value={f.n(u.inputTokens) + ' / ' + f.n(u.outputTokens)} />
                <Sub label={a.cached} value={f.n(u.cachedInputTokens)} />
                <Sub label={a.reasoning} value={f.n(u.reasoningTokens)} />
                {u.unknownCost > 0 && <Sub label={a.unknown} value={f.n(u.unknownCost)} warn />}
              </Figure>
            )
          })}
        </div>
        {data.byPurpose.length > 0 && (
          <details className="border-t">
            <summary className="cursor-pointer px-4 py-3 text-sm font-medium hover:bg-muted/60 focus-ring sm:px-5">
              {a.byPurpose}
            </summary>
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>{t.admin.user.purpose}</TableHead>
                  <TableHead numeric>{t.admin.user.cost}</TableHead>
                  <TableHead numeric>{a.calls}</TableHead>
                  <TableHead numeric>{a.tokens}</TableHead>
                  <TableHead numeric>{t.admin.user.tokens}</TableHead>
                  <TableHead numeric>{a.unknown}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.byPurpose.map((u) => (
                  <TableRow key={u.purpose}>
                    <TableCell>{humanize(u.purpose)}</TableCell>
                    <TableCell numeric>{cost(u)}</TableCell>
                    <TableCell numeric>{f.n(u.calls)}</TableCell>
                    <TableCell numeric>{f.n(u.inputTokens + u.outputTokens)}</TableCell>
                    <TableCell numeric className="whitespace-nowrap">
                      {f.n(u.inputTokens)} / {f.n(u.outputTokens)}
                    </TableCell>
                    <TableCell numeric className={cn(u.unknownCost > 0 && 'text-warning')}>
                      {f.n(u.unknownCost)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </details>
        )}
      </Panel>
    </Block>
  )
}

// ── Crawl health ──

function CrawlHealth({ data }: { data: Health }) {
  const t = useT()
  const f = useFormat()
  const c = t.admin.crawl
  const biggest = Math.max(1, ...data.ats.map((a) => a.active + a.moved + a.dead))
  return (
    <>
      <Block title={c.title} description={c.description}>
        <Panel>
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>{c.ats}</TableHead>
                <TableHead className="w-[28%]">{c.boards}</TableHead>
                <TableHead numeric>{c.openJobs}</TableHead>
                <TableHead>{c.backlog}</TableHead>
                <TableHead>{c.failing}</TableHead>
                <TableHead>{c.audit}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.ats.map((a) => (
                <TableRow key={a.source}>
                  <TableCell>
                    <Link
                      href={pageHref(`/admin/jobs?ats=${a.source}`)}
                      className="font-medium underline-offset-4 hover:underline"
                    >
                      {a.source}
                    </Link>
                  </TableCell>
                  <TableCell>
                    <BoardBar ats={a} biggest={biggest} />
                  </TableCell>
                  <TableCell numeric>{f.n(a.openJobs)}</TableCell>
                  <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                    {a.dueNew + a.dueKnown === 0 ? (
                      '—'
                    ) : (
                      <>
                        <span className="text-foreground">{c.backlogNew(f.n(a.dueNew))}</span>,{' '}
                        {c.backlogKnown(f.n(a.dueKnown))}
                        {a.oldestDueHours != null && <span className="block">{c.oldest(f.n(a.oldestDueHours))}</span>}
                      </>
                    )}
                  </TableCell>
                  <TableCell className="text-xs">
                    <Failing failing={a.failing} />
                  </TableCell>
                  <TableCell className="text-xs">
                    <Audit audit={a.audit} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Panel>
      </Block>

      <div className="grid gap-10">
        <Block title={c.emptiedTitle} description={c.emptiedDescription}>
          {data.emptied.length ? (
            <Panel>
              <Table>
                <TableBody>
                  {data.emptied.map((b) => (
                    <TableRow key={b.feedId}>
                      <TableCell className="font-mono text-xs">
                        {b.employerId ? (
                          <Link
                            href={pageHref(`/admin/companies/${b.employerId}`)}
                            className="underline-offset-4 hover:underline"
                          >
                            {b.source}:{b.slug}
                          </Link>
                        ) : (
                          `${b.source}:${b.slug}`
                        )}
                      </TableCell>
                      <TableCell className="text-right text-xs text-muted-foreground">
                        {c.closedOpen(f.n(b.closed), f.n(b.open))}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </Panel>
          ) : (
            <p className="text-sm text-muted-foreground">{c.emptiedNone}</p>
          )}
        </Block>

        <Block title={c.discoveryTitle} description={c.discoveryDescription}>
          {data.discovery.length ? (
            <Panel>
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead>{c.job}</TableHead>
                    <TableHead>{c.lastRun}</TableHead>
                    <TableHead numeric>{c.found}</TableHead>
                    <TableHead numeric>{c.newBoards}</TableHead>
                    <TableHead>{c.nextRun}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {data.discovery.map((d) => (
                    <TableRow key={d.job}>
                      <TableCell className="align-top">
                        <span className="font-mono text-xs">{d.job}</span>
                        {d.note && <span className="block text-xs text-muted-foreground">{d.note}</span>}
                        {d.waitingFor && (
                          <span className="block text-xs text-muted-foreground">{c.waiting(d.waitingFor)}</span>
                        )}
                        {d.lastError && (
                          <span className="block text-xs text-destructive">
                            {c.failedTimes(d.failures)}: {d.lastError}
                          </span>
                        )}
                      </TableCell>
                      <TableCell className="align-top text-xs whitespace-nowrap">
                        {d.lastStartedAt ? f.dateTime(d.lastStartedAt) : t.admin.common.never}
                        {d.lastStartedAt && (
                          <span className="block text-muted-foreground">
                            {d.minutes == null ? c.running : c.minutes(d.minutes)}
                          </span>
                        )}
                      </TableCell>
                      <TableCell numeric className="align-top">
                        {f.n(d.lastFound)}
                      </TableCell>
                      <TableCell numeric className="align-top">
                        {f.n(d.lastNew)}
                      </TableCell>
                      <TableCell className="align-top text-xs whitespace-nowrap">{f.dateTime(d.nextRunAt)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </Panel>
          ) : (
            <p className="text-sm text-muted-foreground">{c.discoveryNone}</p>
          )}
        </Block>
      </div>

      <Block title={c.detailsTitle} description={c.detailsDescription(f.n(data.details.total))}>
        <Panel className="grid gap-x-8 gap-y-2.5 p-4 sm:grid-cols-2 sm:p-5 lg:grid-cols-3">
          {(Object.keys(c.details) as (keyof typeof c.details)[]).map((key) => {
            const share = data.details.total ? (data.details[key] ?? 0) / data.details.total : 0
            return (
              <div key={key} className="space-y-1">
                <div className="flex items-baseline justify-between gap-2 text-xs">
                  <span className="text-muted-foreground">{c.details[key]}</span>
                  <span className="font-mono tabular-nums">
                    {f.n(data.details[key] ?? 0)} <span className="text-muted-foreground">{f.pct(share)}</span>
                  </span>
                </div>
                <div className="h-1 overflow-hidden rounded-full bg-tint">
                  <div className="h-full rounded-full bg-brand" style={{ width: `${share * 100}%` }} />
                </div>
              </div>
            )
          })}
        </Panel>
      </Block>
    </>
  )
}

/**
 * One ATS's boards as a bar: watched and fine (blue, like the other bars here), watched but failing (amber), moved (grey), dead
 * (red). Its length is its share of the ATS with the most boards, so ATSs compare at a glance.
 */
function BoardBar({ ats, biggest }: { ats: AtsHealth; biggest: number }) {
  const t = useT()
  const f = useFormat()
  const c = t.admin.crawl
  const failing = Object.values(ats.failing).reduce((s, v) => s + (v ?? 0), 0)
  const parts = [
    { key: 'ok', n: Math.max(0, ats.active - failing), className: 'bg-brand', label: c.active },
    { key: 'failing', n: failing, className: 'bg-warning', label: c.failing },
    { key: 'moved', n: ats.moved, className: 'bg-muted-foreground/40', label: c.moved },
    { key: 'dead', n: ats.dead, className: 'bg-destructive', label: c.dead },
  ]
  const total = ats.active + ats.moved + ats.dead
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <div className="flex items-center gap-2" tabIndex={0}>
            <div
              className="flex h-2 min-w-1 overflow-hidden rounded-full"
              style={{ width: `${Math.max(2, (total / biggest) * 100)}%` }}
            >
              {parts.map((p) => p.n > 0 && <div key={p.key} className={p.className} style={{ flexGrow: p.n }} />)}
            </div>
            <span className="font-mono text-[0.75rem] text-muted-foreground tabular-nums">{f.n(total)}</span>
          </div>
        }
      />
      <TooltipContent>
        {parts.map((p) => `${p.label} ${f.n(p.n)}`).join(', ')}
        {ats.neverChecked > 0 && `. ${t.admin.overview.neverChecked} ${f.n(ats.neverChecked)}`}
      </TooltipContent>
    </Tooltip>
  )
}

function Failing({ failing }: { failing: Partial<Record<CrawlErrorKind, number>> }) {
  const t = useT()
  const f = useFormat()
  const entries = Object.entries(failing) as [CrawlErrorKind, number][]
  if (!entries.length) return <span className="text-muted-foreground">—</span>
  return (
    <span className="flex flex-col gap-0.5">
      {entries.map(([kind, n]) => (
        <StateDot key={kind} tone={kind === 'not_found' || kind === 'shape' ? 'bad' : 'warn'}>
          {t.admin.crawl.errorKinds[kind]} <span className="font-mono tabular-nums">{f.n(n)}</span>
        </StateDot>
      ))}
    </span>
  )
}

/** The audit's live-and-correct share with its 95% range drawn under it. */
function Audit({ audit }: { audit: AtsHealth['audit'] }) {
  const t = useT()
  const f = useFormat()
  if (!audit) return <span className="text-muted-foreground">{t.admin.crawl.notAudited}</span>
  const tone = audit.liveCorrect >= 0.9 ? 'bg-success' : audit.liveCorrect >= 0.75 ? 'bg-warning' : 'bg-destructive'
  return (
    <div className="w-32 space-y-1" title={t.admin.overview.accuracyRange(f.pct(audit.low), f.pct(audit.high))}>
      <div className="flex items-baseline justify-between">
        <span className="font-mono font-medium tabular-nums">{f.pct(audit.liveCorrect)}</span>
        <span className="text-[0.7rem] text-muted-foreground">
          {t.admin.crawl.auditSample(f.n(audit.sampled), audit.day.slice(5))}
        </span>
      </div>
      <div className="relative h-1 rounded-full bg-tint">
        <div
          className="absolute inset-y-0 rounded-full bg-foreground/15"
          style={{ left: `${audit.low * 100}%`, right: `${100 - audit.high * 100}%` }}
        />
        <div
          className={cn('absolute -top-0.5 h-2 w-0.5 rounded-full', tone)}
          style={{ left: `calc(${audit.liveCorrect * 100}% - 1px)` }}
        />
      </div>
    </div>
  )
}
