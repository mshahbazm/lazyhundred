/** A list of jobs as the admin area shows it: the jobs page and a company's page share it. */
import { Link } from '@inertiajs/react'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { JobRow } from '@/types/admin'
import { Chips, useFormat, wordFor } from './kit'

export function JobsTable({ rows, hideCompany }: { rows: JobRow[]; hideCompany?: boolean }) {
  const t = useT()
  const j = t.admin.jobs
  const f = useFormat()
  const closed = rows.some((r) => r.status === 'closed')
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{j.job}</TableHead>
          {!hideCompany && <TableHead>{j.company}</TableHead>}
          <TableHead>{t.admin.companies.ats}</TableHead>
          <TableHead>{j.countries}</TableHead>
          <TableHead>{j.category}</TableHead>
          <TableHead>{j.workplace}</TableHead>
          <TableHead>{j.firstSeen}</TableHead>
          {closed && <TableHead>{j.closedAt}</TableHead>}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((r) => (
          <TableRow key={r.id}>
            <TableCell className="max-w-80">
              <Link
                href={pageHref(`/admin/jobs/${r.id}`)}
                className="block truncate font-medium underline-offset-4 hover:underline"
              >
                {r.title}
              </Link>
            </TableCell>
            {!hideCompany && (
              <TableCell className="max-w-48 truncate text-xs">
                {r.company ? (
                  <Link
                    href={pageHref(`/admin/companies/${r.company.id}`)}
                    className="underline-offset-4 hover:underline"
                  >
                    {r.company.name}
                  </Link>
                ) : (
                  <span className="text-muted-foreground">—</span>
                )}
              </TableCell>
            )}
            <TableCell className="font-mono text-xs">{r.source}</TableCell>
            <TableCell>
              <Chips values={r.countries} max={3} />
            </TableCell>
            <TableCell className="text-xs">
              {r.category ? wordFor(t.jobs.categories, r.category) : <span className="text-muted-foreground">—</span>}
            </TableCell>
            <TableCell className="text-xs">
              {r.workplaceType ? j.workplaces[r.workplaceType] : <span className="text-muted-foreground">—</span>}
            </TableCell>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground" title={f.dateTime(r.firstSeenAt)}>
              {f.ago(r.firstSeenAt)}
            </TableCell>
            {closed && (
              <TableCell className="text-xs whitespace-nowrap text-muted-foreground" title={f.dateTime(r.closedAt)}>
                {f.ago(r.closedAt)}
              </TableCell>
            )}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
