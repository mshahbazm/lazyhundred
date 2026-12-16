/** Admin: everyone with an account, newest first, filtered from the address. */
import { Link } from '@inertiajs/react'
import { UsersIcon } from 'lucide-react'
import { PlanLabel, wordFor, SearchField, SelectFilter, useFormat, YesNoFilter } from '@/components/admin/kit'
import { isFiltered, useFilters } from '@/components/admin/filters'
import { ListPage } from '@/components/admin/list-page'
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { ListPage as Page, UserFilters, UserRow } from '@/types/admin'

type Props = { filters: UserFilters; options: { plans: string[] }; rows: Page<UserRow> }

export default function AdminUsers({ filters: current, options, rows }: Props) {
  const t = useT()
  const u = t.admin.users
  const [filters, set] = useFilters(current)
  return (
    <ListPage
      rows={rows}
      filtered={isFiltered(filters)}
      empty={{ title: u.empty, body: u.emptyBody, icon: <UsersIcon /> }}
      filters={
        <>
          <SearchField value={filters.q || undefined} onChange={(q) => set({ q })} placeholder={u.searchPlaceholder} />
          <SelectFilter
            label={u.plan}
            value={filters.plan || undefined}
            anyLabel={t.admin.common.any}
            options={options.plans.map((v) => ({ value: v, label: wordFor(t.settings.plans, v) }))}
            onChange={(plan) => set({ plan })}
          />
          <SelectFilter
            label={u.role}
            value={filters.role || undefined}
            anyLabel={t.admin.common.any}
            options={[
              { value: 'admin', label: u.admin },
              { value: 'user', label: u.user },
            ]}
            onChange={(role) => set({ role })}
          />
          <YesNoFilter
            label={u.profile}
            value={filters.hasProfile ?? undefined}
            onChange={(hasProfile) => set({ hasProfile })}
          />
        </>
      }
    >
      {(rows) => <UsersTable rows={rows} />}
    </ListPage>
  )
}

AdminUsers.layout = { fill: true }

function UsersTable({ rows }: { rows: UserRow[] }) {
  const t = useT()
  const u = t.admin.users
  const f = useFormat()
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{u.person}</TableHead>
          <TableHead>{u.plan}</TableHead>
          <TableHead>{u.profile}</TableHead>
          <TableHead numeric>{u.saved}</TableHead>
          <TableHead numeric>{u.applied}</TableHead>
          <TableHead numeric>{u.cvs}</TableHead>
          <TableHead numeric>{u.mcp}</TableHead>
          <TableHead>{u.joined}</TableHead>
          <TableHead>{u.lastSeen}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((r) => (
          <TableRow key={r.id}>
            <TableCell className="max-w-72">
              <Link href={pageHref(`/admin/users/${r.id}`)} className="group block min-w-0 rounded-md focus-ring">
                <span className="flex items-center gap-2">
                  <span className="truncate font-medium group-hover:underline">{r.name || r.email}</span>
                  {r.role === 'admin' && <Badge variant="default">{u.admin}</Badge>}
                </span>
                {r.name && <span className="block truncate text-xs text-muted-foreground">{r.email}</span>}
              </Link>
            </TableCell>
            <TableCell>
              <PlanLabel user={r} />
            </TableCell>
            <TableCell className="text-xs">
              {r.hasProfile ? t.admin.common.yes : <span className="text-muted-foreground">{t.admin.common.no}</span>}
            </TableCell>
            <TableCell numeric>{f.n(r.savedJobs)}</TableCell>
            <TableCell numeric>{f.n(r.applications)}</TableCell>
            <TableCell numeric>{f.n(r.cvs)}</TableCell>
            <TableCell numeric>{f.n(r.connectedApps)}</TableCell>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">{f.date(r.createdAt)}</TableCell>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
              {r.lastSeenAt ? f.ago(r.lastSeenAt) : t.admin.common.never}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
