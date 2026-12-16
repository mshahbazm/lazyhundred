/** Admin: every company, filtered and ordered from the address (so a filtered list can be shared or bookmarked). */
import { Link } from '@inertiajs/react'
import { Building2Icon } from 'lucide-react'
import {
  Chips,
  CompanyMark,
  humanize,
  SearchField,
  SelectFilter,
  useCountryOptions,
  useFormat,
  YesNoFilter,
} from '@/components/admin/kit'
import { isFiltered, useFilters } from '@/components/admin/filters'
import { ListPage } from '@/components/admin/list-page'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'
import type { CompanyFilters, CompanyRow, ListPage as Page } from '@/types/admin'

type Props = {
  filters: CompanyFilters
  options: { industries: string[]; sizes: string[]; ats: string[] }
  rows: Page<CompanyRow>
}

export default function AdminCompanies({ filters: current, options, rows }: Props) {
  const t = useT()
  const c = t.admin.companies
  const countries = useCountryOptions()
  const [filters, set] = useFilters(current)
  return (
    <ListPage
      rows={rows}
      filtered={isFiltered(filters, ['sort'])}
      empty={{ title: c.empty, body: c.emptyBody, icon: <Building2Icon /> }}
      filters={
        <>
          <SearchField value={filters.q || undefined} onChange={(q) => set({ q })} placeholder={c.searchPlaceholder} />
          <YesNoFilter
            label={c.hasWebsite}
            value={filters.hasWebsite ?? undefined}
            onChange={(hasWebsite) => set({ hasWebsite })}
          />
          <SelectFilter
            label={c.industry}
            value={filters.industry || undefined}
            anyLabel={t.admin.common.any}
            options={options.industries.map((v) => ({ value: v, label: humanize(v) }))}
            onChange={(industry) => set({ industry })}
          />
          <SelectFilter
            label={c.country}
            value={filters.country || undefined}
            anyLabel={t.admin.common.any}
            options={countries}
            onChange={(country) => set({ country })}
          />
          <SelectFilter
            label={c.ats}
            value={filters.ats || undefined}
            anyLabel={t.admin.common.any}
            options={options.ats.map((v) => ({ value: v, label: v }))}
            onChange={(ats) => set({ ats })}
          />
          <SelectFilter
            label={c.size}
            value={filters.size || undefined}
            anyLabel={t.admin.common.any}
            options={options.sizes.map((v) => ({ value: v, label: v }))}
            onChange={(size) => set({ size })}
          />
          <SelectFilter
            label={c.sort}
            value={filters.sort || 'open_jobs'}
            options={[
              { value: 'open_jobs', label: c.sortOpenJobs },
              { value: 'newest', label: c.sortNewest },
            ]}
            onChange={(sort) => set({ sort: sort === 'open_jobs' ? undefined : sort })}
          />
        </>
      }
    >
      {(rows) => <CompaniesTable rows={rows} />}
    </ListPage>
  )
}

AdminCompanies.layout = { fill: true }

function CompaniesTable({ rows }: { rows: CompanyRow[] }) {
  const t = useT()
  const c = t.admin.companies
  const f = useFormat()
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{c.company}</TableHead>
          <TableHead>{c.industry}</TableHead>
          <TableHead>{c.country}</TableHead>
          <TableHead>{c.size}</TableHead>
          <TableHead numeric>{c.openJobs}</TableHead>
          <TableHead numeric>{c.new30d}</TableHead>
          <TableHead>{c.ats}</TableHead>
          <TableHead>{c.added}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((r) => (
          <TableRow key={r.id}>
            <TableCell className="max-w-72">
              <Link
                href={pageHref(`/admin/companies/${r.id}`)}
                className="group flex min-w-0 items-center gap-2.5 focus-ring rounded-md"
              >
                <CompanyMark name={r.name} logoUrl={r.logoUrl} />
                <span className="min-w-0">
                  <span className="block truncate font-medium group-hover:underline">{r.name}</span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {r.website ?? '—'}
                    {r.kind === 'agency' || r.kind === 'staffing' || r.kind === 'marketplace'
                      ? ` (${c.kinds[r.kind]})`
                      : ''}
                  </span>
                </span>
              </Link>
            </TableCell>
            <TableCell className="text-xs">
              {r.industry ? humanize(r.industry) : <span className="text-muted-foreground">—</span>}
            </TableCell>
            <TableCell className="font-mono text-xs">{r.country ?? '—'}</TableCell>
            <TableCell className="font-mono text-xs whitespace-nowrap">{r.size ?? '—'}</TableCell>
            <TableCell numeric>{f.n(r.openJobs)}</TableCell>
            <TableCell numeric>{f.n(r.newJobs30d)}</TableCell>
            <TableCell>
              <Chips values={r.ats} max={2} />
            </TableCell>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">{f.date(r.createdAt)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
