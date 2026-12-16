/** Admin: buyers' data API keys and their last 30 days of use. Keys are made on the command line; here they can be revoked. */
import { CheckIcon, CopyIcon, KeyRoundIcon } from 'lucide-react'
import { useState } from 'react'
import { Confirm, send } from '@/components/admin/confirm'
import { EmptyState, PageHeader, Panel, StateDot, useFormat } from '@/components/admin/kit'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { DataKey } from '@/types/admin'

/** Run on the server (`apps/backend`, commands/data_key.go); prints the new key once. */
const MAKE_KEY_COMMAND = 'go run . data:key create "Buyer name"'

export default function AdminDataKeys({ keys }: { keys: DataKey[] }) {
  const t = useT()
  const k = t.admin.keys
  return (
    <>
      <PageHeader title={k.title} description={k.description} className="mb-5" />
      <div className="mb-8 max-w-xl space-y-1.5">
        <p className="text-xs font-medium">{k.makeOne}</p>
        <Command text={MAKE_KEY_COMMAND} />
      </div>
      {!keys.length ? (
        <EmptyState icon={<KeyRoundIcon />} title={k.empty} description={k.emptyBody} />
      ) : (
        <Panel>
          <KeysTable keys={keys} />
        </Panel>
      )}
    </>
  )
}

function KeysTable({ keys }: { keys: DataKey[] }) {
  const t = useT()
  const k = t.admin.keys
  const f = useFormat()
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{k.buyer}</TableHead>
          <TableHead>{k.state}</TableHead>
          <TableHead>{k.created}</TableHead>
          <TableHead>{k.lastUsed}</TableHead>
          <TableHead numeric>{k.requests}</TableHead>
          <TableHead numeric>{k.rows}</TableHead>
          <TableHead>{k.usage}</TableHead>
          <TableHead />
        </TableRow>
      </TableHeader>
      <TableBody>
        {keys.map((key) => (
          <TableRow key={key.id}>
            <TableCell>
              <span className="block font-medium">{key.name}</span>
              <span className="font-mono text-xs text-muted-foreground">{key.keyPrefix}…</span>
            </TableCell>
            <TableCell className="text-xs">
              {key.revokedAt ? (
                <StateDot tone="quiet">{k.revoked(f.date(key.revokedAt))}</StateDot>
              ) : (
                <StateDot tone="good">{k.live}</StateDot>
              )}
            </TableCell>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">{f.date(key.createdAt)}</TableCell>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
              {key.lastUsedAt ? f.ago(key.lastUsedAt) : t.admin.common.never}
            </TableCell>
            <TableCell numeric>{f.n(key.requests30d)}</TableCell>
            <TableCell numeric>{f.n(key.rows30d)}</TableCell>
            <TableCell>
              <Usage usage={key.usage} />
            </TableCell>
            <TableCell className="text-right">
              {!key.revokedAt && (
                <Confirm
                  trigger={
                    <Button variant="destructive" size="sm">
                      {k.revoke}
                    </Button>
                  }
                  title={k.revokeTitle(key.name)}
                  description={k.revokeBody}
                  confirm={k.revoke}
                  onConfirm={() => send('delete', pageHref(`/admin/data-keys/${key.id}`))}
                />
              )}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** Requests per UTC day over the last 30, as small bars (a day with none is a gap). */
function Usage({ usage }: { usage: DataKey['usage'] }) {
  const f = useFormat()
  const byDay = new Map(usage.map((u) => [u.day, u.requests]))
  const days = Array.from({ length: 30 }, (_, i) =>
    new Date(Date.now() - (29 - i) * 86_400_000).toISOString().slice(0, 10),
  )
  const top = Math.max(1, ...usage.map((u) => u.requests))
  return (
    <div
      className="flex h-6 w-32 items-end gap-px"
      role="img"
      aria-label={usage.map((u) => `${u.day}: ${f.n(u.requests)}`).join(', ') || '0'}
    >
      {days.map((day) => {
        const n = byDay.get(day) ?? 0
        return (
          <div
            key={day}
            className={n ? 'flex-1 rounded-t-[1px] bg-brand' : 'flex-1 bg-tint'}
            style={{ height: n ? `${Math.max(12, (n / top) * 100)}%` : '2px' }}
            title={`${day}: ${f.n(n)}`}
          />
        )
      })}
    </div>
  )
}

/** A command to run on the server, with a button that copies it. */
function Command({ text }: { text: string }) {
  const t = useT()
  const [copied, setCopied] = useState(false)
  return (
    <div className="flex items-center gap-2 rounded-lg border bg-muted/40 py-1 pr-1 pl-3">
      <code className="min-w-0 flex-1 truncate font-mono text-xs">{text}</code>
      <Button
        variant="ghost"
        size="icon-xs"
        aria-label={copied ? t.common.copied : t.common.copy}
        onClick={() =>
          void navigator.clipboard.writeText(text).then(() => {
            setCopied(true)
            setTimeout(() => setCopied(false), 1500)
          })
        }
      >
        {copied ? <CheckIcon /> : <CopyIcon />}
      </Button>
    </div>
  )
}
