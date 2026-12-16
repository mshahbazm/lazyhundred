/** Admin log entries as a table: the log page shows them all, a person's page those about them. */
import { Link } from '@inertiajs/react'
import { MoveRightIcon } from 'lucide-react'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { LogEntry } from '@/types/admin'
import { useFormat } from './kit'

export function LogTable({ rows, hideTarget }: { rows: LogEntry[]; hideTarget?: boolean }) {
  const t = useT()
  const l = t.admin.log
  const f = useFormat()
  // Translate the display of old entries without changing the recorded event.
  const display = (action: LogEntry['action'], value: string | null) => {
    if (!value || action !== 'set_plan') return value ?? '—'
    const match = /^(free|pro|ultra|pass|starter|max|pro_weekly|pro_monthly|ultra_monthly)(?: until (\d{4}-\d{2}-\d{2}))?$/.exec(value)
    if (!match) return value
    const [, code, date] = match
    const plan = t.settings.plans[code === 'free' ? 'free' : code.startsWith('ultra') ? 'ultra' : 'pro']
    return date ? plan + ' ' + t.admin.user.until(date) : plan
  }
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{l.when}</TableHead>
          <TableHead>{l.who}</TableHead>
          <TableHead>{l.what}</TableHead>
          {!hideTarget && <TableHead>{l.target}</TableHead>}
          <TableHead>{l.change}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((e) => (
          <TableRow key={e.id}>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">{f.dateTime(e.createdAt)}</TableCell>
            <TableCell className="text-xs">
              {e.actor ? (
                <Link href={pageHref(`/admin/users/${e.actor.id}`)} className="underline-offset-4 hover:underline">
                  {e.actor.email}
                </Link>
              ) : (
                <span className="text-muted-foreground">{l.commandLine}</span>
              )}
            </TableCell>
            <TableCell className="text-sm font-medium whitespace-nowrap">{l.actions[e.action]}</TableCell>
            {!hideTarget && (
              <TableCell className="text-xs">
                {e.target.kind === 'user' ? (
                  <Link href={pageHref(`/admin/users/${e.target.id}`)} className="underline-offset-4 hover:underline">
                    {e.target.label}
                  </Link>
                ) : (
                  e.target.label
                )}
              </TableCell>
            )}
            <TableCell className="text-xs">
              {(e.before || e.after) && (
                <span className="inline-flex items-center gap-1.5 font-mono text-[0.75rem]">
                  <span className="text-muted-foreground">{display(e.action, e.before)}</span>
                  <MoveRightIcon className="size-3 text-muted-foreground" aria-hidden="true" />
                  <span>{display(e.action, e.after)}</span>
                </span>
              )}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
