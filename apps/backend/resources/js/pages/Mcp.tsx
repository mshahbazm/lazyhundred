// Never load a client-supplied logo or link to its unverified URL.
import { Link, router } from '@inertiajs/react'
import { PlugIcon } from 'lucide-react'
import { useState } from 'react'
import { CopyBlock } from '@/components/app/copy-block'
import { PageHeader } from '@/components/app/page'
import { McpSetup } from '@/components/mcp/setup'
import { Button } from '@/components/ui/button'
import { useLocale, useT } from '@/i18n'
import { pageHref, useMaybeMe, useSignInHref } from '@/lib/me'
import type { PlanLimits } from '@/types/applying'

type ConnectedApp = {
  clientId: string
  name: string | null
  uri: string | null
  connectedAt: string
  lastUsedAt: string | null
}

type Props = { apps: ConnectedApp[]; mcpUrl: string; reads: PlanLimits['mcpReads']; pageSize: number }

export default function Mcp({ apps, mcpUrl, reads, pageSize }: Props) {
  const { mcp: t, nav, support } = useT()
  const me = useMaybeMe()
  const signIn = useSignInHref()
  return (
    <div>
      <PageHeader title={nav.mcp} description={t.description} />
      <section className="mb-8 space-y-3">
        <h2 className="font-semibold">{t.address}</h2>
        <CopyBlock text={mcpUrl} kind="address" />
        <p className="text-sm leading-relaxed text-muted-foreground">
          {!me && t.signIn} {t.allowance(reads.searchesPerDay, reads.jobViewsPerDay, pageSize)}{' '}
          {!me ? (
            <a className="font-medium text-foreground underline underline-offset-4 focus-ring" href={signIn}>
              {nav.signUp}
            </a>
          ) : me.plan === 'free' ? (
            <Link
              className="font-medium text-foreground underline underline-offset-4 focus-ring"
              href={pageHref('/pro')}
            >
              {support.seePlans}
            </Link>
          ) : null}
        </p>
        <p className="text-sm leading-relaxed text-muted-foreground">{t.match}</p>
      </section>
      <McpSetup mcpUrl={mcpUrl} />
      {apps.length > 0 && (
        <section className="mt-10 border-t pt-7">
          <h2 className="text-lg font-semibold">{t.connectedTitle}</h2>
          <p className="mt-1 text-sm text-muted-foreground">{t.connectedDescription}</p>
          <ul className="mt-4 divide-y overflow-hidden rounded-xl border bg-card">
            {apps.map((app) => (
              <AppRow key={app.clientId} app={app} />
            ))}
          </ul>
        </section>
      )}
    </div>
  )
}

function AppRow({ app }: { app: ConnectedApp }) {
  const t = useT()
  const { locale } = useLocale()
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const name = app.name ?? t.mcp.unnamed
  const date = (iso: string) => new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(new Date(iso))
  return (
    <li className="px-5 py-3.5">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <span
          className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted text-foreground [&_svg]:size-4"
          aria-hidden="true"
        >
          <PlugIcon />
        </span>
        <div className="min-w-0 flex-1 basis-48">
          <p className="truncate font-medium">{name}</p>
          <p className="truncate text-sm text-muted-foreground">
            {t.mcp.connectedOn(date(app.connectedAt))},{' '}
            {app.lastUsedAt ? t.mcp.lastUsed(date(app.lastUsedAt)) : t.mcp.neverUsed}
          </p>
        </div>
        {!asking && (
          <Button size="sm" variant="outline" onClick={() => setAsking(true)}>
            {t.mcp.disconnect}
          </Button>
        )}
      </div>
      {asking && (
        <div className="mt-3 rounded-xl border p-3">
          <p className="font-medium">{t.mcp.disconnectTitle(name)}</p>
          <p className="mt-1 text-sm text-muted-foreground">{t.mcp.disconnectBody}</p>
          <div className="mt-3 flex gap-2">
            <Button
              size="sm"
              variant="destructive"
              disabled={busy}
              onClick={() =>
                router.delete(pageHref(`/mcp/${encodeURIComponent(app.clientId)}`), {
                  preserveScroll: true,
                  onStart: () => setBusy(true),
                  onFinish: () => setBusy(false),
                })
              }
            >
              {t.mcp.disconnect}
            </Button>
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => setAsking(false)}>
              {t.common.cancel}
            </Button>
          </div>
        </div>
      )}
    </li>
  )
}
